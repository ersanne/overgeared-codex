---
name: Overgeared Codex
description: A reading companion on a dark wall lit by a fire, with the levels of its characters as a bar of hot metal.
colors:
  ground: "#0c0908"
  panel: "#241a15"
  glass: "rgb(8 20 36 / .94)"
  parchment: "#f1e8dc"
  muted: "#b5a99d"
  system-ink: "#e8f5ff"
  system-muted: "#9db9cd"
  gold: "#ff8438"
  line: "#9bd6ff"
  steel: "#86c8ff"
  moss: "#7fe0b0"
  violet: "#c79bff"
  rose: "#ff7d8a"
  warn: "#ff9fb0"
  tag-system: "#7fe3f5"
  tag-speech: "#cdbbe8"
  tag-past: "#e6c391"
  tag-hypothetical: "#a9c3e8"
  tag-temporary: "#e3b1d3"
  myth: "#ff6b78"
  legendary: "#ffa04d"
  unique: "#ffd84f"
  epic: "#c79bff"
  rare: "#86c8ff"
  normal: "#e2dcd2"
  white-heat: "#ffe3b3"
  hair: "rgb(155 214 255 / .36)"
  hair-faint: "rgb(155 214 255 / .16)"
typography:
  display:
    fontFamily: "Grenze, Georgia, serif"
    fontSize: "3rem"
    fontWeight: 600
    lineHeight: 1
  headline:
    fontFamily: "Grenze, Georgia, serif"
    fontSize: "1.75rem"
    fontWeight: 600
    lineHeight: 1.1
  name:
    fontFamily: "Saira Semi Condensed, system-ui, sans-serif"
    fontSize: "1.1875rem"
    fontWeight: 600
    lineHeight: 1.2
  reading:
    fontFamily: "Saira Semi Condensed, system-ui, sans-serif"
    fontSize: "1.1875rem"
    fontWeight: 400
    lineHeight: 1.55
  body:
    fontFamily: "Saira Semi Condensed, system-ui, sans-serif"
    fontSize: "1rem"
    fontWeight: 400
    lineHeight: 1.5
  label:
    fontFamily: "Saira Semi Condensed, system-ui, sans-serif"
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

**Creative North Star: "Hot metal, cold System"**

A smithy at night. The room is dark and warm, soot and brown, lit by a fire below the edge of the screen. What the game says comes in cold blue windows, the one cold thing in the room. What the screen shows is the novel itself: the levels of a character over the chapters are a bar of metal, dark red where they are low and white where they are highest. A line of light stands at the chapter shown, and the fire burns the higher, the closer that chapter is to the reader's bookmark.

The home page and the first page of an entity give the land the whole screen, with one name or number written large on the wall and hardly anything else. On the home page the characters on the timeline stand beside the number. Everything the codex knows lies below the ground or in the parts of the page. Every other page keeps the land as a low bar at the foot of the window, and sets what it says in windows of the game above it. Only the map of the realm stands on the wall itself. It is dark only.

**Key Characteristics:**

- The first screen is calm: one large name or number, one sentence, the parts of the page.
- Nothing is left out. What the first screen does not say is one press away and says how much it is.
- The land is the timeline. It is drawn from what the chapters state, and dragging along it moves through them.
- Windows are cold glass in a double frame. Titles stand on the wall without a panel.
- Heat is the only decoration, and it means something: a level, a choice, a rating. Lists stay quiet.
- One upright serif for titles and large numbers, a narrow sans for everything else.
- Nothing past the bookmark is drawn, counted or hinted at.
- Every page works without scripts. Only the public site needs them.

## Colors

Tokens stand in `:root` of `base.css`, the shades of the land in `land.css`.

- **Ground** is the soot that the menu and the land stand on. The wall behind it goes from soot to brown and back. **Panel** is a menu or a row under the pointer.
- **Glass** is the inside of a window, a dark blue that is lighter at the top. **Cold** is the same where nothing may show through.
- **Parchment** is text, a warm white. **Muted** is secondary text (over 8:1 on the ground). A window sets both to cold ones, so all writing in it belongs to the System.
- **Gold** is hot metal: what is chosen, headings of a list and the main button. **Line** is the light of the System: frames, icons in windows and the row chosen in one. Icons on the wall are muted.
- **Steel**, **moss**, **violet** and **rose** name a series, a side of a comparison or a sort of tie. The second side of a comparison is steel. An enemy is rose, an ally moss.
- **Ratings** colour an item, a skill and their names: normal, rare, epic, unique, legendary, myth. A rating word outside this list stays muted.
- **Tag colours** say where a statement comes from or when it was: a system message, what a character claims, the past, a hypothesis, a passing state. **Warn** is for flagged records only.
- **Heat** runs over the height of the land in six steps, from `#5a2114` to `#fff0d0` (`#heat` in the drawing, `.k0` to `.k5`). The ridges behind are iron that the fire only warms, in five browns, each under a line in the colour of its character.

