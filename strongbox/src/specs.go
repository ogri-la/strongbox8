package strongbox

import (
	"fmt"
	"log/slog"
	"reflect"
	"slices"
	"strings"

	z "github.com/Oudwins/zog"
)

// returns the validation issues in `issues` as a single line, "field: message (value); ...".
func format_zog_issues(issues z.ZogIssueList) string {
	bits := []string{}
	for _, issue := range issues {
		field := issue.PathString()
		if field == "" {
			field = "$root" // the value as a whole
		}
		value := issue.Value
		if rv := reflect.ValueOf(value); rv.Kind() == reflect.Pointer && !rv.IsNil() {
			value = rv.Elem().Interface() // zog gives a pointer to the value, which prints as an address
		}
		bits = append(bits, fmt.Sprintf("%v: %v (%v)", field, issue.Message, value))
	}
	slices.Sort(bits)
	return strings.Join(bits, "; ")
}

// ---

func FlexStringSchema() *z.StringSchema[FlexString] {
	s := &z.StringSchema[FlexString]{}
	return s
}

var source_map_schema = z.Struct(z.Shape{
	"Source":   z.String().Required().OneOf(SUPPORTED_HOSTS_LIST),
	"SourceID": FlexStringSchema().Required(),
})

// --- NFO

// a complete nfo: the per-addon data written to an addon directory as `.strongbox.json`.
// read with the same rules, see `parse_nfo_object`. a legacy-host object is read with
// `_nfo_legacy_schema` instead.
var _nfo_schema = z.Struct(z.Shape{
	"InstalledVersion":     z.String().Required(),
	"Name":                 z.String().Required(),
	"GroupID":              z.String().Required(),
	"Primary":              z.Bool(),
	"Source":               z.String().Required().OneOf(SUPPORTED_HOSTS_LIST),
	"InstalledGameTrackID": z.String().Required().OneOf(SUPPORTED_GAME_TRACKS_LIST),
	"SourceID":             FlexStringSchema().Required(),
	"SourceMapList":        z.Slice(source_map_schema),
	"Ignored":              z.Ptr(z.Bool().Optional()),
	"PinnedVersion":        z.String().Optional(),
})

// a partial nfo carrying grouping data only, written when the source data needed for a
// complete nfo is missing. every other field must be empty.
// `Pick` on `_nfo_schema` won't do: the remaining fields must be asserted empty, not
// merely dropped. the Clojure implementation needed its `limit-keys` macro for the
// same reason.
var _nfo_just_grouped_schema = z.Struct(z.Shape{
	"InstalledVersion":     z.String().Len(0),
	"Name":                 z.String().Len(0),
	"GroupID":              z.String().Required(),
	"Primary":              z.Bool(),
	"Source":               z.String().Len(0),
	"InstalledGameTrackID": z.String().Len(0),
	"SourceID":             FlexStringSchema().Len(0),
	"SourceMapList":        z.Slice(source_map_schema).Len(0),
	"Ignored":              z.Ptr(z.Bool().Optional()),
	"PinnedVersion":        z.String().Optional(),
})

// a complete nfo naming a host that no longer exists, written by strongbox 7. read only:
// strongbox writes it as a grouping-only nfo, see `nfo_migrate_legacy`.
var _nfo_legacy_schema = z.Struct(z.Shape{
	"InstalledVersion":     z.String().Required(),
	"Name":                 z.String().Required(),
	"GroupID":              z.String().Required(),
	"Primary":              z.Bool(),
	"Source":               z.String().Required().OneOf(DISABLED_HOSTS.ToSlice()),
	"InstalledGameTrackID": z.String().Required().OneOf(ALL_GAME_TRACKS_LIST),
	"SourceID":             FlexStringSchema().Required(),
	"SourceMapList":        z.Slice(z.Struct(z.Shape{"Source": z.String().Required(), "SourceID": FlexStringSchema().Required()})),
	"Ignored":              z.Ptr(z.Bool().Optional()),
	"PinnedVersion":        z.String().Optional(),
})

// returns the issues that stop `nfo` being written: it must be a complete nfo or a
// grouping-only nfo. nil when it is valid.
func (nfo *NFO) Valid() z.ZogIssueList {
	if err := nfo_field_errors(*nfo); err != nil {
		return z.ZogIssueList{&z.ZogIssue{Message: err.Error()}}
	}
	err1 := _nfo_schema.Validate(nfo)
	if err1 == nil {
		return nil
	}
	err2 := _nfo_just_grouped_schema.Validate(nfo)
	if err2 == nil {
		return nil
	}
	slog.Debug("nfo is neither complete nor grouping-only", "complete-issues", format_zog_issues(err1), "grouping-issues", format_zog_issues(err2))
	return err1
}
