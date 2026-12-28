package scoreboard

import (
	"fmt"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	fileObjectives = "Objectives"
	fileScores     = "PlayerScores"
	fileSlots      = "DisplaySlots"
	fileTeams      = "Teams"
	formatKind     = "type"
)

var (
	tagWords       = [...]string{Always: "always", Never: "never", Others: "hideForOtherTeams", Own: "hideForOwnTeam"}
	collisionWords = [...]string{Always: "always", Never: "never", Others: "pushOtherTeams", Own: "pushOwnTeam"}
)

// Words are how commands and files name who sees the name tags or the deaths of a team, and CollisionWords whom it pushes.
func Words() []string          { return tagWords[:] }
func CollisionWords() []string { return collisionWords[:] }

func relation(words []string, c *nbt.Compound, name string) Relation {
	word, _ := c.String(name)
	return Relation(max(slices.Index(words, word), 0))
}

// String names a slot like commands and files do.
func (s Slot) String() string {
	switch s {
	case List:
		return "list"
	case Sidebar:
		return "sidebar"
	case BelowName:
		return "below_name"
	}
	return "sidebar.team." + Colors[s-BelowName-1]
}

// ParseSlot reads the name of a slot.
func ParseSlot(name string) (Slot, bool) {
	for s := range Slots {
		if s.String() == name {
			return s, true
		}
	}
	return 0, false
}

// Load reads the saved form of a board. Entries that make no sense are left out and named.
func Load(w Watcher, c *nbt.Compound) (b *Board, broken []error) {
	b = New(w)
	b.rest = c
	for _, saved := range compounds(c, fileObjectives) {
		if err := b.loadObjective(saved); err != nil {
			broken = append(broken, err)
		}
	}
	for _, saved := range compounds(c, fileScores) {
		if err := b.loadScore(saved); err != nil {
			broken = append(broken, err)
		}
	}
	for _, saved := range compounds(c, fileTeams) {
		if err := b.loadTeam(saved); err != nil {
			broken = append(broken, err)
		}
	}
	slots, _ := c.Compound(fileSlots)
	for name, v := range slots.All() {
		s, known := ParseSlot(name)
		of, _ := v.(string)
		o := b.Objective(of)
		if !known || o == nil {
			broken = append(broken, fmt.Errorf("the slot %q with the objective %q", name, of))
			continue
		}
		b.slots[s] = o
		o.shown++
	}
	return b, broken
}

func compounds(c *nbt.Compound, name string) (found []*nbt.Compound) {
	list, _ := c.List(name)
	if list == nil {
		return nil
	}
	for _, v := range list.Items {
		if x, ok := v.(*nbt.Compound); ok {
			found = append(found, x)
		}
	}
	return found
}

func textIn(c *nbt.Compound, name, usual string) text.Text {
	switch v, _ := c.Get(name); v := v.(type) {
	case string, *nbt.Compound:
		return text.Text{Value: v}
	}
	return text.Plain(usual)
}

func optionalText(c *nbt.Compound, name string) *text.Text {
	if !c.Has(name) {
		return nil
	}
	t := textIn(c, name, "")
	return &t
}

func (b *Board) loadObjective(c *nbt.Compound) error {
	name, _ := c.String("Name")
	word, ok := c.String("CriteriaName")
	if !ok {
		word = string(Dummy)
	}
	criterion, known := ParseCriterion(word)
	if !known {
		return fmt.Errorf("the objective %q with the criterion %q", name, word)
	}
	look, _ := c.String("RenderType")
	updates, _ := c.Bool("display_auto_update")
	format, _ := c.Compound("format")
	if b.Add(Objective{Name: name, Criterion: criterion, Title: textIn(c, "DisplayName", name), Hearts: look == "hearts", Updates: updates,
		Format: format, rest: c}) == nil {
		return fmt.Errorf("a second objective %q", name)
	}
	return nil
}

func (b *Board) loadScore(c *nbt.Compound) error {
	owner, _ := c.String("Name")
	of, _ := c.String("Objective")
	o := b.Objective(of)
	if o == nil {
		return fmt.Errorf("a score of %q for the objective %q", owner, of)
	}
	value, _ := c.Int32("Score")
	locked, _ := c.Bool("Locked")
	format, _ := c.Compound("format")
	o.scores[owner] = &Score{Value: value, Open: !locked, Shown: optionalText(c, "display"), Format: format}
	return nil
}

