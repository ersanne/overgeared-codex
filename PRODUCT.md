# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

One reader, the author of the tool, partway through the web novel Overgeared
(about two thousand chapters). They read on a computer or a handheld device
and open the companion beside the novel, mid-chapter, to look something up
and go back to reading. A desktop browser beside the novel leads. A phone or
tablet has to work as well.

The second audience is other readers of Overgeared, on the public site, which
covers chapters 1 to 2059. Only this novel is in scope.

## Product Purpose

Overgeared Codex shows the state of the characters and the world as of the
chapter the reader has reached, and nothing from later chapters. It exists
because a long novel introduces more names, levels, items and skills than a
reader keeps in mind, and every other place to look them up gives away what
happens later.

The reader comes with one of four questions, all of them common:

- Who is this again: what kind of thing a name is, what was last said about
  it, where it first appeared.
- What are their level and gear now: the latest stated values, classes,
  titles, skills and items.
- How do two compare: who is stronger or who beat whom, and what that rests
  on.
- What does this item or skill do, and who has it.

Beyond a lookup, the reader browses: who else is in the story besides the
leads, who belongs to which side, what gear there is, and how the fights went.

Success is an answer in a few seconds that the reader can trust, without
learning anything they have not read yet.

## Positioning

A wiki describes the novel as it ends. The codex is a log of what each
chapter states, replayed up to a chapter the reader picks, so the same page
is correct for every reader wherever they are. Every value leads back to the
sentence it comes from.

## Operating Context

- Served by the Go command `ogcodex companion` from the SQLite database
  `data/codex.db`, on the reader's own machine.
- The data comes from a pipeline that extracts one chapter at a time with
  the Claude API, checks quotes against the text and matches names across
  chapters. `docs/design.md` describes it. That file is the pipeline design,
  not a visual design system.
- The reader moves through the novel in order, so the chapter they set
  rises over weeks and months. Looking back at an earlier chapter is
  possible and rare.
- A second surface, the review page (`internal/review`), is where a person
  judges extracted claims against the chapter text to score a run. It is a
  tool of the pipeline, used at a desk, and not part of the reader's
  companion.

## Capabilities and Constraints

Confirmed:

- The chapter is the main control. Navigation is a timeline over the
  chapters, drawn as a land whose ridges are the levels: the reader moves
  along it and sees the characters and the world as of that chapter. It stays
  in reach on every page, however far the reader scrolls.
- The timeline shows the level of the lead characters over the chapters, as
  the chapters state it, so the reader sees how their power grew. The reader
  chooses whom it follows, up to five characters: one by one, or the most
  present, the highest in level or those around lately.
- Four pages set things side by side: characters by presence, level and
  faction; factions with their members; items by rating and holder; and a
  chronicle of fights and turning points. They keep to the viewed chapter.
  A list shows what the chosen row names beside it, without leaving the page.
  The map of the factions and their people, which the reader arranges by
  moving the factions, and the attack power of the weapons over the chapters
  are views of their own beside the lists.
- Something from before the story is told as such, with the chapter that tells
  it and, where the sentence says so, how long ago it was.
- Every page opens with the main things and leads to the rest: a character
  with class, faction, items and the latest changes, a chapter with what it
  changed, the chronicle with decided fights and turning points. Everything
  else is one click away, and nothing is left out.
- The life of a character is one of the parts of their page, on one scale of
  chapters: level, presence, fights, deaths, classes, titles, factions and
  items.
- Pages show what the statements amount to and not only list them: who was
  ahead of somebody over the chapters, and through whose hands an item went.
  Both follow what is stated, and say where only a character claims it.
- Only like is set beside like. Things have a sort within their kind (weapon,
  dungeon, guild), and Compare offers those of one sort that have a value in
  common.
- Somebody has a race where a chapter states it, from that chapter on, and
  nobody is called human for lack of a statement. A race has a page with its
  branches and its people.
- The site remembers the last chapter the reader has read, the bookmark. The
  timeline moves freely from chapter 1 up to the bookmark and stops there.
  Moving the bookmark forward is a separate, deliberate step. Past it the
  page is blank and no data is loaded.
- Landing on a chapter shows the land and the chapter, and right below it
  three things before any search: what changed in the last few chapters, the
  cast so far with the most present first, and the standing of the world (factions, places, notable items and skills and
  who holds them).
- Nothing from later chapters appears anywhere: no names, no aliases, no
  counts, no hints in the layout that more exists. The companion reads only
  the chapters up to the chosen one. On the public site the bookmark hides
  them, and the data files hold all chapters.
- Lookup leads. Checking the extraction (sources, tags, flags) stays one
  step away and is never removed: every value can show the statements
  behind it, and every statement its quote.
- A value is the one stated last. Later changes stand beside it, with their
  sum where every one is a number, marked as a sum. Nothing is guessed, and what only a character claims is marked
  as such.
- Names appear as the chapter writes them, beside the entity they were
  matched with.
- Entities have a kind (such as character, item, skill, faction), and most
  have a sort or a race, which are decided per name and can be corrected. Events
  have a type, a source (narration, system, speech) and a time (now, past,
  hypothetical).
- No external resources at run time: the pages work offline from the binary
  and the database.
- The reader corrects what the extraction got wrong on the pages themselves,
  on their own machine only. Corrections are kept in files apart from the
  results.
- The public site is static, needs JavaScript, and shows everything that was
  extracted except the quotes from the novel. It cannot be edited.
- The novel's text is copyrighted. The repository holds none of it, and
  tests and docs use invented names.

Built today: all of the above. A workflow of the repository builds the public
site from `site-data` and puts it on GitHub Pages.

Undecided:

- Whether a public version may ever show short quotes from the novel. It
  starts without them.
- How the comparison of two entities is computed. The pipeline keeps hard
  numbers, fights and stated comparisons, and no single power score.

## Brand Commitments

The name is Overgeared Codex. The repository is `overgeared-codex` and the
binary `ogcodex`.

The codex speaks plainly and says what it does not know: "It misses what
the chapters do not state."

The reader chose the look from clickable prototypes: a dark, warm room lit by
a fire, the levels as a bar of hot metal that is in reach on every page, and
cold windows of the game. It stays close to a medieval fantasy game and is
modern like the HUD of one. First screens are calm and striking, and the
information lies behind them, complete. Items have no drawings of their own,
because there are hundreds of them. No art of the novel, its anime or its
webtoon is used.

It must not read like a wiki: long neutral pages and tables that could
belong to any novel. The reader asked for a site that is striking to look
at.

## Evidence on Hand

- The templates and style sheet of the first version, under
  `internal/companion`.
- `site-data` holds the facts of chapters 1 to 2059: names, values,
  ties and outcomes, with one short line about each entity and no sentences.
  The results with their sentences and quotes exist only on the reader's machine under
  `data/`, which git ignores. Tests use invented data.
- No logo, illustration or cover art. Art from the novel is not ours to
  use.

## Product Principles

1. The reader's chapter is the boundary of the world. A spoiler is the one
   failure that cannot be undone.
2. Answer, then evidence. The reader gets the fact first and the proof on
   request, and the main facts before the many.
3. Stated, not inferred. The codex repeats what the novel says and shows
   who said it.
4. Back to the book. A lookup that takes the reader out of the story for
   long has failed, however complete it is.
