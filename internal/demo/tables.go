package demo

// lead is the character the novel follows.
const lead = "Maren"

// missing are the chapters the novel has no result for.
var missing = []int{57, 143, 288, 371}

// person is a recurring character.
type person struct {
	name  string
	first int
	about string
	class string
	// level is the level at the first appearance and rate the levels gained a
	// chapter. No level is ever stated for a level of 0.
	level int
	rate  float64
	// claimed means that only characters say what the level is.
	claimed bool
	// alias is a second name. From chapter aliasFrom on, a chapter may call
	// the person only that, and from chapter linkFrom on it may state both
	// names together.
	alias     string
	aliasFrom int
	linkFrom  int
	skills    []string
}

var cast = []person{
	{name: lead, first: 1, about: "A smith who fights with what she forges.", class: "Apprentice Smith", level: 4,
		skills: []string{"Ember Strike", "Anvil Oath", "Quench", "Hammer of Nine"}},
	{name: "Pell Ostrander", first: 8, about: "A quick courier who knows every back road.", class: "Trail Runner", level: 9, rate: 0.3,
		skills: []string{"Quickstep", "Ember Strike"}},
	{name: "Garrick Dunmore", first: 31, about: "A patient shield bearer of the Saltmere Watch.", class: "Warden", level: 34, rate: 0.25,
		skills: []string{"Shield Wall"}},
	{name: "Ilse Varn", first: 62, about: "An archer who prefers not to be seen.", class: "Shadow Archer", level: 41, rate: 0.35,
		alias: "Nightjar", aliasFrom: 118, linkFrom: 233, skills: []string{"Shadow Volley"}},
	{name: "Duke Arvend", first: 74, about: "The ruler of Greywater, who rarely says what he means.", class: "Lord of Greywater"},
	{name: "Tobin Hale", first: 96, about: "A proud lancer from a poor house.", class: "Lancer", level: 58, rate: 0.35,
		alias: "Red Lance", aliasFrom: 112, linkFrom: 105, skills: []string{"Piercing Charge"}},
	{name: "Brakk", first: 131, about: "The chieftain of the Stonehide clans.", class: "Stonehide Chieftain", level: 90, rate: 0.2, claimed: true,
		skills: []string{"Stonehide"}},
	{name: "Sister Calla", first: 180, about: "A healer of the Order of the Pale Lamp.", class: "Hierophant", level: 102, rate: 0.3,
		skills: []string{"Sanctuary Light"}},
	{name: "Mirel Quist", first: 214, about: "A mapmaker who reads runes in the land.", class: "Rune Cartographer", level: 77, rate: 0.4,
		skills: []string{"Mapfold"}},
	{name: "Corvin Ashe", first: 262, about: "A duelist who keeps a tally of his wins.", class: "Stillwater Duelist", level: 140, rate: 0.3,
		skills: []string{"Stillwater Cut"}},
	{name: "Nyssa Brell", first: 330, about: "A sailor who can call the tide inland.", class: "Tidecaller", level: 121, rate: 0.45,
		skills: []string{"Tide Call"}},
	{name: "Vess Orrin", first: 410, about: "A tinker who builds doors into nowhere.", class: "Void Tinker", level: 204, rate: 0.3,
		skills: []string{"Void Latch"}},
}

// skill says from which chapter on somebody has a skill.
type skill struct {
	about  string
	rarity string
	from   int
}

var skills = map[string]skill{
	"Ember Strike":    {"A blow that carries the heat of the forge.", "Common", 5},
	"Anvil Oath":      {"A vow that hardens whatever its speaker holds.", "Unique", 38},
	"Quench":          {"A burst of cold that sets metal and stops flame.", "Rare", 90},
	"Hammer of Nine":  {"Nine blows that land as one.", "Legendary", 230},
	"Quickstep":       {"A short dash that leaves no tracks.", "Common", 8},
	"Shield Wall":     {"A stance that covers everyone behind it.", "Common", 31},
	"Shadow Volley":   {"Arrows that arrive from the wrong direction.", "Rare", 62},
	"Piercing Charge": {"A straight rush with the lance lowered.", "Rare", 96},
	"Stonehide":       {"Skin that turns as hard as the hills.", "Epic", 131},
	"Sanctuary Light": {"A circle of light that closes wounds.", "Epic", 180},
	"Mapfold":         {"A way to make two places briefly touch.", "Unique", 214},
	"Stillwater Cut":  {"A cut made without any movement to warn of it.", "Epic", 262},
	"Tide Call":       {"Water answers from wherever it is nearest.", "Epic", 330},
	"Void Latch":      {"A latch that opens onto an empty place.", "Unique", 410},
}