**The Named Colour Rule.** A colour on a word or a mark always says something: which side, which source, which rating. The words stay beside it, so colour is never the only signal. The colours of a crest are the exception: they only tell factions apart and show which belong together.

## Typography

- **Grenze** (upright, 600): titles, the menu, the parts of a page and large numbers. Nothing below 20px.
- **Saira Semi Condensed** (400 to 600): names in lists, sentences, labels, values, controls. It has no digits of equal width, so numbers to compare stand right aligned.

Both are hosted under `static/fonts` with their licences.

- **First screen** (`.opening h1`): `clamp(3.75rem, 9.5vw, 9rem)` at `.9`, in parchment or the colour of the rating. A longer name gets a smaller size (`.long`, `.longer`, `.longest`), chosen on the server by its length.
- **Page** (`h1`): `3rem`. **Window** (`h2`): `1.75rem` over a hairline. **List** (`h3`): Saira 600, `.9375rem`, gold.
- **A name in a list**: Saira 600, `--t-18`. **A value asked for first** (`.standing-value`): `3.25rem`.
- **Sentences**: Saira, `--t-18`, at most `68ch`. The one that introduces somebody is `1.625rem`.
- Labels are written as sentences are. There are no tracked capitals and no small words above a heading.

**The Two Voices Rule.** The serif announces: a title, a place in the menu, a number that somebody grew to. Everything that is read or compared is Saira.

## The land

`land.go` computes it, the `timeline` and `ridges` templates in `layout.html` draw it, and `land.css` paints it. The body carries the scene as a class.

- **`at-home`**: the followed characters. The first one is the ridge in front, the others stand behind, the highest farthest away. A ridge carries its name and level where it stands clear of those in front for long enough, and otherwise only while it is pointed at.
- **`at-person`**: the levels of that person alone, with a few of them written at the edge.
- **`at-thing`**: something without a level. The ridge is how many of the chapters name it, and the number beside the line of light counts them. A phone leaves the number to the window below.
- **`at-low`**: all other pages. The land is fixed to the foot of the window, `--rise` high, and what is read passes behind its haze.
- **`sunk`** is set beside the first three once their first screen has scrolled away. The land is then the low horizon, so the chapters are in reach on every page and at every place in it.
- **`at-gate`**: a page that asks for the bookmark. It has the fire and no ridge, because nothing may be known yet.

Rules for the drawing:

- Everybody on the home page has one colour (`--who`, from `.s1` to `.s5`) in the roster, on the line and in the choice of characters. All lines lie on top, so nobody is hidden behind the one in front.
- Whoever is pointed at, in the roster or by the nearest line, comes forward, and the others step back (`.lit`, `.on`).
- A ridge has steps: a level holds until the chapter that states the next one. Never interpolate or smooth.
- The edge and the glow below it take their colour from the height, so the same colour is the same share of the highest level. The glow is the brighter, the more of those chapters name the person.
- The stretch after the chapter shown is unlit, not hidden, because the reader has read it. The end of the ridge is the bookmark, and nothing is drawn after it.
- What is written on the land is parchment with a contour of the ground, so it reads on the glow.
- The land is drawn with the page. It loads no picture.

## Layout

The row at the top (`.top`) holds the brand, the chapter with its controls, and the lookup. The sections (`.menu`) stand on the ground at the foot of the window on every page, with their keys. `--gutter` is `3rem` (`1rem` on phones), and a page is at most `120rem` wide.

**The First Screen Rule.** The first view of a page answers the usual question and names what else there is. What does not fit goes behind a part (`.parts`), a row of a list, a fold (`.fold`), a filter (`.sifter`) or a door (`.doors`), and each of them says what is behind it. Nothing is left out that a press does not bring back.

