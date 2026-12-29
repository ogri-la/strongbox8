package strongbox

import (
	"archive/zip"
	"bw/core"
	"bw/http_utils"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	mapset "github.com/deckarep/golang-set/v3"
)

// zip files: inspected before anything is extracted, extracted only when safe.

type ZipReport struct {
	Contents              []string           // every entry's normalised path
	TopLevelDirs          mapset.Set[string] // directories at the top level, including those only implied by a file's path
	TopLevelFiles         mapset.Set[string] // files at the top level
	UnsafeEntries         []string           // entries that would be written outside the destination, or are links
	InvalidNames          []string           // entries whose names are not portable, each with the reason
	CaseCollisions        []string           // paths that differ from another entry's path only by case
	EntryCount            int
	CompressedSizeBytes   int64
	DecompressedSizeBytes int64 // as declared by the entries, `math.MaxInt64` when the sum overflows
}

// a zip entry as its central directory describes it.
type zip_entry struct {
	Name             string // as recorded in the zip
	IsDir            bool
	IsLink           bool
	CompressedSize   uint64
	UncompressedSize uint64
}

// returns the zip entry path `name` normalised: forward slashes, no leading './'.
// a Windows-built zip may separate with backslashes.
func normalise_entry_name(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	return strings.TrimPrefix(name, "./")
}

// returns `true` when the normalised entry path `name` would stay inside the directory it
// is extracted into: not absolute, no drive letter, no '..' segment.
func safe_entry_name(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || (len(name) > 1 && name[1] == ':') {
		return false
	}
	if slices.Contains(strings.Split(name, "/"), "..") {
		return false
	}
	clean := path.Clean(name)
	return clean != "." && !strings.HasPrefix(clean, "../")
}

// returns `true` when `segment` is a device name Windows reserves, in any case, with or
// without an extension: "con", "NUL.tar.gz", "com1 .lua".
func reserved_device_name(segment string) bool {
	base, _, _ := strings.Cut(segment, ".")
	base = strings.ToUpper(strings.TrimRight(base, " "))
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return true
	}
	if len(base) > 3 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) {
		switch base[3:] {
		case "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³":
			return true
		}
	}
	return false
}

// returns why the normalised entry path `name` is not portable across Linux, macOS and
// Windows, or "" when it is.
// the rules are those of Windows, the strictest of the three, so an addon zip behaves the
// same everywhere.
func entry_name_error(name string) string {
	if !utf8.ValidString(name) {
		return "not valid UTF-8"
	}
	if strings.ContainsFunc(name, unicode.IsControl) {
		return "holds a control character"
	}
	if strings.ContainsAny(name, `<>:"|?*`) {
		return "holds a character not allowed on Windows"
	}
	segment_list := strings.Split(strings.TrimSuffix(name, "/"), "/")
	if len(segment_list) > MAX_ZIP_PATH_DEPTH {
		return fmt.Sprintf("deeper than %d directories", MAX_ZIP_PATH_DEPTH)
	}
	for _, seg := range segment_list {
		switch {
		case seg == "":
			return "has an empty path segment"
		case len(seg) > MAX_ZIP_SEGMENT_BYTES:
			return fmt.Sprintf("has a name longer than %d bytes", MAX_ZIP_SEGMENT_BYTES)
		case reserved_device_name(seg):
			return "uses a reserved Windows device name"
		case strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " "):
			return "has a name that ends in a dot or a space"
		}
	}
	return ""
}

// returns `path` folded for comparison on a case-insensitive file system.
func fold_case(path string) string {
	return strings.ToLower(strings.ToUpper(path))
}

// returns the paths in `name_list` that differ from another path only by case, sorted.
// every directory a path passes through is compared too, and only the shortest colliding
// paths are returned: "A/Media/x" and "A/media/x" collide at "A/Media" and "A/media".
func case_collisions(name_list []string) []string {
	first_seen := map[string]string{} // folded path => path as first seen
	collisions := mapset.NewSet[string]()
	for _, name := range name_list {
		segment_list := strings.Split(strings.TrimSuffix(name, "/"), "/")
		for i := range segment_list {
			p := strings.Join(segment_list[:i+1], "/")
			key := fold_case(p)
			seen, present := first_seen[key]
			if !present {
				first_seen[key] = p
				continue
			}
			if seen != p {
				collisions.Add(seen)
				collisions.Add(p)
				break
			}
		}
	}
	out := collisions.ToSlice()
	slices.Sort(out)
	return out
}

