package core

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// opening web pages and local directories outside the app. links come from addons and their
// hosts, so what can be opened is decided here and nowhere else.

// returns the "file" URL of the local file or directory `path`.
func FileURL(path string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path // "C:/Games" => "file:///C:/Games"
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

// returns the local path of the "file" URL `u`.
func file_url_path(u *url.URL) string {
	path := u.Path
	if len(path) > 2 && path[2] == ':' && runtime.GOOS == "windows" {
		path = path[1:] // "/C:/Games" => "C:/Games"
	}
	return filepath.FromSlash(path)
}

// returns what to open for the link `raw_url`, and `false` when it is not one: only an "https" URL
// and the "file" URL of something that exists are links.
// a file is opened as the directory it is in, so a file from an addon is never run.
func LinkTarget(raw_url string) (string, bool) {
	u, err := url.Parse(raw_url)
	if err != nil {
		return "", false
	}
	switch {
	case u.Scheme == "https" && u.Hostname() != "" && u.User == nil:
		return u.String(), true
	case u.Scheme == "file" && u.Host == "" && filepath.IsAbs(file_url_path(u)):
		path := file_url_path(u)
		stat, err := os.Stat(path)
		if err != nil {
			return "", false
		}
		if !stat.IsDir() {
			path = filepath.Dir(path)
		}
		return path, true
	}
	return "", false
}

// returns the command that opens `target` with the desktop's program for it on `goos`.
func open_command(goos string, target string) []string {
	switch goos {
	case "windows":
		return []string{"rundll32", "url.dll,FileProtocolHandler", target}
	case "darwin":
		return []string{"open", target}
	default:
		return []string{"xdg-open", target}
	}
}

// opens `target`, a URL or an absolute path, without waiting for the program to close.
func open_target(target string) error {
	args := open_command(runtime.GOOS, target)
	cmd := exec.Command(args[0], args[1:]...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // detached, the program outlives the call
	return nil
}

// opens `raw_url` in the web browser or file manager.
// returns an error when it is not a link, see `LinkTarget`, or nothing can open it.
func (app *App) OpenLink(raw_url string) error {
	target, ok := LinkTarget(raw_url)
	if !ok {
		return fmt.Errorf("not a link that can be opened: %s", raw_url)
	}
	if err := app.OpenTarget(target); err != nil {
		return fmt.Errorf("failed to open %s: %w", target, err)
	}
	return nil
}
