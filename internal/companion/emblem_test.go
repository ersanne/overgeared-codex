package companion

import (
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"

	"overgeared-codex/internal/names"
)

func TestEmblem(t *testing.T) {
	for _, test := range []struct{ name, sort, want string }{
		{"Halden's Maul", "weapon", "hammer"},
		{"Saltglass Bow", "weapon", "bow"},
		{"Twin Axes", "weapon", "axe"},
		{"Hammer of the Sword Saint", "tool", "hammer"},
		{"Dragon Sword Sheath", "weapon", "sheath"},
		{"Heart of the Blade", "weapon", "blade"},
		{"Swordfish Stew", "consumable", "flask"},
		{"Redthorn", "weapon", "arms"},
		{"Redthorn", "", "chest"},
		{"Tide Rake", "tool", "chest"},
	} {
		if got := emblem(names.Entity{Name: test.name, Sort: test.sort}); got != test.want {
			t.Errorf("emblem(%q, %q) = %q, want %q", test.name, test.sort, got, test.want)
		}
	}
}

func spelled(sort string, all ...names.Spelling) names.Entity {
	return names.Entity{Name: all[len(all)-1].Text, Sort: sort, Kind: "faction", Spellings: all}
}

func TestCrest(t *testing.T) {
	watch := spelled("army", names.Spelling{Text: "Saltmere Watch", First: 3})
	got := crestOf(watch, watch)
	if got.Shape != "army" || got.Charge != "shield" {
		t.Errorf("crest of the watch is %+v", got)
	}
	// A name that the chapters use later changes nothing.
	later := spelled("army", names.Spelling{Text: "Harbour Wolves", First: 9, Chapters: 50}, names.Spelling{Text: "Saltmere Watch", First: 3})
	later.Name = "Harbour Wolves"
	if again := crestOf(later, later); again != got {
		t.Errorf("a later name turns %+v into %+v", got, again)
	}
	// A part has the colours of its whole and a drawing of its own.
	court := spelled("country", names.Spelling{Text: "Greywater Court", First: 1})
	part := crestOf(watch, court)
	whole := crestOf(court, court)
	if part.Field != whole.Field || part.Metal != whole.Metal || part.Shape != "army" || part.Charge != "shield" {
		t.Errorf("a part has %+v, its whole %+v", part, whole)
	}
	if c := crestOf(names.Entity{Name: "Nobody"}, names.Entity{Name: "Nobody"}); c.Shape != "other" || c.Charge == "" {
		t.Errorf("a faction without a sort has %+v", c)
	}
}

// A use of a drawing that does not exist shows nothing, without any error.
func TestDrawingsExist(t *testing.T) {
	file, err := fs.ReadFile(pages, "pages/emblems.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(file)
	has := func(id string) {
		t.Helper()
		if !strings.Contains(html, `id="`+id+`"`) {
			t.Errorf("emblems.html has no %q", id)
		}
	}
	all := slices.Concat(slices.Collect(maps.Values(itemWords)), slices.Collect(maps.Values(sortDrawings)), slices.Collect(maps.Values(charges)), []string{"chest"})
	for _, some := range sortCharges {
		all = append(all, some...)
	}
	for _, drawing := range all {
		has("em-" + drawing)
	}
	for _, sort := range names.Sorts["faction"] {
		if _, ok := crestShapes[sort]; !ok || len(sortCharges[sort]) == 0 {
			t.Errorf("no crest for the sort %q", sort)
		}
		has("sh-" + sort)
		has("in-" + sort)
	}
	for _, division := range crestDivisions[1:] {
		has("di-" + division)
	}
	css, err := fs.ReadFile(static, "static/base.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, class := range slices.Concat(crestFields, crestMetals) {
		if !strings.Contains(string(css), ".t-"+class+" ") && !strings.Contains(string(css), ".m-"+class+" ") {
			t.Errorf("base.css has no colour %q", class)
		}
	}
}
