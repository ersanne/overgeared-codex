# Design

## Goal

A companion for reading a long light novel: set the chapter you have reached
and see who a character is, what their level and gear are, and how they
compare to others, without anything from later chapters.

## Approach

The novel becomes a log of events, each tied to a chapter. Code replays the
log up to chapter N to show the state of the world at that point. The model
only reports what one chapter says. It never keeps the running state.

```
chapters -> extract -> check -> fill -> correct -> resolve -> fold -> companion
            (model)    (code)  (model)  (person)   (code and  (code)  and site
                                                    model)
```

| Stage | What it does | State |
|---|---|---|
| Import | EPUB files to one file per chapter | Built |
| Extract | One request per chapter returns entities and events | Built |
| Check | Flags what the chapter text does not support and what breaks a convention of the prompt | Built |
| Fill | Asks again about the system messages that no event of the result quotes | Built |
| Correct | Applies what a person changed, added or took out | Built |
| Resolve | Decides which names across chapters are the same entity | Built |
| Fold | Selects what is known about an entity as of a chapter | Built |
| Companion | Local web pages to look things up while reading, and to correct what they show | Built |
| Export | The facts that the chapters state, without sentences, as files for the repository | Built |
| Publish | The same pages as a static site, from the database or from those files | Built |

`internal/extract/prompt.md` defines the entities and events for the model, and
`internal/novel` holds them as types.