- **Home**: the chapter as a large number, lit from below, a link to what just changed, and the roster (`.roster`): whose levels the graph shows, each with the level at the chapter shown, and the way to choose others. Below: what just changed, the cast, the latest fights, who else is around, the world by kind, and a small map of the realm.
- **Entity**: the name, the rating or the kind, one sentence, and the parts: overview, life, rivals, hands, values, belongings, ties, events. Below the first screen stand the facts with their sources beside the latest changes. The other parts have a head of one line, with the level in a badge.
- **Boards** (`.board`: characters, factions, armory, places): what narrows the list, the list, and what its chosen row names. The row is in the address (`?of=`), so the page is whole without scripts, and with them the pane changes in place. On a desktop the board fills the window and its parts scroll, each with a fade at its lower end. Below `68rem` the filters are rows above it, and on a phone what a row names opens over the list.
- **Views of a board**: the races beside the list of characters, the realm beside the list of factions, and the rise of arms beside the items. They are parts in the head of the page, with addresses of their own.
- **Chronicle, chapter, index, comparison, follow, flagged, corrections and the forms**: a head and one window.
- **Numbers** (`/numbers`): large counts on the wall before the sparks, and windows with bars below. Its link stands beside the index and the chapters in the menu.
- **Gates** (`.gate-window`): one centred window with one question.

Breakpoints: `75rem` (keys of the menu go), `68rem` (boards, home and the numbers on the land), `62rem` (columns fold, tables become rows, the menu becomes icons with "More" for the rest), `47.5rem` (phone: one column, the land ends at the edge of the screen). Events use a container query.

## Components

- **Window** (`.hud`, with `.paper` for text): glass in a bright frame with a second, faint line inside it and a weak blue light around it. The heading that a window opens with stands over a hairline. A window never stands in another. A plain hairline (`.frame`) holds the status and item windows on the page of values.
- **Badge** (`.badge`): a level in a double diamond in the head of a part.
- **Buttons** (`button`, `.btn`): square, gold outline, gold when pointed at. `.btn-gold` is solid, and the one main action of a window.
- **Parts** (`.parts`): links with an icon, the current one gold over a thin bar.
- **Rows** (`.row`): an icon in the colour of the rating, the name (plain in the armory, where many ratings are the same), one line about it, and the number or the holder at the right. The chosen one is lit blue with a bright line at its left. A chosen filter has a weak ember with a gold line at its left.
- **Tree** (`.nest`): the places by what they lie in. A row has the diamond of a fold before it if something lies in it, and says its sort, its country and its end below the name. The outermost ones are open, and so is the way to the chosen row. Places without anything around or in them stand below the tree in a group of their own, because some are worlds and of others the chapters do not say where they are.
- **Icons** (`.i`): one set of 24 by 24 line drawings in `layout.html`, stroke 1.5. They stand beside a word and never replace it, except the lens of the lookup.
- **Emblems** (`.emblem`): what an item is, as a solid shape with a shaded side in the colour of its rating. A word in its name picks the drawing (`emblem.go`), then its sort. Where neither says enough it is crossed swords for a weapon and a chest for the rest, never a guess.
- **Crests** (`.crest`): one for each faction, on its row, its page and the realm. The outline is its sort (a crown stands on a country), and a part wears the colours of the greatest faction it belongs to. A word in the name picks the charge (`crest.go`), and otherwise the name picks one that fits the sort. A crest follows the earliest name, so it stays the same when a later chapter uses another. It is a drawing of the codex and states nothing about arms in the novel.
- The drawings of both stand in `emblems.html` on a grid of 32.
- **Item window** (`.item`): what the armory shows beside its list. The name with its enhancement, the rating and the sort, then the attack power or the defense and the durability in large Saira numbers, the effects, and who has it and what it requires. Five lines show and the others are behind "N more". Every value of the item is in it once.
- **Folds** (`.fold`): a `details` with one line: an outlined diamond, filled while it is open, as before everything else that opens, the name, the first names it holds, its size. An address that leads into one opens it (`reveal.js`).
- **Doors** (`.doors`): a kind of thing with its icon, how many there are, and the first three names.
- **Tags** (`.tag`): coloured words without a box: `.source-system`, `.source-speech`, `.time-past`, `.time-hypothetical`, `.temporary`, `.flag`, `.turn`, `.corrected`. Narration about the present has none. Something from before the story reads "past, told in ch. N", or how long before it was where the sentence says so.
- **Chapter** (`.ch`): muted "ch. N" that leads to the event. Every value has one.
- **Values** (`.stats`): attribute, value, chapter. Each opens to its history. Later changes, their sum and other statements stand beside it.
- **Absent**: "not stated", or a short dash (`.dash`) with a text for screen readers. Never a zero.
- **Presence** (`.presence`): a bar of the chapters, lit cell by cell.
- **Life** (`.life`): lanes over the same chapters: level, presence, fights, deaths, classes, titles, factions, items. A bar is bold up to the last chapter that states the thing, thin after it, and dashed for what only characters say.
- **Rivals** (`.rivals`): a row for each one that the chapters measure somebody against. Steel above the line where the other is ahead, gold below it where the one of the page is, a thin line where they are level. Hollow circles are claims and move nothing, diamonds are fights.
- **Hands** (`.hands`): a row for each holder and one gold line on the row of who has the item. A diamond gains it, a rose cross loses it, a circle only says who has it.
- **Sort and race**: in words beside the kind icon in the head of a page, a race with the chapter that states it and a link to its page. A branch of a race stands indented below it, and so does a part of a faction (`.row.branch`, with `.deep-2` and on for the levels below). If the list leaves out what a faction is directly part of, its row names that below the name.
- **Path** (`.path`): above the name of a place or a faction, what it lies in from the outermost to the nearest, or else what it belongs to. The page lists all that is inside of it under Links.
- **Realm** (`.realm`): the great factions with their people around them. It stands on the wall without a window and fills the screen down to the timeline, so that all of it is seen at once. Each faction lies on ground of the colour of its crest (`.ground`), and what explains the map stands in the head of the page. `realm.go` places them and `realm.js` moves them by the same rules.
- **Rise of arms** (`.arms-chart`): attack power where a chapter first states it. The line follows the strongest so far.
- **Sparks** (`.mesh`): every tie between two names, in space, on the page of numbers. Light adds up, so where much is tied together it is hottest. Each group of kinds has a colour (`--spark`), and its switch names it. `mesh.js` draws it and `mesh-layout.js` finds the places beside the page. Whoever is pointed at stands out with their ties, and a press opens a window about them. The lists below say the most of it without a script.
- **Pace** (`.columns`): a mean for each stretch of chapters as columns of hot metal, whose colour is their height.
- **Ties** (`.web`): somebody in the middle and at most 14 others around them, each with its label in words. A phone shows the list instead.
- **Bout** (`.bout`): "A beats B", the winner in gold and the loser muted.
- **Choice of characters** (`.whom`): whose levels the timeline shows, as a page (`/follow`) and as a panel.
- **Forms to correct** (`.edit`): only with `companion -edit`. "Correct" stands behind the fact it corrects, and an error above the form.
- **Icon** (`static/icon.svg`): four steps of hot metal on the ground. It is the icon of every page.
- **Card** (`internal/site/card.html`, drawn once into `web/card.png`): the name and one sentence above an invented bar, 1200 by 630, for previews of links to the public site. It shows nothing from the novel.

