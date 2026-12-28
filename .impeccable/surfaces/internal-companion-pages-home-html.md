---
version: 1
slug: "internal-companion-pages-home-html"
primary_target: "internal/companion/pages/home.html"
related_targets: ["internal/companion/pages/layout.html"]
---

# Surface brief: the companion

Scope: every page of the reading companion (`internal/companion`): home at a
chapter, entities, entity, chapter, flagged, compare, start, past the
bookmark, unknown. The home page is the lead surface.

Mode: Experience for the home page and the timeline; the entity, list and
compare pages hold the same world with the discipline of a tool (density,
consistency, speed).

Audience and job: see PRODUCT.md. Desktop beside the novel leads; a phone
has to work.

Proof: the invented demo novel (`ogcodex demo`, 446 chapters) and, for
robustness, the reader's own database.

Constraints: no external resources at run time (fonts are self-hosted under
`static/fonts`); the Content-Security-Policy allows no inline styles or
scripts; nothing past the bookmark is loaded or hinted at; the page body
shows the view chapter, the timeline the chapters up to the bookmark.

Chosen from three clickable prototypes: the land.

## Direction contract

- **THESIS:** The codex is the screen of the game the novel is set in, and the
  screen shows the novel: the levels of its characters are a land of ridges
  that the reader moves through. It refuses the fan wiki page, the infobox
  over long neutral tables.
- **OWN-WORLD:** `DESIGN.md` holds the colours, faces and materials.
- **STORY:** The reader sees where they are and how the characters grew, drags
  the flag to any chapter they have read, and finds below the ground what
  changed, who the cast is and how the world stands there. A typed name leads
  to its page. The bookmark moves forward only on a deliberate press.
- **FIRST VIEWPORT:** The chapter as a very large number on the sky, a link to
  what just changed, the ridges with the flag, the sun and the level of the
  first character, the castle past the bookmark, and the menu on the ground.
- **FORM:** Signature interaction: dragging along the land moves the flag, the
  sun, the light and the numbers at once, and letting go opens that chapter.
  From page to page the land grows or sinks. Nothing moves under reduced
  motion.
- **FINISH:** "unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance"

## Open decisions

- The visual system is recorded in `DESIGN.md` in the project root, beside
  `docs/design.md`, which is the pipeline design. Whether the two keep such
  similar names is the reader's call.
- What a public version may show of the novel's quotes.
