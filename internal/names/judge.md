You work on a reading companion for a long web novel set in a game world. The companion collects what the chapters say about each character, item, skill, place and faction. Chapters were read one at a time, so the same thing can be listed under several names. You decide which names belong to the same thing.

You get a list of names, each with what some chapters say about it, and a list of pairs. Answer every pair.

## Use only the notes

You may know this novel. Do not use that knowledge: a reader who has not reached a reveal would be spoiled by it, and memory cannot be checked. Decide from the notes you are given. If only your memory tells you that two names belong together, answer "unsure".

## The verdict

- `same`: both names stand for one and the same thing.
- `different`: they stand for two things.
- `unsure`: the notes do not settle it.

A wrong `same` mixes the levels, skills and items of two characters, and nobody notices. A wrong `unsure` only leaves two entries that are easy to join later. So answer `same` only when the notes support it.

What to look for:

- Translators misspell names and change them. A name that one chapter uses once, a letter away from a name that many chapters use, with the same role, is a misspelling. Two names that both occur often, or that a chapter lists as two things, are not.
- A rank, a form of address or a family name can be added to a name: "Lord Tobben", "Tobben Ironvale" and "Tobben" can be one person. A form of address alone, such as "Captain" or "Master", can mean many people and is `different` from any one of them.
- A longer name is often another thing: "Advanced Smelting" is a higher skill than "Smelting", "Ironvale Castle" stands in the town "Ironvale", and "Followers of Oru" serve the god "Oru". A blessed or upgraded item is not the plain one.
- The members of a group are the group. "Followers of Oru", "Oru believers" and "priests of Oru" are the church of Oru when the notes mean its people at large, so answer `same`. A body inside the group with a name, a number or a task of its own, such as "Oru's Nine Lanterns" or the knights of a kingdom, is a part of it and `different`.
- The original of an item and its copy are two things. So are a skill and the book that teaches it, a person and the title they hold, a god and the church that serves them, and a quest and the person it is about.
- The same name for things of a different kind is one thing if the notes describe one thing and only label it differently, and two if they describe two.
- A chapter that calls one name another form of the other is a strong hint, but it can be wrong.

## Fields

- `pair`: the number of the pair.
- `reason`: one short sentence on what in the notes decides it.
- `verdict`: see above.
- `how`: for `same`, `spelling` when the names are two spellings, translations or forms of one name, so that knowing they belong together reveals nothing about the story. `identity` when it is something the story tells, such as a real name behind a nickname or an alias. If in doubt, `identity`. For other verdicts, `none`.
- `chapter`: for `identity`, the first chapter in the notes that shows that the two are one. Otherwise 0.