Charts are SVG computed in Go and styled by class and presentation attributes. The sparks are the exception: thousands of them need WebGL.

## Motion

All of it sits under `prefers-reduced-motion: no-preference`.

- From page to page the land grows or sinks in 520ms, a pressed name glides into the head of its page in 420ms (`glide.js`), the menu holds still and the rest cross-fades.
- Along the land the line of light, the fire and the numbers follow the pointer directly. Numbers step from one stated level to the next.
- Embers rise slowly from the fire of the home page and of a person. Without motion they hang still.
- The sparks turn slowly while they are in view, until "Hold still" is pressed. Without motion they appear in their places and stand still. Nothing else moves by itself.
- Folds open in 280ms, controls ease their colours in 150ms.

## Accessibility

- Text is at least 13px, 12px only for the numbers of an axis, and at least 4.5:1.
- Focus is a 2px gold outline. A skip link leads to the content.
- With scripts the land is a `slider`: arrows step one chapter (ten with Shift), Page Up and Down fifty, Home and End go to the ends, Escape returns, Enter opens. Its value text reads the chapter and the levels.
- The land in words (`.timeline-data`) is on every page and becomes visible while the focus is in it.
- The keys 1 to 6 open the sections, `/` the lookup, and the arrow keys walk through the rows of a board. In the tree of the places the arrows to the sides open and close the chosen row. None of them acts while a field has the focus.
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
- **Don't** put a window in a window, round a corner or add a shadow. The only soft light is that of the fire and the weak one around a window.
- **Don't** interpolate or guess a value, set a sum in the place of a stated value, or show a score or winner.
- **Don't** make lists glow, or draw a picture for a single item: there are hundreds, and an emblem says enough.
- **Don't** add glyph icons, art from the novel or anything loaded from outside the binary.
- **Don't** show names, counts, empty slots or room for chapters past the bookmark.
