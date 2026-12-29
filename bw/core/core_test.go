package core

import (
	"bw/http_utils"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	mapset "github.com/deckarep/golang-set/v3"
	"github.com/stretchr/testify/assert"
)

var test_ns = MakeNS("bw", "test", "ns")

// create app, update state
func TestAppAddResults(t *testing.T) {
	expected := []Result{
		{
			NS:               test_ns,
			ID:               "dummy-id",
			Item:             "",
			ChildrenRealised: true,
			Tags:             mapset.NewSet[Tag](),
		},
	}

	a := NewApp()
	assert.Equal(t, []Result{}, a.StateRoot())

	r2 := Result{
		NS:               test_ns,
		ID:               "dummy-id",
		Item:             "",
		ChildrenRealised: false, // !important
		Tags:             mapset.NewSet[Tag](),
	}

	a.AppendResults(r2)
	a.ProcessUpdate()
	assert.Equal(t, expected, a.StateRoot())
}

// many new items can be added to results
func TestAppAddResults__many(t *testing.T) {
	expected := []Result{
		{
			NS:               test_ns,
			ID:               "dummy-id1",
			Item:             "",
			ChildrenRealised: true,
			Tags:             mapset.NewSet[Tag](),
		},
		{
			NS:               test_ns,
			ID:               "dummy-id2",
			Item:             "",
			ChildrenRealised: true,
			Tags:             mapset.NewSet[Tag](),
		},
		{
			NS:               test_ns,
			ID:               "dummy-id3",
			Item:             "",
			ChildrenRealised: true,
			Tags:             mapset.NewSet[Tag](),
		},
	}

	a := NewApp()

	a.AppendResults([]Result{
		{
			NS:               test_ns,
			ID:               "dummy-id1",
			Item:             "",
			ChildrenRealised: false, // !important
			Tags:             mapset.NewSet[Tag](),
		},
	}...)

	a.AppendResults([]Result{
		{
			NS:               test_ns,
			ID:               "dummy-id2",
			Item:             "",
			ChildrenRealised: false,
			Tags:             mapset.NewSet[Tag](),
		},
		{
			NS:               test_ns,
			ID:               "dummy-id3",
			Item:             "",
			ChildrenRealised: false,
			Tags:             mapset.NewSet[Tag](),
		},
	}...)

	a.ProcessUpdate()
	assert.Equal(t, 1, len(a.StateRoot()))

	a.ProcessUpdate()
	assert.Equal(t, expected, a.StateRoot())
}

// duplicate items (items sharing an ID) are not added to results.
func TestAppAddResults__duplicates(t *testing.T) {
	r := MakeResult(test_ns, "foo", "dummy-id1")
	r.ChildrenRealised = true
	expected := []Result{r}

	a := NewApp()
	a.AppendResults(MakeResult(test_ns, "foo", "dummy-id1"))
	a.ProcessUpdate()

	a.AppendResults(MakeResult(test_ns, "bar", "dummy-id1"))
	a.ProcessUpdate()

	assert.Equal(t, expected, a.GetResultList())
}

// duplicate items replace results
func TestAppSetResults(t *testing.T) {
	r := MakeResult(test_ns, "bar", "dummy-id")
	r.ChildrenRealised = true
	expected := []Result{r}

	a := NewApp()
	a.AddReplaceResults(MakeResult(test_ns, "foo", "dummy-id"))
	a.ProcessUpdate()

	a.AddReplaceResults(MakeResult(test_ns, "bar", "dummy-id"))
	a.ProcessUpdate()

	assert.Equal(t, expected, a.StateRoot())
}

// new items are added to, and duplicate items replace, results
func TestAppSetResults__many(t *testing.T) {
	r1 := MakeResult(test_ns, "bar", "dummy-id1")
	r1.ChildrenRealised = true
	r2 := MakeResult(test_ns, "baz", "dummy-id2")
	r2.ChildrenRealised = true
	expected := []Result{r1, r2}

	a := NewApp()
	a.AddReplaceResults(MakeResult(test_ns, "foo", "dummy-id1"))
	a.ProcessUpdate()

	a.AddReplaceResults(MakeResult(test_ns, "bar", "dummy-id1"), MakeResult(test_ns, "baz", "dummy-id2"))
	a.ProcessUpdate()

	assert.Equal(t, expected, a.StateRoot())
}

// a Result can be removed by ID
func TestAppRemoveResult(t *testing.T) {
	r := MakeResult(test_ns, "bar", "dummy-id1")

	a := NewApp()
	a.AppendResults(r)
	a.ProcessUpdate()

	assert.Equal(t, 1, len(a.GetResultList()))

	a.RemoveResult("dummy-id1")
	a.ProcessUpdate()
	assert.Equal(t, 0, len(a.GetResultList()))
}

