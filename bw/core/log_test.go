package core

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// returns an app and a logger that records to its log and writes to `out` at `level`.
func log_app(t *testing.T, level slog.Level) (*App, *slog.Logger, *bytes.Buffer) {
	t.Helper()
	app := NewApp()
	go app.ProcessUpdateLoop()
	t.Cleanup(app.Stop)
	out := &bytes.Buffer{}
	return app, slog.New(app.LogHandler(slog.NewTextHandler(out, &slog.HandlerOptions{Level: level}))), out
}

func log_messages(app *App) []string {
	out := []string{}
	for _, item := range app.Log() {
		out = append(out, item.Message)
	}
	return out
}

func TestLog__metadata(t *testing.T) {
	app, logger, out := log_app(t, slog.LevelInfo)
	before := time.Now()
	logger.With("host", "github").WithGroup("req").Warn("failed", About("a"), "error", errors.New("no such host"), "status", 500)

	actual := app.Log()
	assert.Len(t, actual, 1)
	assert.Equal(t, "failed", actual[0].Message)
	assert.Equal(t, slog.LevelWarn, actual[0].Level)
	assert.Equal(t, "a", actual[0].Meta.ItemID)
	assert.Equal(t, `host=github req.error="no such host" req.status=500`, actual[0].Meta.Details)
	assert.WithinRange(t, actual[0].Time, before, time.Now())
	assert.Contains(t, out.String(), "failed")
	assert.NotContains(t, out.String(), log_item_key, "the terminal is not told the ID")
}

func TestLog__item_id_from_with(t *testing.T) {
	app, logger, out := log_app(t, slog.LevelInfo)
	logger.With(About("a")).Info("hello")
	assert.Equal(t, "a", app.Log()[0].Meta.ItemID)
	assert.NotContains(t, out.String(), log_item_key)
}

func TestLog__levels_recorded(t *testing.T) {
	for _, given := range []struct {
		terminal slog.Level
		expected []string
	}{
		{slog.LevelError, []string{"info", "warn"}},
		{slog.LevelInfo, []string{"info", "warn"}},
		{slog.LevelDebug, []string{"debug about", "info", "warn"}},
	} {
		app, logger, out := log_app(t, given.terminal)
		logger.Debug("debug")
		logger.Debug("debug about", About("a"))
		logger.Info("info")
		logger.Warn("warn")
		assert.Equal(t, given.expected, log_messages(app), given.terminal)
		assert.Equal(t, given.terminal == slog.LevelError, out.Len() == 0, "the terminal keeps its own level")
	}
}

func TestLog__oldest_removed(t *testing.T) {
	app, logger, _ := log_app(t, slog.LevelError)
	for i := range LOG_MAX + 1 {
		logger.Info(fmt.Sprint(i))
	}
	actual := app.Log()
	assert.Len(t, actual, LOG_MAX)
	assert.Equal(t, "1", actual[0].Message)
}

func TestLog__from_inside_a_state_update(t *testing.T) {
	app, logger, _ := log_app(t, slog.LevelError)
	app.UpdateState(func(s State) State {
		for range 500 { // more than the update channel holds
			logger.Info("inside")
		}
		return s
	}).Wait()
	assert.Len(t, app.Log(), 500)
}

func TestLog__concurrent(t *testing.T) {
	app, logger, _ := log_app(t, slog.LevelError)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 100 {
				logger.Warn("x", About("a"))
				app.LogCounts()
				app.RestartLogCounts("b")
			}
		})
	}
	wg.Wait()
	assert.Len(t, app.Log(), 800)
	idx := map[uint64]bool{}
	for _, item := range app.Log() {
		idx[item.ID] = true
	}
	assert.Len(t, idx, 800, "each has its own ID")
}

// --- counting

func TestLogCounts(t *testing.T) {
	app, logger, _ := log_app(t, slog.LevelDebug)
	logger.Warn("one", About("a"))
	logger.Warn("two", About("a"))
	logger.Warn("two", About("a"))
	logger.Warn("two", About("a"), "status", 500)
	logger.Error("three", About("a"))
	logger.Info("four", About("a"))
	logger.Debug("five", About("a"))
	logger.Warn("one", About("b"))
	logger.Warn("one")

	by_id, total := app.LogCounts()
	assert.Equal(t, LogCount{Debug: 1, Info: 1, Warn: 3, Error: 1}, by_id["a"])
	assert.Equal(t, LogCount{Warn: 1}, by_id["b"])
	assert.Equal(t, LogCount{Warn: 1}, by_id[""])
	assert.Equal(t, LogCount{Debug: 1, Info: 1, Warn: 5, Error: 1}, total)
}

func TestLogCount_String(t *testing.T) {
	for expected, given := range map[string]LogCount{
		"":                    {Info: 3, Debug: 1},
		"1 warning":           {Warn: 1},
		"2 warnings":          {Warn: 2, Info: 1},
		"1 error":             {Error: 1},
		"2 errors, 1 warning": {Error: 2, Warn: 1},
	} {
		assert.Equal(t, expected, given.String())
	}
}

func TestRestartLogCounts(t *testing.T) {
	app, logger, _ := log_app(t, slog.LevelError)
	warn := func(id string) { logger.Warn("x", About(id)) }
	counted := func() string {
		by_id, _ := app.LogCounts()
		out := []string{}
		for _, id := range []string{"a", "a/1", "a/1/2", "b"} {
			if by_id[id].Warn > 0 {
				out = append(out, id)
			}
		}
		return strings.Join(out, " ")
	}
	child := MakeResult(NS{}, 1, "a/1")
	child.ParentID = "a"
	grandchild := MakeResult(NS{}, 1, "a/1/2")
	grandchild.ParentID = "a/1"
	app.AddReplaceResults(MakeResult(NS{}, 1, "a"), child, grandchild, MakeResult(NS{}, 1, "b")).Wait()

	for _, id := range []string{"a", "a/1", "a/1/2", "b"} {
		warn(id)
	}
	assert.Equal(t, "a a/1 a/1/2 b", counted())
	app.RestartLogCounts("a/1")
	assert.Equal(t, "a b", counted())
	app.RestartLogCounts("a")
	assert.Equal(t, "b", counted())
	warn("a/1")
	assert.Equal(t, "a/1 b", counted())
	app.RestartAllLogCounts()
	assert.Equal(t, "", counted())
	warn("b")
	assert.Equal(t, "b", counted())
	assert.Len(t, app.Log(), 6, "every message is still in the log")
}

// --- telling observers

type log_observer struct{ on_log func() }

func (lo log_observer) OnResultsChanged(_, _ *Snapshot) {}
func (lo log_observer) OnAction(a Action) {
	if a.Type == ACTION_LOG_CHANGED {
		lo.on_log()
	}
}

// observers are told after the last message, but not once for each.
func TestLog__announced(t *testing.T) {
	app := NewApp()
	seen, told := 0, 0
	done := make(chan bool, 1000)
	app.AddObserver(log_observer{func() {
		told++
		seen = len(app.Log())
		if seen == 1000 {
			done <- true
		}
	}})
	logger := slog.New(app.LogHandler(slog.DiscardHandler))
	for range 1000 {
		logger.Info("x")
	}
	go app.ProcessUpdateLoop()
	t.Cleanup(app.Stop)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("not told of the last message")
	}
	app.Flush()
	assert.Less(t, told, 10)

	version := app.LogVersion()
	app.RestartAllLogCounts()
	assert.Greater(t, app.LogVersion(), version, "observers are told of a restart too")
}
