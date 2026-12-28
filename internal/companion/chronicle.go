package companion

import (
	"cmp"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"overgeared-codex/internal/codex"
	"overgeared-codex/internal/novel"
	"overgeared-codex/internal/textmatch"
)

const (
	// chronicleEntries is how many entries the chronicle shows at once.
	chronicleEntries = 20
	// shownRecords is how many fighters the table of records holds.
	shownRecords = 30
)

// chronicleView is the page of what happened: the fights and the turning
// points, the latest first.
type chronicleView struct {
	Show  string
	Shows []choice
	// Chosen is the choice of Shows that is on.
	Chosen choice
	// Parts are what happened and the records of the fighters, of which the page
	// shows one.
	Parts []choice
	// Who is the entity that the chronicle is limited to, or 0.
	Who     int64
	WhoName string
	// Everybody leads to the chronicle without that limit.
	Everybody string
	Chapters  []chronicleChapter
	Total     int
	Earlier   string
	Later     string
	Records   []recordView
	// Course shows how much of it happened when.
	Course flowView
}

type chronicleChapter struct {
	Number  int
	Entries []entryView
}

// entryView is one thing that happened.
type entryView struct {
	Event   int64
	Chapter int
	// Sort is one of the sorts of the chronicle.
	Sort string
	// Word says in a word or two what happened.
	Word    string
	Subject refView
	Object  refView
	// Said is the sentence of the event. A source without sentences leaves it
	// empty for a fight, which Fight tells already, and otherwise names who it
	// is about, because Word says what happened.
	Said []segment
	// Brief is true for an event without a sentence of its own.
	Brief bool
	Claim bool
	// Past is true if the chapter only looks back at it, and Ago is how long
	// before the chapter it was, if that is said.
	Past bool
	Ago  string
	// Fight says how a fight ended, and is nil for everything else.
	Fight *fightView
	// Again is true if the chapter looks back at a fight between the two that
	// ended the same way and was told before. The records leave it out.
	Again bool
}

// Main reports whether the entry is one that the chronicle shows unasked: a
// fight that somebody won or a turning point, told as it happens.
func (e entryView) Main() bool {
	if e.Past || e.Claim || e.Again {
		return false
	}
	if e.Fight != nil {
		return e.Fight.Outcome == "won"
	}
	return e.Sort != "states"
}

// fightView is a fight with the winner first. Without a winner the sides stand
// in the order of the chapter.
type fightView struct {
	First, Second refView
	// Outcome is won, draw or unresolved.
	Outcome string
}

// recordView is how the fights of somebody ended.
type recordView struct {
	refView
	Won, Lost, Open int
	Address         string
	// WonShare and LostShare are what part of the decided fights the two make
	// up, in percent.
	WonShare, LostShare float64
}

// Fights is how many fights the record counts.
func (r recordView) Fights() int { return r.Won + r.Lost + r.Open }

// everything is the choice of all entries, and recorded the one that shows the
// records of the fighters.
const (
	everything = "all"
	recorded   = "records"
)

// shows are the sorts of the chronicle. The first holds the main entries.
var shows = []struct{ value, label string }{
	{"", "main events"}, {everything, "everything"}, {"fights", "fights"}, {"deaths", "deaths and returns"}, {"states", "other states"}, {"classes", "classes"}, {"titles", "titles"}, {"allegiances", "allegiances"},
}

// fates are the states of somebody who died or came back.
var fates = append([]string{"dying", "soul scattered", "soul", "bodiless", "bodiless soul", "wiped out"}, append(deadWords, aliveWords...)...)

