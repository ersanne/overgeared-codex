---
name: Overgeared Codex
description: A reading companion that stands on a land drawn from the levels of its characters.
colors:
  ground: "#07181a"
  panel: "#0e2a2d"
  glass: "rgb(6 22 25 / .86)"
  parchment: "#f6eed6"
  muted: "#b9cbbd"
  gold: "#f0c766"
  line: "#c9a55a"
  steel: "#8fbfe6"
  moss: "#9fd0a2"
  violet: "#c3a6ea"
  rose: "#f19a8e"
  warn: "#f5a3a8"
  tag-system: "#8fd0c6"
  tag-speech: "#cdbbe8"
  tag-past: "#d9c08f"
  tag-hypothetical: "#a9c3e8"
  tag-temporary: "#e3b1d3"
  myth: "#f19a8e"
  legendary: "#f0a552"
  unique: "#f0c766"
  epic: "#c3a6ea"
  rare: "#8fbfe6"
  normal: "#f6eed6"
  flag: "#b5382c"
  sun: "#ffe9b2"
  hair: "rgb(201 165 90 / .5)"
  hair-faint: "rgb(201 165 90 / .24)"
typography:
  display:
    fontFamily: "Junicode Condensed, Junicode, Georgia, serif"
    fontSize: "3.375rem"
    fontWeight: 300
    lineHeight: 0.98
    letterSpacing: "-0.012em"
  headline:
    fontFamily: "Junicode Condensed, Junicode, Georgia, serif"
    fontSize: "1.875rem"
    fontWeight: 400
    lineHeight: 1.1
  name:
    fontFamily: "Junicode Condensed, Junicode, Georgia, serif"
    fontSize: "1.3125rem"
    fontWeight: 400
    lineHeight: 1.2
  reading:
    fontFamily: "Junicode, Georgia, serif"
    fontSize: "1.1875rem"
    fontWeight: 400
    lineHeight: 1.55
  body:
    fontFamily: "Figtree, system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.5
    fontFeature: "\"tnum\", \"lnum\""
  label:
    fontFamily: "Figtree, system-ui, sans-serif"
    fontSize: "0.875rem"
    fontWeight: 500
    lineHeight: 1.3
rounded:
  none: "0"
spacing:
  s-1: "0.25rem"
  s-2: "0.5rem"
  s-3: "0.75rem"
  s-4: "1rem"
  s-5: "1.5rem"
  s-6: "2rem"
  s-7: "3rem"
components:
  button:
    textColor: "{colors.gold}"
    rounded: "{rounded.none}"
    padding: "0 1rem"
    height: "2.75rem"
  button-gold:
    backgroundColor: "{colors.gold}"
    textColor: "{colors.ground}"
    rounded: "{rounded.none}"
    height: "2.75rem"
  field:
    textColor: "{colors.parchment}"
    rounded: "{rounded.none}"
    padding: "0 0.75rem"
    height: "2.75rem"
  window:
    backgroundColor: "{colors.glass}"
    textColor: "{colors.parchment}"
    rounded: "{rounded.none}"
    padding: "0.75rem 1.5rem 1.5rem"
---

# Design System: Overgeared Codex

## Overview

**Creative North Star: "The land of levels"**

The companion is the screen of a fantasy game in a medieval world, with a modern HUD over it. What the screen shows is the novel itself: the levels of the characters over the chapters are a land of ridges. A flag stands on the ridge at the chapter shown, and the sun behind it is the higher, and the sky the brighter, the closer that chapter is to the reader's bookmark. Early chapters lie in the night.

The home page and the first page of an entity give the land the whole screen, with one name or number written large on the sky and hardly anything else. Everything the codex knows lies below the ground or in the parts of the page. Every other page keeps the land as a low horizon at the foot of the window, and sets what it says in windows of the game above it. It is dark only.

**Key Characteristics:**

