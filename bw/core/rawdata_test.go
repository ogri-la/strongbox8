package core

import (
	"testing"
	"testing/quick"
	"time"

	mapset "github.com/deckarep/golang-set/v3"
	"github.com/stretchr/testify/assert"
)

func TestRawData(t *testing.T) {
	type part struct {
		Name string
		Set  mapset.Set[string]
	}
	type item struct {
		Zeta     string `json:"zeta-name"`
		Alpha    int
		Big      int64
		Part     part
		PartList []part
		Tags     []string
		Nums     []int
		None     *part
		Empty    []part
		When     time.Time
		Mixed    []any
		Map      map[string]bool
		hidden   string
	}
	given := item{
		Zeta: "z\n[x] $y", Alpha: 0, Big: 9007199254740993,
		Part:     part{"one", mapset.NewSet("retail", "classic")},
		PartList: []part{{"two", mapset.NewSet[string]()}, {"three", mapset.NewSet("a")}},
		Tags:     []string{"b", "a"}, Nums: []int{10, 9}, Empty: []part{},
		When:   time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Mixed:  []any{1, []int{2}},
		Map:    map[string]bool{"y": true, "x": false},
		hidden: "not shown",
	}
	expected := []RawValue{
		{Name: "zeta-name", Text: "z\n[x] $y"},
		{Name: "Alpha", Text: "0"},
		{Name: "Big", Text: "9007199254740993"},
		{Name: "Part", Children: []RawValue{{Name: "Name", Text: "one"}, {Name: "Set", Text: "classic, retail"}}},
		{Name: "PartList", Text: "2 items", Children: []RawValue{
			{Name: "1", Children: []RawValue{{Name: "Name", Text: "two"}, {Name: "Set"}}},
			{Name: "2", Children: []RawValue{{Name: "Name", Text: "three"}, {Name: "Set", Text: "a"}}},
		}},
		{Name: "Tags", Text: "a, b"},
		{Name: "Nums", Text: "9, 10"},
		{Name: "None"},
		{Name: "Empty"},
		{Name: "When", Text: "2026-01-02T03:04:05Z"},
		{Name: "Mixed", Text: "2 items", Children: []RawValue{{Name: "1", Text: "1"}, {Name: "2", Text: "2"}}},
		{Name: "Map", Children: []RawValue{{Name: "x", Text: "false"}, {Name: "y", Text: "true"}}},
	}
	actual, err := RawData(given)
	assert.NoError(t, err)
	assert.Equal(t, expected, actual)
}

func TestRawData__not_an_object(t *testing.T) {
	actual, err := RawData("text")
	assert.NoError(t, err)
	assert.Equal(t, []RawValue{{Name: "value", Text: "text"}}, actual)
}

func TestRawData__cannot_be_written(t *testing.T) {
	_, err := RawData(struct{ Fn func() }{func() {}})
	assert.Error(t, err)
}

// a set is written in a different order each time, the data is not.
func TestRawData__always_the_same(t *testing.T) {
	assert.NoError(t, quick.Check(func(words []string, nums map[int]string) bool {
		given := struct {
			Words mapset.Set[string]
			Nums  map[int]string
		}{mapset.NewSet(words...), nums}
		first, err := RawData(given)
		second, _ := RawData(given)
		return err == nil && assert.ObjectsAreEqual(first, second)
	}, nil))
}
