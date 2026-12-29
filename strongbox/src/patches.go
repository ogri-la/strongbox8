package strongbox

import (
	"fmt"
	"strings"
)

// the name of each patch of WoW that has one, by version. titles are from
// https://warcraft.wiki.gg/wiki/Logo
// each expansion needs an entry with its major version alone: it names the patches that have no title
// of their own.
// clj: `constants.clj/releases`
var PATCH_NAMES = map[string]string{
	"12.1.7": "Midnight: Echoes of the Worldcore",
	"12.1":   "Midnight: Curse of Ula'tek",
	"12.0.7": "Midnight: Revelations",
	"12":     "Midnight",

	"11.2.7": "The War Within: The Warning",
	"11.2.5": "The War Within: WoW Remix: Legion",
	"11.2":   "The War Within: Ghosts of K'aresh",
	"11.1.7": "The War Within: Legacy of Arathor",
	"11.1":   "The War Within: Undermine(d)",
	"11.0.7": "The War Within: Siren Isle",
	"11.0.5": "The War Within: 20th Anniversary Celebration",
	"11":     "The War Within",

	"10.2.7": "Dragonflight: Dark Heart",
	"10.2.6": "Dragonflight: Plunderstorm",
	"10.2.5": "Dragonflight: Seeds of Renewal",
	"10.2":   "Dragonflight: Guardians of the Dream",
	"10.1.7": "Dragonflight: Fury Incarnate",
	"10.1.5": "Dragonflight: Fractures in Time",
	"10.1":   "Dragonflight: Embers of Neltharion",
	"10.0.7": "Dragonflight: Return to the Forbidden Reach",
	"10.0.5": "Dragonflight: Trading Post",
	"10":     "Dragonflight",

	"9.2": "Shadowlands: Eternity's End",
	"9.1": "Shadowlands: Chains of Domination",
	"9":   "Shadowlands",

	"8.3": "Battle for Azeroth: Visions of N'Zoth",
	"8.2": "Battle for Azeroth: Rise of Azshara",
	"8.1": "Battle for Azeroth: Tides of Vengeance",
	"8":   "Battle for Azeroth",

	"7.3": "Legion: Shadows of Argus",
	"7.2": "Legion: The Tomb of Sargeras",
	"7.1": "Legion: Return to Karazhan",
	"7":   "Legion",

	"6.2": "Warlords of Draenor: Fury of Hellfire",
	"6":   "Warlords of Draenor",

	"5.4": "Mists of Pandaria: Siege of Orgrimmar",
	"5.3": "Mists of Pandaria: Escalation",
	"5.2": "Mists of Pandaria: The Thunder King",
	"5.1": "Mists of Pandaria: Landfall",
	"5":   "Mists of Pandaria",

	"4.3": "Cataclysm: Hour of Twilight",
	"4.2": "Cataclysm: Rage of the Firelands",
	"4.1": "Cataclysm: Rise of the Zandalari",
	"4":   "Cataclysm",

	"3.3": "Wrath of the Lich King: Fall of the Lich King",
	"3.2": "Wrath of the Lich King: Call of the Crusade",
	"3.1": "Wrath of the Lich King: Secrets of Ulduar",
	"3":   "Wrath of the Lich King",

	"2.4": "The Burning Crusade: Fury of the Sunwell",
	"2.3": "The Burning Crusade: The Gods of Zul'Aman",
	"2.1": "The Burning Crusade: Black Temple",
	"2":   "The Burning Crusade",

	"1.12": "World of Warcraft: Drums of War",
	"1.11": "World of Warcraft: Shadow of the Necropolis",
	"1.10": "World of Warcraft: Storms of Azeroth",
	"1.9":  "World of Warcraft: The Gates of Ahn'Qiraj",
	"1.8":  "World of Warcraft: Dragons of Nightmare",
	"1.7":  "World of Warcraft: Rise of the Blood God",
	"1.6":  "World of Warcraft: Assault on Blackwing Lair",
	"1.5":  "World of Warcraft: Battlegrounds",
	"1.4":  "World of Warcraft: The Call to War",
	"1.3":  "World of Warcraft: Ruins of the Dire Maul",
	"1.2":  "World of Warcraft: Mysteries of Maraudon",
	"1":    "World of Warcraft",
}

// returns the name of the patch `game_version`, or "" when it is not known. a patch without a name of
// its own has that of its `major.minor` patch, else that of its expansion.
//
//	"8.2.5" => "Battle for Azeroth: Rise of Azshara"
//	"11.0.2" => "The War Within"
//
// clj: `utils.clj/patch-name`
func PatchName(game_version string) string {
	for version := game_version; version != ""; {
		if name, present := PATCH_NAMES[version]; present {
			if version == "1" && is_forever(game_version) {
				return name + ": Forever"
			}
			return name
		}
		version = version[:max(0, strings.LastIndex(version, "."))]
	}
	return ""
}

// returns `true` when `game_version` is of the Forever game track.
func is_forever(game_version string) bool {
	var major, minor int
	if _, err := fmt.Sscanf(game_version, "%d.%d", &major, &minor); err != nil {
		return false
	}
	game_track, err := InterfaceVersionToGameTrack(major*10000 + minor*100)
	return err == nil && game_track == GAMETRACK_FOREVER
}

// returns the names of the patches in `game_versions`, as an addon shows them. several are each given
// with their version, one per line. those without a name are left out.
//
//	"11.0.2, 3.4.3" => "11.0.2: The War Within\n3.4.3: Wrath of the Lich King"
func PatchNameList(game_versions string) string {
	version_list := strings.Split(game_versions, ", ")
	if len(version_list) == 1 {
		return PatchName(game_versions)
	}
	line_list := []string{}
	for _, version := range version_list {
		if name := PatchName(version); name != "" {
			line_list = append(line_list, version+": "+name)
		}
	}
	return strings.Join(line_list, "\n")
}