- The first screen is calm: one large name or number, one sentence, the parts of the page.
- Nothing is left out. What the first screen does not say is one press away and says how much it is.
- The land is the timeline. It is drawn from what the chapters state, and dragging along it moves through them.
- Windows have notched corners with a stud in each. Every corner is square.
- One condensed book face for names and numbers, its wide form for sentences, a sans for data.
- Nothing past the bookmark is drawn, counted or hinted at.
- Every page works without scripts. Only the public site needs them.

## Colors

Tokens stand in `:root` of `base.css`, the shades of the land in `land.css`.

- **Ground** is the earth that the menu and the text stand on. **Glass** is the inside of a window, nearly the ground, so that the land shows through at its edge and text keeps its contrast. **Panel** is a menu or a row under the pointer.
- **Parchment** is text, **muted** is secondary text (10:1 on the ground).
- **Gold** is what is chosen, the edge of the ridge in front, headings of a list and the main button. **Line** is the darker gold of frames and icons.
- **Steel**, **moss**, **violet** and **rose** name a series, a side of a comparison or a sort of tie. The second side of a comparison is steel. An enemy is rose, an ally moss.
- **Ratings** colour an item, a skill and their names: normal, rare, epic, unique, legendary, myth. A rating word outside this list stays muted.
- **Tag colours** say where a statement comes from or when it was: a system message, what a character claims, the past, a hypothesis, a passing state. **Warn** is for flagged records only.
- **The sky** goes from `#040f16` by night to a green day with a yellow horizon, and the ridges behind get lighter with the distance. Their greens belong to the land and name nothing.

**The Named Colour Rule.** A colour on a word or a mark always says something: which side, which source, which rating. The words stay beside it, so colour is never the only signal.

## Typography

- **Junicode Condensed** (300, 400): names, headings, large numbers, buttons, the menu.
- **Junicode** (400, 500): sentences, descriptions, quotes.
- **Figtree** (400 to 600): labels, values in tables, chapters, controls.

All are hosted under `static/fonts` with their licences. The files of Junicode have lining numerals in the place of the old style ones, because a level is read as a number and not as a word.

- **First screen** (`.opening h1`): 300, `clamp(4.5rem, 12vw, 11.5rem)` at `.82`. A longer name gets a smaller size (`.long`, `.longer`, `.longest`), chosen on the server by its length.
- **Page** (`h1`): 300, `3.375rem`. **Window** (`h2`): 400, `1.875rem`. **List** (`h3`): Figtree 600, `.9375rem`, gold.
- **A name in a list**: 400, `--t-21`. **A value asked for first** (`.standing-value`): 300, `3.5rem`.
- **Sentences**: Junicode, `--t-18`, at most `68ch`. The one that introduces somebody is `1.625rem`.
- Labels are written as sentences are. There are no tracked capitals and no small words above a heading.

**The Three Voices Rule.** What the novel says is Junicode, what the codex measures is Figtree, and names and what the menu calls things are Junicode Condensed.

## The land

`land.go` computes it, the `timeline` and `ridges` templates in `layout.html` draw it, and `land.css` paints it. The body carries the scene as a class.

- **`at-home`**: the followed characters. The first one is the ridge in front, the others stand behind, the highest farthest away. A ridge carries its name and level where it stands clear of those in front for long enough, and none otherwise.
- **`at-person`**: the levels of that person alone, with a few of them written at the edge.
- **`at-thing`**: something without a level. The ridge is how many of the chapters name it, and the number beside the flag counts them.
- **`at-low`**: all other pages. The land is fixed to the foot of the window, `--rise` high, and what is read passes behind its haze.
- **`at-gate`**: a page that asks for the bookmark. It has mountains and no ridge, because nothing may be known yet.

Rules for the drawing:

- A ridge has steps: a level holds until the chapter that states the next one. Never interpolate or smooth.
- The lights below the edge are the brighter, the more of those chapters name the person.
- The stretch after the chapter shown is unlit, not hidden, because the reader has read it. The end of the ridge is the bookmark, and the mountains and the castle after it hold nothing.
- The number beside the flag is dark on the bright sky (`.light`) and parchment by night.
- The art (stars, mountains, castle) is drawn for the codex and stands as data URIs in `land.css`.