// handover is a chapter in which an item changes hands. An empty to means
// that the holder loses it, and an empty from that nobody held it before.
type handover struct {
	chapter  int
	from, to string
}

// grade is what an item is from a chapter on.
type grade struct {
	from   int
	rating string
	power  int
}

type item struct {
	name  string
	about string
	// power is the attribute in which the grades measure the item.
	power    string
	required int
	weight   int
	grades   []grade
	hands    []handover
}

var items = []item{
	{"Halden's Maul", "A two-handed maul with an old maker's mark.", "attack power", 10, 42,
		[]grade{{12, "Rare", 85}, {150, "Epic", 340}, {331, "Unique", 910}},
		[]handover{{12, "", lead}}},
	{"Ember Hammer", "A smithing hammer that never cools.", "attack power", 20, 11,
		[]grade{{55, "Epic", 160}, {260, "Unique", 520}},
		[]handover{{55, "", lead}}},
	{"Thornmail", "A coat of mail that bites whoever strikes it.", "defense", 45, 28,
		[]grade{{40, "Rare", 210}, {196, "Epic", 430}},
		[]handover{{40, "", "Garrick Dunmore"}, {121, "Garrick Dunmore", lead}, {298, lead, ""}, {340, "", "Corvin Ashe"}}},
	{"Saltglass Bow", "A clear bow that is hard to see in daylight.", "attack power", 40, 4,
		[]grade{{62, "Rare", 130}, {301, "Epic", 480}},
		[]handover{{62, "", "Ilse Varn"}}},
	{"Greywater Signet", "The ring that seals the orders of Greywater.", "authority", 1, 1,
		[]grade{{74, "Unique", 10}},
		[]handover{{74, "", "Duke Arvend"}, {233, "Duke Arvend", "Ilse Varn"}, {356, "Ilse Varn", "Duke Arvend"}}},
	{"Redthorn Lance", "The last heirloom of the Hale family.", "attack power", 50, 19,
		[]grade{{96, "Rare", 190}, {279, "Epic", 450}},
		[]handover{{96, "", "Tobin Hale"}}},
	{"Stonehide Cleaver", "A blade of black stone taller than a child.", "attack power", 80, 77,
		[]grade{{131, "Epic", 390}},
		[]handover{{131, "", "Brakk"}, {279, "Brakk", "Tobin Hale"}, {362, "Tobin Hale", ""}}},
	{"Pilgrim's Lantern", "A lantern that burns without oil.", "healing", 90, 6,
		[]grade{{180, "Unique", 280}},
		[]handover{{180, "", "Sister Calla"}}},
	{"Cinder Compass", "A compass that points to the last fire lit.", "range", 60, 1,
		[]grade{{214, "Rare", 30}},
		[]handover{{214, "", "Mirel Quist"}, {305, "Mirel Quist", "Pell Ostrander"}}},
	{"Tideglass Orb", "A glass ball with weather inside.", "attack power", 110, 3,
		[]grade{{330, "Epic", 610}},
		[]handover{{330, "", "Nyssa Brell"}}},
	{"Cogwork Satchel", "A bag that is larger inside than out.", "capacity", 150, 9,
		[]grade{{410, "Unique", 500}},
		[]handover{{410, "", "Vess Orrin"}}},
}

// milestone is a lasting change that one chapter brings.
type milestone struct {
	chapter int
	who     string
	kind    string // the event type
	object  string
}

