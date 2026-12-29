package core

import (
	"errors"
	"log/slog"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/quick"
	"time"

	"github.com/stretchr/testify/assert"
)

var test_private = private_details{home: "/home/alice", user: "alice", host: "rama"}

func Test_sanitise(t *testing.T) {
	for given, expected := range map[string]string{
		"/home/alice/wow/AddOns": "~/wow/AddOns",
		"/home/alice":            "~",
		"in /home/alice.":        "in ~.",
		"file:///home/alice/wow": "file://~/wow",
		"/home/alice2/wow":       "/home/alice2/wow",
		"/run/media/alice/wow":   "/run/media/<user>/wow",
		"/mnt/home/alice/wow":    "/mnt/home/<user>/wow",
		"owner=alice":            "owner=<user>",
		"alice@rama":             "<user>@<host>",
		"/wow/alice-frames malice alice_x alice.db": "/wow/alice-frames malice alice_x alice.db",
		"https://example.org/a.zip?sig=abc":         "https://example.org/a.zip",
		`url="https://example.org/a?x=1&y=2" n=1`:   `url="https://example.org/a" n=1`,
		"what? nothing": "what? nothing",
		"":              "",
	} {
		assert.Equal(t, expected, sanitise(given, test_private), given)
	}
	assert.Equal(t, `dir="~\\wow"`, sanitise(`dir="C:\\Users\\alice\\wow"`, private_details{home: `C:\Users\alice`, user: "alice"}), "as slog quotes it")
	assert.Equal(t, "file://~/wow", sanitise("file:///home/al%20ice/wow", private_details{home: "/home/al ice", user: "al ice"}))
	assert.Equal(t, "a /b c", sanitise("a /b c", private_details{home: "/"}), "nothing is known")
}

// no private value is left as a whole path segment, wherever it was.
func Test_sanitise__nothing_private_left(t *testing.T) {
	segments := []string{"alice", "rama", "home", "wow", "AddOns", "alice-frames", "malice", "x.y", "ünï"}
	private_segment := regexp.MustCompile(`(^|[/ ="])(alice|rama)([/ ="]|$)`)
	check := func(seed int64) bool {
		r := rand.New(rand.NewSource(seed))
		text := ""
		for range 1 + r.Intn(8) {
			text += []string{"/", " ", "=", `"`, "/home/alice/"}[r.Intn(5)] + segments[r.Intn(len(segments))]
		}
		actual := sanitise(text, test_private)
		return !private_segment.MatchString(actual) && actual == sanitise(actual, test_private)
	}
	assert.NoError(t, quick.Check(check, &quick.Config{MaxCount: 5000}))
}

func Test_log_file_header(t *testing.T) {
	env := map[string]string{"XDG_SESSION_TYPE": "wayland", "XDG_CURRENT_DESKTOP": "KDE", "APPIMAGE": "/home/alice/strongbox.appimage"}
	actual := log_file_header("strongbox", "8.0.0", func(key string) string { return env[key] }, "NAME=x\nPRETTY_NAME=\"Arch Linux\"\n")
	assert.True(t, strings.HasPrefix(actual, "strongbox: 8.0.0\n"), actual)
	for _, expected := range []string{"Arch Linux", "wayland, KDE", "package: appimage\n", "go: go1."} {
		assert.Contains(t, actual, expected)
	}
	assert.NotContains(t, actual, "alice")

	actual = log_file_header("strongbox", "8.0.0", func(string) string { return "" }, "")
	assert.Contains(t, actual, "package: none\n")
	assert.Contains(t, actual, "session: unknown\n")
}

func TestOpenLogFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	now := time.Date(2026, 12, 27, 15, 4, 5, 0, time.Local)
	lf, err := open_log_file(dir, "strongbox", "8.0.0", now, test_private)
	assert.NoError(t, err)
	defer lf.Close()
	assert.Equal(t, filepath.Join(dir, "strongbox-20261227-150405.log"), lf.Path)

	logger := slog.New(lf.Handler(func(r slog.Record) bool { return r.Message == "drawing" }))
	logger.With("a", 1).WithGroup("b").Debug("drawing")
	logger.Debug("reading", "path", "/home/alice/a b")
	logger.Warn("failed", "url", "https://example.org/a?sig=abc", "error", errors.New("open /home/alice/x: no"))

	b, err := os.ReadFile(lf.Path)
	assert.NoError(t, err)
	actual := string(b)
	assert.True(t, strings.HasPrefix(actual, "strongbox: 8.0.0\n"))
	assert.Contains(t, actual, `path="~/a b"`)
	assert.Contains(t, actual, `url="https://example.org/a"`)
	assert.NotContains(t, actual, "alice")
	assert.NotContains(t, actual, "sig")
	assert.NotContains(t, actual, "drawing")
	stat, _ := os.Stat(lf.Path)
	assert.Equal(t, os.FileMode(0o600), stat.Mode().Perm())
	stat, _ = os.Stat(dir)
	assert.Equal(t, os.FileMode(0o700), stat.Mode().Perm())

	_, err = open_log_file(dir, "strongbox", "8.0.0", now, test_private)
	assert.Error(t, err, "an existing file is never written over")
}

func TestClearLogFiles(t *testing.T) {
	app := NewApp()
	app.SetDataDir(t.TempDir())
	assert.NoError(t, app.ClearLogFiles(), "there are none")
	assert.NoDirExists(t, LogDir(app.DataDir()))

	assert.NoError(t, os.MkdirAll(LogDir(app.DataDir()), 0o700))
	path := func(name string) string { return filepath.Join(LogDir(app.DataDir()), name) }
	for _, name := range []string{"strongbox-1.log", "strongbox-2.log", "notes.txt"} {
		assert.NoError(t, os.WriteFile(path(name), nil, 0o600))
	}
	app.State().SetKeyAnyVal(KV_LOG_FILE, path("strongbox-2.log"))
	assert.NoError(t, app.ClearLogFiles())
	assert.NoFileExists(t, path("strongbox-1.log"))
	assert.FileExists(t, path("strongbox-2.log"), "it is being written")
	assert.FileExists(t, path("notes.txt"))
}

// the home directory left out is the one paths are made from.
func Test_find_private_details__home(t *testing.T) {
	t.Setenv("HOME", "/elsewhere")
	assert.Equal(t, HomePath(""), find_private_details().home)
	assert.Equal(t, "~/x", sanitise(HomePath("/x"), find_private_details()))
}
