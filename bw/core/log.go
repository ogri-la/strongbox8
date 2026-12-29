package core

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// the log: a sequence of the messages the application logged, oldest first.
// a message may say which result it is about, by ID. results know nothing about the log, what is
// about a result is found by going through the list.
// it is kept apart from the result list, as jobs are, because every state update compares every
// result. changes are announced to observers with an `ACTION_LOG_CHANGED` action.

// the most messages kept. the oldest are removed first.
const LOG_MAX = 5000

// the title of a table column showing how each row is doing: how many errors and warnings the log has
// about it and the rows below it, what its provider says of it, and the progress of a job about it.
// a table that declares it has one, whatever its items are.
const COLUMN_STATUS = "status"

// what a provider says about a result in the status column.
type StatusMark struct {
	Symbol string // "⚫"
	Text   string // "pinned to 1.2.3"
}

// announced to observers when messages have been logged or counts restarted.
// the payload is nil: observers read the log with `App.Log`.
var ACTION_LOG_CHANGED ActionType = "log-changed"

// what is known about a message besides its text.
type LogMeta struct {
	ItemID  string // the result the message is about. empty when it is about the application
	Details string // `status=500 error="no such host"`
}

// a logged message.
type LogItem struct {
	ID      uint64 // increases with each message
	Time    time.Time
	Level   slog.Level
	Message string
	Meta    LogMeta
}

// the number of different messages at each level.
type LogCount struct {
	Debug int
	Info  int
	Warn  int
	Error int
}

// returns the sum of the two counts.
func (lc LogCount) Add(other LogCount) LogCount {
	return LogCount{
		Debug: lc.Debug + other.Debug,
		Info:  lc.Info + other.Info,
		Warn:  lc.Warn + other.Warn,
		Error: lc.Error + other.Error,
	}
}

// returns the errors and warnings counted, or "" when there are none:
//
//	"1 error, 2 warnings"
//	"1 warning"
func (lc LogCount) String() string {
	bits := []string{}
	for _, x := range []struct {
		num  int
		name string
	}{{lc.Error, "error"}, {lc.Warn, "warning"}} {
		switch {
		case x.num == 1:
			bits = append(bits, "1 "+x.name)
		case x.num > 1:
			bits = append(bits, fmt.Sprintf("%d %ss", x.num, x.name))
		}
	}
	return strings.Join(bits, ", ")
}

// returns the number of messages in `item_list` about each result, by result ID, going by
// `counted`. a message repeated with the same level, text and metadata is counted once.
func count_log(item_list []LogItem, counted func(LogItem) bool) map[string]LogCount {
	type message struct {
		level slog.Level
		text  string
		meta  LogMeta
	}
	seen := map[message]bool{}
	idx := map[string]LogCount{}
	for _, item := range item_list {
		key := message{item.Level, item.Message, item.Meta}
		if seen[key] || !counted(item) {
			continue
		}
		seen[key] = true
		one := LogCount{}
		switch {
		case item.Level >= slog.LevelError:
			one.Error = 1
		case item.Level >= slog.LevelWarn:
			one.Warn = 1
		case item.Level >= slog.LevelInfo:
			one.Info = 1
		default:
			one.Debug = 1
		}
		idx[item.Meta.ItemID] = idx[item.Meta.ItemID].Add(one)
	}
	return idx
}

// --- storage

type log_store struct {
	mu        sync.Mutex
	item_list []LogItem
	last_id   uint64            // the ID of the newest message
	from_all  uint64            // messages up to this ID are not counted
	from      map[string]uint64 // result ID => messages about it up to this ID are not counted

	version   atomic.Uint64 // increases with every change
	announced atomic.Bool   // observers are to be told of a change and have not been yet
}

func new_log_store() *log_store {
	return &log_store{from: map[string]uint64{}}
}

func (ls *log_store) add(item LogItem) {
	ls.mu.Lock()
	defer ls.mu.Unlock()
	ls.last_id++
	item.ID = ls.last_id
	ls.item_list = append(ls.item_list, item)
	if len(ls.item_list) > LOG_MAX {
		ls.item_list = ls.item_list[1:]
	}
	ls.version.Add(1)
}

// tells observers the log changed, without waiting for them to be told, so a message can be logged
// from anywhere, including from inside a state update.
// changes made before observers are told are covered by the one announcement.
func (app *App) announce_log() {
	if app.stopped.Load() || app.log.announced.Swap(true) {
		return
	}
	go func() {
		var wg sync.WaitGroup
		wg.Add(1)
		app.enqueue(StateUpdate{Action: &Action{Type: ACTION_LOG_CHANGED}, Wg: &wg})
	}()
}

// returns the messages logged, oldest first.
func (app *App) Log() []LogItem {
	app.log.mu.Lock()
	defer app.log.mu.Unlock()
	return slices.Clone(app.log.item_list)
}

