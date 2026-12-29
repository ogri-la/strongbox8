package core

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLinkTarget(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Every Addon")
	file := filepath.Join(dir, "x.toc")
	assert.NoError(t, os.Mkdir(dir, 0o755))
	assert.NoError(t, os.WriteFile(file, nil, 0o644))
	for given, expected := range map[string]string{
		"https://github.com/a/b?x=1#y":        "https://github.com/a/b?x=1#y",
		FileURL(dir):                          dir,
		FileURL(file):                         dir,
		FileURL(filepath.Join(dir, "gone")):   "",
		"http://example.org":                  "",
		"https://":                            "",
		"https://user:secret@example.org/":    "",
		"javascript:alert(1)":                 "",
		"--help":                              "",
		dir:                                   "",
		"file://remote.host/share":            "",
		"see https://github.com/a/b for more": "",
		"https://example.org/\nhttps://other.org": "",
		"": "",
	} {
		actual, ok := LinkTarget(given)
		assert.Equal(t, expected, actual, given)
		assert.Equal(t, expected != "", ok, given)
	}
}

func TestFileURL(t *testing.T) {
	assert.Equal(t, "file:///a/b%20c", FileURL("/a/b c"))
	u, err := url.Parse(FileURL("/a/100%/ü?#x"))
	assert.NoError(t, err)
	assert.Equal(t, "/a/100%/ü?#x", u.Path)
}

func Test_open_command(t *testing.T) {
	for goos, expected := range map[string][]string{
		"linux":   {"xdg-open", "x"},
		"freebsd": {"xdg-open", "x"},
		"darwin":  {"open", "x"},
		"windows": {"rundll32", "url.dll,FileProtocolHandler", "x"},
	} {
		assert.Equal(t, expected, open_command(goos, "x"), goos)
	}
}

func TestApp_OpenLink(t *testing.T) {
	app := NewApp()
	opened := []string{}
	app.OpenTarget = func(target string) error { opened = append(opened, target); return nil }
	assert.NoError(t, app.OpenLink("https://github.com/a/b"))
	assert.Error(t, app.OpenLink("http://github.com/a/b"))
	assert.Error(t, app.OpenLink("/etc/passwd"))
	assert.Equal(t, []string{"https://github.com/a/b"}, opened)
}
