package strongbox

// checks shared by every parser of outside input: source IDs, URLs and text.
// a value that fails is refused where it enters, before it becomes a URL, a path or
// displayed text.

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	mapset "github.com/deckarep/golang-set/v3"
)

var ErrInvalidInput = errors.New("invalid input")

// the grammars of source IDs, by source. see the `strongbox/input-validation` spec.
var (
	github_owner_regex   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}$`)
	github_repo_regex    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	gitlab_segment_regex = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,254}$`)
	wowi_id_regex        = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)
)

// returns nil when `source_id` matches the grammar of `source`, otherwise an error
// wrapping `ErrInvalidInput`.
// only the supported sources have a grammar: any other source is an error.
func valid_source_id(source Source, source_id string) error {
	invalid := func() error {
		return fmt.Errorf("%w: %s source ID %q", ErrInvalidInput, source, source_id)
	}
	switch source {
	case SOURCE_GITHUB:
		owner, repo, found := strings.Cut(source_id, "/")
		if !found || !github_owner_regex.MatchString(owner) || !github_repo_regex.MatchString(repo) || repo == "." || repo == ".." {
			return invalid()
		}
	case SOURCE_GITLAB:
		segment_list := strings.Split(source_id, "/")
		if len(segment_list) < 2 || len(segment_list) > 3 {
			return invalid()
		}
		for _, segment := range segment_list {
			if !gitlab_segment_regex.MatchString(segment) {
				return invalid()
			}
		}
	case SOURCE_WOWI:
		if !wowi_id_regex.MatchString(source_id) {
			return invalid()
		}
	default:
		return fmt.Errorf("%w: unsupported source %q", ErrInvalidInput, source)
	}
	return nil
}

// the web hosts of each source, where addon pages are.
var SOURCE_WEB_HOSTS = map[Source][]string{
	SOURCE_GITHUB: {"github.com", "www.github.com"},
	SOURCE_GITLAB: {"gitlab.com", "www.gitlab.com"},
	SOURCE_WOWI:   {"www.wowinterface.com", "wowinterface.com"},
}

// returns the hosts a plain HTTP URL from input is converted to HTTPS on.
func known_hosts() mapset.Set[string] {
	host_set := mapset.NewSet(AllowedHosts()...)
	for _, host_list := range SOURCE_WEB_HOSTS {
		host_set.Append(host_list...)
	}
	return host_set
}

// returns `true` when `segment`, percent-decoded, could change what a URL path names.
func unsafe_path_segment(segment string) bool {
	if segment == "." || segment == ".." {
		return true
	}
	return strings.ContainsAny(segment, "/?#\\") || strings.ContainsFunc(segment, unicode.IsControl)
}

// returns the absolute HTTPS URL in `raw_url`, taken from input such as a catalogue, a
// `.toc` file or the user.
// a URL without a scheme is read as HTTPS. a plain HTTP URL is converted to HTTPS when its
// host is one strongbox knows and refused otherwise. the query and fragment are removed.
// returns an error wrapping `ErrInvalidInput` for any other scheme, user information, a
// port, no host, an IP address as the host, or a path segment that is `.`, `..` or holds
// `/`, `?`, `#`, `\` or a control character once percent-decoded.
// URLs strongbox builds itself are not passed through this.
func parse_input_url(raw_url string) (*url.URL, error) {
	invalid := func(reason string) error {
		return fmt.Errorf("%w: URL %q: %s", ErrInvalidInput, raw_url, reason)
	}
	given := strings.TrimSpace(raw_url)
	if !utf8.ValidString(given) || strings.ContainsFunc(given, unicode.IsControl) {
		return nil, invalid("not text")
	}
	switch {
	case strings.HasPrefix(given, "//"):
		given = "https:" + given
	case !strings.HasPrefix(given, "/"):
		// a scheme ends with ':' before any '/', '?' or '#'
		authority, _, _ := strings.Cut(given, "/")
		authority, _, _ = strings.Cut(authority, "?")
		authority, _, _ = strings.Cut(authority, "#")
		if !strings.Contains(authority, ":") {
			given = "https://" + given
		}
	}
	u, err := url.Parse(given)
	if err != nil {
		return nil, invalid(err.Error())
	}
	host := strings.ToLower(u.Hostname())
	switch {
	case u.Opaque != "":
		return nil, invalid("not a URL with a host")
	case u.User != nil:
		return nil, invalid("user information is not allowed")
	case u.Port() != "":
		return nil, invalid("a port is not allowed")
	case host == "":
		return nil, invalid("no host")
	case net.ParseIP(host) != nil:
		return nil, invalid("an IP address is not allowed")
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
	case "http":
		if !known_hosts().Contains(host) {
			return nil, invalid("only HTTPS is allowed")
		}
	default:
		return nil, invalid("only HTTPS is allowed")
	}
	for _, segment := range strings.Split(u.EscapedPath(), "/") {
		decoded, err := url.PathUnescape(segment)
		if err != nil || unsafe_path_segment(decoded) {
			return nil, invalid("unsafe path")
		}
	}
	return &url.URL{Scheme: "https", Host: host, Path: u.Path, RawPath: u.RawPath}, nil
}

// returns the path segments of the URL `raw_url` taken from input, when its host is one
// of the web hosts of `source`.
// the segments are percent-decoded and empty segments are dropped.
func source_url_segments(source Source, raw_url string) ([]string, bool) {
	u, err := parse_input_url(raw_url)
	if err != nil {
		return nil, false
	}
	if !slices.Contains(SOURCE_WEB_HOSTS[source], u.Hostname()) {
		return nil, false
	}
	segment_list := []string{}
	for _, segment := range strings.Split(u.Path, "/") {
		if segment != "" {
			segment_list = append(segment_list, segment)
		}
	}
	return segment_list, true
}

// returns nil when `s` is 1 to `max_size` characters of valid UTF-8 with no whitespace or
// control characters, as names are, otherwise an error wrapping `ErrInvalidInput`.
func valid_slug(s string, max_size int) error {
	if s == "" {
		return fmt.Errorf("%w: empty", ErrInvalidInput)
	}
	if strings.ContainsFunc(s, unicode.IsSpace) {
		return fmt.Errorf("%w: %q holds whitespace", ErrInvalidInput, s)
	}
	return valid_text(s, max_size, false)
}

// returns nil when the directory name `name` is valid UTF-8 with no control characters.
// names are never rewritten, they are paths: a directory that fails is skipped.
func valid_dir_name(name string) error {
	if !utf8.ValidString(name) {
		return fmt.Errorf("%w: not valid UTF-8", ErrInvalidInput)
	}
	if strings.ContainsFunc(name, unicode.IsControl) {
		return fmt.Errorf("%w: holds a control character", ErrInvalidInput)
	}
	return nil
}

// returns nil when `s` is valid UTF-8 of at most `max_size` characters with no control
// characters, otherwise an error wrapping `ErrInvalidInput`.
// `allow_breaks` also allows tab, line feed and carriage return.
func valid_text(s string, max_size int, allow_breaks bool) error {
	switch {
	case !utf8.ValidString(s):
		return fmt.Errorf("%w: text is not valid UTF-8", ErrInvalidInput)
	case utf8.RuneCountInString(s) > max_size:
		return fmt.Errorf("%w: text is longer than %d characters", ErrInvalidInput, max_size)
	}
	for _, r := range s {
		if allow_breaks && (r == '\t' || r == '\n' || r == '\r') {
			continue
		}
		if unicode.IsControl(r) {
			return fmt.Errorf("%w: text holds the control character %U", ErrInvalidInput, r)
		}
	}
	return nil
}
