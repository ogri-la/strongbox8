package core

import (
	"cmp"
	"math"
	"testing"
	"testing/quick"
	"time"

	"github.com/stretchr/testify/assert"
)

// Mock struct that implements ItemInfo
type MockItemInfo struct {
	name string
}

func (m MockItemInfo) ItemKeys() []string {
	return []string{"name"}
}

func (m MockItemInfo) ItemMap() map[string]string {
	return map[string]string{"name": m.name}
}

func (m MockItemInfo) ItemHasChildren() ITEM_CHILDREN_LOAD {
	return ITEM_CHILDREN_LOAD_FALSE
}

func (m MockItemInfo) ItemChildren(*App) []Result {
	return []Result{}
}

// Mock struct that does NOT implement ItemInfo
type MockNonItemInfo struct {
	value string
}

func TestHasItemInfo(t *testing.T) {
	// Test with a struct that implements ItemInfo
	itemInfoStruct := MockItemInfo{name: "test"}
	assert.True(t, HasItemInfo(itemInfoStruct), "MockItemInfo should implement ItemInfo")

	// Test with a struct that doesn't implement ItemInfo
	nonItemInfoStruct := MockNonItemInfo{value: "test"}
	assert.False(t, HasItemInfo(nonItemInfoStruct), "MockNonItemInfo should not implement ItemInfo")

	// Test with basic types
	assert.False(t, HasItemInfo("string"), "string should not implement ItemInfo")
	assert.False(t, HasItemInfo(42), "int should not implement ItemInfo")
	assert.False(t, HasItemInfo([]string{}), "slice should not implement ItemInfo")
}

func TestItemChildrenLoadConstants(t *testing.T) {
	assert.Equal(t, ITEM_CHILDREN_LOAD("load"), ITEM_CHILDREN_LOAD_TRUE)
	assert.Equal(t, ITEM_CHILDREN_LOAD("do-not-load"), ITEM_CHILDREN_LOAD_FALSE)
	assert.Equal(t, ITEM_CHILDREN_LOAD("lazy-load"), ITEM_CHILDREN_LOAD_LAZY)
}

func TestItemFieldConstants(t *testing.T) {
	assert.Equal(t, ItemField("name"), ITEM_FIELD_NAME)
	assert.Equal(t, ItemField("description"), ITEM_FIELD_DESC)
	assert.Equal(t, ItemField("url"), ITEM_FIELD_URL)
	assert.Equal(t, ItemField("version"), ITEM_FIELD_VERSION)
	assert.Equal(t, ItemField("updated-date"), ITEM_FIELD_DATE_UPDATED)
	assert.Equal(t, ItemField("created-date"), ITEM_FIELD_DATE_CREATED)
}

func TestMockItemInfo(t *testing.T) {
	mock := MockItemInfo{name: "test-name"}

	// Test ItemKeys
	keys := mock.ItemKeys()
	assert.Equal(t, []string{"name"}, keys)

	// Test ItemMap
	itemMap := mock.ItemMap()
	expected := map[string]string{"name": "test-name"}
	assert.Equal(t, expected, itemMap)

	// Test ItemHasChildren
	hasChildren := mock.ItemHasChildren()
	assert.Equal(t, ITEM_CHILDREN_LOAD_FALSE, hasChildren)

	// Test ItemChildren
	children := mock.ItemChildren(nil) // App can be nil for this test
	assert.Equal(t, []Result{}, children)
}

func TestSortableInt(t *testing.T) {
	assert.Less(t, SortableInt(23), SortableInt(2824))
	assert.Less(t, SortableInt(2824), SortableInt(11816))
	assert.Less(t, SortableInt(0), SortableInt(1))
	assert.Less(t, SortableInt(1), SortableInt(math.MaxInt64))
}

// sort values order as text the way the numbers do.
func TestSortableInt__property(t *testing.T) {
	property := func(a, b uint32) bool {
		return cmp.Compare(SortableInt(int64(a)), SortableInt(int64(b))) == cmp.Compare(a, b)
	}
	assert.NoError(t, quick.Check(property, nil))
}

func TestSortableTime(t *testing.T) {
	assert.Equal(t, "", SortableTime(time.Time{}))

	// 01:00 at +02:00 is 23:00 the day before in UTC
	earlier := time.Date(2026, 1, 2, 1, 0, 0, 0, time.FixedZone("", 2*60*60))
	later := time.Date(2026, 1, 1, 23, 30, 0, 0, time.UTC)
	assert.Less(t, SortableTime(earlier), SortableTime(later))
}

// sort values order as text the way the times do.
func TestSortableTime__property(t *testing.T) {
	property := func(a, b uint32) bool {
		return cmp.Compare(SortableTime(time.Unix(int64(a), 0)), SortableTime(time.Unix(int64(b), 0))) == cmp.Compare(a, b)
	}
	assert.NoError(t, quick.Check(property, nil))
}

func TestFormatCount(t *testing.T) {
	for given, expected := range map[int64]string{0: "0", 999: "999", 1000: "1,000", 11816: "11,816", 100000: "100,000", 10602207: "10,602,207", -1000: "-1,000", -100: "-100"} {
		assert.Equal(t, expected, FormatCount(given))
	}
}
