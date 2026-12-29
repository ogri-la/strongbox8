package strongbox

import (
	"bw/core"
	"bw/http_utils"
	"testing"

	"github.com/stretchr/testify/assert"
)

// returns the service `id` offered by the strongbox provider.
func find_provider_service(t *testing.T, id string) core.Service {
	t.Helper()
	for _, group := range provider() {
		for _, service := range group.ServiceList {
			if service.ID == id {
				return service
			}
		}
	}
	t.Fatalf("no such service: %s", id)
	return core.Service{}
}

// every service the menus refer to exists.
func TestMenuServicesExist(t *testing.T) {
	for _, menu := range Provider(test_app_with_settings(t, NewSettings())).Menu() {
		for _, item := range menu.MenuItemList {
			if item.ServiceID != "" {
				find_provider_service(t, item.ServiceID)
			}
		}
	}
}

func TestParseZipsToKeep(t *testing.T) {
	three := 3
	zero := 0
	cases := []struct {
		given    string
		expected *int
	}{
		{"", nil},
		{"  ", nil},
		{"3", &three},
		{" 0 ", &zero},
	}
	for _, c := range cases {
		actual, err := parse_zips_to_keep(nil, c.given)
		assert.NoError(t, err)
		assert.Equal(t, c.expected, actual)
	}
	for _, given := range []string{"-1", "two", "1.5"} {
		_, err := parse_zips_to_keep(nil, given)
		assert.Error(t, err, given)
	}
}

// changed preferences are saved straight away.
func TestPreferenceServices(t *testing.T) {
	app := test_app_with_settings(t, NewSettings())
	two := 2
	call := func(id string, args core.ServiceFnArgs) Preferences {
		assert.NoError(t, find_provider_service(t, id).Fn(app, args).Err)
		actual := saved_settings(t, app).Preferences
		assert.Equal(t, FindSettings(app).Preferences.AddonZipsToKeep, actual.AddonZipsToKeep)
		return actual
	}
	assert.Equal(t, &two, call(SERVICE_ID_ZIPS_TO_KEEP, core.MakeServiceFnArgs("addon-zips-to-keep", &two)).AddonZipsToKeep)
	none := core.NewServiceFnArgs()
	assert.True(t, call(SERVICE_ID_TOGGLE_KEEP_USER_CAT, none).KeepUserCatalogueUpdated)
	assert.False(t, call(SERVICE_ID_TOGGLE_KEEP_USER_CAT, none).KeepUserCatalogueUpdated)
	actual := call(SERVICE_ID_TOGGLE_CHECK_FOR_UPDATE, none)
	assert.False(t, actual.CheckForUpdate)
	assert.Equal(t, &two, actual.AddonZipsToKeep, "the others are as they were")
}

// the catalogues are listed with the one in use ticked, and no key is used twice.
func TestMenu(t *testing.T) {
	app := test_app_with_settings(t, NewSettings())
	menus := map[string][]core.MenuItem{}
	keys := []string{}
	for _, menu := range Provider(app).Menu() {
		menus[menu.Name] = menu.MenuItemList
		for _, item := range menu.MenuItemList {
			if item.Key != "" {
				keys = append(keys, item.Key)
			}
		}
	}
	assert.Equal(t, []string{"F5"}, keys)
	ticked := func() (names []string) {
		for _, item := range menus["Catalogue"] {
			if item.Ticked != nil && item.Ticked(app) {
				names = append(names, item.Name)
			}
		}
		return names
	}
	assert.Len(t, menus["Catalogue"], len(DEFAULT_CATALOGUE_LOC_LIST)+2)
	assert.Equal(t, []string{CAT_SHORT.Label}, ticked())
	change_preferences(app, func(prefs *Preferences) { prefs.SelectedCatalogue = CAT_GITHUB.Name })
	assert.Equal(t, []string{CAT_GITHUB.Label}, ticked())
}

