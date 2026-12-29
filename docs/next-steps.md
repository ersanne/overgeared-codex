# Next steps

Planned and not built. `design.md` describes what is. Numbers are of the
database with all chapters, on 2026-12-28.

## Nested places and factions

### Where it stands

The data is a graph already: entities are the nodes, and events are links with
a type and a chapter. What is missing are the links that say what is inside
what, so the index can only show flat lists.

| | Places | Factions |
|---|---|---|
| Entities | 495 | 481 |
| In five chapters or more | 127 | 166 |
| With a parent | 0 | 99, of which 41 in five chapters or more |
| Deepest nesting | none | two levels above |

- Places have no page of their own beside those of characters, factions, races
  and the armory. They are only in the index.
- Most countries are factions (65) and few are places (3). A chain therefore
  has to cross the two kinds: a city, which is a place, belongs to a country,
  which is a faction, and that lies on a continent, which is a place.
- The descriptions of 241 places name another place or faction. That is where
  to start, and no proof that the one is inside the other.

SQLite stays. A graph database would not add the missing links, and the static
site runs everything in the browser.

### 1. Two links, each with the chapter that states it

Built, and described in `design.md`: "lies in" and "belongs to", between places
and factions, with `sort -in`, `sort -part` and a form. No link of a place is
filled yet.

### 2. A page for places

- [ ] A tree to fold open, by "lies in", with the country of each place beside
      it. What has no parent stands at the top level in a group of its own, so
      gaps are seen.
- [ ] It works without scripts, takes the viewed chapter from the path, and
      reads nothing from later chapters.

### 3. Fill the links

- [ ] One continent first, to judge the result before the rest.
- [ ] Then region by region, with agents that read the chapters of a region
      together, and others that try to refute each link against the text.
- [ ] The parent stays empty where the novel does not say.
- [ ] The chapter of a link is the one that states it, so that a reveal stays
      one.
- [ ] Look at the 125 factions in five chapters or more without a parent. A
      country or an independent guild has none, and that is right.

### 4. Navigation

- [ ] The path at the head of a page: continent, country, city.
- [ ] What is inside an entity, listed on its page.
- [ ] The index grouped the same way.
- [ ] The factions page shows all levels, also where a part is of another sort
      than its whole.

A drawn network is left out at first. A tree with paths is easier to use for
about a thousand nodes.

## Left over from the review of the data

- [ ] Old ties that are over: plain gear, offices and quests done once. In a
      blind sample that leaned towards old ties, 20% of those shown as current
      were wrong, against 31% before. The sample is from before the last sweep
      and the rule about the items of the dead, so measure again first.
- [ ] Skills. 3,701 are shown as current, and only the first pass over the
      chapters looked at them.
- [ ] 43 pairs of names to decide, and 6 pairs judged the same that another
      decision keeps apart.
- [ ] About 1,050 notes of the reviewers, many of them settled since. They are
      in `data/archive/review-result-2026-12-28/notes` and give away the plot.
- [ ] Whether enmity towards somebody who died is over. The rules say nothing
      about it, and the pages show it as current.