func (b *Board) loadTeam(c *nbt.Compound) error {
	name, _ := c.String("Name")
	if b.Team(name) != nil {
		return fmt.Errorf("a second team %q", name)
	}
	t := newTeam(name)
	t.rest = c
	t.Title, t.Prefix, t.Suffix = textIn(c, "DisplayName", name), textIn(c, "MemberNamePrefix", ""), textIn(c, "MemberNameSuffix", "")
	if color, ok := c.String("TeamColor"); ok {
		t.Color = int8(slices.Index(Colors[:], color)) // -1 for the old name of no colour
	}
	if v, ok := c.Bool("AllowFriendlyFire"); ok {
		t.FriendlyFire = v
	}
	if v, ok := c.Bool("SeeFriendlyInvisibles"); ok {
		t.SeeInvisible = v
	}
	t.Tags, t.Deaths = relation(tagWords[:], c, "NameTagVisibility"), relation(tagWords[:], c, "DeathMessageVisibility")
	t.Collision = relation(collisionWords[:], c, "CollisionRule")
	b.enlist(t)
	if members, _ := c.List("Players"); members != nil {
		for _, v := range members.Items {
			if member, ok := v.(string); ok && b.membership[member] == nil {
				b.membership[member] = t
				t.members = append(t.members, member)
			}
		}
	}
	return nil
}

// Save returns the form of files, with everything that Load did not understand.
func (b *Board) Save() *nbt.Compound {
	c := again(b.rest)
	objectives, scores, teams := nbt.NewList(nbt.CompoundKind), nbt.NewList(nbt.CompoundKind), nbt.NewList(nbt.CompoundKind)
	for _, o := range b.objectives {
		objectives.Append(o.save())
		for _, owner := range o.Owners() {
			scores.Append(o.scores[owner].save(owner, o.Name))
		}
	}
	for _, t := range b.teams {
		teams.Append(t.save())
	}
	slots := nbt.NewCompound()
	for s, o := range b.slots {
		if o != nil {
			slots.Put(Slot(s).String(), o.Name)
		}
	}
	return c.Put(fileObjectives, objectives).Put(fileScores, scores).Put(fileSlots, slots).Put(fileTeams, teams)
}

func again(c *nbt.Compound) *nbt.Compound {
	if c == nil {
		return nbt.NewCompound()
	}
	return c.Clone()
}

func written(t text.Text) any {
	if t.Value == nil {
		return ""
	}
	return t.Value
}

func putFormat(c, format *nbt.Compound) {
	if format == nil {
		c.Delete("format")
	} else {
		c.Put("format", format)
	}
}

func (o *Objective) save() *nbt.Compound {
	look := "integer"
	if o.Hearts {
		look = "hearts"
	}
	c := again(o.rest).Put("Name", o.Name).Put("CriteriaName", o.Criterion.String()).Put("DisplayName", written(o.Title)).Put("RenderType", look).
		PutBool("display_auto_update", o.Updates)
	putFormat(c, o.Format)
	return c
}

func (s *Score) save(owner, objective string) *nbt.Compound {
	c := nbt.NewCompound().Put("Name", owner).Put("Objective", objective).Put("Score", s.Value).PutBool("Locked", !s.Open)
	if s.Shown != nil {
		c.Put("display", written(*s.Shown))
	}
	putFormat(c, s.Format)
	return c
}

func (t *Team) save() *nbt.Compound {
	members := nbt.NewList(nbt.String)
	for _, name := range t.members {
		members.Append(name)
	}
	c := again(t.rest).Put("Name", t.Name).Put("DisplayName", written(t.Title)).Put("MemberNamePrefix", written(t.Prefix)).Put("MemberNameSuffix", written(t.Suffix)).
		PutBool("AllowFriendlyFire", t.FriendlyFire).PutBool("SeeFriendlyInvisibles", t.SeeInvisible).
		Put("NameTagVisibility", tagWords[t.Tags]).Put("DeathMessageVisibility", tagWords[t.Deaths]).Put("CollisionRule", collisionWords[t.Collision]).
		Put("Players", members)
	if t.Color == Colorless {
		c.Delete("TeamColor")
	} else {
		c.Put("TeamColor", Colors[t.Color])
	}
	return c
}

// CheckFormat reports what is wrong with the format of a number, which clients would not understand.
func CheckFormat(c *nbt.Compound) error {
	switch kind, _ := c.String(formatKind); kind {
	case "blank", "minecraft:blank", "styled", "minecraft:styled":
		return nil
	case "fixed", "minecraft:fixed":
		switch v, _ := c.Get("value"); v.(type) {
		case string, *nbt.Compound:
			return nil
		}
		return fmt.Errorf("a fixed number needs a text as its value")
	default:
		return fmt.Errorf("no format of numbers has the type %q", kind)
	}
}