// when a Result is removed, so are it's children.
func TestAppRemoveResult__with_children(t *testing.T) {
	gp := MakeResult(test_ns, "bar", "grandparent")

	p := MakeResult(test_ns, "baz", "parent")
	p.ParentID = "grandparent"

	c := MakeResult(test_ns, "bup", "child")
	c.ParentID = "parent"

	// should be preserved
	s := MakeResult(test_ns, "boo", "stranger")

	a := NewApp()
	a.AppendResults(s, gp, p, c)
	a.ProcessUpdate()

	assert.Equal(t, 4, len(a.GetResultList()))

	a.RemoveResult("grandparent")
	a.ProcessUpdate()

	assert.Equal(t, 1, len(a.GetResultList()))
}

//

// any Result can be found by it's ID
func TestFindResultByID(t *testing.T) {
	expected := MakeResult(test_ns, "", "bar")
	expected.ChildrenRealised = true

	a := NewApp()
	a.AppendResults(MakeResult(test_ns, "", "foo"), MakeResult(test_ns, "", "bar"))
	a.ProcessUpdate()

	actual := a.FindResultByID("bar")
	assert.Equal(t, expected, actual)
}

func TestSnapshot_GetResult(t *testing.T) {
	a := NewApp()

	a.AppendResults(
		MakeResult(test_ns, "r1", "id-1"),
		MakeResult(test_ns, "r2", "id-2"),
		MakeResult(test_ns, "r3", "id-3"),
	)
	a.ProcessUpdate()

	snap := MakeSnapshot(a.State().GetResults())

	r := snap.GetResult("id-2")
	assert.NotNil(t, r)
	assert.Equal(t, "id-2", r.ID)
	assert.Equal(t, "r2", r.Item)

	assert.Nil(t, snap.GetResult("nonexistent"))
}

func TestObserver_SnapshotLookup(t *testing.T) {
	a := NewApp()

	var captured_snapshot *Snapshot
	obs := &testObserver{fn: func(_, new_snapshot *Snapshot) {
		captured_snapshot = new_snapshot
	}}
	a.AddObserver(obs)

	a.AppendResults(MakeResult(test_ns, "r1", "id-1"), MakeResult(test_ns, "r2", "id-2"))
	a.ProcessUpdate()

	assert.NotNil(t, captured_snapshot.GetResult("id-1"))
	assert.NotNil(t, captured_snapshot.GetResult("id-2"))

	first_snapshot := captured_snapshot

	a.RemoveResult("id-1")
	a.ProcessUpdate()

	// original snapshot still has id-1
	assert.NotNil(t, first_snapshot.GetResult("id-1"))
	// new snapshot does not
	assert.Nil(t, captured_snapshot.GetResult("id-1"))
}

func TestObserver_SnapshotCapturesModification(t *testing.T) {
	a := NewApp()

	a.AppendResults(MakeResult(test_ns, "r1", "id-1"))
	a.ProcessUpdate()

	var old_snap, new_snap *Snapshot
	obs := &testObserver{fn: func(old, new_ *Snapshot) {
		old_snap = old
		new_snap = new_
	}}
	a.AddObserver(obs)

	a.UpdateResult("id-1", func(r Result) Result {
		r.Item = "r1-updated"
		return r
	})
	a.ProcessUpdate()

	assert.Equal(t, "r1", old_snap.GetResult("id-1").Item)
	assert.Equal(t, "r1-updated", new_snap.GetResult("id-1").Item)
}

// a state read before an update keeps its values: readers such as `GetResult` hold it
// without a lock while the update loop runs.
func TestUpdateResult__earlier_state_unchanged(t *testing.T) {
	a := NewApp()
	a.AppendResults(MakeResult(test_ns, "r1", "id-1"))
	a.ProcessUpdate()

	given := a.State()
	given_result := a.GetResult("id-1")

	a.UpdateResult("id-1", func(r Result) Result {
		r.Item = "r1-updated"
		return r
	})
	a.ProcessUpdate()

	expected := "r1"
	assert.Equal(t, expected, given.GetResults()[0].Item)
	assert.Equal(t, expected, given_result.Item)
	assert.Equal(t, "r1-updated", a.GetResult("id-1").Item)
}