// returns `a` + `b`, or `math.MaxInt64` when the sum does not fit.
func add_size(a int64, b uint64) int64 {
	if b > uint64(math.MaxInt64-a) {
		return math.MaxInt64
	}
	return a + int64(b)
}

// returns the report on a zip holding the entries `entry_list`.
// a top-level directory without an entry of its own is still reported, implied by the
// paths of the files inside it, as many zip tools write no directory entries.
func zip_report(entry_list []zip_entry) ZipReport {
	report := ZipReport{
		Contents:       []string{},
		TopLevelDirs:   mapset.NewSet[string](),
		TopLevelFiles:  mapset.NewSet[string](),
		UnsafeEntries:  []string{},
		InvalidNames:   []string{},
		CaseCollisions: []string{},
		EntryCount:     len(entry_list),
	}
	portable := []string{}
	for _, e := range entry_list {
		name := normalise_entry_name(e.Name)
		if e.IsDir && !strings.HasSuffix(name, "/") {
			name += "/" // a directory is known by its slash wherever `Contents` is read
		}
		report.Contents = append(report.Contents, name)
		report.CompressedSizeBytes = add_size(report.CompressedSizeBytes, e.CompressedSize)
		report.DecompressedSizeBytes = add_size(report.DecompressedSizeBytes, e.UncompressedSize)

		if !safe_entry_name(name) || e.IsLink {
			report.UnsafeEntries = append(report.UnsafeEntries, e.Name)
			continue
		}
		if reason := entry_name_error(name); reason != "" {
			report.InvalidNames = append(report.InvalidNames, fmt.Sprintf("%q %s", e.Name, reason))
			continue
		}
		portable = append(portable, name)

		is_dir := e.IsDir || strings.HasSuffix(name, "/")
		bits := strings.Split(strings.TrimSuffix(name, "/"), "/")
		switch {
		case len(bits) > 1, is_dir:
			report.TopLevelDirs.Add(bits[0]) // note: no trailing slash
		default:
			report.TopLevelFiles.Add(bits[0])
		}
	}
	report.CaseCollisions = case_collisions(portable)
	return report
}

// returns the paths, top-level entries and sizes of the given `zipfile`.
// returns an error when the file is missing or cannot be opened as a .zip.
// reports on the .zip without extracting it, so the analysis can be tested separately
// from the extraction.
// clj: `zip.clj/zipfile-normal-entries`
func inspect_zipfile(zipfile string) (ZipReport, error) {
	if !core.FileExists(zipfile) {
		return ZipReport{}, fmt.Errorf("zipfile not found: %v", zipfile)
	}

	fh, err := zip.OpenReader(zipfile)
	if err != nil {
		return ZipReport{}, fmt.Errorf("failed to open .zip file for reading: %w", err)
	}
	defer fh.Close()

	entry_list := []zip_entry{}
	for _, f := range fh.File {
		entry_list = append(entry_list, zip_entry{
			Name:             f.Name,
			IsDir:            f.FileInfo().IsDir(),
			IsLink:           f.Mode()&os.ModeSymlink != 0,
			CompressedSize:   f.CompressedSize64,
			UncompressedSize: f.UncompressedSize64,
		})
	}
	return zip_report(entry_list), nil
}

// returns the game tracks the zip file at `zipfile` is for: those of every .toc file directly inside
// a top-level directory, read as an installed addon's are. empty when none are known.
// a .toc file over `MAX_SMALL_FILE` is ignored.
// returns an error when the zip file or a .toc file in it cannot be read.
func zip_game_tracks(zipfile PathToFile) (mapset.Set[GameTrackID], error) {
	fh, err := zip.OpenReader(zipfile)
	if err != nil {
		return nil, fmt.Errorf("failed to open .zip file for reading: %w", err)
	}
	defer fh.Close()

	game_tracks := mapset.NewSet[GameTrackID]()
	for _, f := range fh.File {
		name := normalise_entry_name(f.Name) // "EveryAddon/EveryAddon.toc"
		if strings.Count(name, "/") != 1 || path.Ext(name) != ".toc" || !f.Mode().IsRegular() {
			continue
		}
		b, err := read_zip_entry(f, MAX_SMALL_FILE)
		if err != nil {
			return nil, err
		}
		if int64(len(b)) > MAX_SMALL_FILE {
			slog.Debug("ignoring .toc file, it is too large", "zipfile", zipfile, "file", name)
			continue
		}
		contents := strings.TrimPrefix(string(b), "\uFEFF")
		game_tracks.Append(coerce_toc_data(parse_toc_file(contents), filepath.FromSlash(name)).GameTrackIDSet.ToSlice()...)
	}
	return game_tracks, nil
}