var milestones = []milestone{
	{38, lead, "class", "Smith of the Ninth Anvil"},
	{44, lead, "affiliation", "Ninth Anvil Guild"},
	{66, "Ilse Varn", "affiliation", "Oru Trading House"},
	{77, "Duke Arvend", "affiliation", "The Greywater Court"},
	{88, lead, "title", "Friend of Saltmere"},
	{93, "Garrick Dunmore", "title", "Unbroken"},
	{117, "Pell Ostrander", "affiliation", "Ninth Anvil Guild"},
	{158, "Tobin Hale", "title", "Lance of Vantry"},
	{182, "Sister Calla", "affiliation", "Order of the Pale Lamp"},
	{204, "Brakk", "affiliation", "Stonehide Clans"},
	{219, "Mirel Quist", "affiliation", "Oru Trading House"},
	{247, "Ilse Varn", "title", "Ghost of the Court"},
	{266, "Sister Calla", "title", "Lampbearer"},
	{310, "Tobin Hale", "affiliation", "The Greywater Court"},
	{344, "Nyssa Brell", "affiliation", "Ninth Anvil Guild"},
	{385, "Corvin Ashe", "title", "Hundredfold Victor"},
	{409, lead, "title", "Ashwalker"},
	{120, "Garrick Dunmore", "status", "takes a wound that will not fully heal"},
	{176, lead, "status", "awakens the ninth anvil"},
	{279, "Brakk", "status", "is bound by an oath not to raid Saltmere"},
	{318, "Sister Calla", "status", "loses the sight of one eye"},
	{398, "Duke Arvend", "status", "is stripped of his army"},
}

// ties are what somebody is to somebody else from a chapter on.
var ties = []struct {
	chapter        int
	who, to, label string
}{
	{33, "Pell Ostrander", lead, "friend"},
	{71, "Garrick Dunmore", lead, "teacher"},
	{99, "Tobin Hale", "Duke Arvend", "nephew"},
	{128, "Tobin Hale", lead, "rival"},
	{186, "Brakk", "Duke Arvend", "enemy"},
	{221, "Mirel Quist", lead, "partner"},
	{240, "Ilse Varn", "Duke Arvend", "agent"},
	{287, "Corvin Ashe", lead, "rival"},
	{335, "Nyssa Brell", "Mirel Quist", "sister"},
}

// quest is a task that one character has from one chapter to another.
type quest struct {
	name, about     string
	who, difficulty string
	from, until     int
	end             string // the sort of the event that ends it
}

var quests = []quest{
	{"The Cold Forge", "The harbour master asks for the old forge of Saltmere to be lit again.", lead, "B", 12, 38, "quest completed"},
	{"Bread for the Ford", "A miller asks for safe carts to Hollow Ford.", "Garrick Dunmore", "D", 52, 61, "quest failed"},
	{"The Ninth Hammer", "The guild asks for a hammer that no fire can soften.", lead, "S", 232, 0, ""},
}

// turns says what an event does to the tie that it states, by the sort of its
// wording. Any other sort of tie goes on.
var turns = map[string]string{
	"class gained": "gains", "title gained": "gains", "affiliation": "gains", "skill learned": "gains",
	"item obtained": "gains", "item given": "loses", "item lost": "loses",
	"quest given": "gains", "quest completed": "completes", "quest failed": "fails",
}

// labels say what the subject of an event is, by the type of the event.
var labels = map[string]string{"affiliation": "member", "comparison": "stronger", "status": "changed"}

// factions says what each faction is.
var factions = map[string]string{
	"Ninth Anvil Guild":      "A small guild of smiths.",
	"Oru Trading House":      "A merchant house with agents in every port.",
	"The Greywater Court":    "The nobles who govern around the duke.",
	"Order of the Pale Lamp": "A healing order with strict vows.",
	"Stonehide Clans":        "Hill clans that answer to a single chieftain.",
	"Saltmere Watch":         "The guards of a harbour town.",
}

type place struct {
	name  string
	first int
	about string
}

