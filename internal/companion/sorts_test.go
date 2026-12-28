package companion

import (
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"overgeared-codex/internal/names"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/store"
)

// sorted serves four chapters with two bows, a cloak and people whose races and
// factions come out one after the other.
func sorted(t *testing.T) string {
	t.Helper()
	measured := func(item, attribute, value string) novel.CheckedEvent {
		return event("lore", item, "", item+" is described.", novel.Value{Attribute: attribute, Value: value, Kind: novel.Absolute})
	}
	chapters := []novel.Extraction{
		{Chapter: 1, Entities: []novel.CheckedEntity{entity("Osric", "character"), entity("Pell", "character"), entity("Ash Bow", "item"), entity("Salt Cloak", "item")},
			Events: []novel.CheckedEvent{level("Osric", "5", "Osric reaches 5."), measured("Ash Bow", "attack power", "20"), measured("Salt Cloak", "attack power", "1")}},
		{Chapter: 2, Entities: []novel.CheckedEntity{entity("Reed Bow", "item"), entity("Bone Bow", "item"), entity("Tide Lords", "title")},
			Events: []novel.CheckedEvent{measured("Reed Bow", "attack power", "30"), measured("Bone Bow", "weight", "3")}},
		{Chapter: 3, Entities: []novel.CheckedEntity{entity("Harl", "character")}},
		{Chapter: 4, Entities: []novel.CheckedEntity{entity("Osric", "character")}},
	}
	s, err := store.Create(t.Context(), filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.Build(t.Context(), store.Origin{}, chapters); err != nil {
		t.Fatal(err)
	}
	being := func(name, field, value, label string, from int) names.Sorting {
		return names.Sorting{Name: names.Of(name, "character"), Field: field, Value: value, Label: label, From: from, By: names.ByPerson}
	}
	sortings := []names.Sorting{
		being("Osric", names.AsRace, "selkie", "", 2), being("Osric", names.AsRace, "selkie", "former", 4),
		being("Pell", names.AsRace, "giant/hill giant", "half", 1), being("Harl", names.AsRace, "giant", "", 3),
		being("Pell", names.AsMember, "Tide Lords", "2nd", 2), being("Osric", names.AsMember, "Tide Lords", "1st", 3),
	}
	for name, sort := range map[string]string{"Ash Bow": "weapon", "Reed Bow": "weapon", "Bone Bow": "weapon", "Salt Cloak": "armor"} {
		sortings = append(sortings, names.Sorting{Name: names.Of(name, "item"), Field: names.AsSort, Value: sort})
	}
	if err := s.SetSortings(t.Context(), sortings); err != nil {
		t.Fatal(err)
	}
	web := httptest.NewServer((&Server{Source: s}).Handler())
	t.Cleanup(web.Close)
	return web.URL
}

func TestRacesPage(t *testing.T) {
	web := sorted(t)
	first := get(t, web+"/1/races", 200)
	contains(t, first, "Giant", "Hill giant", "Pell", "half")
	lacks(t, first, "Selkie", "Harl")

	page := get(t, web+"/3/races?of=giant", 200)
	inOrder(t, after(t, page, "data-pane"), "Giant", unbranched, "Harl", "Hill giant", "Pell")
	inOrder(t, after(t, get(t, web+"/3/races?of=selkie", 200), "data-pane"), "Who is one", "Osric")
	inOrder(t, after(t, get(t, web+"/4/races?of=selkie", 200), "data-pane"), "Were once", "Osric")

	head := get(t, web+find(t, web, "3", "Osric"), 200)
	contains(t, head, "/3/races?of=selkie")
	lacks(t, get(t, web+find(t, web, "1", "Osric"), 200), "selkie")
	lacks(t, get(t, web+find(t, web, "1", "Osric"), 200), "Tide Lords")
	contains(t, get(t, web+"/1/characters", 200), "/1/races")
}

func TestDecidedFactions(t *testing.T) {
	web := sorted(t)
	lacks(t, get(t, web+"/1/factions", 200), "Tide Lord")
	early := after(t, get(t, web+"/2/factions", 200), "data-pane")
	contains(t, early, "Tide Lords", "Pell", "2nd")
	lacks(t, early, "Osric")
	inOrder(t, after(t, get(t, web+"/3/factions", 200), "data-pane"), "Tide Lords", "Osric", "1st", "Pell", "2nd")
}

func TestPartsOfFactions(t *testing.T) {
	s, err := store.Create(t.Context(), filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.Build(t.Context(), store.Origin{}, []novel.Extraction{
		{Chapter: 1, Entities: []novel.CheckedEntity{entity("Oru's Lanterns", "faction"), entity("Tide Court", "faction"), entity("Oru Church", "faction")}},
		{Chapter: 2, Entities: []novel.CheckedEntity{entity("Oru's Lanterns", "faction")}},
		{Chapter: 3, Entities: []novel.CheckedEntity{entity("Oru's Lanterns", "faction")}},
	}); err != nil {
		t.Fatal(err)
	}
	part := func(name, whole, label string, from int) names.Sorting {
		return names.Sorting{Name: names.Of(name, "faction"), Field: names.AsPart, Value: whole, Label: label, From: from}
	}
	// The second one closes a circle and is left out.
	if err := s.SetSortings(t.Context(), []names.Sorting{part("Oru's Lanterns", "Oru Church", "", 2), part("Oru Church", "Oru's Lanterns", "", 2),
		part("Oru's Lanterns", "Oru Church", "former", 3), part("Oru Church", "Oru's Lanterns", "former", 3)}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer((&Server{Source: s}).Handler())
	t.Cleanup(server.Close)
	web := server.URL
	for _, chapter := range []string{"1", "3"} {
		lacks(t, get(t, web+"/"+chapter+"/factions", 200), "row branch", "Part of")
	}
	page := get(t, web+"/2/factions", 200)
	if n := strings.Count(page, "row branch"); n != 1 {
		t.Errorf("%d factions stand below another, want 1", n)
	}
	for _, name := range []string{"Oru's Lanterns", "Tide Court", "Oru Church"} {
		get(t, web+find(t, web, "2", name), 200)
	}
}

func TestWorldsOfFactions(t *testing.T) {
	s, err := store.Create(t.Context(), filepath.Join(t.TempDir(), "codex.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.Build(t.Context(), store.Origin{}, []novel.Extraction{
		{Chapter: 1, Entities: []novel.CheckedEntity{entity("Vantry", "faction")}},
		{Chapter: 2, Entities: []novel.CheckedEntity{entity("Lowtide Bank", "faction"), entity("Ash Guard", "class")}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSortings(t.Context(), []names.Sorting{
		{Name: names.Of("Vantry", "faction"), Field: names.AsSort, Value: "country"},
		{Name: names.Of("Lowtide Bank", "faction"), Field: names.AsSort, Value: "company"},
		{Name: names.Of("Lowtide Bank", "faction"), Field: names.AsWorld, Value: names.Earth},
		{Name: names.Of("Ash Guard", "class"), Field: names.AsSort, Value: "knight"},
	}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer((&Server{Source: s}).Handler())
	t.Cleanup(server.Close)
	web := server.URL
	lacks(t, get(t, web+"/1/factions", 200), "on Earth")
	contains(t, get(t, web+"/2/factions", 200), "Vantry", "Lowtide Bank", "on Earth")
	earth := get(t, web+"/2/factions?world=earth", 200)
	contains(t, earth, "Lowtide Bank", "company on Earth")
	lacks(t, earth, "Vantry")
	lacks(t, get(t, web+"/2/factions?world=game", 200), "Lowtide Bank")
	contains(t, get(t, web+find(t, web, "2", "Ash Guard"), 200), "knight class")
}

func TestSortsFilter(t *testing.T) {
	web := sorted(t)
	page := get(t, web+"/2/armory?show=list&sort=weapon", 200)
	contains(t, page, "Ash Bow", "Reed Bow")
	lacks(t, after(t, page, "data-rows"), "Salt Cloak")
	lacks(t, get(t, web+"/1/armory", 200), "Reed Bow")
}

// Compare offers only things of the same sort with a value in common.
func TestCompareLikeWithLike(t *testing.T) {
	web := sorted(t)
	link := "/2/compare?a="
	contains(t, get(t, web+find(t, web, "2", "Ash Bow"), 200), link)
	for _, name := range []string{"Bone Bow", "Salt Cloak"} {
		lacks(t, get(t, web+find(t, web, "2", name), 200), link)
	}
	lacks(t, get(t, web+find(t, web, "1", "Ash Bow"), 200), "/1/compare?a=")

	path := find(t, web, "2", "Ash Bow")
	page := after(t, get(t, web+link+path[strings.LastIndex(path, "/")+1:], 200), "Of the same sort")
	contains(t, page, "Reed Bow")
	lacks(t, page, "Bone Bow", "Salt Cloak")
}