func TestObserver_SharedSnapshots(t *testing.T) {
	a := NewApp()

	var obs1_snap, obs2_snap *Snapshot
	obs1 := &testObserver{fn: func(_, new_snap *Snapshot) {
		obs1_snap = new_snap
	}}
	obs2 := &testObserver{fn: func(_, new_snap *Snapshot) {
		obs2_snap = new_snap
	}}

	a.AddObserver(obs1)
	a.AddObserver(obs2)

	a.AppendResults(MakeResult(test_ns, "original", "id-1"))
	a.ProcessUpdate()

	assert.Equal(t, "original", obs1_snap.GetResult("id-1").Item)
	assert.Equal(t, "original", obs2_snap.GetResult("id-1").Item)

	// both observers share the same snapshot — isolation is the observer's responsibility
	obs1_snap.GetResult("id-1").Item = "mutated"
	assert.Equal(t, "mutated", obs2_snap.GetResult("id-1").Item)
}

func TestFindResultByItem(t *testing.T) {
	expected := MakeResult(test_ns, "foo", "foo")
	expected.ChildrenRealised = true

	a := NewApp()
	a.AppendResults(MakeResult(test_ns, "foo", "foo"), MakeResult(test_ns, "foo", "bar"))
	a.ProcessUpdate()

	actual := a.FindResultByItem("foo")
	assert.Equal(t, &expected, actual)
}

/*
//

var FOO_NS = NS{Major: "bw", Minor: "test", Type: "thing"}

type Foo struct {
	Nom string `json:"nom"`
}

func NewFoo() Foo {
	return Foo{Nom: "foo"}
}

func NewFooItem(f Foo) Result {
	return Result{
		ID:   f.Nom,
		NS:   FOO_NS,
		Item: f,
	}
}

func (f Foo) ItemKeys() []string {
	return []string{"Name"}
}

func (f Foo) ItemMap() map[string]string {
	return map[string]string{
		"Name": f.Nom + "!",
	}
}

func (f Foo) ItemHasChildren() ITEM_CHILDREN_LOAD {
	//return ITEM_CHILDREN_LOAD_TRUE // infinite recursion. how to protect against this?
	return ITEM_CHILDREN_LOAD_LAZY
}

func (f Foo) ItemChildren() []Result {
	new_foo := NewFoo()
	new_foo.Nom = f.Nom + ".o" // "foo", "fooo" "foooo"
	return []Result{
		NewFooItem(new_foo),
	}
}

func _Test_realise_children(t *testing.T) {
	foo_item := NewFooItem(NewFoo())
	app := NewApp()
	app.SetResults(foo_item)

	expected := []Result{foo_item}
	assert.Equal(t, expected, app.GetResultList())

	actual := realise_children(app, foo_item)

	fmt.Println("actual:", QuickJSON(actual))

	foo_item.ChildrenRealised = true
	foo_child := NewFoo()
	foo_child.Nom = "foo.o"
	foo_child_item := NewFooItem(foo_child)
	foo_child_item.ParentID = foo_item.ID
	expected = []Result{
		foo_child_item,
		foo_item,
	}

	fmt.Println("expected:", QuickJSON(expected))

	assert.Equal(t, expected, actual)
}
*/

// the HTTP cache lives in the app's data directory once it is set, readable only by the
// user.
func TestSetDataDir__cache_location(t *testing.T) {
	app := NewApp()
	given := t.TempDir()
	expected := filepath.Join(given, "cache")
	assert.NoError(t, os.Mkdir(expected, 0o755))
	assert.NoError(t, os.Chmod(expected, 0o755))
	app.SetDataDir(given)

	caching, is_caching := app.HTTPClient.Transport.(*http_utils.FileCachingRequest)
	assert.True(t, is_caching)
	assert.Equal(t, expected, caching.Dir)
	stat, err := os.Stat(expected)
	assert.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), stat.Mode().Perm(), "an existing cache directory is made private")

	url := "https://example.org/thing"
	app.SetNetwork(http_utils.NewFixtureTransport(map[string]http_utils.Fixture{url: {Body: []byte("hi")}}))
	app.AllowHosts("example.org")
	_, err = http_utils.Download(app.HTTPClient, url, nil, 1<<20)
	assert.NoError(t, err)
	entries, err := os.ReadDir(expected)
	assert.NoError(t, err)
	assert.NotEmpty(t, entries, "the response is cached in the data directory")
}