Next to the pipeline, `review` and `eval` measure how well a run extracts.
See [Measuring a run](#measuring-a-run).

## Decisions

### One chapter per request

The model sees a single chapter and nothing else, so every request is
independent and can be repeated or batched. Showing it the ending of the
previous chapter as well made it report names and events from that ending
as the chapter's own, so `-previous` is off by default.

A quote counts as evidence when the chapter holds every part of it. Models
cut quotes short and join lines that are apart, such as the lines of a
status window, and neither makes the fact less supported. Some chapters carry
quotation marks that their source decoded wrongly. Models quote them as they
were meant, so both sides are compared in that form.

### Checks flag and never drop

Code compares each result with the chapter and with the conventions of the
prompt. It flags a name or quote that the chapter does not hold, a value
that its quote does not hold, a `stat` event without values, a fight
without an opponent or outcome, a link whose object is of the wrong kind or
that carries values of its object, and an alias that is another entity of
the chapter.

Four checks go by the wording of the quote: a reduction without a minus
sign, a level-up message without a level value, an item link on a quote
about how the item is made, and words in quotation marks filed as narration.
On the first hundred chapters most of what they flagged was wrong, but not
all, so a flag marks an event for a person or a later stage to look at, and
the result keeps everything the model reported.

`recheck` applies the checks to stored results. Checks cost nothing, so a
new one can be tried on old runs before any chapter is extracted again.

### What is missing cannot be flagged, so it is looked for

A check can only flag what a result holds. What the model left out shows
only in the chapter text, and there only where the text has a form that code
can find: system messages stand in brackets and state facts by nature.
`fill` lists the bracketed lines that no event quotes and asks the model
about those lines alone. The answer is checked and added to the result.

A line that is left out is often a repetition or holds nothing to record,
so a chapter is asked about only from three such lines on. Facts missing
from narration are not found this way. The recall that `eval` reports
measures those on the chapters of the answer key.

### Corrections are files next to the results

A person corrects an event or a name on the pages of `companion -edit`. The
correction goes to a file of its own, `data/corrections/0001.json`, and
never into the result: extracting the chapter again replaces the result, and
the database is built anew from both.

A correction holds the entity or event as the model reported it and as it
should be. It is applied where the result still holds the former. If a new
extraction reports something else there, the correction is stale. It is not
applied by guess, and the page of corrections lists it. If the new result
says by itself what the correction said, nothing is left to do.

An event follows its entity to a corrected name. When another entity of the
chapter keeps the old name, an event that a correction added stays with that
one.

A correction whose two sides are equal says that a person looked and found the
result right. It takes away what the checks said, and the fact does not count
as corrected.

Decisions about names and narrators are kept the same way, in
`names.json`. The database can be deleted and built again without losing
paid or manual work, and the files are text whose history git can keep.

A name that a chapter uses for somebody it does not name, or for one of
several who share it, can be filed under another name by a correction. That
counts for the one chapter, while a decision about two names counts for all.

### Batches are resumable

`extract -batch` sends all chapters as one batch at half the price. The
request of each chapter is the one that a single extraction sends, so the
results compare, except that the Batch API cannot fall back to another
model.

A batch is paid for once it is sent, whether or not anybody collects it.
The command therefore notes its ID, model and prompt in the results
directory before it waits, collects an open batch before it sends another,
and never repeats the request that creates one. Chapters that failed are not
sent again by the same command, because one that always fails would be paid
for each time.

### Events are statements, not truth

An event records what a chapter states, with a quote as evidence. The novel
contradicts itself, skips steps, and gives numbers that do not add up. The
extractor reports every statement as written. Reconciling them is the fold's
job:

- An event carries a list of values, so a status window is one event with
  all its numbers. A value is `absolute` (the level is 60), a `change` of the
  subject that lasts (strength +2) or an `effect`: what an item or skill
  does, a bonus shown in brackets or the damage of a hit. An absolute value
  replaces what was known. An amount that is taken away carries a minus sign
  even when the chapter states the loss in words, and a level-up message
  without a number is a change of +1, so that both can be applied without
  reading the quote.
- The fold lists the changes stated after a value beside it, with their sum
  if every one of them is a plain number. The stated value stays the main
  one, because the chapters do not state every change. Experience is not
  summed, since it starts over with each level. Effects are never summed.
  Results of older prompts have one kind, `delta`, for changes and effects,
  and get no sum.
- What the system or the narrator states is believed over what a character
  says, and an exact value over a vague one such as "over 70". The statement
  that lost is shown beside the value.
- A value belongs to the subject of its event: the level of a skill to the
  skill, the price of an item to the item. Otherwise the level of a skill
  would replace the level of the character who has it.
- The values of a skill carry an `owner`, because two characters can have one
  skill at different levels. The fold keeps the values of a skill for each
  owner, and those without an owner apart from them. A skill has one level on
  its page only if a single level is stated, and otherwise one per owner.
  Results of older prompts lack it. Where a chapter gives the skill to
  one character only, the owner can be read from that link.
- Who has which class, title, skill, item and faction is reported even when
  the chapter only shows it in passing. The first prompt asked for skills
  that are learned and items that change hands, and the smaller model left
  out more than half of the links the answer key holds.
- The fold does not fill gaps. A value that was last stated long ago is shown
  with the chapter it comes from.
- Statements that disagree are both shown.
- Chapters word one attribute in several ways, such as "critical hit rate" and
  "critical chance", and a rating as "legendary" or "Legendary". The fold keeps
  them under one word, so that a later statement replaces an earlier one. The
  events keep the words of the chapter.
- A link, such as who has which item, counts from the first chapter that
  states it. `change` says whether an event begins it (`gains`), ends it
  (`loses`, or `completes` and `fails` for a quest) or shows that it holds
  (`has`). The last statement decides, and links that have ended are listed
  apart. Results of older prompts lack it, so the page shows the latest
  summary with each link.
- `label` says in a word or two what a link or state is, such as the rank in
  a guild or how two people are related. `speaker` names who makes a claim,
  because what it is worth depends on that.
- A quest is an entity, so that its reward, its state and who has it are
  found in one place.
- Plans do not count, and neither do events with a problem that puts the
  fact itself in doubt, such as a quote that the chapter does not hold. A
  problem of form, such as a name missing from the list, is only shown.
- `source` separates system messages from narration and from what characters
  claim. `time` separates the present from flashbacks and from plans.
- `temporary` names the passing state that a fact depends on, such as a
  spirit that lends a character its class, or a potion. The fold lists such
  facts apart and does not let them replace what the character has for good.
  It does not know when the state ends. Results of older prompts lack it, so
  their temporary facts look like lasting ones.

### Names are kept as written

Translators rename characters partway through, and chapters contain typos.
The extractor reports each name exactly as the chapter spells it, with the
other spellings the same chapter uses for it. The check flags a name that
is not in the text, which catches a model that writes the name it knows
instead of the one on the page.

An entity the chapter does not name is marked as unnamed and carries a short
description instead. A first-person narrator whose name the chapter does not
give is reported as "the narrator".

Who that is, a person says for each chapter. The narrator of a chapter that
nobody has settled stays an entity of its own, because a novel told by its
hero can still hand a chapter to somebody else. The "I" of a diary or a
memory is not the narrator, and the prompt asks for the name of its writer.

One name can stand for several things in a chapter, such as a quest and the
skill it teaches. An event then means the one whose kind fits its type.

### Names stay apart when in doubt

Two entries for one character are easy to spot and to join. One entry that
mixes the levels and items of two characters is neither. So nothing joins
two names on a guess:

- Code joins names that differ only in typography, an article, a label such
  as "skill", an enhancement such as "+8", punctuation or a plural.
- Code finds other pairs worth a question: an alias that a chapter states,
  spellings one or two letters apart, a name that holds the words of
  another, the same name for things of different kinds, and a character who
  appears after another is gone and has the same skills or items. On the
  first hundred chapters that is about one question for every five names.
- The model answers same, different or unsure from what the chapters say
  about both names. Unsure keeps them apart and is left to a person.
- An alias that a chapter states is shown as another name of its entity, but
  never joins two entities by itself. Chapters list forms of address, such as
  "Master", which fit many people and would join them all.
- Similar spelling alone proves little: among names within two letters of
  each other, about half were different things.

Chapters also disagree about what kind of thing a name stands for, and write
the same name with and without capitals. An entity gets the kind that most
chapters give it, unless a person or a model decided on one, and its name is
shown as a heading, with a capital at each word. Neither changes what an event
shows as the chapter's own words.

A decision is about a pair of names, not about a list of entities. The
entities are worked out from the decisions each time, for a given chapter. A
wrong decision can be undone by itself, and a decision that two names differ
blocks any chain of others that would join them.

A decision says from which chapter on it counts. Two spellings of one name
reveal nothing and count from the start. If the story reveals that two people
are one, the names stay apart until that chapter.

Two names can be linked only by a third that a later chapter brings. The
decisions about the third count from the start, so its links hold before that
chapter too, and the name itself stays hidden. Such a link never overrides a
reveal that is still to come, nor a decision that two names differ.

SQLite holds the results and the decisions for the pages. `build` replaces
the results and reads the decisions from their file.

### No spoilers

Every fact and every link has a chapter number. Commands take the chapter
range to work on, and their output names numbers and files, never text. The
exceptions are `names` and the companion, which show what a reader of the
given chapter knows.

Both read only the chapters up to that one from the database, and match the
names from them alone. Leaving later facts out of a finished list is not
enough: an alias is hidden when another entity has that name, so an entity
of a later chapter would change what an earlier one shows. A decision about two names is the one thing that can
rest on later chapters, so it carries the chapter it counts from.

### Sorts, races and factions are decided per name

The extraction gives each entity one of nine kinds. That is too coarse to set
things side by side: a dungeon and a kingdom are both places and share no
value. A finer list in the prompt would need every chapter extracted again, and
chapters would disagree about the sort as they do about the kind. So a sort is
decided once for each name, like the question of which names belong together,
and stored beside those decisions in `names.json`. It can be corrected with
`sort`, and a new extraction does not touch it.

The same record holds races, what places and factions are inside of, and the factions that no chapter states as a tie,
such as an order whose members only have its name as a title. A sort gives
nothing away and holds from the start. A race or a membership can be a reveal,
so it carries the chapter that states it.

A place or a faction can be inside of another in two ways. It *belongs to* what
controls it: the knights of a kingdom, the branch of a guild, a city of a
country. It *lies in* what surrounds it: a building in a city, a country on a
continent. The two are apart because a conquered city changes its country and
not its continent. Each side of both can be a place or a faction, because the
chapters call countries either. For the same reason a link names the outer one
by its name and the family of that name, and not by its kind. A link without a
family names a faction.

A link carries the chapter that states it, and an entity has one of each at a
time: the latest counts. A record labelled "former" ends the link that it names,
and an earlier one does not come back then. A link also ends when the outer
entity does, such as a country that is destroyed. What belonged to it then
belongs to nothing until a later chapter says to what, and not to the
conqueror. The page of what ended still lists what belonged to it then, marked
"until the end", also if that belongs to something else since. A link that would close a circle is refused, and left out of the
pages if the chapters come to one. `sort` replaces all links of one field of a
name, so it takes several at once, each with its chapter. The form in the edit
mode adds and takes back one at a time.

On the page of the places, a tree by "lies in", a place also stays where it was
when the outer one is destroyed, because the ground does not move.

The index arranges a whole list of places by "lies in" and one of factions by
"belongs to". An entity stands below the nearest one in the list, because the
one between them can be of another kind or sort. A list that is cut short keeps
the order by chapters, so that it starts with the most present ones.

What is inside of something keeps its own page, people and sort. It is listed
under the nearest one that it belongs to only, and its people are not counted
for that, because the chapters say which of the two somebody belongs to. A word for the people of a faction at large, such as its
followers, is another name of it and a decision about names.

The novel tells of two worlds, the one in which the game is played and the one
inside it, and both have countries, companies and armies. Which of the two a
faction is in is therefore stored beside its sort and does not multiply the
sorts. A faction about which nothing is said is in the game. Titles and quests
have no sort.

The sorts go into `site-data` with the export, because the site needs them. A
link to something that only a later chapter names is left out.
`export` therefore refuses to write over a directory that has sorts from a
database that has none.

### The companion shows its sources

The pages serve two purposes: looking somebody up, and checking by eye what
the extraction got right. Every value therefore leads to its events, and
every event shows its quote. Names appear as the chapter writes them, next to
the entity they were matched with, so that a wrong match stands out. A page
per chapter shows what belongs to no entity, such as events about people the
chapter leaves unnamed.

The server reads the database for each request, so a new decision about a
name shows after a reload. On a database the size of the whole novel a page
takes up to a second.

### The reader has a bookmark and a view

The companion keeps two chapters apart. The bookmark is the last chapter the
reader has read. It lives in a cookie and changes only when the reader sends
it, with a form that another site cannot submit. The view is the chapter in
the path, anywhere from 1 to the bookmark. A page past the bookmark loads
nothing and says nothing about what lies there.

The timeline is the levels over the chapters, drawn as a land under every
page, and it is drawn as of the bookmark, because the reader has read that
far. The body of a page is drawn as of the view. When the two differ, the
server reads the database twice, each time only up to the chapter in question.

A level is a point on the chart only where a chapter states it about the
entity itself as a plain number, and neither as a change nor as a
character's claim. The line holds until the next point and is never
interpolated, since the chapters say nothing in between.

"What changed" on the first page lists a level only when it differs from the
one stated before, and a link only when it is stated for the first time. A
chapter that repeats a fact changes nothing.

### Counts say what they count

The pages that set entities side by side rest on the same statements as the
rest, and a few choices keep them honest:

- A fight counts once, however many events of a chapter tell it, and a later
  look back at it counts nothing. A record is a count of fights that the
  chapters tell, and not of strength.
- What somebody is in a faction is the label that most of the last statements
  use, because a single chapter can call a leader a member.
- Somebody is dead as of the first chapter that says so, and no longer once a
  chapter says that they live. What only a character claims does not count, and
  a death that later chapters mention again is listed once. Once later chapters
  tell what they do, the pages give the death as an event of the past, and do
  not claim a return that no chapter states.
- A place, a faction or an item ends with a state that says so, such as
  destroyed or disbanded, and is there again once a chapter says that it was
  restored or that somebody gains the item. Damage, a seal or the loss of a
  part is not its end. The chapters go on to name what is no more, so other
  events do not bring it back. Whatever ties others had to it are over from
  then on, because no chapter lists every member of a guild that is disbanded.
  Its own page keeps the people who were in it at the end.
- The items and quests of the dead, and of a faction at its end, are over with
  them, unless a later chapter says that they still have one. Class, titles and
  allies stay, because they say who somebody was.

- Who is ahead of whom is what the narrator or the game system said last, and
  holds until one of them says something else. A claim by a character is shown
  and changes nothing. The page names whom it says it of and adds up no
  strength.
- An item is with whoever gained it last. Chapters often say in passing that
  somebody has an item, also of an earlier holder, so such a statement moves it
  only if the next one agrees. Materials and consumables are left out, because
  many can have them at once.

The page of numbers counts what the chapters up to the view hold. A tie there
is a pair of entities that a statement links, whatever it says about them and
however often, so a tie that has ended counts too. What is in doubt or did not
happen links nothing. Its counts differ on the static site, whose files leave
out the events that are only a sentence.

Whom the timeline follows is kept in a cookie like the bookmark, and without a
choice it follows the five who appear most. Five lines are the most that can
be told apart.

`PRODUCT.md` holds who the pages are for, and `DESIGN.md` how they look.

### The site runs the companion in the browser

`publish` writes the companion as files for a web host without a server
program, such as GitHub Pages. Every page depends on the entity, the viewed
chapter and the bookmark, so writing each one out would take millions of
files. Instead the Go program that makes the pages is compiled to
WebAssembly and answers the requests in a service worker, which is a script
that the browser puts between a site and the network. The site therefore has
the same pages as the companion, from the same code, and a test compares the
two on the same facts. It needs JavaScript, unlike the companion.

What the chapters say is stored in files of a hundred chapters each, about
120 kB per file. The browser loads those up to the bookmark. The rest is on
the host for anybody who looks at the files: on the site the bookmark hides
later chapters, and only the companion guarantees that nothing of them is
read.

The novel is copyrighted, and summaries of every event in it would retell it
even in other words. The files therefore hold facts and no text: the fields of
the events, and for each entity one line of at most nine words, from the first
chapters that describe it. Quotes, summaries, all other descriptions, events
that are only a sentence (lore, what an item does), values that are a sentence,
what did not happen, and the reasons for decisions about names stay out. Where
a page needs a sentence, it makes one from the fields, such as "A beats B".
The companion on the database shows the full text. The site cannot correct anything: it has no part that writes.

A search engine or a preview of a link does not run the worker, so all it
reads is the page that installs it. That page therefore says what the codex
is, in words and in the tags that such readers look for, and names nothing
from the chapters, because a search result has no bookmark. A host without a
server program answers every other address with the same page and the status
404, which keeps those addresses out of an index, and `robots.txt` does the
same for the data files. Pages of single characters cannot be found by a
search for that reason.

`export` writes the same data files into `site-data`, and those are in the
repository. A workflow can therefore build the site without the novel, the
results or the corrections, none of which can be public. The files end at a
chosen chapter: a decision about a name that only later chapters use is left
out, since it would give that name away.

### Power is not one number

The model does not score power, because a score would drift over two
thousand chapters. The log keeps hard numbers (levels, stats, item ratings),
fights with their conditions, and comparisons with who made them. A ranking
can be computed from these and can show what it rests on.

## Measuring a run

Runs differ even when little changes between them: three runs of the first
ten chapters reported 150, 167 and 174 events. Reading results side by side
cannot tell a better prompt from chance, so runs are scored against an
answer key instead.

### Only exact facts are scored

A run is broken down into claims that code can compare without judgment:
values, links between entities, names and aliases. Free text (descriptions,
summaries, lore) is left out. Scoring it would need a model as judge, which
costs money on every run, varies, and needs checking itself. The exact
facts are also the ones the companion rests on.

### A value is identified by where it stands

Runs word the same fact differently: one calls an attribute "required
level" and another "conditions of use level", one writes "+10" and another
"10". Matching on the words would count these as different facts. Each
value is therefore located inside the quote the run gave for it, and its
position in the chapter, together with its subject, whether it is a change,
and its time, identifies it. The wording of the attribute is shown to the
reviewer, who can mark a wrong one, but does not take part in matching.

Two readings of one position can both be right: a hit's damage passes for
a value and for a change, and a fact gained earlier that still holds passes
for the past and for now. A run gives one reading. Recall therefore counts
the right values of one subject at one position as one fact, and a run that
gave either reading has found it. Precision still judges each reading on
its own.

The same goes for links and names. A link that is right for the past and for
now is one fact. So is a name with and without the article before it or the
label after it, such as "Ember Strike" and "the Ember Strike skill".
Otherwise every run would miss the wordings it did not choose, and each new
run in the pool would lower the recall of the others.

Runs also quote too little: the quote ends a sentence before the number.
Such a value has no position of its own. It counts as the value that has
one and the same subject, attribute, value, kind of change and time, if
the answer key holds exactly one. Otherwise it counts toward precision
only, because the key cannot tell whether another run found the same one.
`eval` reports per run how many values its quotes did not hold, so that
careless quoting shows as a number of its own and not as missed facts.

### The answer key is pooled and judged, not written

Writing down every fact of a chapter by hand is slow, and nobody lists them
all. Instead the claims of several runs are merged into one list per
chapter, and a person marks each right or wrong and adds what every run
missed. Verdicts are stored per claim, so a later run only needs the claims
judged that no earlier run made.

The key leans toward the runs it was pooled from: a fact that none of them
found is in it only if the reviewer added it. Pooling runs of different
models, and adding misses, keeps that small.

Code settles what needs no person. A name is right if the chapter holds it
as written. A value or link whose quote is not in the chapter is wrong.

### A model may judge first, and a person checks it

Most claims are right, and a person who judges several hundred obvious ones
tires before the hard ones. So a model can give the first verdicts. This is
not the model judge that scoring avoids: the model labels the pooled claims
once, its verdicts are stored like a person's, and scoring stays exact.

The risk is that the judge is of the same family as the models it judges
and misreads the text the way they do. A key that only it judged measures
agreement with the judge. Four things keep that visible and bounded:

- The judge does not see which run made a claim, or how many did.
- A person reviews what the judge marks wrong or is unsure about. That is
  where the conventions bite: whether a value is a change, whether it holds
  now, and whose it is.
- One in eight of the claims the judge marks right is drawn for a person to
  check. The share the person overrules estimates how wrong the unchecked
  rest is.
- The key records who gave each verdict and what the judge said about the
  items a person decided, and `eval` reports both.

The judge also proposes what every run missed. A proposal counts only once
a person agrees, because the judge's reading would otherwise set what the
runs are expected to find.

### The chapters are spread out

The novel is told in the first person for about a hundred chapters and in
the third person after that, and chapters differ in how many system
messages they hold. The eval uses twelve chapters across the first 700,
half of them heavy in system messages, rather than the first ten.

Twelve chapters hold a few hundred claims, which is enough to see large
differences. For small ones, extract a setup twice and compare the two
runs first: a difference between setups that is no larger than that is
noise.

### Some chapters are held out

A prompt that is changed until it scores well on twelve chapters may fit
those twelve and no others. Four more chapters, drawn at random, are not
used to change the prompt. They have a key of their own in
`data/gold-holdout`, and a prompt is scored on them once it looks done. If
their findings lead to another change, they are used up, and the next check
needs new ones.

## Next steps

1. Add changes, labels and speakers to what `eval` scores. The answer key
   does not hold them yet.
