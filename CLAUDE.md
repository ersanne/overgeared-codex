# Overgeared Codex

A Go command line tool that extracts characters and world facts from light
novel chapters with the Claude API. `docs/design.md` holds the pipeline design
and what is built. `PRODUCT.md` says who the reading companion is for and
what it must do, and `DESIGN.md` records how its pages look.

## Commands

```bash
mise run check    # gofmt check, go vet, go test
mise run build    # writes ./ogcodex
mise run extract -- -chapters 1-10
mise run extract -- -batch -chapters 1-100   # half the price, up to 24 hours
mise run fill -- -results data/runs/A            # what results lack; -send asks for it
mise run recheck -- -results data/runs/A         # current checks on stored results
mise run build-db -- -results data/runs/A        # results into data/codex.db
mise run resolve -- -send                        # ask a model which names belong together
mise run names -- -upto 100                      # entities as a reader of chapter 100 knows them
mise run sort -- "Ember Hammer" weapon            # correct a sort, a race (-race), a faction (-member), or what a place or faction belongs to (-part) or lies in (-in)
mise run sort -- -take site-data                 # take over the sorts that the repository holds
mise run companion                               # the pages for reading, on data/codex.db
mise run edit                                    # the same with forms to correct
mise run export -- -upto 1000                    # the facts of the chapters, without sentences, into site-data
mise run publish -- -from site-data -out DIR -url https://HOST/NAME   # the pages as a static site
mise run demo                                    # an invented novel into data/demo.db, to see the pages
mise run eval -- -runs data/runs/A,data/runs/B   # score runs against data/gold
mise run candidates -- -runs data/runs/A,data/runs/B   # claims for a model to judge
mise run verdicts -- FILE                        # record a model's verdicts in data/gold
```

`mise.toml` defines the tasks. Without mise, run the `go` commands it lists.

## Layout

- `cmd/ogcodex`: the commands. `extract.go` holds `extract` with its batch
  mode, `main.go` holds `recheck`, `names.go` holds `build`, `resolve`,
  `names`, `decide`, `narrator` and `kind`, `fill.go`, `sort.go` and
  `publish.go` the commands of their names.
- `internal/novel`: the output types that define the request schema, and the
  problems that checks report. It and `codex`, `names`, `fold` and `companion`
  also run in the browser, so they import neither the SDK nor SQLite.
- `internal/epub`: EPUB file to chapters.
- `internal/corpus`: chapter files under `data/chapters`.
- `internal/extract`: the prompt (`prompt.md`), the batch, the checks and what
  results lack (`gaps.go`).
- `internal/claude`: one question to the API with a structured answer.
- `internal/names`: decides which names belong to one entity. `candidates.go`
  finds pairs to ask about, `judge.md` is the question. `internal/judge` sends
  it. `heading.go` writes the name of an entity as the pages show it.
  `sorting.go` holds the sorts of things, the races and the factions that were
  decided for names, and `links.go` what places and factions lie in and belong
  to.
- `internal/codex`: what is known about a novel, with a number for each
  statement.
- `internal/corrections`: the files with what a person corrected or decided.
- `internal/library`: the database together with those files. Every change goes
  through it.
- `internal/store`: the SQLite database (`schema.sql`). A change to the schema
  raises `version` and extends the upgrade, because an older database can hold
  decisions that no file has yet, and those cost money.
  Reads take the last chapter to read.
- `internal/fold`: what is known about an entity as of a chapter.
  `spelling.go` holds the other words for an attribute or a rating.
- `internal/companion`: the local pages for a reader (`pages` holds the
  templates, `static` the style sheets, the scripts and the fonts).
  `timeline.go` holds the levels over the chapters and `land.go` draws them as
  the land that every page stands on (`static/land.css`), `life.go` the lanes
  on the page of a character, `rivals.go` who was ahead of them, `hands.go` who
  had an item, `itemwindow.go` the window of an item beside the armory, `realm.go` the map of the factions and `arms.go`
  the chart of the armory. `realm.go` and `static/realm.js` place people by
  the same forces and names by the same rule: change them together. `edit.go`
  holds the forms to correct, `inside.go` the path and the lists of what places and
  factions are inside of. `characters.go`, `factions.go`, `armory.go`,
  `races.go`, `places.go` and `chronicle.go` are the pages of their names, `sorts.go` says
  what is alike enough to compare, `overview.go` what an entity
  page shows first and what it folds, `head.go` the head of it, `crest.go` and
  `emblem.go` choose the drawings of factions and items (`pages/emblems.html`), `ties.go` the
  drawing on it, `fate.go` whether somebody is dead, `follow.go` whom the
  timeline follows, `numbers.go` the page of counts with the ties that
  `static/mesh.js` draws as sparks. `static/keys.js` holds the keys and shows beside a list
  what its rows name.
- `internal/site`: the companion as a static site. `wasm` is the program for the
  browser, `web` the service worker and the page that installs it, which is
  the only one that search engines and previews of links read. `card.html` is
  the source of the picture for those previews.
- `site-data`: the facts of the published chapters, written by `export`. The
  workflow in `.github/workflows` builds the site from it.
- `internal/demo`: an invented novel to build and show the companion with.
- `internal/textmatch`: finds quotes and values in a chapter text.
- `internal/eval`: turns a run into comparable claims, holds the answer key
  (`data/gold`) and scores runs against it. `suggest.go` records what a
  model says about the claims.
- `internal/review`: the local page on which a person judges claims
  (`page.html`, one file without external resources).

## Rules

- Novel text is copyrighted: `data/` and `*.epub` stay out of git. Write test
  text yourself and use invented names. The repository is public: `site-data`
  is the only place for what was extracted, and it holds facts: no quotes, no
  summaries, and one short line about each entity.
- Nothing the tool prints, and nothing in tests, docs or commit messages, may
  give away the plot. The reader is partway through the novel.
- Tests do not call the Claude API. They point the SDK client at an
  `httptest` server.
- A command that prints names takes `-upto` and shows nothing from later
  chapters. The companion has the viewed chapter in the path instead and the
  reader's bookmark in a cookie: a page shows the viewed chapter, the
  timeline the chapters up to the bookmark, and nothing is read past the
  bookmark. All of them read only those chapters from the database, and do
  not filter afterwards.
- The static site is the exception: its files hold all published chapters, and
  the bookmark only hides the later ones. What a search engine can show of it
  (the first page, the picture for previews) names nothing from the chapters,
  and `robots.txt` keeps crawlers out of the data files.
- The companion's pages carry no inline styles or scripts and load nothing
  from outside the binary. They work without scripts, except on the static
  site. A script that builds an address puts `data-base` of the document before
  it.
- `prompt.md` and the `jsonschema` tags in `internal/novel/novel.go` describe the
  same output. Change them together, and the lists of choices beside them.
- Corrections never change a result file.
