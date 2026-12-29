package main

import (
	"bytes"
	"log/slog"
	"os"
	strongbox "strongbox/src"
	"testing"

	"github.com/stretchr/testify/assert"
)

// INFO is the default, DEBUG is opt-in, and unknown levels are refused.
func Test_parse_args__verbosity(t *testing.T) {
	cases := []struct {
		given    []string
		expected slog.Level
	}{
		{nil, slog.LevelInfo},
		{[]string{"--verbosity", "debug"}, slog.LevelDebug},
		{[]string{"-verbosity=warn"}, slog.LevelWarn},
		{[]string{"--verbosity", "error"}, slog.LevelError},
	}
	for _, c := range cases {
		actual, err := parse_args(c.given)
		assert.NoError(t, err, c.given)
		assert.Equal(t, c.expected, actual.logging_level, c.given)
	}
	for _, given := range [][]string{{"--verbosity", "fatal"}, {"--bogus"}} {
		_, err := parse_args(given)
		assert.Error(t, err, given)
	}
}

func Test_parse_args__version(t *testing.T) {
	actual, err := parse_args([]string{"--version"})
	assert.NoError(t, err)
	assert.True(t, actual.version)

	actual, err = parse_args(nil)
	assert.NoError(t, err)
	assert.False(t, actual.version)
}

func Test_parse_args__debug(t *testing.T) {
	for _, given := range [][]string{{"--debug"}, {"--debug", "--verbosity", "error"}} {
		actual, err := parse_args(given)
		assert.NoError(t, err)
		assert.True(t, actual.debug)
		assert.Equal(t, slog.LevelDebug, actual.logging_level)
	}
	actual, _ := parse_args(nil)
	assert.False(t, actual.debug)
}

// every message reaches both the terminal and the file.
func Test_with_log_file(t *testing.T) {
	var terminal bytes.Buffer
	logger, path, err := with_log_file(make_logger(&terminal, slog.LevelDebug, func(string) string { return "1" }), t.TempDir())
	assert.NoError(t, err)
	logger.Debug("a detail")
	b, err := os.ReadFile(path)
	assert.NoError(t, err)
	assert.Contains(t, string(b), "strongbox: "+strongbox.VERSION)
	assert.Contains(t, string(b), "a detail")
	assert.Contains(t, terminal.String(), "a detail")
}

func Test_make_logger__no_color(t *testing.T) {
	cases := []struct {
		given    map[string]string
		expected bool // the output is coloured
	}{
		{map[string]string{}, true},
		{map[string]string{"NO_COLOR": ""}, true},
		{map[string]string{"NO_COLOR": "1"}, false},
	}
	for _, c := range cases {
		var out bytes.Buffer
		make_logger(&out, slog.LevelInfo, func(key string) string { return c.given[key] }).Warn("a problem", "key", "val")
		assert.Contains(t, out.String(), "a problem")
		assert.Equal(t, c.expected, bytes.Contains(out.Bytes(), []byte("\x1b[")), "%v", c.given)
	}
}
