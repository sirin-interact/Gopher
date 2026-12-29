package blocks

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/app/in"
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
	writer entity.ID // who may write on it now
}

var signSides = [2]string{"front_text", "back_text"}

func newSign(*level, pos, state) entityData {
	return &signData{sides: [2]*nbt.Compound{written([4]text.Text{}), written([4]text.Text{})}}
}

func readSign(_ *Blocks, saved *nbt.Compound) entityData {
	d := &signData{}
	d.waxed, _ = saved.Bool("is_waxed")
	for i, name := range signSides {
		if side, ok := saved.Compound(name); ok {
			d.sides[i] = side
		} else {
			d.sides[i] = written([4]text.Text{})
		}
	}
	return d
}

// written returns a side with black lines.
func written(lines [4]text.Text) *nbt.Compound {
	plain := true
	for i := range lines {
		if lines[i].Value == nil {
			lines[i].Value = ""
		}
		_, ok := lines[i].Value.(string)
		plain = plain && ok
	}
	list := &nbt.List{}
	for _, line := range lines {
		if word, ok := line.Value.(string); ok && !plain {
			line.Value = nbt.NewCompound().Put("text", word) // a list holds one kind of values
		}
		list.Append(line.Value)
	}
	return nbt.NewCompound().Put("messages", list).Put("color", "black").PutBool("has_glowing_text", false)
}

func (d *signData) Save(into *nbt.Compound) {
	for i, name := range signSides {
		into.Put(name, d.sides[i])
	}
	into.PutBool("is_waxed", d.waxed)
}

func (d *signData) ClientData() *nbt.Compound {
	c := nbt.NewCompound()
	d.Save(c)
	return c
}

func (l *level) signAt(p pos) *signData {
	if e := l.entity(p); e != nil {
		d, _ := e.Data.(*signData)
		return d
	}
	return nil
}

// facingFront reports whether somebody stands before the front of a sign.
func (l *level) facingFront(p pos, s state, who geom.Vec3) bool {
	t := l.b.table
	way := block.Toward(t.Facing(s))
	if t.Has(s, block.Rotation) {
		way = block.Gazing(geom.Rot{Yaw: float32(t.Get(s, block.Rotation)) * 22.5})
	}
	at := block.Middle(p)
	return (who.X-at.X)*way.X+(who.Z-at.Z)*way.Z >= 0
}

// Why somebody gets to write on a sign, in the words of the plugin API.
const signPlaced, signClicked, signByPlugin = "PLACE", "INTERACT", "PLUGIN"

func followSign(l *level, p pos, s state, c *placing) {
	if d := l.signAt(p); d != nil && c.by != nil {
		if !l.b.env.Listener.Signing(c.by, l.place(p, s), true, signPlaced) || l.signAt(p) != d {
			return
		}
		d.writer = c.by.Body().ID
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
			if click, ok := line.Compound("click_event"); ok {
				list = append(list, click)
			}
		}
	}
	return list
}

// runSign does what the side of a sign says that a player looks at. It reports false when that is nothing.
func (l *level) runSign(p pos, s state, d *signData, c *Click) bool {
	if l.b.env.Signs == nil {
		return false
	}
	front, side := l.facingFront(p, s, c.By.Body().Body.Pos), d.sides[1]
	if front {
		side = d.sides[0]
	}
	list := clicks(side)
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
		return refused
	}
	if !c.By.Builds(p, s) {
		return passed
	}
	if other := l.Ents.ByID(d.writer); d.writer != 0 && d.writer != c.By.Body().ID && other != nil && l.near(other, p) {
		return refused
	}
	front := l.facingFront(p, s, c.By.Body().Body.Pos)
	if !l.b.env.Listener.Signing(c.By, l.place(p, s), front, signClicked) || l.signAt(p) != d {
		return refused
	}
	d.writer = c.By.Body().ID
	c.By.Open(l.place(p, s), Window{Kind: SignText, Front: front})
	return done
}

// near tells whether a writer is still close to the sign.
func (l *level) near(e being, p pos) bool {
	const reach = 8
	at, mid := e.Body.Pos, block.Middle(p)
	return squared(at.X-mid.X, at.Y-mid.Y, at.Z-mid.Z) <= reach*reach
}

func useSignWith(l *level, p pos, s state, c *Click) result {
	d := l.signAt(p)
	if d == nil || d.waxed || !c.By.Builds(p, s) {
		return passed
	}
	side := d.sides[1]
	if l.facingFront(p, s, c.By.Body().Body.Pos) {
		side = d.sides[0]
	}
	info, k := &l.b.data.Items[c.Stack.Item], &l.b.known
	glowing, _ := side.Bool("has_glowing_text")
	switch {
	case l.b.env.Items.Transformer(c.Stack) == "honeycomb":
		d.waxed = true
		l.happen(p, "PARTICLES_WAX_ON", 0, 0)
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
	if d == nil || d.waxed || d.writer != p.Body().ID || !b.inReach(p, m.Pos) {
		return
	}
	d.writer = 0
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
