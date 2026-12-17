package ui

import (
	"slices"
	"testing"
	"testing/quick"

	"github.com/stretchr/testify/assert"
	"github.com/visualfc/atk/tk"
)

func TestValidateColumns(t *testing.T) {
	valid_list := [][]UIColumn{
		nil,
		{{Title: "name"}},
		{{Title: "name", MaxWidth: 30}},
		{{Title: "desc", Stretch: true, MinWidth: 20}},
		{{Title: "desc", Stretch: true, MinWidth: 20, MaxWidth: 75}},
		{{Title: "desc", Stretch: true, MinWidth: 20, MaxWidth: 20}},
		{{Title: "name"}, {Title: "desc", Stretch: true, MinWidth: 20, Hidden: true}},
	}
	for _, given := range valid_list {
		assert.NoError(t, ValidateColumns(given), "%+v", given)
	}

	invalid_list := map[string][]UIColumn{
		"stretch without a minimum width": {{Title: "desc", Stretch: true}},
		"minimum width on a fit column":   {{Title: "name", MinWidth: 10}},
		"negative minimum width":          {{Title: "desc", Stretch: true, MinWidth: -1}},
		"negative maximum width":          {{Title: "name", MaxWidth: -1}},
		"minimum wider than maximum":      {{Title: "desc", Stretch: true, MinWidth: 30, MaxWidth: 20}},
		"empty title":                     {{Title: ""}},
		"duplicate title":                 {{Title: "name"}, {Title: "name"}},
	}
	for label, given := range invalid_list {
		assert.Error(t, ValidateColumns(given), label)
	}
}

func Test_tablelist_column(t *testing.T) {
	cases := []struct {
		label    string
		given    UIColumn
		expected func(*tk.TablelistColumn)
	}{
		{"fit column", UIColumn{Title: "name"}, func(c *tk.TablelistColumn) {}},
		{"fit column with a maximum width", UIColumn{Title: "name", MaxWidth: 30}, func(c *tk.TablelistColumn) {
			c.MaxWidth = 30
		}},
		{"hidden fit column", UIColumn{Title: "name", Hidden: true}, func(c *tk.TablelistColumn) {
			c.Hide = true
		}},
		{"stretch column", UIColumn{Title: "name", Stretch: true, MinWidth: 20, MaxWidth: 75}, func(c *tk.TablelistColumn) {
			c.Width = 20
			c.MaxWidth = 75
			c.Stretchable = true
		}},
	}
	for _, c := range cases {
		expected := tk.NewTablelistColumn()
		expected.Title = c.given.Title
		c.expected(expected)
		actual := tablelist_column(c.given)
		assert.Equal(t, expected, actual, c.label)
	}
}

func Test_stretch_titles(t *testing.T) {
	cases := []struct {
		label    string
		given    []UIColumn
		expected []string
	}{
		{"no columns", nil, []string{}},
		{"one stretch column", []UIColumn{{Title: "a"}, {Title: "b", Stretch: true, MinWidth: 1}, {Title: "c"}}, []string{"b"}},
		{"two stretch columns", []UIColumn{{Title: "a", Stretch: true, MinWidth: 1}, {Title: "b"}, {Title: "c", Stretch: true, MinWidth: 1}}, []string{"a", "c"}},
		{"no stretch column, last visible column", []UIColumn{{Title: "a"}, {Title: "b"}}, []string{"b"}},
		{"hidden stretch column, last visible column", []UIColumn{{Title: "a"}, {Title: "b", Stretch: true, MinWidth: 1, Hidden: true}, {Title: "c"}}, []string{"c"}},
		{"hidden trailing columns", []UIColumn{{Title: "a"}, {Title: "b"}, {Title: "c", Hidden: true}}, []string{"b"}},
		{"hidden and visible stretch columns", []UIColumn{{Title: "a", Stretch: true, MinWidth: 1, Hidden: true}, {Title: "b", Stretch: true, MinWidth: 1}, {Title: "c"}}, []string{"b"}},
		{"no visible columns", []UIColumn{{Title: "a", Hidden: true}}, []string{}},
	}
	for _, c := range cases {
		assert.Equal(t, c.expected, stretch_titles(c.given), c.label)
	}
}

