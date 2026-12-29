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

- Most countries are factions (65) and few are places (3). A chain therefore
  has to cross the two kinds: a city, which is a place, belongs to a country,
  which is a faction, and that lies on a continent, which is a place.
- The descriptions of 241 places name another place or faction. That is where
  to start, and no proof that the one is inside the other.

SQLite stays. A graph database would not add the missing links, and the static
site runs everything in the browser.

### 1. Two links, each with the chapter that states it

Built, and described in `design.md`: "lies in" and "belongs to", between places
and factions, with `sort -in`, `sort -part` and a form.

### 2. A page for places

Built: `/places`, a tree by "lies in" with the country of each place, and those
without a place in it in a group of their own.

### 3. Fill the links

- [x] All places and countries. 334 of the 494 places lie in another one, and
      31 more only have others in them. The links are 381 statements of "lies in"
      and 91 of "belongs to". Agents read the passages that name each place, and
      others tried to refute every link.
- [ ] About 130 places stand alone although they are no world of their own. For about
      100 no statement was found, 15 names stand for several places, and for 6
      what surrounds them is not listed.
- [ ] Look at the 125 factions in five chapters or more without a parent. A
      country or an independent guild has none, and that is right.

### 4. Navigation

- [x] The path at the head of a page: continent, country, city.
- [x] What is inside an entity, listed on its page.
- [x] The index grouped the same way.
- [x] The factions page shows all levels, also where a part is of another sort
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
