package companion

import (
	"strings"
	"testing"
)

func TestCompareByName(t *testing.T) {
	web := site(t, 4)
	maren := find(t, web, "3", "Maren")
	zaira := find(t, web, "3", "Zaira")
	id := func(path string) string { return path[strings.LastIndex(path, "/")+1:] }
	compare := web + "/3/compare"

	// Names and aliases lead to the address with the IDs.
	got := read(t, compare+"?an=m%C3%A1ren&bn=Zaira", 3, 303)
	if want := "/3/compare?a=" + id(maren) + "&b=" + id(zaira); got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	got = read(t, compare+"?an=Red+Captain&bn=", 3, 303)
	if !strings.HasPrefix(got, "/3/compare?a=") {
		t.Errorf("got %s", got)
	}

	// A field that was emptied drops the entity that was picked.
	got = read(t, compare+"?a="+id(maren)+"&an=&bn=Zaira", 3, 303)
	if want := "/3/compare?b=" + id(zaira); got != want {
		t.Errorf("got %s, want %s", got, want)
	}

	page := get(t, compare+"?an=Nobody&bn=Zaira", 200)
	contains(t, page, "No name like that in the chapters you have read", `value="Nobody"`)

	contains(t, get(t, compare+"?a="+id(maren)+"&b="+id(maren), 200), "Both fields name the same one.")
}
