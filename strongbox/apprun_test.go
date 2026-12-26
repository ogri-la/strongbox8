package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

// an empty entry in `LD_LIBRARY_PATH` is the current directory, so a library planted where
// the AppImage is started from would be loaded.
func TestAppRun__library_path(t *testing.T) {
	app_dir, err := filepath.EvalSymlinks(t.TempDir())
	assert.NoError(t, err)
	script, err := os.ReadFile("../AppImage/AppRun")
	assert.NoError(t, err)
	assert.NoError(t, os.MkdirAll(filepath.Join(app_dir, "usr/bin"), 0o755))
	assert.NoError(t, os.WriteFile(filepath.Join(app_dir, "AppRun"), script, 0o755))
	stub := "#!/bin/sh\nprintf %s \"$LD_LIBRARY_PATH\"\n"
	assert.NoError(t, os.WriteFile(filepath.Join(app_dir, "usr/bin/linux-amd64"), []byte(stub), 0o755))
	lib_dir := filepath.Join(app_dir, "usr/lib")

	cases := []struct {
		name     string
		given    []string
		expected string
	}{
		{"unset", nil, lib_dir},
		{"empty", []string{"LD_LIBRARY_PATH="}, lib_dir},
		{"set", []string{"LD_LIBRARY_PATH=/opt/lib"}, lib_dir + ":/opt/lib"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cmd := exec.Command(filepath.Join(app_dir, "AppRun"))
			cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, c.given...)
			actual, err := cmd.Output()
			assert.NoError(t, err)
			assert.Equal(t, c.expected, string(actual))
		})
	}
}