// the app's requests go only to allowed hosts, over HTTPS, with credentials on their host
// only.
func TestApp__egress(t *testing.T) {
	app := NewApp()
	api := "https://api.github.com/repos/a/b/releases"
	raw := "https://raw.githubusercontent.com/a/b/main/release.json"
	ft := http_utils.NewFixtureTransport(map[string]http_utils.Fixture{api: {}, raw: {}, "https://example.org/": {}})
	app.SetNetwork(ft)
	app.AllowHosts("api.github.com", "raw.githubusercontent.com")
	app.SetCredential("api.github.com", "Authorization", "Bearer t0k3n")

	for _, given := range []string{api, raw} {
		_, err := app.Download(given, nil, 1<<20)
		assert.NoError(t, err)
	}
	_, err := app.Download("https://example.org/", nil, 1<<20)
	assert.ErrorIs(t, err, http_utils.ErrEgressRefused)
	assert.ErrorIs(t, app.DownloadFile("http://api.github.com/x.zip", filepath.Join(t.TempDir(), "x.zip"), 1<<20, nil), http_utils.ErrEgressRefused)

	assert.Equal(t, []string{api, raw}, ft.Requested())
	actual := ft.RequestHeaders()
	assert.Equal(t, "Bearer t0k3n", actual[0].Get("Authorization"))
	assert.Empty(t, actual[1].Get("Authorization"))
}

// the client never follows a redirect itself, so a transport used without the cache
// cannot follow one unchecked.
func TestApp__client_does_not_follow_redirects(t *testing.T) {
	app := NewApp()
	given := "https://example.org/a"
	app.HTTPClient.Transport = http_utils.NewFixtureTransport(map[string]http_utils.Fixture{
		given: {Status: http.StatusFound, Header: http.Header{"Location": {"https://example.org/b"}}},
	})
	actual, err := app.Download(given, nil, 1<<20)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusFound, actual.StatusCode)
}

func TestMapDownloader__maximum(t *testing.T) {
	given := "https://example.org/a"
	d := MakeMapDownloaderBytes(map[string][]byte{given: []byte("0123456789")})
	app := NewApp()
	app.Downloader = d

	_, err := app.Download(given, nil, 9)
	assert.ErrorIs(t, err, http_utils.ErrTooLarge)
	assert.ErrorIs(t, app.DownloadFile(given, filepath.Join(t.TempDir(), "a"), 9, nil), http_utils.ErrTooLarge)

	actual, err := app.Download(given, nil, 10)
	assert.NoError(t, err)
	assert.Equal(t, "0123456789", actual.Text)
	assert.Equal(t, []int64{9, 9, 10}, d.RequestedMaxList)

	_, err = app.Download(given, nil, 0)
	assert.Error(t, err)
}

func TestSetDataDir__old_entries_deleted(t *testing.T) {
	given := t.TempDir()
	cache_dir := filepath.Join(given, "cache")
	assert.NoError(t, os.Mkdir(cache_dir, 0o700))
	for name, days := range map[string]int{"two-days": 2, "thirty-one-days": 31} {
		path := filepath.Join(cache_dir, name)
		assert.NoError(t, os.WriteFile(path, nil, 0o600))
		written := time.Now().AddDate(0, 0, -days)
		assert.NoError(t, os.Chtimes(path, written, written))
	}
	NewApp().SetDataDir(given)
	assert.FileExists(t, filepath.Join(cache_dir, "two-days"))
	assert.NoFileExists(t, filepath.Join(cache_dir, "thirty-one-days"))
}

// a failed request is repeated without waiting in tests, and a stored response is used until
// the cache is expired or cleared.
func TestApp__http_cache(t *testing.T) {
	url := "https://example.org/thing"
	app := NewApp()
	app.SetDataDir(t.TempDir())
	app.AllowHosts("example.org")
	ft := http_utils.NewFixtureTransport(map[string]http_utils.Fixture{url: {Status: 500}})
	app.SetNetwork(ft)
	get := func(expected_requests int) {
		t.Helper()
		_, err := app.Download(url, nil, 1<<20)
		assert.NoError(t, err)
		assert.Len(t, ft.Requested(), expected_requests)
	}

	start := time.Now()
	get(3)
	assert.Less(t, time.Since(start), time.Second)

	ft.Set(url, http_utils.Fixture{Body: []byte("hi"), Header: http.Header{"Etag": {`"1"`}}})
	get(4)
	get(4)
	app.ExpireHTTPCache()
	get(5)
	assert.Equal(t, `"1"`, ft.RequestHeaders()[4].Get("If-None-Match"))
	assert.NoError(t, app.ClearHTTPCache())
	get(6)
	assert.Empty(t, ft.RequestHeaders()[5].Get("If-None-Match"))
}

func TestApp__http_cache_replaced_transport(t *testing.T) {
	app := NewApp()
	app.HTTPClient.Transport = http_utils.NewFixtureTransport(nil)
	app.ExpireHTTPCache()
	assert.NoError(t, app.ClearHTTPCache())
}