// returns a number that increases each time a message is logged or counts are restarted.
func (app *App) LogVersion() uint64 {
	return app.log.version.Load()
}

// returns the number of messages about each result, by result ID, and about everything.
// messages from before a restart are not counted, see `RestartLogCounts`.
func (app *App) LogCounts() (map[string]LogCount, LogCount) {
	ls := app.log
	ls.mu.Lock()
	idx := count_log(ls.item_list, func(item LogItem) bool {
		return item.ID > ls.from_all && item.ID > ls.from[item.Meta.ItemID]
	})
	ls.mu.Unlock()
	total := LogCount{}
	for _, lc := range idx {
		total = total.Add(lc)
	}
	return idx, total
}

// counts messages about the result `id` and those below it from now on. the messages stay in the
// log. call it before trying something again, or loading the result again.
func (app *App) RestartLogCounts(id string) {
	id_list := append(DescendentIDs(app.State().GetResults(), id).ToSlice(), id)
	app.log.mu.Lock()
	for _, id := range id_list {
		app.log.from[id] = app.log.last_id
	}
	app.log.mu.Unlock()
	app.log.version.Add(1)
	app.announce_log()
}

// counts every message from now on. the messages stay in the log.
func (app *App) RestartAllLogCounts() {
	app.log.mu.Lock()
	app.log.from_all = app.log.last_id
	app.log.from = map[string]uint64{}
	app.log.mu.Unlock()
	app.log.version.Add(1)
	app.announce_log()
}

// --- logging

// the key of the attribute naming the result a message is about.
const log_item_key = "bw.item-id"

// returns the attribute saying a message is about the result `id`:
//
//	slog.Warn("failed to check for updates", core.About(r.ID), "error", err)
func About(id string) slog.Attr {
	return slog.String(log_item_key, id)
}

// returns `attr` as it is shown in a message's details, or "" for an empty one.
func format_attr(group string, attr slog.Attr) string {
	val := attr.Value.Resolve()
	if val.Kind() == slog.KindGroup {
		bits := []string{}
		for _, a := range val.Group() {
			bits = append(bits, format_attr(group+attr.Key+".", a))
		}
		return strings.Join(bits, " ")
	}
	if attr.Equal(slog.Attr{}) {
		return ""
	}
	text := val.String()
	if text == "" || strings.ContainsAny(text, " =\"\n\t") {
		text = strconv.Quote(text)
	}
	return group + attr.Key + "=" + text
}

// a `slog.Handler` that adds messages to an app's log and passes them on to `next`.
// a decorator: `next` logs what it would have without it, at its own level.
type log_handler struct {
	app     *App
	next    slog.Handler
	group   string // "req."
	item_id string
	details []string
}

var _ slog.Handler = (*log_handler)(nil)

// returns a handler that adds messages to the app's log and passes them on to `next`.
// messages at INFO and above are recorded whatever the level of `next`. a DEBUG message is only
// recorded when `next` wants it and it is about a result: the GUI logs one for every row it
// draws, so drawing the log would otherwise add to it.
func (app *App) LogHandler(next slog.Handler) slog.Handler {
	return &log_handler{app: app, next: next}
}

func (lh *log_handler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= slog.LevelInfo || lh.next.Enabled(ctx, level)
}

func (lh *log_handler) Handle(ctx context.Context, r slog.Record) error {
	item := LogItem{Time: r.Time, Level: r.Level, Message: r.Message, Meta: LogMeta{ItemID: lh.item_id}}
	details := slices.Clone(lh.details)
	passed_on := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(attr slog.Attr) bool {
		if attr.Key == log_item_key {
			item.Meta.ItemID = attr.Value.String()
			return true
		}
		passed_on.AddAttrs(attr)
		if text := format_attr(lh.group, attr); text != "" {
			details = append(details, text)
		}
		return true
	})
	if r.Level >= slog.LevelInfo || item.Meta.ItemID != "" {
		item.Meta.Details = strings.Join(details, " ")
		lh.app.log.add(item)
		lh.app.announce_log()
	}
	if !lh.next.Enabled(ctx, r.Level) {
		return nil
	}
	return lh.next.Handle(ctx, passed_on)
}

func (lh *log_handler) WithAttrs(attr_list []slog.Attr) slog.Handler {
	out := *lh
	out.details = slices.Clone(lh.details)
	kept := []slog.Attr{}
	for _, attr := range attr_list {
		if attr.Key == log_item_key {
			out.item_id = attr.Value.String()
			continue
		}
		kept = append(kept, attr)
		if text := format_attr(lh.group, attr); text != "" {
			out.details = append(out.details, text)
		}
	}
	out.next = lh.next.WithAttrs(kept)
	return &out
}

func (lh *log_handler) WithGroup(name string) slog.Handler {
	if name == "" {
		return lh
	}
	out := *lh
	out.group = lh.group + name + "."
	out.next = lh.next.WithGroup(name)
	return &out
}
