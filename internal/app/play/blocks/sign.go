package blocks

import (
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// signData is what stands on a sign. Everything stays in the saved form, because plugins and commands use it like that.
type signData struct {
	sides  [2]*nbt.Compound // front and back
	waxed  bool
	rights bool // an operator allows it what only operators may do
	mute   bool // clicks do nothing
}

var signSides = [2]string{"front_text", "back_text"}

// signRights is the field of signs that may run commands. Versions without it let all signs do so.
const signRights = "allow_op_features"

// signItems reports whether the version keeps the text of signs in components of their items. Such versions have signRights, too.
func (b *Blocks) signItems() bool { return b.known.signText != registry.None }

func newSign(l *level, _ pos, _ state) entityData { return readSign(l.b, nbt.NewCompound()) }

func readSign(b *Blocks, saved *nbt.Compound) entityData {
	d := &signData{}
	d.waxed, _ = saved.Bool("is_waxed")
	if b.signItems() {
		said := false
		d.rights, said = saved.Bool(signRights)
		d.mute = !d.rights && (said || b.env.SignsAsk)
	}
	for i, name := range signSides {
		blank := written([4]text.Text{})
		side, ok := saved.Compound(name)
		if !ok {
			side = blank
		}
		if lines, _ := side.List("messages"); lines.Len() != 4 {
			side.Delete("messages")
		}
		for field, v := range blank.All() {
			if !side.Has(field) {
				side.Put(field, v)
			}
		}
		d.sides[i] = side
	}
	return d
}

// written returns a side with black lines.
func written(lines [4]text.Text) *nbt.Compound {
	all := make([]any, len(lines))
	for i, line := range lines {
		if all[i] = line.Value; line.Value == nil {
			all[i] = ""
		}
	}
	return nbt.NewCompound().Put("messages", uniform(all, nil)).Put("color", "black").PutBool("has_glowing_text", false)
}

// uniform makes a list of texts, after change had its say. A list holds one kind of values.
func uniform(lines []any, change func(any) any) *nbt.List {
	all, plain := make([]any, len(lines)), true
	for i, line := range lines {
		if all[i] = line; change != nil {
			all[i] = change(nbt.Unwrap(line))
		}
		_, ok := all[i].(string)
		plain = plain && ok
	}
	list := &nbt.List{}
	for _, line := range all {
		switch line.(type) {
		case string:
			if !plain {
				line = nbt.NewCompound().Put("text", line)
			}
		case *nbt.Compound:
		default:
			line = nbt.NewCompound().Put("", line)
		}
		list.Append(line)
	}
	return list
}

// Unwritten reports whether a side of a sign is as it is on a new one.
func Unwritten(side *nbt.Compound) bool {
	color, _ := side.String("color")
	glows, _ := side.Bool("has_glowing_text")
	return blank(side) && (color == "" || color == "black") && !glows
}

// typed reports whether a line begins with plain words. Nobody can write over a side that has other ones.
func typed(line any) bool {
	switch line := nbt.Unwrap(line).(type) {
	case string:
		return true
	case *nbt.List:
		return line.Len() > 0 && typed(line.Items[0])
	case *nbt.Compound:
		return line.Has("text")
	}
	return false
}

func editable(side *nbt.Compound) bool {
	lines, ok := side.List("messages")
	return !ok || !slices.ContainsFunc(lines.Items, func(line any) bool { return !typed(line) })
}

func (d *signData) Save(into *nbt.Compound) {
	for i, name := range signSides {
		into.Put(name, d.sides[i])
	}
	into.PutBool("is_waxed", d.waxed)
}

// fresh reports whether nobody has written on a sign or waxed it.
func (d *signData) fresh() bool { return !d.waxed && Unwritten(d.sides[0]) && Unwritten(d.sides[1]) }

func (d *signData) ClientData() *nbt.Compound {
	c := nbt.NewCompound()
	if d.Save(c); d.rights {
		c.PutBool(signRights, true)
	}
	return c
}

func (d *signData) side(front bool) *nbt.Compound {
	if front {
		return d.sides[0]
	}
	return d.sides[1]
}

func (l *level) signAt(p pos) *signData {
	if e := l.entity(p); e != nil {
		d, _ := e.Data.(*signData)
		return d
	}
	return nil
}

const (
	signBehind = 0.4375 // how far behind the middle of its block the plate of a wall sign is
	signPlane  = 1e-7   // who is no farther from it is in the plane of a sign
)

// facingFront reports whether somebody stands before the front of a sign. In its plane that is the front too, but for two sides.
func (l *level) facingFront(p pos, s state, who geom.Vec3) bool {
	t := l.b.table
	way := block.Toward(t.Facing(s))
	if t.Has(s, block.Rotation) {
		way = block.Gazing(geom.Rot{Yaw: float32(t.Get(s, block.Rotation)) * 22.5})
	}
	at := block.Middle(p)
	if l.b.data.BlockOf(s).Class == "WallSignBlock" {
		at.X, at.Z = at.X-signBehind*way.X, at.Z-signBehind*way.Z
	}
	x, z := who.X-at.X, who.Z-at.Z
	if ahead := x*way.X + z*way.Z; math.Abs(ahead) > signPlane {
		return ahead > 0
	}
	west, north := way.X < signPlane-1, way.Z < signPlane-1
	return !(west && z > 0 || north && x < 0 && l.kind(s).is(onWallForm))
}

// Why somebody gets to write on a sign, in the words of the plugin API.
const signPlaced, signClicked, signByPlugin = "PLACE", "INTERACT", "PLUGIN"

func followSign(l *level, p pos, s state, c *placing) {
	if d := l.signAt(p); d != nil && c.by != nil && l.hosts(c.by) {
		if opens := !d.waxed && editable(d.sides[0]); !opens || !l.b.signItems() && !d.fresh() {
			return
		}
		if !l.b.env.Listener.Signing(c.by, l.place(p, s), true, signPlaced) || l.signAt(p) != d {
			return
		}
		l.lend(p, c.by.Body().UUID)
		c.by.Open(l.place(p, s), Window{Kind: SignText, Front: true})
	}
}

// clicks returns what the lines of a side do when somebody clicks on them.
func clicks(side *nbt.Compound) (list []*nbt.Compound) {
	lines, _ := side.List("messages")
	if lines == nil {
		return nil
	}
	for _, line := range lines.Items {
		if line, ok := line.(*nbt.Compound); ok {
			click, _ := line.Compound("click_event")
			switch action, _ := click.String("action"); action {
			case "run_command", "show_dialog", "custom": // the client does all others
				list = append(list, click)
			}
		}
	}
	return list
}

// runSign does what the side of a sign says that a player looks at. It reports false when that is nothing.
func (l *level) runSign(p pos, s state, d *signData, c *Click) bool {
	front := l.facingFront(p, s, c.By.Body().Body.Pos)
	list := clicks(d.side(front))
	if d.mute && len(list) > 0 {
		c.By.Send(&out.SystemChat{Text: text.Text{Value: nbt.NewCompound().Put("translate", "sign.click_actions_disabled").Put("color", "red")}, ActionBar: true})
		return true
	}
	if l.b.env.Signs == nil {
		return false
	}
	for _, click := range list {
		l.b.env.Signs(c.By, l.place(p, s), front, click)
	}
	return len(list) > 0
}

func useSign(l *level, p pos, s state, c *Click) result {
	d := l.signAt(p)
	if d == nil {
		return passed
	}
	followed := l.runSign(p, s, d, c)
	if l.signAt(p) != d {
		return done
	}
	if d.waxed {
		sound := l.b.sounds.SignWaxFail
		if strings.Contains(l.b.data.BlockOf(s).Class, "Hanging") {
			sound = l.b.sounds.HangingWaxFail
		}
		l.sound(p, sound, 1, 1, 0)
	}
	if followed {
		return done
	}
	if d.waxed {
		l.waves(c)
		return refused
	}
	front := l.facingFront(p, s, c.By.Body().Body.Pos)
	if !c.By.Builds(p, s) || !editable(d.side(front)) {
		return passed
	}
	if other := l.writer(p); other != (entity.UUID{}) && other != c.By.Body().UUID {
		return refused
	}
	if !l.b.env.Listener.Signing(c.By, l.place(p, s), front, signClicked) || l.signAt(p) != d {
		return refused
	}
	l.lend(p, c.By.Body().UUID)
	l.waves(c)
	c.By.Open(l.place(p, s), Window{Kind: SignText, Front: front})
	return done
}

// The pen of a sign belongs to whoever may write on it now, until that one has written or gets too far away.

// signPen is the field by which plugins lend it. It is not saved.
const signPen = "allowed_editor"

func (l *level) lend(p pos, to entity.UUID) {
	if l.pens == nil {
		l.pens = map[pos]entity.UUID{}
	}
	l.pens[p] = to
}

// writer returns who has the pen of a sign, or nobody.
func (l *level) writer(p pos) entity.UUID {
	who, lent := l.pens[p]
	if lent && !l.near(who, p) {
		delete(l.pens, p)
		return entity.UUID{}
	}
	return who
}

// takePens takes the pens of all who have gone away.
func (l *level) takePens() {
	for p := range l.pens {
		l.writer(p)
	}
}

// penned takes the pen out of the data that a plugin has for a sign.
func (l *level) penned(p pos, data *nbt.Compound) *nbt.Compound {
	name, ok := data.String(signPen)
	if !ok || l.signAt(p) == nil {
		return data
	}
	who, _ := entity.ParseUUID(name)
	l.b.Lend(l.Level, p, who)
	data = data.Clone()
	data.Delete(signPen)
	return data
}

const penReach = 4 // blocks farther than one that the writer can click

// near tells whether a writer is still close to the sign.
func (l *level) near(who entity.UUID, p pos) bool {
	e := l.Ents.ByUUID(who)
	if e == nil {
		return false
	}
	by := l.b.env.Beings.PlayerOf(e)
	return by != nil && within(by, p, penReach)
}

func useSignWith(l *level, p pos, s state, c *Click) result {
	d := l.signAt(p)
	if d == nil || d.waxed || !c.By.Builds(p, s) {
		return passed
	}
	side := d.side(l.facingFront(p, s, c.By.Body().Body.Pos))
	info, k := &l.b.data.Items[c.Stack.Item], &l.b.known
	glowing, _ := side.Bool("has_glowing_text")
	switch {
	case c.Stack.Item == k.honeycomb:
		d.waxed = true
		l.happen(p, "PARTICLES_AND_SOUND_WAX_ON", 0, 0)
		if _, silent := l.b.data.LevelEvents["PARTICLES_WAX_ON"]; silent {
			l.happen(p, "PARTICLES_WAX_ON", 0, 0)
			l.sound(p, l.b.sounds.Wax, 1, 1, 0)
		}
	case c.Stack.Item != k.glowInk && c.Stack.Item != k.ink && info.Dye == registry.None, blank(side):
		return passed
	case c.Stack.Item == k.glowInk && !glowing:
		side.PutBool("has_glowing_text", true)
		l.sound(p, l.b.sounds.GlowInk, 1, 1, 0)
	case c.Stack.Item == k.ink && glowing:
		side.PutBool("has_glowing_text", false)
		l.sound(p, l.b.sounds.Ink, 1, 1, 0)
	case info.Dye != registry.None && int(info.Dye) < len(l.b.dyes):
		if now, _ := side.String("color"); now == l.b.dyes[info.Dye] {
			return passed
		}
		side.Put("color", l.b.dyes[info.Dye])
		l.sound(p, l.b.sounds.Dye, 1, 1, 0)
	default:
		return passed
	}
	l.spend(c)
	l.refresh(p)
	return done
}

// blank reports whether a side has nothing that ink or dye could change.
func blank(side *nbt.Compound) bool {
	lines, _ := side.List("messages")
	if lines == nil {
		return true
	}
	for _, line := range lines.Items {
		if c, ok := line.(*nbt.Compound); ok && c.Len() == 1 {
			line, _ = c.Get("text")
		}
		if line != "" {
			return false
		}
	}
	return true
}

// plainLine leaves out what nobody can type: control characters, and the codes that would colour the text.
func plainLine(line string) string {
	var kept strings.Builder
	code := false
	for _, r := range line {
		switch {
		case code && strings.ContainsRune("0123456789abcdefklmnorxABCDEFKLMNORX", r):
			code = false
		case r == '§':
			code = true
		case r >= ' ' && r != 0x7F:
			code = false
			kept.WriteRune(r)
		}
	}
	return kept.String()
}

const longestLine = 384

// Write puts the text of a player on a sign.
func (b *Blocks) Write(p Player, m *in.SignText) {
	l := b.of(p.Level())
	d := l.signAt(m.Pos)
	if d == nil || d.waxed || l.writer(m.Pos) != p.Body().UUID {
		return
	}
	delete(l.pens, m.Pos)
	var lines [4]text.Text
	for i, line := range m.Lines {
		if len(line) > longestLine {
			return
		}
		lines[i].Value = plainLine(line)
	}
	s := l.get(m.Pos)
	if !b.env.Listener.Writing(p, l.place(m.Pos, s), m.Front, &lines) || l.signAt(m.Pos) != d {
		l.refresh(m.Pos)
		return
	}
	side := 1
	if m.Front {
		side = 0
	}
	text := written(lines)
	for _, keep := range [...]string{"color", "has_glowing_text"} {
		if v, ok := d.sides[side].Get(keep); ok {
			text.Put(keep, v)
		}
	}
	d.sides[side] = text
	l.refresh(m.Pos)
}