var places = []place{
	{"Saltmere", 1, "A harbour town that smells of brine."},
	{"Hollow Ford", 14, "A river crossing with a ruined toll house."},
	{"The Cinder Pass", 48, "A mountain road covered in old ash."},
	{"Greywater", 70, "A walled city on a slow river."},
	{"Glasswood", 128, "A forest of brittle white trees."},
	{"Vantry", 150, "A market city of many towers."},
	{"Kettle Deep", 225, "A mine that runs far below the hills."},
	{"Morrowfen", 300, "A marsh where paths move overnight."},
	{"The Pale Stair", 395, "Steps cut into a cliff above the sea."},
}

var (
	firstNames = []string{"Aldo", "Bettan", "Cai", "Dorrit", "Emric", "Fenna", "Gosse", "Hild", "Ivo", "Jorun", "Kasimir", "Liesel",
		"Mabon", "Neve", "Odo", "Petra", "Quill", "Rasmus", "Sunna", "Teague", "Ulla", "Verrin", "Wim", "Yrsa"}
	lastNames = []string{"Ambler", "Birk", "Corriday", "Dunlin", "Eskew", "Fallow", "Grist", "Hollin", "Ketter", "Lorne",
		"Mossby", "Nettle", "Pardoe", "Rushton", "Sallow", "Thrane", "Umber", "Wexley"}
	beastTraits = []string{"Ash", "Bog", "Brine", "Cinder", "Frost", "Gloom", "Iron", "Moss", "Rust", "Thorn"}
	beasts      = []string{"Hound", "Wyrm", "Boar", "Stalker", "Crab", "Harrier", "Golem", "Lurker"}
	unnamed     = []string{"the masked knight", "the toll keeper", "the one-armed peddler", "the hooded stranger", "the old ferrywoman",
		"the guild clerk", "the young sentry", "the scarred mercenary", "the blind fiddler", "the tall envoy"}
)

// line is a way to word an event. In both texts {s} stands for the subject,
// {o} for the object and {v} for a value.
type line struct{ summary, quote string }

