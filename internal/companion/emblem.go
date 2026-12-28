package companion

import (
	"strings"
	"unicode"

	"overgeared-codex/internal/names"
)

// itemWords says which drawing of emblems.html a word in the name of an item
// calls for.
var itemWords = drawings(map[string]string{
	"sword":      "sword longsword shortsword rapier excalibur",
	"greatsword": "greatsword claymore zweihander",
	"blade":      "blade dao katana saber sabre scimitar falchion",
	"dagger":     "dagger knife dirk stiletto kunai bayonet",
	"spear":      "spear lance halberd trident pike javelin glaive polearm harpoon",
	"axe":        "axe hatchet cleaver pickaxe",
	"hammer":     "hammer maul mjolnir sledgehammer",
	"mace":       "mace club flail morningstar cudgel",
	"staff":      "staff wand rod scepter sceptre cane",
	"bow":        "bow longbow shortbow crossbow",
	"arrow":      "arrow bolt quiver",
	"gun":        "gun rifle pistol musket cannon artillery",
	"claws":      "claw fang talon knuckle",
	"scythe":     "scythe sickle",
	"sheath":     "sheath scabbard",
	"horn":       "horn",
	"shield":     "shield buckler",
	"cuirass":    "armor armour plate mail chainmail thornmail breastplate cuirass clothing clothes robe",
	"helmet":     "helmet helm hat hood",
	"glove":      "glove gauntlet",
	"boot":       "boot shoe gaiter greave",
	"cloak":      "cloak cape mantle",
	"ring":       "ring bracelet bangle",
	"necklace":   "necklace pendant amulet earring talisman",
	"mask":       "mask",
	"crown":      "crown tiara circlet",
	"gem":        "gem jewel orb stone rune crystal pearl diamond",
	"tome":       "book tome scroll grimoire manual",
	"flask":      "potion elixir flask bottle",
	"ore":        "ore ingot mineral",
	"anvil":      "anvil",
	"wing":       "wing",
	"flame":      "lantern lamp torch candle",
	"star":       "compass",
	"gear":       "machine engine",
	"eye":        "eye",
})

// sortDrawings are for the items whose name says nothing about their form.
var sortDrawings = map[string]string{"weapon": "arms", "armor": "cuirass", "accessory": "ring", "relic": "gem", "material": "ore",
	"consumable": "flask", "book": "tome", "creation": "gear"}

// drawings turns the words of each drawing into the drawing of each word.
func drawings(words map[string]string) map[string]string {
	of := map[string]string{}
	for drawing, all := range words {
		for _, word := range strings.Fields(all) {
			of[word] = drawing
		}
	}
	return of
}

// emblem returns the drawing for an item. It follows the name and the sort
// alone, so it says no more than the page already does.
func emblem(e names.Entity) string {
	// "The Hammer of a Sword Saint" is a hammer: what follows "of" is not the
	// thing itself.
	own, _, _ := strings.Cut(strings.ToLower(e.Name), " of ")
	for _, name := range []string{own, strings.ToLower(e.Name)} {
		if drawing := lastDrawing(name, itemWords); drawing != "" {
			return drawing
		}
	}
	if drawing := sortDrawings[e.Sort]; drawing != "" {
		return drawing
	}
	return "chest"
}

// lastDrawing returns the drawing of the last word that has one, in the
// singular or the plural, because an English name ends in what a thing is.
func lastDrawing(name string, of map[string]string) string {
	found := ""
	for _, word := range strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) }) {
		for _, form := range []string{word, strings.TrimSuffix(word, "s")} {
			if drawing := of[form]; drawing != "" {
				found = drawing
				break
			}
		}
	}
	return found
}