// entries returns what the chronicle holds, in the order of the novel.
func (v *view) entries() []entryView {
	var all []entryView
	// A chapter can tell one fight from both sides.
	type bout struct {
		chapter     int
		one, other  string
		first, open bool
	}
	told := map[bout]bool{}
	before := map[bout]bool{} // the same without the chapter
	gone := map[string]bool{} // who is dead as of the entries so far
	turns := v.turns()
	for _, e := range v.events {
		if e.Doubtful() || e.Time == "hypothetical" {
			continue
		}
		entry := entryView{Event: e.ID, Chapter: e.Chapter, Subject: v.known.name(e.SubjectID, e.Subject), Object: v.known.name(e.ObjectID, e.Object),
			Claim: e.Source == "speech", Brief: e.Summary == "", Past: e.Time == "past"}
		if e.Type != "combat" && e.LooksBack() {
			entry.Past, entry.Ago = true, e.Ago()
		}
		switch {
		case e.Type == "combat" && e.Object != "":
			f := fightOf(e, entry.Subject, entry.Object)
			if f == nil {
				continue
			}
			one, other := sideKey(f.First), sideKey(f.Second)
			open := f.Outcome != "won"
			if open && one > other {
				one, other = other, one
			}
			b := bout{e.Chapter, one, other, true, open}
			if told[b] {
				continue
			}
			told[b] = true
			b.chapter = 0
			entry.Sort, entry.Fight, entry.Again = "fights", f, entry.Past && before[b]
			before[b] = true
		case e.Type == "status" && e.Time != "now" && !ends(e):
			// What state somebody was in once is on their page.
			continue
		case e.Type == "status" && e.Label != "":
			entry.Sort, entry.Word = "states", e.Label
			if slices.Contains(fates, strings.ToLower(e.Label)) {
				entry.Sort = "deaths"
			}
			// Many chapters mention that somebody is dead. Only the first one
			// after a life tells of the death.
			who, word := sideKey(entry.Subject), strings.ToLower(e.Label)
			switch dead := slices.Contains(deadWords, word); {
			case dead && gone[who]:
				continue
			case dead && !entry.Claim && e.Temporary == "":
				gone[who] = true
				if i, ok := v.owner[e.SubjectID]; ok && v.before(i, e) {
					entry.Past = true
				}
			case slices.Contains(aliveWords, word):
				delete(gone, who)
			}
		case !turns[e.ID] || e.Object == "" || e.Temporary != "":
			continue
		case e.Type == "class" && e.Change == "gains":
			entry.Sort, entry.Word = "classes", "new class"
		case e.Type == "class" && e.Change == "loses":
			entry.Sort, entry.Word = "classes", "class lost"
		case e.Type == "title" && e.Change == "gains":
			entry.Sort, entry.Word = "titles", "new title"
		case e.Type == "title" && e.Change == "loses":
			entry.Sort, entry.Word = "titles", "title lost"
		case e.Type == "affiliation" && e.Change == "gains":
			entry.Sort, entry.Word = "allegiances", "new tie"
		case e.Type == "affiliation" && e.Change == "loses":
			entry.Sort, entry.Word = "allegiances", "tie ended"
		default:
			continue
		}
		switch {
		case e.Summary != "":
			entry.Said = linked(e.Summary, entry.Subject, entry.Object)
		case entry.Fight != nil:
		case e.Type == "affiliation":
			entry.Said = stated(e, entry.Subject, entry.Object)
		default:
			entry.Said = []segment{{entry.Subject.Text, entry.Subject.ID}}
			if e.Object != "" {
				entry.Said = append(entry.Said, segment{Text: ": "}, segment{entry.Object.Text, entry.Object.ID})
			}
		}
		all = append(all, entry)
	}
	return all
}

// name returns an entity under the name that most chapters use, or the name in
// the chapter if it is none.
func (k *known) name(mention int64, text string) refView {
	if i, ok := k.owner[mention]; ok {
		return refView{Text: k.entities[i].Name, ID: k.entities[i].Mentions[0]}
	}
	return refView{Text: text}
}

func sideKey(r refView) string {
	if r.ID != 0 {
		return "#" + formatID(r.ID)
	}
	return textmatch.Normalize(r.Text)
}

func fightOf(e codex.Event, subject, object refView) *fightView {
	switch outcomeOf(e.Values) {
	case "won":
		return &fightView{subject, object, "won"}
	case "lost":
		return &fightView{object, subject, "won"}
	case "draw":
		return &fightView{subject, object, "draw"}
	case "unresolved":
		return &fightView{subject, object, "unresolved"}
	}
	return nil
}