## Layout

The row at the top (`.top`) holds the brand, the chapter with its controls, and the lookup. The sections (`.menu`) stand on the ground at the foot of the window on every page, with their keys. `--gutter` is `3rem` (`1rem` on phones), and a page is at most `120rem` wide.

**The First Screen Rule.** The first view of a page answers the usual question and names what else there is. What does not fit goes behind a part (`.parts`), a row of a list, a fold (`.fold`), a filter (`.sifter`) or a door (`.doors`), and each of them says what is behind it. Nothing is left out that a press does not bring back.

- **Home**: the chapter as a large number. Below: what just changed, the cast, the latest fights, who else is around, the world by kind, and a small map of the realm.
- **Entity**: the name, the rating or the kind, one sentence, and the parts: overview, life, rivals, hands, values, belongings, ties, events. Below the first screen stand the facts with their sources beside the latest changes. The other parts have a head of one line, with the level in a badge.
- **Boards** (`.board`: characters, factions, armory): what narrows the list, the list, and what its chosen row names. The row is in the address (`?of=`), so the page is whole without scripts, and with them the pane changes in place. On a desktop the board fills the window and its parts scroll. Below `68rem` the filters are rows above it, and on a phone what a row names opens over the list.
- **Views of a board**: the races beside the list of characters, the realm beside the list of factions, and the rise of arms beside the items. They are parts in the head of the page, with addresses of their own.
- **Chronicle, chapter, index, comparison, follow, flagged, corrections and the forms**: a head and one window.
- **Gates** (`.gate-window`): one centred window with one question.

Breakpoints: `75rem` (keys of the menu go), `68rem` (boards, home and the numbers on the land), `62rem` (columns fold, tables become rows, the menu becomes icons with "More" for the rest), `47.5rem` (phone: one column, the land ends at the edge of the screen). Events use a container query.

## Components

- **Window** (`.hud`, with `.paper` for text): a `border-image` with notched corners and studs, over glass that is cut to the same shape. A window never stands in another. A plain hairline (`.frame`) holds the status and item windows on the page of values.
- **Badge** (`.badge`): a level in a double diamond in the head of a part.
- **Buttons** (`button`, `.btn`): square, gold outline, gold when pointed at. `.btn-gold` is solid and the one main action of a window.
- **Parts** (`.parts`): links with an icon, the current one gold over a line with a diamond.
- **Rows** (`.row`): an icon in the colour of the rating, the name, one line about it, and the number or the holder at the right. The chosen one is lit gold.
- **Icons** (`.i`): one set of 24 by 24 line drawings in `layout.html`, stroke 1.5. They stand beside a word and never replace it, except the lens of the lookup.
- **Folds** (`.fold`): a `details` with one line: an outlined diamond, the name, the first names it holds, its size. An address that leads into one opens it (`reveal.js`).
- **Doors** (`.doors`): a kind of thing with its icon, how many there are, and the first three names.
- **Tags** (`.tag`): coloured words without a box: `.source-system`, `.source-speech`, `.time-past`, `.time-hypothetical`, `.temporary`, `.flag`, `.turn`, `.corrected`. Narration about the present has none. Something from before the story reads "past, told in ch. N", or how long before it was where the sentence says so.
- **Chapter** (`.ch`): muted "ch. N" that leads to the event. Every value has one.
- **Values** (`.stats`): attribute, value, chapter. Each opens to its history. Later changes, their sum and other statements stand beside it.
- **Absent**: "not stated", or a short dash (`.dash`) with a text for screen readers. Never a zero.
- **Presence** (`.presence`): a bar of the chapters, lit cell by cell.
- **Life** (`.life`): lanes over the same chapters: level, presence, fights, deaths, classes, titles, factions, items. A bar is bold up to the last chapter that states the thing, thin after it, and dashed for what only characters say.
- **Rivals** (`.rivals`): a row for each one that the chapters measure somebody against. Steel above the line where the other is ahead, gold below it where the one of the page is, a thin line where they are level. Hollow circles are claims and move nothing, diamonds are fights.
- **Hands** (`.hands`): a row for each holder and one gold line on the row of who has the item. A diamond gains it, a rose cross loses it, a circle only says who has it.
- **Sort and race**: in words beside the kind icon in the head of a page, a race with the chapter that states it and a link to its page. A branch of a race stands indented below it, and so does a part of a faction (`.row.branch`).
- **Realm** (`.realm`): the great factions with their people around them. `realm.go` places them and `realm.js` moves them by the same rules.
- **Rise of arms** (`.arms-chart`): attack power where a chapter first states it. The line follows the strongest so far.
- **Ties** (`.web`): somebody in the middle and at most 14 others around them, each with its label in words. A phone shows the list instead.
- **Bout** (`.bout`): "A beats B", the winner in gold and the loser muted.
- **Choice of characters** (`.whom`): whose levels the land shows, as a page (`/follow`) and as a panel.
- **Forms to correct** (`.edit`): only with `companion -edit`. "Correct" stands behind the fact it corrects, and an error above the form.
- **Icon** (`static/icon.svg`): a ridge of three steps with its gold edge and the flag on top, on the ground. It is the icon of every page.
- **Card** (`internal/site/card.html`, drawn once into `web/card.png`): the gate with the name and one sentence, 1200 by 630, for previews of links to the public site. Like the gate, it shows nothing from the novel.