// returns the contents of `f`, reading at most `max_size`+1 bytes whatever size it declares.
func read_zip_entry(f *zip.File, max_size int64) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", f.Name, err)
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, max_size+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", f.Name, err)
	}
	return b, nil
}

// returns at most three of `names`, sorted, joined for an error message, with an ellipsis
// when there are more.
func first_three(names []string) string {
	names = slices.Clone(names)
	slices.Sort(names)
	joined := strings.Join(core.Take(3, names), ", ")
	if len(names) > 3 {
		joined += ", ..."
	}
	return joined
}

// returns an error when the .zip described by `report` is not a usable addon archive.
// an addon archive must have:
//   - only safe entries with portable names
//   - no paths that differ only by case
//   - at most `MAX_ZIP_ENTRIES` entries, declaring at most `MAX_ZIP_UNPACKED_BYTES`
//   - no top-level files
//   - at least one top-level directory, each with a .toc file directly inside it
//
// at most three offending entries are named in the error.
// clj: `zip/valid-addon-zip-file?`
func valid_addon_zip_file(report ZipReport) error {
	if len(report.UnsafeEntries) > 0 {
		return fmt.Errorf("addon zip file contains entries that would be written outside the addons directory: %s", first_three(report.UnsafeEntries))
	}

	if report.EntryCount > MAX_ZIP_ENTRIES {
		return fmt.Errorf("addon zip file has %d entries, more than the %d strongbox allows", report.EntryCount, MAX_ZIP_ENTRIES)
	}

	if report.DecompressedSizeBytes > MAX_ZIP_UNPACKED_BYTES {
		return fmt.Errorf("addon zip file unpacks to %s, more than the %s strongbox allows",
			http_utils.FormatSize(report.DecompressedSizeBytes), http_utils.FormatSize(MAX_ZIP_UNPACKED_BYTES))
	}

	if len(report.InvalidNames) > 0 {
		return fmt.Errorf("addon zip file contains names that are not portable: %s", first_three(report.InvalidNames))
	}

	if len(report.CaseCollisions) > 0 {
		return fmt.Errorf("addon zip file contains paths that differ only by case: %s", first_three(report.CaseCollisions))
	}

	if report.TopLevelFiles.Cardinality() > 0 {
		return fmt.Errorf("addon zip file contains top level files: %s", first_three(report.TopLevelFiles.ToSlice()))
	}

	if report.TopLevelDirs.Cardinality() == 0 {
		return fmt.Errorf("addon zip file contains no directories")
	}

	dirs_with_toc := mapset.NewSet[string]()
	for _, name := range report.Contents {
		bits := strings.Split(name, "/") // "EveryAddon/EveryAddon.toc" => ["EveryAddon", "EveryAddon.toc"]
		if len(bits) == 2 && strings.HasSuffix(strings.ToLower(bits[1]), ".toc") {
			dirs_with_toc.Add(bits[0])
		}
	}

	if missing := report.TopLevelDirs.Difference(dirs_with_toc); missing.Cardinality() != 0 {
		return fmt.Errorf("addon zip file contains top level directories missing a .toc file: %s", first_three(missing.ToSlice()))
	}

	return nil
}

