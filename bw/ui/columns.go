package ui

import (
	"bw/core"
	"errors"
	"fmt"
	"slices"

	"github.com/visualfc/atk/tk"
)

// a column of a tab's table, as a provider declares it.
// the column's kind decides how the columns share the table's width:
//   - fit, the default: as wide as its widest value or header, and no wider than
//     `MaxWidth` when it is set.
//   - stretch, when `Stretch` is set: `MinWidth` wide plus a share of the blank space to
//     the right of the last column. a value wider than the column is truncated.
//
// widths are in average characters of the table's font.
// Tablelist has no minimum width for a column that follows its values, so only a stretch
// column has `MinWidth`: it is the column's static width, and stretching only adds to it.
type UIColumn struct {
	Title    string
	Hidden   bool
	MaxWidth int  // the widest a column becomes to show its values. 0 is no limit
	MinWidth int  // the narrowest a stretch column becomes when the table narrows
	Stretch  bool // the column takes a share of the blank space

	ServiceIDs []string                 // clicking a cell calls the first of these that applies to its row
	FilterTab  string                   // clicking a cell lists its values, to filter this tab by one. it has a filter for a column with the same title
	TooltipFn  func(core.Result) string // the text shown when the pointer rests on a cell. nil or "" is none
}

// returns the title of each column in `column_list`, in order.
func column_titles(column_list []UIColumn) []string {
	title_list := []string{}
	for _, col := range column_list {
		title_list = append(title_list, col.Title)
	}
	return title_list
}

// returns an error for each column in `column_list` that the table cannot honour, joined.
// returns nil when every column is valid.
func ValidateColumns(column_list []UIColumn) error {
	err_list := []error{}
	seen := map[string]bool{}
	for i, col := range column_list {
		fail := func(msg string) {
			err_list = append(err_list, fmt.Errorf("column %d %q: %s", i, col.Title, msg))
		}
		if col.Title == "" {
			fail("has no title")
		}
		if seen[col.Title] {
			fail("has the title of an earlier column")
		}
		seen[col.Title] = true
		if col.MinWidth < 0 || col.MaxWidth < 0 {
			fail("has a negative width")
		}
		if col.Stretch && col.MinWidth <= 0 {
			fail("stretches but has no minimum width")
		}
		if !col.Stretch && col.MinWidth != 0 {
			fail("has a minimum width but does not stretch")
		}
		if col.MaxWidth > 0 && col.MinWidth > col.MaxWidth {
			fail("has a minimum width greater than its maximum width")
		}
	}
	return errors.Join(err_list...)
}

// returns the Tablelist column for `col`.
// a fit column has a dynamic width, 0. a stretch column has a static width of
// `MinWidth`, so stretching adds to it and the column returns to it as the table narrows.
// `MaxWidth` caps a dynamic width only, so for a stretch column it applies once the user
// right-sizes the column, which makes its width dynamic.
func tablelist_column(col UIColumn) *tk.TablelistColumn {
	tk_col := tk.NewTablelistColumn()
	tk_col.Title = col.Title
	tk_col.MaxWidth = col.MaxWidth
	tk_col.Hide = col.Hidden
	if col.Stretch {
		tk_col.Width = col.MinWidth
		tk_col.Stretchable = true
	}
	return tk_col
}

// returns the titles of the columns in `column_list` that take the blank space: the
// visible stretch columns or, when there are none, the last visible column.
// returns an empty list when no column is visible.
func stretch_titles(column_list []UIColumn) []string {
	title_list := []string{}
	last_visible := ""
	for _, col := range column_list {
		if col.Hidden {
			continue
		}
		last_visible = col.Title
		if col.Stretch {
			title_list = append(title_list, col.Title)
		}
	}
	if len(title_list) == 0 && last_visible != "" {
		title_list = append(title_list, last_visible)
	}
	return title_list
}

// returns the index in `order`, a table's column titles in table order, of each column
// in `column_list` that takes the blank space, see `stretch_titles`.
// a column missing from `order` is skipped.
func stretch_indices(order []string, column_list []UIColumn) []int {
	idx_list := []int{}
	for _, title := range stretch_titles(column_list) {
		if idx := slices.Index(order, title); idx >= 0 {
			idx_list = append(idx_list, idx)
		}
	}
	return idx_list
}

// returns the Tablelist `movecolumn` moves, as source and target index pairs, that put the
// columns titled `wanted` first and in that order, and the order of `known` after the moves.
// columns not in `wanted` keep their order after the wanted ones. a title in `wanted` that
// is not in `known` is skipped.
func column_moves(known []string, wanted []string) ([][2]int, []string) {
	var move_list [][2]int
	order := slices.Clone(known)
	target := 0
	for _, title := range wanted {
		// the columns before `target` are already the wanted ones, so `source` is never
		// less than `target`, and moving `source` before `target` puts it at `target`.
		source := slices.Index(order, title)
		if source < 0 {
			continue
		}
		if source != target {
			move_list = append(move_list, [2]int{source, target})
			order = slices.Delete(order, source, source+1)
			order = slices.Insert(order, target, title)
		}
		target++
	}
	return move_list, order
}

// returns whether each column in `order`, a table's column titles in table order, is to
// be hidden: a column is hidden when `column_list` marks it hidden or does not declare it.
func column_hide_states(order []string, column_list []UIColumn) []bool {
	hidden := map[string]bool{}
	for _, col := range column_list {
		hidden[col.Title] = col.Hidden
	}
	hide_list := make([]bool, len(order))
	for i, title := range order {
		hide, declared := hidden[title]
		hide_list[i] = hide || !declared
	}
	return hide_list
}

// returns the index of the first column not hidden in `hide_list`, or 0 when every column
// is hidden.
func first_visible_index(hide_list []bool) int {
	idx := slices.Index(hide_list, false)
	if idx < 0 {
		return 0
	}
	return idx
}