Charts are SVG computed in Go and styled by class and presentation attributes.

## Motion

All of it sits under `prefers-reduced-motion: no-preference`.

- From page to page the land grows or sinks in 520ms, a pressed name glides into the head of its page in 420ms (`glide.js`), the menu holds still and the rest cross-fades.
- Along the land the flag, the sun, the sky and the numbers follow the pointer directly. Numbers step from one stated level to the next.
- The flag sways. Nothing else moves by itself.
- Folds open in 280ms, controls ease their colours in 150ms.

## Accessibility

- Text is at least 13px, 12px only for the numbers of an axis, and at least 4.5:1.
- Focus is a 2px gold outline. A skip link leads to the content.
- With scripts the land is a `slider`: arrows step one chapter (ten with Shift), Page Up and Down fifty, Home and End go to the ends, Escape returns, Enter opens. Its value text reads the chapter and the levels.
- The land in words (`.timeline-data`) is on every page and becomes visible while the focus is in it.
- The keys 1 to 5 open the sections, `/` the lookup, and the arrow keys walk through the rows of a board. None of them acts while a field has the focus.
- The factions of the realm take the focus and move with the arrow keys. Its people are left out of the tab order, because the lists hold them.
- Without scripts, forms move the chapter and the bookmark, a row opens by its link, and script-only hints stay hidden.
- The Content-Security-Policy allows no inline style or script and nothing from another host. Style by class and set geometry through SVG attributes.

## Do's and Don'ts

### Do:

- **Do** keep the first screen to one name, one sentence and the ways on.
- **Do** give every value its chapter, and mark what only a character claims.
- **Do** say "not stated" where the novel says nothing.
- **Do** make a new control work as a form or link before adding a script to it.
- **Do** keep the chapter shown and the bookmark as the limits of everything drawn.

### Don't:

- **Don't** drop a fact to make a page calmer. Give it a part, a row or a fold.
- **Don't** make a page that reads like a wiki: an infobox over long neutral tables.
- **Don't** put a window in a window, round a corner or add a drop shadow.
- **Don't** interpolate or guess a value, set a sum in the place of a stated value, or show a score or winner.
- **Don't** add glyph icons, art from the novel or anything loaded from outside the binary.
- **Don't** show names, counts, empty slots or room for chapters past the bookmark.