var lines = map[string][]line{
	"level system": {
		{"{s} reaches level {v}.", "[{s} has reached level {v}.]"},
		{"{s} rises to level {v}.", "[Level up! {s} is now level {v}.]"},
		{"The system shows {s} at level {v}.", "[Name: {s}. Level: {v}.]"},
	},
	"level narration": {
		{"{s} is level {v}.", "By now {s} had reached level {v}. It showed in every step."},
		{"{s} stands at level {v}.", "{s} was level {v}, and knew it."},
	},
	"level speech": {
		{"Someone says that {s} is level {v}.", "\"{s}? Level {v}, if I am any judge,\" the man said."},
		{"A rumour puts {s} at level {v}.", "\"I heard {s} is level {v},\" she whispered."},
	},
	"level delta": {
		{"{s} gains {v} to level.", "[{s}'s level has risen by {v}.]"},
		{"{s} gets {v} levels from the fight.", "[Experience overflows. Level {v}.]"},
	},
	"window": {
		{"The status window of {s} lists new attributes.", "[{v}]"},
		{"{s} checks the attributes in the status window.", "{s} opened the window. [{v}]"},
	},
	"affinity": {
		{"The affinity between {s} and {o} is {v}.", "[Affinity with {o}: {v}.]"},
	},
	"class": {
		{"The class of {s} is {o}.", "{s} had not trained as {o} for nothing."},
		{"{s} is called by the class {o}.", "\"Leave it to the {o},\" they said, and {s} stepped up."},
	},
	"class gained": {
		{"{s} advances to the class {o}.", "[The class of {s} is now {o}.]"},
	},
	"title gained": {
		{"{s} gains the title {o}.", "[{s} has earned the title '{o}'.]"},
	},
	"tie": {
		{"{s} is the {v} of {o}.", "\"Didn't you know? {s} is the {v} of {o}.\""},
	},
	"affiliation": {
		{"{s} joins {o}.", "\"From today, {s} belongs to {o}.\""},
	},
	"status": {
		{"{s} {o}.", "From that day on, everyone knew that {s} {o}."},
	},
	"skill": {
		{"{s} uses {o}.", "{s} called out, \"{o}!\""},
		{"{s} fights with {o}.", "A moment later {o} flared around {s}."},
		{"{s} relies on {o}.", "{s} did not hesitate to use {o}."},
	},
	"skill learned": {
		{"{s} learns {o}.", "[{s} has learned {o}.]"},
	},
	"skill stat": {
		{"{o}'s {s} has these values.", "[{s}: {v}]"},
		{"The skill window of {o} describes {s}.", "The window for {o} read: [{s}: {v}]"},
	},
	"skill lore": {
		{"{s} is a skill of {v} rarity.", "[{s} is a {v} skill.]"},
	},
	"item": {
		{"{s} uses {o}.", "{s} raised {o} without a word."},
		{"{s} carries {o}.", "The weight of {o} was a comfort to {s}."},
		{"{s} has {o} ready.", "{s} checked {o} twice before moving on."},
	},
	"item obtained": {
		{"{s} obtains {o}.", "[{s} has acquired {o}.]"},
	},
	"item given": {
		{"{s} hands {o} over to someone else.", "\"It suits you better,\" said {s}, and let go of {o}."},
	},
	"item lost": {
		{"{s} loses {o}.", "{o} slipped from the grip of {s} and was gone."},
	},
	"item stat": {
		{"{s} has these values.", "[{s}: {v}]"},
		{"An appraisal shows the values of {s}.", "The appraisal of {s} appeared. [{v}]"},
	},
	"quest given": {
		{"{s} takes on the quest {o}.", "[{s} has accepted the quest '{o}'.]"},
	},
	"quest completed": {
		{"{s} completes the quest {o}.", "[{s} has completed the quest '{o}'.]"},
	},
	"quest failed": {
		{"{s} fails the quest {o}.", "[{s} has failed the quest '{o}'.]"},
	},
	"quest stat": {
		{"{s} has difficulty {v}.", "[{s}. Difficulty: {v}.]"},
	},
	"combat won": {
		{"{s} defeats {o}.", "{o} fell, and {s} was still standing."},
		{"{s} wins against {o} after a short fight.", "It was over quickly. {s} had beaten {o}."},
	},
	"combat lost": {
		{"{s} loses to {o}.", "{s} went down on one knee before {o}."},
	},
	"combat draw": {
		{"{s} and {o} fight to a draw.", "Neither {s} nor {o} could claim the fight."},
	},
	"combat unresolved": {
		{"The fight of {s} against {o} is not over.", "{s} and {o} were still circling when the bell rang."},
	},
	"comparison": {
		{"{s} is judged stronger than {o}.", "\"In a fair fight I would bet on {s} over {o}.\""},
		{"{s} is said to be faster than {o}.", "{o} was quick, but {s} was quicker."},
		{"{s} is ranked above {o}.", "Everyone at the table put {s} above {o}."},
	},
	"lore place": {
		{"{s} has its own rules after dark.", "Nobody in {s} opened a door after the second bell."},
		{"{s} is older than the kingdom.", "The stones of {s} were laid before there was any king."},
		{"Travel to {s} is dangerous this season.", "The roads around {s} were never safe in the wet months."},
	},
	"lore faction": {
		{"{s} is taking in new members.", "A notice said that {s} was looking for able hands."},
		{"{s} holds great influence.", "Little was traded or decided without {s} hearing of it."},
	},
	"past": {
		{"{s} once failed a trial in {o}.", "Years ago, {s} had failed a trial in {o}. It still stung."},
		{"{s} passed through {o} long ago.", "{s} remembered walking through {o} as a stranger."},
	},
	"hypothetical": {
		{"{s} plans to visit {o}.", "\"One day I will go to {o},\" said {s}."},
		{"{s} might be needed in {o}.", "If {o} fell, {s} would have to answer for it."},
	},
	"trance": {
		{"In the Forge Trance, {s} has {v} strength.", "[Forge Trance: {s}'s strength is {v} while the trance lasts.]"},
	},
	"vigil": {
		{"During the Dawn Vigil, {s} serves as {o}.", "Until sunrise the vigil made {s} a {o}."},
	},
}
