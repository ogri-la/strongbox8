package strongbox

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// clj: `utils_test.clj/patch-name`
func TestPatchName(t *testing.T) {
	cases := []struct {
		given    string
		expected string
	}{
		{"", ""}, {"foo", ""}, {"a.b", ""}, {".", ""},
		{"1.2", "World of Warcraft: Mysteries of Maraudon"},
		{"10.2.7", "Dragonflight: Dark Heart"},
		{"8.2.0", "Battle for Azeroth: Rise of Azshara"},
		{"8.2.5", "Battle for Azeroth: Rise of Azshara"},
		{"9.2.0", "Shadowlands: Eternity's End"},
		{"11.0.2", "The War Within"},
		{"12.0.1", "Midnight"},
		{"1.15.7", "World of Warcraft"},
		{"1.60.0", "World of Warcraft: Forever"},
		{"99.0.0", ""},
	}
	for _, c := range cases {
		assert.Equal(t, c.expected, PatchName(c.given), c.given)
	}
}

// every patch belongs to an expansion that can be named.
func TestPatchName__expansions(t *testing.T) {
	for version, name := range PATCH_NAMES {
		major, _, _ := strings.Cut(version, ".")
		expansion, present := PATCH_NAMES[major]
		assert.True(t, present, version)
		assert.True(t, strings.HasPrefix(name, expansion), version)
	}
}

func TestPatchNameList(t *testing.T) {
	assert.Equal(t, "", PatchNameList(""))
	assert.Equal(t, "The War Within", PatchNameList("11.0.2"))
	assert.Equal(t, "11.0.2: The War Within\n3.4.3: Wrath of the Lich King", PatchNameList("11.0.2, 99.0.0, 3.4.3"))
	assert.Equal(t, "", PatchNameList("99.0.0, 98.0.0"))
}