// with no available addons dir, the menu items that install are disabled.
func TestMenuServices__no_addons_dir(t *testing.T) {
	app := test_app_with_settings(t, NewSettings())
	id_list := []string{
		SERVICE_ID_INSTALL_FROM_FILE, SERVICE_ID_IMPORT_ADDON, SERVICE_ID_UPDATE_ALL,
		SERVICE_ID_CLEAR_ADDON_ZIPS, SERVICE_ID_BROWSE_SELECTED_DIR, SERVICE_ID_REMOVE_SELECTED_DIR,
	}
	for _, id := range id_list {
		assert.False(t, find_provider_service(t, id).IsApplicable(app, nil), id)
	}
	assert.True(t, find_provider_service(t, SERVICE_ID_NEW_ADDONS_DIR).IsApplicable(app, nil))
	assert.True(t, find_provider_service(t, SERVICE_ID_CLEAR_ALL).IsApplicable(app, nil))
}

// "Update all" applies only while there is something to update.
func TestUpdateAllService__applicable(t *testing.T) {
	app, _, _ := batch_app(t, batch_addon{Label: "Alpha", Repo: "a/a"})
	service := find_provider_service(t, SERVICE_ID_UPDATE_ALL)
	assert.True(t, service.IsApplicable(app, nil))
	assert.NoError(t, UpdateAll(app))
	assert.False(t, service.IsApplicable(app, nil))
}

// what is declared for tabs exists.
func TestTabs(t *testing.T) {
	for _, parts := range (&StrongboxProvider{}).Tabs() {
		assert.Contains(t, []string{TAB_LABEL_INSTALLED, TAB_LABEL_SEARCH}, parts.Tab)
		for _, id := range parts.ServiceIDs {
			find_provider_service(t, id)
		}
	}
}

// the addons dir in use is marked, and no other.
func TestSelectAddonsDir__current(t *testing.T) {
	first, second := test_dir(t, "First"), test_dir(t, "Second")
	settings := NewSettings()
	settings.AddonsDirList = []AddonsDir{MakeAddonsDir(first), MakeAddonsDir(second)}
	settings.Preferences.SelectedAddonsDir = first
	app := test_app_with_settings(t, settings)
	current := func() []string {
		out := []string{}
		for _, r := range app.FilterResultListByNS(NS_ADDONS_DIR) {
			if r.Tags.Contains(core.TAG_CURRENT) {
				out = append(out, r.ID)
			}
		}
		return out
	}
	assert.Equal(t, []string{first}, current())
	assert.NoError(t, SelectAddonsDir(app, second))
	assert.Equal(t, []string{second}, current())
}

// an installed addon with no catalogue entry cannot be starred, and says why.
func TestStarService__unmatched(t *testing.T) {
	app, _, _ := app_with_installed(t, nil, test_addon_spec{DirList: []string{"EveryAddon"}})
	r, _ := only_addon(t, app)
	service := find_provider_service(t, SERVICE_ID_STAR_ADDON)
	assert.False(t, service.IsApplicable(app, []core.Result{*r}))

	result := service.Fn(app, core.MakeServiceFnArgs("selected", r))
	assert.ErrorContains(t, result.Err, "has no catalogue entry")
	assert.NoFileExists(t, get_paths(app)["strongbox.paths.user-catalogue-file"])
}

// the menu services that need no input do what they say without failing.
func TestMenuServices__refresh_user_catalogue(t *testing.T) {
	app, _ := test_app_with_routes(t, map[string]http_utils.Fixture{
		CAT_FULL.Source: {Body: []byte(catalogue_json(catalogue_entry("github", "a/b", "EveryAddon Renamed")))},
	})
	assert.NoError(t, StarCatalogueAddon(app, everyaddon_ca))
	actual := capture_log(func() {
		result := find_provider_service(t, SERVICE_ID_REFRESH_USER_CAT).Fn(app, core.NewServiceFnArgs())
		assert.NoError(t, result.Err)
	})
	assert.NotContains(t, actual, "not implemented")
	user := read_user_catalogue(get_paths(app)["strongbox.paths.user-catalogue-file"])
	assert.Equal(t, "EveryAddon Renamed", user.AddonSummaryList[0].Label)
}
