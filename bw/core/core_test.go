package core

import (
	"bw/http_utils"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	mapset "github.com/deckarep/golang-set/v2"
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

// the HTTP cache lives in the app's data directory once it is set.
func TestSetDataDir__cache_location(t *testing.T) {
	app := NewApp()
	given := t.TempDir()
	app.SetDataDir(given)

	caching, is_caching := app.HTTPClient.Transport.(*http_utils.FileCachingRequest)
	assert.True(t, is_caching)
	expected := filepath.Join(given, "cache")
	assert.Equal(t, expected, caching.Dir)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("hi")) }))
	defer srv.Close()
	_, err := http_utils.Download(app.HTTPClient, srv.URL+"/thing", nil)
	assert.NoError(t, err)
	entries, err := os.ReadDir(expected)
	assert.NoError(t, err)
	assert.NotEmpty(t, entries, "the response is cached in the data directory")
}
