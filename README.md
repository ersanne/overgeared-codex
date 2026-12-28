# Overgeared Codex

Reads a light novel chapter by chapter and records what each chapter says
about its characters and its world, so that a reader can look up who someone
is and how strong they are at the chapter they have reached.

The novel is Overgeared, and this repository holds what chapters 1 to 2059
state. They are read at [overgeared-codex.com](https://overgeared-codex.com),
which the workflow of this repository puts on GitHub Pages: set the last
chapter you have read, and the pages show the characters, factions, items,
skills and fights as of that chapter.

- [site-data](site-data) holds facts from the chapters, no text. Opening the
  files gives away the plot, and the site hides what lies past your bookmark.
- [docs/design.md](docs/design.md) describes the pipeline and why it works the
  way it does, [PRODUCT.md](PRODUCT.md) who the pages are for, and
  [DESIGN.md](DESIGN.md) how they look.

This is a fan project without ties to the author or the publishers of
Overgeared. The novel is not in this repository, and neither are quotes from
it. What the pages state was read out of the chapters by a language model,
checked by code and corrected in part by hand, so some of it is wrong.

## Trying it

Needs Go 1.26, and nothing else:

```bash
go build -o ogcodex ./cmd/ogcodex
./ogcodex companion -from site-data   # http://127.0.0.1:8322
```

The rest of this page is about extracting a novel of your own.

## Setup

Needs Go 1.26 and access to the Claude API.

```bash
go build -o ogcodex ./cmd/ogcodex
ant auth login   # or set ANTHROPIC_API_KEY, ant CLI: https://platform.claude.com/docs/en/cli-sdks-libraries/cli/quickstart
```

## Usage

Import the chapters of one or more EPUB files, in reading order:

```bash
./ogcodex import vol1.epub vol2.epub
```

The summary lists the chapter numbers it found, the numbers that are missing,
and the documents it left out. It prints no text of the novel.

Extract chapters, given as a range or a list such as `2,3,50-52`:

```bash
./ogcodex extract -chapters 1-10
```

Each request costs money. A chapter that already has a result is not
extracted again unless you pass `-force`, and the command says when a kept
result was made with an older prompt. To compare models or settings, give
each run its own directory:

```bash
./ogcodex extract -chapters 1-10 -model claude-haiku-5-5 -out data/haiku
```

For more than a few chapters, pass `-batch`. It uses the Batch API, which
costs half as much and takes its time: usually less than an hour, at most 24.

```bash
./ogcodex extract -batch -chapters 1-100 -model claude-sonnet-5-6 -out data/runs/sonnet-1-100
```

The command waits for the results. You can stop it with Ctrl-C or close the
laptop: `batch.json` in the results directory names the batch, and the same
command collects it later without paying again. The API keeps results for 29
days. Chapters that failed are listed at the end, and the next run of the
command sends only those. If the model declined a chapter, run the command
without `-batch`: only then does another model take over.

The model sees one chapter at a time. Pass `-previous` to also show it the
ending of the previous chapter, which can help it tell who a pronoun refers
to when a chapter opens mid-scene. It is off by default because the model
then reports names and events from that ending as the chapter's own.

The command says for each chapter how many entities and events its checks
flagged. `recheck` applies the checks of the current code to results that
are already stored, and counts each kind of problem with the chapters it
occurs in:

```bash
./ogcodex recheck -results data/runs/sonnet-1-100
```

Results can also lack something. `fill` counts the system messages that no
event quotes, and with `-send` asks the model about them and adds the answer
to the results:

```bash
./ogcodex fill -results data/runs/sonnet-1-100         # counts, and says what asking costs
./ogcodex fill -results data/runs/sonnet-1-100 -send
```

`recheck` and `fill` print no text of the novel. `recheck -list` adds the
place of every flagged entity and event in its result file, and
`recheck -write` stores the problems in the results, so that `build` loads
them.

## Matching names

Chapters are extracted one at a time, so one character can appear under
several names. Load the results into a database and match them:

```bash
./ogcodex build -results data/runs/sonnet-1-100   # results into data/codex.db
./ogcodex narrator -chapters 1-100 "Maren"         # who tells first-person chapters
./ogcodex resolve                                 # counts the open pairs and what asking costs
./ogcodex resolve -send                           # asks the model
./ogcodex names -upto 100                         # lists the entities and their names
```

`names` shows nothing from chapters after `-upto`. Names that the model could
not settle stay apart: list them with `names -upto 100 -unsure` and settle
one with `decide same` or `decide different`. If a chapter reveals that two
names are one, pass it as `-from`, and they stay apart until then. When a
name fits several things, add its kind, as in `"Oru (faction)"`.

A chapter told in the first person does not always say who is talking, and
it is not the same person in every chapter. `build` lists the chapters where
nobody has said who it is, and `narrator` settles them. Until then, each has
an entry "the narrator" of its own. `narrator -chapters 7 -clear` takes an
answer back.

One chapter can file a dragon as a monster and the next as a character. The
kind that most chapters give counts, unless you say which it is:

```bash
./ogcodex kind "Oru" character   # -clear and the name take it back
```

Things have a sort within their kind, such as weapon or dungeon, and characters
a race where a chapter states one. The sorts of this novel are part of
`site-data`. Take them over into your database once, and correct what is wrong:

```bash
./ogcodex sort -take site-data                          # keeps what you said yourself
./ogcodex sort "Ember Hammer" tool
./ogcodex sort -race -from 41 "Maren" "half giant"      # known from chapter 41 on
./ogcodex sort -member -as 9th "Maren" "Night Wardens"  # belongs to a faction
./ogcodex sort -part -from 12 "Oru's Lanterns" "Oru Church"  # a part of another faction
./ogcodex sort -world "Lowtide Bank" earth              # outside of the game
```

A part of a faction keeps its own page and stands below the whole in the list.
Another word for the people of a faction, such as "followers of Oru", is not a
part but the same faction: say so with `decide same`.

`-clear` and the name take one back. A branch of a race stands after it, as in
`"elf/wood elf"`. Names that are new in later
extractions have no sort until you give them one.

Decisions are kept in `data/corrections/names.json`. They stay when you run
`build` again, for example after extracting more chapters into the same
directory. `resolve` then asks only about new pairs. What you decide weighs
more than what the model decides.

## Reading companion

Look up what the chapters say, up to the one you have reached:

```bash
./ogcodex companion   # http://127.0.0.1:8322
```

The page first asks for the last chapter you have read. That is your
bookmark. Nothing from later chapters is shown, not even in counts, and a
page past the bookmark loads no data at all.

The land that every page stands on is the timeline. Its ridges are the levels
of the characters who appear most, as the chapters state them, from chapter 1
to your bookmark, and a line of light stands at the chapter shown. Drag along it or
use the arrow keys to see the characters and the world as of an earlier
chapter. The page you are on stays open. The bookmark never moves by itself:
press the chapter at the top and then "I have read chapter N".

Every page opens with the main things. The rest is below, behind a tab, a row
of a list or a line that opens. The keys 1 to 5 open the sections.

- The first page at a chapter shows the land with the characters you chose,
  each in a colour of their own. Point at a name or a line to bring one
  forward, or press "Choose others". Below it are the six most
  present characters, who else was around lately, the six main changes of
  the last eight chapters, the latest fights, and what is known of the world
  by kind.
- **Characters** lists everybody by presence, level or how lately they were
  around, for one faction or all, and shows who is chosen beside the list. The
  arrow keys walk through it. **Follow** puts a character on the land, up to
  five at once, and so does "Choose whose levels the timeline shows" under the
  chapter at the top. Its view **Races** lists the races with their branches
  and who is of them.
- **Factions** lists them with their people by what they are there, their
  levels, allies and enemies. Its view **Realm** draws the great ones as a map.
  Drag a faction to move it: its people follow, and your browser keeps where
  you put it.
- **Armory** lists the items with a stated rating or value, by rating or by who
  holds them, with their values beside the list. Its view **The rise of arms**
  draws the attack power of the weapons over the chapters.
- **Chronicle** is what happened, the latest first. It starts with the main
  events: decided fights, deaths and returns, new classes, titles and
  allegiances. "Show" picks one sort of them or everything, and the records of
  the fighters have their own tab.
- Type a name into the field at the top, or press `/` first. A name that
  fits one entity opens its page.
- An entity's page opens on an overview: for a character the level, class,
  faction, main items, fights and latest changes. Its tabs hold the rest: the
  life over the chapters, the rivals with who was ahead when, for an item the
  hands it went through, the values with every statement behind them, what
  belongs to it, a drawing of its ties, and its events with their quotes,
  twenty chapters at a time.
- **Compare** sets two characters, or two things of one sort, side by side: level, faction and the fights
  between them, and below, to open, their values, their levels over the
  chapters, the events in which one meets the other, and what each has. It
  gives no verdict.
- **Index** searches all names and aliases, and lists one kind once you pick
  it.
- **Chapters** shows what one chapter changed and its fights. Its names and all
  that was recorded for it, including what belongs to no entity, open below.
- **Flagged**, with `-edit` only, lists what a check could not find in the
  text.

A value is the one that was stated last. Changes stated after it stand beside
it, with their sum where all of them are numbers. What somebody has lost and
quests that have ended are listed apart, under "No longer". A level is drawn only where a chapter states it as a plain number,
and holds until the next one: nothing is filled in between.

To see the pages without a novel, write an invented one and open it:

```bash
./ogcodex demo                        # 446 invented chapters into data/demo.db
./ogcodex companion -edit -db data/demo.db
```

## Correcting

```bash
./ogcodex companion -edit
```

The pages then have a "Correct" link at every event and name, buttons to add
what a chapter lacks, and "Correct the names" on the page of an entity, which
says that two names are one or are not. A correction shows at once. The page
**Corrections** lists all of them, and each can be undone. Saving something
as it is says that you looked at it and found it right, which takes the flag of
a check away.

Corrections go to files under `data/corrections` and leave the results as the
model made them. `build` applies them again, also to a new extraction. If the
new result no longer holds what a correction was about, the correction is
marked and left out.

Whoever reaches the address of the pages can correct, so keep it at the
default, which is your computer only.

## Publishing

The site is built from the files in `site-data`, which are part of the
repository. `export` writes them from the database:

```bash
./ogcodex export -upto 1000   # into site-data, in place of what is there
```

They hold facts from the chapters up to `-upto` and none of the text: names,
values, ties, how fights ended, and one line of at most nine words about each
entity. Quotes, summaries of events, lore and names from later chapters stay in
the database, so the site says less than the companion on your machine. Commit
them and push to `main`: the workflow in `.github/workflows/site.yml` runs the
checks, builds the site and puts it on GitHub Pages. That needs one setting,
once: Settings, Pages, Source "GitHub Actions". A custom domain is entered on
the same page. The workflow asks GitHub for the address of the site, which is
the domain if there is one and the name of the repository under `github.io`
without one.

A search engine does not run the program that makes the pages, so it reads the
first page alone. That page says what the codex is and names nothing from the
chapters. With the address of the site `publish` also writes onto it which
address to keep and a picture for previews of links (`card.png`), and beside
it a `sitemap.xml`. A site at the root of its host gets a `robots.txt`, which
keeps crawlers out of the data files.

The bookmark only hides later chapters on the site: whoever opens the data
files can read all of them. Browsers run the site only from an https address or
from localhost, and it needs JavaScript.

To build it for another host, write it to a directory:

```bash
./ogcodex publish -from site-data -out ../codex-site -url https://example.org/codex-site   # the address it will have
```

`-base /codex-site` gives the path alone, for a site whose host is not known
yet. Search engines and previews are then told no address.

`publish` needs Go and the source of this repository, because it builds the
program that makes the pages in the browser. Without `-from` it takes all
chapters of the database. Into the directory of an earlier site it writes an
update, which replaces the files of the site and leaves `.git` alone.

## Comparing runs

To tell whether a prompt, model or effort level extracts better, score its
run against an answer key that you judged by hand. `mise.toml` names the
twelve chapters the comparison uses, and the tasks below pass them along.

1. Extract those chapters once per setup, each into its own directory. Two
   runs of one setup show how much the numbers move by chance.

   ```bash
   mise run eval-extract -- -out data/runs/haiku-a -model claude-haiku-5-5
   mise run eval-extract -- -out data/runs/haiku-b -model claude-haiku-5-5
   mise run eval-extract -- -out data/runs/sonnet -model claude-sonnet-5-6
   ```

2. Judge what the runs claim. The page shows a chapter beside the values
   and links that the runs found in it, each with its quote marked in the
   text. Mark each one right or wrong (`r` and `w`, `j` and `k` to move),
   and add what every run missed by selecting it in the text.

   ```bash
   mise run review -- -runs data/runs/haiku-a,data/runs/haiku-b,data/runs/sonnet
   ```

3. Score the runs. The table holds counts only, no text of the novel.

   ```bash
   mise run eval -- -runs data/runs/haiku-a,data/runs/haiku-b,data/runs/sonnet
   ```

A later run can make claims that the key has no verdict on. The table
counts them as unjudged, and the review page lists them as to do: judge them
before you trust the comparison. Verdicts are kept, so that takes minutes.

### Checking a prompt on chapters it was not tuned on

Once a prompt scores well, score it on the four chapters held out in
`mise.toml`. Their key lives in a directory of its own:

```bash
mise run holdout-extract -- -out data/runs/holdout-sonnet -model claude-sonnet-5-6
go run ./cmd/ogcodex review -chapters 47,261,477,653 -gold data/gold-holdout -runs data/runs/holdout-sonnet
go run ./cmd/ogcodex eval -gold data/gold-holdout -runs data/runs/holdout-sonnet
```

### Letting a model judge first

Most claims are right, and judging hundreds of them by hand is slow. A
model can give the first verdicts, and you check a part of them:

```bash
mise run candidates -- -runs data/runs/haiku-a,data/runs/haiku-b,data/runs/sonnet
mise run verdicts -- verdicts.json
```

`candidates` writes what the runs claim to `data/candidates.json`, with the
passages around each claim and without the runs that made it or the verdicts
so far. A judge reads that file and the chapters and answers with a file of
verdicts, which `verdicts` records in the answer key:

```json
{"judge": "name of the model", "chapters": [{"chapter": 2, "verdicts": [
  {"item": {"kind": "value", "subject": "…", "attribute": "level", "value": "14",
            "change": "absolute", "time": "now", "at": 131, "len": 2},
   "verdict": "wrong", "note": "why, in the judge's words"},
  {"item": {"kind": "name", "subject": "…"}, "verdict": "right", "missed": true}
]}]}
```

`item` is copied from the candidates file. `verdict` is `right`, `wrong` or
`unsure`. `missed` marks an item that no run found. A missed value comes
with a `quote` from the chapter instead of `at` and `len`.

A model's verdict counts until you decide otherwise, and never replaces one
of yours. Set to show "to do", the review page lists what is left for you:
what the model marked wrong or was unsure about, what it proposes as
missed, and one in eight of the claims it marked right, drawn as a sample.
Set to show the sample, it lists only those: checking them is the quickest
way to learn how far the rest can be trusted. A proposed item counts only
once you agree to it. `eval` says how many
verdicts are yours and how many the model's, and how often you overruled
it. If you overrule more than a few of the sample, do not trust the rest of
its verdicts.

The model shares blind spots with the models it judges, so a key that only
a model judged rewards runs for reading the text the way the judge does.

What is scored, per kind:

| Kind | A claim is | Example |
|---|---|---|
| value | a number or other value of an entity, at one place in the text | a level in a status window |
| link | two entities tied by a class, title, skill, item, affiliation or fight | who has which class |
| name | a name the chapter gives | |
| alias | two names the chapter uses for one entity | |

Descriptions, summaries and lore are free text and are not scored. Neither
are claims about entities that the chapter leaves unnamed, since every run
describes those in its own words.

A number can be read in two ways, as a value or as a change, or as holding
now or in the past. When you mark both readings of one place right, they
count as one fact, and a run that gave either has found it. The same goes
for a link that is right for now and for the past, and for a name with and
without a label, such as "Ember Strike" and "the Ember Strike skill".

A verdict is about the fact, not about the quote. When a run quotes a
sentence that does not hold its value, the value joins the same value that
another run placed in the text. Below the table, `eval` says how many values
of each run were not in their quote.

## Tasks

With [mise](https://mise.jdx.dev) the commands run without a build step.
Arguments go after `--`:

```bash
mise run import -- vol1.epub
mise run extract -- -chapters 1-10 -model claude-haiku-5-5
mise run recheck -- -results data/runs/A
mise run eval-extract -- -out data/runs/NAME -model claude-haiku-5-5
mise run holdout-extract -- -out data/runs/holdout-NAME -model claude-sonnet-5-6
mise run fill -- -results data/runs/A
mise run companion
mise run edit             # the companion with forms to correct
mise run export -- -upto 1000
mise run publish -- -from site-data -out ../codex-site -url https://example.org/codex-site
mise run demo
mise run review -- -runs data/runs/A,data/runs/B
mise run eval -- -runs data/runs/A,data/runs/B
mise run candidates -- -runs data/runs/A,data/runs/B
mise run verdicts -- FILE
mise run check    # format check, vet and tests
mise run build    # writes ./ogcodex
```

Tasks run from the repository root, so relative paths start there.

## Data

Everything but the files for the site lives under `data/`, which git ignores.

| Path | Content |
|---|---|
| `data/chapters/0001.json` | One imported chapter: number, title, source and text |
| `data/extractions/0001.json` | The entities and events of that chapter, and the model, prompt and tokens that produced them |
| `data/runs/NAME/0001.json` | The same, for a run that is compared with others |
| `data/corrections/0001.json` | What a person corrected in that chapter |
| `data/corrections/names.json` | What was decided about names, their kinds, sorts and races, and who tells which chapter |
| `data/codex.db` | SQLite database for the pages, made from the results and the corrections by `build` |
| `data/demo.db`, `data/demo-files` | The same for the invented novel that `demo` writes, with its results and corrections |
| `data/gold/0001.json` | The answer key of that chapter: the judged claims, each right or wrong, and who judged it |
| `data/gold-holdout/0047.json` | The same for a chapter held out from tuning |
| `data/candidates.json` | What the runs claim, written for a model that judges |

The results, corrections and answer keys cost money and time and cannot be
made again for free. `data/runs`, `data/corrections`, `data/gold` and
`data/gold-holdout` are text and suit a private git repository. They hold
quotes from the novel, so do not make it public.

An entity or event has a `problems` list when a check found that the chapter
does not support it, for example when the quoted evidence is not in the text,
or that it breaks a convention of the prompt, for example when a `stat` event
has no values or a reduction lacks its minus sign. The checks that go by
wording can be mistaken, so a problem is a reason to look, and nothing is
dropped because of one.

## Licence

The code is under the [MIT licence](LICENSE). It does not cover the novel, its
names and its world, which belong to their author and publishers, nor what was
extracted from it into `site-data`.

The fonts under `internal/companion/static/fonts` are under the SIL Open Font
License, with the licences beside them. The skill under
`.claude/skills/impeccable` is third-party work under the Apache License 2.0.
