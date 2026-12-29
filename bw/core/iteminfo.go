package core

import (
	"fmt"
	"log/slog"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// when the children of an item should be loaded
type ITEM_CHILDREN_LOAD string

const (
	ITEM_CHILDREN_LOAD_TRUE  ITEM_CHILDREN_LOAD = "load"
	ITEM_CHILDREN_LOAD_FALSE ITEM_CHILDREN_LOAD = "do-not-load"
	ITEM_CHILDREN_LOAD_LAZY  ITEM_CHILDREN_LOAD = "lazy-load"
)

// an item that can be displayed as a row.
// implement it to give the UI a set of fields, a preferred field order and a way to
// load child rows.
type ItemInfo interface {
	// returns a list of fields available to the table in their preferred order.
	ItemKeys() []string
	// returns a map of fields to their stringified values.
	ItemMap() map[string]string
	// returns how to load children *if* a row has children.
	ItemHasChildren() ITEM_CHILDREN_LOAD
	// returns a list of child rows for this row, if any
	ItemChildren(*App) []Result // has to be a Result so a unique ID+NS can be set

	// note: disabled. in the gui the dynamic value isn't refreshed on every update to the table,
	// causing stale values to persist.
	// if the underlying model was more frp-like this might work better.
	//ItemValueLookup(col string, ui UI) string
}

// an item with fields whose text does not order the way their values do, such as
// "3 weeks ago" or "11816".
// a map beside `ItemMap` rather than a richer cell, because most items do not need it.
type SortableItem interface {
	// returns a map of fields to the text to sort them by. a field that is missing or
	// empty is sorted by its value in `ItemMap`.
	ItemSortMap() map[string]string
}

// returns `n` as text that sorts in numeric order. a negative `n` sorts as zero.
func SortableInt(n int64) string {
	return fmt.Sprintf("%019d", max(n, 0)) // 23 => "0000000000000000023"
}

// returns `n` with a comma between thousands.
func FormatCount(n int64) string {
	text := strconv.FormatInt(n, 10)
	digits := strings.TrimPrefix(text, "-")
	var out strings.Builder
	out.WriteString(text[:len(text)-len(digits)])
	for i, digit := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out.WriteString(",")
		}
		out.WriteString(string(digit))
	}
	return out.String() // 10602207 => "10,602,207"
}

// returns `t` as text that sorts in time order, or "" for the zero time.
func SortableTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05.000000000")
}

// returns true if a given `thing` implements `ItemInfo`.
// panics if `thing` is nil.
func HasItemInfo(thing any) bool {
	table_row_interface := reflect.TypeFor[ItemInfo]()
	does := reflect.TypeOf(thing).Implements(table_row_interface)
	if !does {
		slog.Debug("thing does NOT implement ItemInfo", "thing-type", reflect.TypeOf(thing)) //  "thing", thing)
	}
	return does
}

// common fields for structs implementing the ItemInfo interface

type ItemField = string

const (
	ITEM_FIELD_NAME         ItemField = "name"
	ITEM_FIELD_DESC         ItemField = "description"
	ITEM_FIELD_URL          ItemField = "url"
	ITEM_FIELD_VERSION      ItemField = "version"
	ITEM_FIELD_DATE_UPDATED ItemField = "updated-date"
	ITEM_FIELD_DATE_CREATED ItemField = "created-date"
)