// outcomeOf returns how a fight ended for its subject, or an empty string.
func outcomeOf(values []novel.Value) string {
	for _, value := range values {
		if plain(value.Attribute) == "outcome" {
			return plain(value.Value)
		}
	}
	return ""
}

// records counts how the fights in the entries ended for everybody who is an
// entity, the one with the most fights first. A look back at a fight that was
// told before counts nothing.
func records(entries []entryView) []recordView {
	at := map[int64]int{}
	var all []recordView
	of := func(r refView) *recordView {
		i, ok := at[r.ID]
		if !ok {
			i = len(all)
			at[r.ID] = i
			all = append(all, recordView{refView: r})
		}
		return &all[i]
	}
	for _, e := range entries {
		if e.Fight == nil || e.Again {
			continue
		}
		for n, side := range []refView{e.Fight.First, e.Fight.Second} {
			if side.ID == 0 {
				continue
			}
			r := of(side)
			switch {
			case e.Fight.Outcome != "won":
				r.Open++
			case n == 0:
				r.Won++
			default:
				r.Lost++
			}
		}
	}
	slices.SortStableFunc(all, func(x, y recordView) int { return cmp.Compare(y.Fights(), x.Fights()) })
	for i, r := range all {
		if decided := r.Won + r.Lost; decided > 0 {
			all[i].WonShare = round(float64(r.Won) / float64(decided) * 100)
			all[i].LostShare = round(100 - all[i].WonShare)
		}
	}
	return all
}

func (s *Server) chronicle(v *view, r *http.Request) error {
	c := &chronicleView{Show: r.FormValue("show")}
	if c.Show != recorded && !slices.ContainsFunc(shows, func(s struct{ value, label string }) bool { return s.value == c.Show }) {
		c.Show = ""
	}
	who, limited := 0, false
	if id, err := strconv.ParseInt(r.FormValue("who"), 10, 64); err == nil {
		if who, limited = v.owner[id]; limited {
			c.Who, c.WhoName = v.entities[who].Mentions[0], v.entities[who].Name
		}
	}
	address := func(show string, who int64, before int) string {
		q := url.Values{}
		if show != "" {
			q.Set("show", show)
		}
		if who != 0 {
			q.Set("who", formatID(who))
		}
		if before > 0 {
			q.Set("before", strconv.Itoa(before))
		}
		return withQuery(pageAt(v.Upto, "/chronicle"), q)
	}

	counts := map[string]int{}
	var all []entryView
	entries := v.entries()
	for _, e := range entries {
		if limited && e.Subject.ID != c.Who && e.Object.ID != c.Who {
			continue
		}
		counts[e.Sort]++
		counts[everything]++
		if e.Main() {
			counts[""]++
		}
		if c.Show == everything || c.Show == recorded || c.Show == e.Sort || c.Show == "" && e.Main() {
			all = append(all, e)
		}
	}
	c.Total = len(all)
	for _, s := range shows {
		one := choice{Label: s.label, Value: s.value, Count: counts[s.value], On: s.value == c.Show, Address: address(s.value, c.Who, 0)}
		if c.Shows = append(c.Shows, one); one.On {
			c.Chosen = one
		}
	}
	c.Parts = []choice{{Label: "What happened", On: c.Show != recorded, Address: address("", c.Who, 0)},
		{Label: "Fight records", On: c.Show == recorded, Address: address(recorded, c.Who, 0)}}
	c.Everybody = address(c.Show, 0, 0)
	v.Chronicle = c
	if c.Show == recorded {
		records := records(entries)
		if limited {
			records = opponents(all, c.Who)
		}
		for i := range records[:min(len(records), shownRecords)] {
			records[i].Address = address("fights", records[i].ID, 0)
			c.Records = append(c.Records, records[i])
		}
		return nil
	}
	c.Course = v.courseOfEvents(all, func(before int) string { return address(c.Show, c.Who, before) + "#entries" })

	c.page(all, r, func(before int) string { return address(c.Show, c.Who, before) + "#entries" })
	return nil
}