// any column list with a visible column stretches at least one column, and only visible ones.
func Test_stretch_titles__property(t *testing.T) {
	property := func(hidden_list []bool, stretch_list []bool) bool {
		given := []UIColumn{}
		for i, hidden := range hidden_list {
			stretch := i < len(stretch_list) && stretch_list[i]
			given = append(given, UIColumn{Title: string(rune('a' + i%26)), Hidden: hidden, Stretch: stretch})
		}
		visible := map[string]bool{}
		for _, col := range given {
			if !col.Hidden {
				visible[col.Title] = true
			}
		}
		actual := stretch_titles(given)
		for _, title := range actual {
			if !visible[title] {
				return false
			}
		}
		return len(visible) == 0 || len(actual) > 0
	}
	assert.NoError(t, quick.Check(property, nil))
}

func Test_column_moves(t *testing.T) {
	cases := []struct {
		label          string
		given_known    []string
		given_wanted   []string
		expected_moves [][2]int
		expected_order []string
	}{
		{"already in order", []string{"a", "b", "c"}, []string{"a", "b", "c"}, nil, []string{"a", "b", "c"}},
		{"reversed", []string{"a", "b", "c"}, []string{"c", "b", "a"}, [][2]int{{2, 0}, {2, 1}}, []string{"c", "b", "a"}},
		{"undeclared columns follow the declared ones", []string{"x", "a", "y", "b"}, []string{"a", "b"}, [][2]int{{1, 0}, {3, 1}}, []string{"a", "b", "x", "y"}},
		{"nothing wanted", []string{"a", "b"}, nil, nil, []string{"a", "b"}},
		{"a wanted column the table lacks is skipped", []string{"a", "b"}, []string{"x", "b", "a"}, [][2]int{{1, 0}}, []string{"b", "a"}},
	}
	for _, c := range cases {
		actual_moves, actual_order := column_moves(c.given_known, c.given_wanted)
		assert.Equal(t, c.expected_moves, actual_moves, c.label)
		assert.Equal(t, c.expected_order, actual_order, c.label)
	}
}

// replaying the moves as Tablelist's `movecolumn` does gives the returned order, and the
// wanted columns come first, in order.
func Test_column_moves__property(t *testing.T) {
	property := func(seed []uint8) bool {
		known := []string{}
		for i := range seed {
			known = append(known, string(rune('a'+i%26))+string(rune('a'+i/26)))
		}
		wanted := []string{}
		for i, n := range seed {
			if n%2 == 0 {
				wanted = append(wanted, known[(i*7)%len(known)])
			}
		}
		wanted = slices.Compact(wanted)
		seen := map[string]bool{}
		wanted = slices.DeleteFunc(wanted, func(title string) bool {
			defer func() { seen[title] = true }()
			return seen[title]
		})

		moves, order := column_moves(known, wanted)
		replayed := slices.Clone(known)
		for _, move := range moves {
			title := replayed[move[0]]
			replayed = slices.Delete(replayed, move[0], move[0]+1)
			target := move[1]
			if move[0] < move[1] {
				target-- // `movecolumn` moves a column before the target column
			}
			replayed = slices.Insert(replayed, target, title)
		}
		return slices.Equal(replayed, order) && slices.Equal(order[:len(wanted)], wanted)
	}
	assert.NoError(t, quick.Check(property, nil))
}

func Test_column_hide_states(t *testing.T) {
	given_order := []string{"a", "b", "c", "x"}
	given_columns := []UIColumn{{Title: "a"}, {Title: "b", Hidden: true}, {Title: "c"}}
	expected := []bool{false, true, false, true}
	actual := column_hide_states(given_order, given_columns)
	assert.Equal(t, expected, actual)
}

func Test_stretch_indices(t *testing.T) {
	given_order := []string{"x", "a", "b", "c"}
	given_columns := []UIColumn{{Title: "a", Stretch: true, MinWidth: 1}, {Title: "missing", Stretch: true, MinWidth: 1}, {Title: "c", Stretch: true, MinWidth: 1}}
	expected := []int{1, 3}
	actual := stretch_indices(given_order, given_columns)
	assert.Equal(t, expected, actual, "a stretch column missing from the table is skipped")
	assert.Equal(t, []int{}, stretch_indices(nil, given_columns), "no columns in the table")
}

func Test_first_visible_index(t *testing.T) {
	assert.Equal(t, 0, first_visible_index([]bool{false, false}))
	assert.Equal(t, 1, first_visible_index([]bool{true, false}))
	assert.Equal(t, 0, first_visible_index([]bool{true, true}), "no visible column")
	assert.Equal(t, 0, first_visible_index(nil), "no columns")
}
