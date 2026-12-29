package core

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// a log file the user can share in a public issue tracker.
// everything written to it goes through `sanitise`, so no code that logs has to remember to.

// the state key holding the path of the log file being written, if there is one.
const KV_LOG_FILE = "app.log-file"

// returns the directory log files are kept in.
func LogDir(data_dir string) string {
	return filepath.Join(data_dir, "logs")
}

// --- sanitising

// what a log file must not say about the user.
type private_details struct {
	home string // "/home/alice"
	user string // "alice"
	host string // "rama"
}

// returns the details of whoever is running the app. any that cannot be found are empty.
func find_private_details() private_details {
	private := private_details{}
	private.home, _ = os.UserHomeDir()
	private.host, _ = os.Hostname()
	if u, err := user.Current(); err == nil {
		private.home = u.HomeDir // as `HomePath` has it, whatever `$HOME` is
		private.user = u.Username
		if _, name, found := strings.Cut(u.Username, `\`); found {
			private.user = name // `DOMAIN\alice` on Windows
		}
	}
	return private
}

var url_query_regex = regexp.MustCompile(`(\w+://[^\s"?]+)\?[^\s"]*`)

// returns `true` for a character that continues a file name, so "alice" is not found in
// "alice-frames" or "malice".
func is_name_char(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-'
}

// returns `text` with each `name` that stands alone replaced: it is not part of a longer name.
//
//	"alice", "/media/alice/x"   "/media/<user>/x"
//	"alice", "alice."           "<user>."
//	"alice", "alice.db"         "alice.db"
func replace_name(text string, name string, replacement string) string {
	if name == "" {
		return text
	}
	out := strings.Builder{}
	rest := text
	last := utf8.RuneError // the character before `rest`
	for {
		i := strings.Index(rest, name)
		if i == -1 {
			out.WriteString(rest)
			return out.String()
		}
		if i > 0 {
			last, _ = utf8.DecodeLastRuneInString(rest[:i])
		}
		after := rest[i+len(name):]
		next, size := utf8.DecodeRuneInString(after)
		if next == '.' {
			next, _ = utf8.DecodeRuneInString(after[size:]) // "alice.db" but not "alice."
		}
		out.WriteString(rest[:i])
		if is_name_char(last) || is_name_char(next) {
			out.WriteString(name)
		} else {
			out.WriteString(replacement)
		}
		last, _ = utf8.DecodeLastRuneInString(name)
		rest = after
	}
}

// returns `text` without URL query strings, which may hold signatures, and with what `private`
// holds replaced: the home directory by "~", and the computer's and user's names by "<host>" and
// "<user>" where they are whole path segments or words.
func sanitise(text string, private private_details) string {
	text = url_query_regex.ReplaceAllString(text, "$1")
	if len(private.home) > 1 { // not "/"
		for _, home := range []string{
			private.home,
			strings.ReplaceAll(private.home, `\`, `\\`),                    // quoted by `slog`
			(&url.URL{Path: filepath.ToSlash(private.home)}).EscapedPath(), // in a "file://" URL
		} {
			text = replace_name(text, home, "~")
		}
	}
	text = replace_name(text, private.host, "<host>")
	return replace_name(text, private.user, "<user>")
}

// a writer that sanitises what passes through it. each write must be of whole lines, as those of
// `slog`'s handlers are.
type sanitising_writer struct {
	next    io.Writer
	private private_details
}

func (sw sanitising_writer) Write(b []byte) (int, error) {
	if _, err := io.WriteString(sw.next, sanitise(string(b), sw.private)); err != nil {
		return 0, err
	}
	return len(b), nil
}

// --- the file

// returns the start of a log file: what is running, and on what.
// `os_release` is the contents of `/etc/os-release`, or "".
func log_file_header(name string, version string, getenv func(string) string, os_release string) string {
	var system strings.Builder
	system.WriteString(runtime.GOOS + "/" + runtime.GOARCH)
	for line := range strings.Lines(os_release) {
		if val, found := strings.CutPrefix(strings.TrimSpace(line), "PRETTY_NAME="); found {
			system.WriteString(", " + strings.Trim(val, `"`))
		}
	}
	session := []string{}
	for _, key := range []string{"XDG_SESSION_TYPE", "XDG_CURRENT_DESKTOP"} {
		if val := getenv(key); val != "" {
			session = append(session, val)
		}
	}
	if len(session) == 0 {
		session = append(session, "unknown")
	}
	packaging := "none"
	switch {
	case getenv("FLATPAK_ID") != "":
		packaging = "flatpak"
	case getenv("APPIMAGE") != "":
		packaging = "appimage"
	}
	return fmt.Sprintf("%s: %s\nos: %s\nsession: %s\npackage: %s\ngo: %s\n\n", name, version, system.String(), strings.Join(session, ", "), packaging, runtime.Version())
}

type LogFile struct {
	Path string
	file *os.File
	out  io.Writer
}

// a `slog.Handler` that leaves out the messages `skip` accepts.
type skipping_handler struct {
	slog.Handler
	skip func(slog.Record) bool
}

func (sh skipping_handler) Handle(ctx context.Context, r slog.Record) error {
	if sh.skip(r) {
		return nil
	}
	return sh.Handler.Handle(ctx, r)
}

func (sh skipping_handler) WithAttrs(attr_list []slog.Attr) slog.Handler {
	return skipping_handler{sh.Handler.WithAttrs(attr_list), sh.skip}
}

func (sh skipping_handler) WithGroup(name string) slog.Handler {
	return skipping_handler{sh.Handler.WithGroup(name), sh.skip}
}

// returns a handler writing every message to the file, DEBUG included, but those `skip` accepts.
func (lf *LogFile) Handler(skip func(slog.Record) bool) slog.Handler {
	return skipping_handler{slog.NewTextHandler(lf.out, &slog.HandlerOptions{Level: slog.LevelDebug}), skip}
}

func (lf *LogFile) Close() error {
	return lf.file.Close()
}

// see `OpenLogFile`.
func open_log_file(dir string, name string, version string, now time.Time, private private_details) (*LogFile, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("failed to create log directory: %w", err)
	}
	path := filepath.Join(dir, fmt.Sprintf("%s-%s.log", name, now.Format("20060102-150405"))) // "strongbox-20261227-150405.log"
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("failed to create log file: %w", err)
	}
	lf := &LogFile{Path: path, file: file, out: sanitising_writer{file, private}}
	os_release, _ := os.ReadFile("/etc/os-release")
	if _, err := io.WriteString(lf.out, log_file_header(name, version, os.Getenv, string(os_release))); err != nil {
		file.Close()
		return nil, fmt.Errorf("failed to write log file: %w", err)
	}
	return lf, nil
}

// creates a log file in `dir` for the application `name` at `version`, readable only by the user.
// it is safe to share: see `sanitise` for what is left out.
func OpenLogFile(dir string, name string, version string) (*LogFile, error) {
	return open_log_file(dir, name, version, time.Now(), find_private_details())
}

// deletes the app's log files, except the one being written. a file that cannot be deleted does
// not stop the others, and is in the error returned.
func (app *App) ClearLogFiles() error {
	dir := LogDir(app.DataDir())
	entry_list, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	deleted := 0
	err_list := []error{}
	for _, entry := range entry_list {
		path := filepath.Join(dir, entry.Name())
		if filepath.Ext(path) != ".log" || path == app.State().GetKeyVal(KV_LOG_FILE) {
			continue
		}
		if err := os.Remove(path); err != nil {
			err_list = append(err_list, err)
			continue
		}
		deleted++
	}
	slog.Info("deleted log files", "num-files", deleted)
	return errors.Join(err_list...)
}