// opponents returns the record of one side against everybody it fought.
func opponents(entries []entryView, who int64) []recordView {
	var turned []entryView
	for _, e := range entries {
		if e.Fight != nil {
			turned = append(turned, e)
		}
	}
	var others []recordView
	for _, r := range records(turned) {
		if r.ID != who {
			// What the other one lost, this one won.
			r.Won, r.Lost, r.WonShare, r.LostShare = r.Lost, r.Won, r.LostShare, r.WonShare
			others = append(others, r)
		}
	}
	return others
}

// page fills the entries of one page. It ends before the chapter that the
// address names, and a chapter is never cut in two.
func (c *chronicleView) page(all []entryView, r *http.Request, address func(before int) string) {
	end := len(all)
	if before, err := chapterNumber(r.FormValue("before")); err == nil {
		end, _ = slices.BinarySearchFunc(all, before, func(e entryView, n int) int { return cmp.Compare(e.Chapter, n) })
	}
	start := max(0, end-chronicleEntries)
	for start > 0 && all[start-1].Chapter == all[start].Chapter {
		start--
	}
	if start > 0 {
		c.Earlier = address(all[start].Chapter)
	}
	if end < len(all) {
		to := min(len(all), end+chronicleEntries)
		for to < len(all) && all[to-1].Chapter == all[to].Chapter {
			to++
		}
		if to < len(all) {
			c.Later = address(all[to].Chapter)
		} else {
			c.Later = address(0)
		}
	}
	for _, e := range slices.Backward(all[start:end]) {
		if len(c.Chapters) == 0 || c.Chapters[len(c.Chapters)-1].Number != e.Chapter {
			c.Chapters = append(c.Chapters, chronicleChapter{Number: e.Chapter})
		}
		last := &c.Chapters[len(c.Chapters)-1]
		last.Entries = append(last.Entries, e)
	}
	// Within a chapter the order is that of the text.
	for _, chapter := range c.Chapters {
		slices.Reverse(chapter.Entries)
	}
}

// flowView is the number of entries over the chapters, as columns in a
// drawing with a unit for every column.
type flowView struct {
	Width   int
	Size    int
	Columns []flowColumn
	Scale   []axisLabel
	// Most is the number of the highest column.
	Most int
}

type flowColumn struct {
	X int
	// Fights and Others are the heights of the two parts, in percent.
	Fights, Others float64
	// Top is where the upper part starts, and Base where the lower one does.
	Top, Base float64
	// From and To are the chapters, and Count the entries in them.
	From, To, Count int
	Address         string
}

func (v *view) courseOfEvents(entries []entryView, address func(before int) string) flowView {
	size := binSize(v.Upto)
	c := flowView{Width: (v.Upto + size - 1) / size, Size: size, Scale: scale(v.Upto)}
	fights, others := make([]int, c.Width), make([]int, c.Width)
	for _, e := range entries {
		if e.Fight != nil {
			fights[(e.Chapter-1)/size]++
		} else {
			others[(e.Chapter-1)/size]++
		}
	}
	c.Most = 1
	for i := range fights {
		c.Most = max(c.Most, fights[i]+others[i])
	}
	for i := range fights {
		count := fights[i] + others[i]
		if count == 0 {
			continue
		}
		column := flowColumn{X: i, From: i*size + 1, To: min(v.Upto, (i+1)*size), Count: count,
			Fights: round(float64(fights[i]) / float64(c.Most) * 100), Others: round(float64(others[i]) / float64(c.Most) * 100)}
		column.Base = round(100 - column.Fights)
		column.Top = round(column.Base - column.Others)
		column.Address = address(column.To + 1)
		c.Columns = append(c.Columns, column)
	}
	return c
}

// record is the record of one entity for the head of its page.
func (v *view) record(id int64, entries []entryView) *recordView {
	var own []entryView
	for _, e := range entries {
		if e.Fight != nil && (e.Subject.ID == id || e.Object.ID == id) {
			own = append(own, e)
		}
	}
	for _, r := range records(own) {
		if r.ID == id {
			r.Address = withQuery(pageAt(v.Upto, "/chronicle"), url.Values{"show": {"fights"}, "who": {formatID(id)}})
			return &r
		}
	}
	return nil
}