// returns the top-level directories of an addon zip that do not share its most common
// three-character prefix, when they look like extra addons bundled in: the directories
// fall into several prefix groups, one group is largest, and the smallest group has
// three or fewer members.
// returns nothing for a single group, several equally large groups, or only large groups
// (such as Altoholic's 'Altoholic*' and 'DataStore*'), to avoid false alarms.
// clj: `zip.clj/inconsistently-prefixed`
func inconsistently_prefixed(top_level_dirs mapset.Set[string]) []string {
	const magnitude = 3
	grouped := map[string][]string{} // prefix => dirs
	for _, dir := range top_level_dirs.ToSlice() {
		prefix := dir
		if len(dir) > 3 {
			prefix = dir[:3]
		}
		grouped[prefix] = append(grouped[prefix], dir)
	}
	if len(grouped) < 2 {
		return nil
	}

	group_list := [][]string{}
	for _, dirs := range grouped {
		slices.Sort(dirs)
		group_list = append(group_list, dirs)
	}
	slices.SortFunc(group_list, func(a, b []string) int {
		if c := cmp.Compare(len(b), len(a)); c != 0 {
			return c
		}
		return cmp.Compare(a[0], b[0])
	})

	if len(group_list[len(group_list)-1]) > magnitude {
		return nil
	}
	all_equal := true
	for _, g := range group_list {
		all_equal = all_equal && len(g) == len(group_list[0])
	}
	if all_equal {
		return nil
	}

	suspicious := []string{}
	for _, g := range group_list[1:] {
		suspicious = append(suspicious, g...)
	}
	slices.Sort(suspicious)
	return suspicious
}

// creates each missing directory of the relative path `dir` in `root`, then sets each to
// mode 0o755. a directory in `made` was handled before and is skipped.
// refuses a path that passes through a symbolic link or a file, even one inside `root`.
func make_dirs(root *os.Root, made map[string]bool, dir string) error {
	segment_list := strings.Split(dir, "/")
	for i := range segment_list {
		p := strings.Join(segment_list[:i+1], "/")
		if made[p] {
			continue
		}
		info, err := root.Lstat(p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if err := root.Mkdir(p, 0o755); err != nil {
				return err
			}
		case err != nil:
			return err
		case info.Mode()&fs.ModeSymlink != 0:
			return fmt.Errorf("%s: is a symbolic link", p)
		case info.Mode().Type() != fs.ModeDir: // a Windows junction is irregular, not a link
			return fmt.Errorf("%s: is not a directory", p)
		}
		if err := root.Chmod(p, 0o755); err != nil {
			return err
		}
		made[p] = true
	}
	return nil
}

// extracts the single zip entry `f` into `root`, creating parent directories.
// directories get mode 0o755 and files 0o644, whatever the zip records, so nothing
// extracted is executable or writable by others.
// refuses an entry that would be written outside `root` or through a symbolic link.
func _unzip_file(root *os.Root, made map[string]bool, f *zip.File) error {
	name := normalise_entry_name(f.Name)
	if !safe_entry_name(name) || f.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s: illegal file path", f.Name)
	}

	if f.FileInfo().IsDir() || strings.HasSuffix(name, "/") {
		return make_dirs(root, made, strings.TrimSuffix(name, "/"))
	}
	if parent := path.Dir(name); parent != "." {
		if err := make_dirs(root, made, parent); err != nil {
			return err
		}
	}
	// an existing file is removed and a new one created, so another name for the same
	// file, such as a hard link, is never written through
	info, err := root.Lstat(name)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	case info.Mode()&fs.ModeSymlink != 0:
		return fmt.Errorf("%s: is a symbolic link", name)
	case !info.Mode().IsRegular():
		return fmt.Errorf("%s: is not a regular file", name)
	default:
		if err := root.Remove(name); err != nil {
			return err
		}
	}

	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()

	out, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, copy_err := io.Copy(out, rc)
	chmod_err := out.Chmod(0o644) // the umask may have removed bits
	close_err := out.Close()
	return errors.Join(copy_err, chmod_err, close_err)
}

// extracts the .zip at `source` into `destination`, returning the names of the entries
// extracted.
// nothing is written outside `destination` and no symbolic link is followed, see
// `_unzip_file`.
// stops at the first failure, which may leave `destination` partly written: callers
// validate the zip first, see `valid_addon_zip_file`.
func unzip_file(source, destination string) ([]string, error) {
	r, err := zip.OpenReader(source)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	if err := os.MkdirAll(destination, 0o755); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(destination)
	if err != nil {
		return nil, err
	}
	defer root.Close()

	made := map[string]bool{} // directories already created or checked
	extracted := []string{}
	for _, f := range r.File {
		if err := _unzip_file(root, made, f); err != nil {
			return extracted, err
		}
		extracted = append(extracted, f.Name)
	}
	return extracted, nil
}
