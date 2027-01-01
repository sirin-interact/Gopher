package cmds

import (
	"strconv"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	deepestText = 64      // texts inside of each other whose parts are replaced
	mostParts   = 1 << 13 // of one text that are looked at, because data may hold several texts that stand for the same data
)

// reading replaces the parts of texts that stand for names, scores and data.
type reading struct {
	c      *Commands
	src    *Source
	reader *entity.Entity // who will see it, nil for nobody in particular
	whole  map[any]any    // texts that are the same for every reader
	own    bool           // the present one is not
	blind  bool           // selectors stay as they are
	depth  int
	parts  int
}

func (c *Commands) reading(src *Source) *reading { return &reading{c: c, src: src} }

func (c *Commands) resolved(src *Source, t text.Text) text.Text { return c.reading(src).text(t, nil) }

// Resolve replaces what stands for something in a text of a datapack, with an entity as @s that may be nil.
func (c *Commands) Resolve(t any, as *entity.Entity, l *tick.Level) any {
	src := &Source{Sender: narrator{}, Body: as, Level: l, mute: true}
	if as != nil {
		src.Pos, src.Rot = as.Body.Pos, as.Body.Rot
		if p, ok := c.env.Players.Of(as); ok {
			src.Player = p
		}
	}
	return c.reading(src).text(text.Text{Value: t}, as).Value
}

// longestPage is how many letters a page of a book may have as JSON.
const longestPage = 32767

// TextAt does what Resolve does for a text at a place, such as on a sign.
func (c *Commands) TextAt(l *tick.Level, at geom.BlockPos, t any) any {
	return c.resolved(placeSource(l, at), text.Text{Value: t}).Value
}

func placeSource(l *tick.Level, at geom.BlockPos) *Source {
	return &Source{Sender: narrator{}, Level: l, Pos: block.Middle(at), mute: true}
}

// Book fills in the names, scores and data in a written book for the player who opens it. It is false when there is nothing to do.
func (c *Commands) Book(p Player, l *tick.Level, book *nbt.Compound) (*nbt.Compound, bool) {
	src := PlayerSource(p, l)
	src.Sender, src.mute = narrator{}, true
	return c.bookFor(src, p.Body(), book)
}

// BookAt does what Book does for a book at a place, such as on a lectern. Nobody is @s there.
func (c *Commands) BookAt(l *tick.Level, at geom.BlockPos, book *nbt.Compound) (*nbt.Compound, bool) {
	return c.bookFor(placeSource(l, at), nil, book)
}

func (c *Commands) bookFor(src *Source, reader *entity.Entity, book *nbt.Compound) (*nbt.Compound, bool) {
	if done, _ := book.Bool("resolved"); done || book == nil {
		return book, false
	}
	now := book.Clone()
	now.PutBool("resolved", true)
	pages, _ := now.List("pages")
	r := c.reading(src)
	r.blind = !c.env.BookSelectors
	all, _ := command.Elements(pages)
	filled := &nbt.List{}
	for _, page := range all {
		about, _ := page.(*nbt.Compound)
		if !about.Has("raw") {
			about = nbt.NewCompound().Put("raw", page)
		}
		full := nbt.NewCompound()
		for _, part := range [...]string{"raw", "filtered"} { // the second is for those who want no bad words
			if t, ok := about.Get(part); ok {
				said := r.text(text.Text{Value: t}, reader).Value
				if len(nbt.Format(said)) > longestPage {
					return now, true
				}
				full.Put(part, said)
			}
		}
		filled.Append(full)
	}
	if filled.Len() > 0 {
		now.Put("pages", filled)
	}
	return now, true
}

// narrator asks for a text that is not part of a command.
type narrator struct{}

func (narrator) May(int, string) bool { return true }
func (narrator) Name() text.Text      { return text.Plain("Server") }
func (narrator) Send(text.Text)       {}

func (r *reading) text(t text.Text, reader *entity.Entity) text.Text {
	c, ok := t.Value.(*nbt.Compound)
	if ok && r.whole[c] != nil {
		return text.Text{Value: r.whole[c]}
	}
	r.reader, r.own, r.parts = reader, false, 0
	v := r.part(t.Value)
	if ok && !r.own {
		if r.whole == nil {
			r.whole = map[any]any{}
		}
		r.whole[c] = v
	}
	return text.Text{Value: v}
}

func (r *reading) part(v any) any {
	if r.parts++; r.depth >= deepestText || r.parts > mostParts {
		return v
	}
	r.depth++
	defer func() { r.depth-- }()
	switch v := v.(type) {
	case *nbt.List:
		list := &nbt.List{}
		for _, part := range v.Items {
			list.Append(r.part(part))
		}
		return list
	case *nbt.Compound:
		if inner := nbt.Unwrap(v); inner != any(v) {
			if part := r.part(inner); part != nil {
				return nbt.NewCompound().Put("", part)
			}
		}
		n := v.Clone()
		switch {
		case n.Has("selector"):
			if r.blind {
				return v
			}
			r.names(n)
		case n.Has("score"):
			r.score(n)
		case n.Has("nbt"):
			r.data(n)
		}
		for _, name := range []string{"extra", "with"} {
			if parts, ok := n.List(name); ok {
				n.Put(name, r.part(parts))
			}
		}
		for _, name := range [...]string{"hover_event", "hoverEvent"} {
			hover, ok := n.Compound(name)
			if action, _ := hover.String("action"); !ok || action != "show_text" {
				continue
			}
			for _, field := range [...]string{"value", "contents"} {
				if said, ok := hover.Get(field); ok {
					hover.Put(field, r.part(said))
				}
			}
		}
		return n
	}
	return v
}

// separated puts texts in the place of a part, with the separator of the part or a grey comma between them. A single text gets the
// style of the part.
func (r *reading) separated(n *nbt.Compound, parts []any, field string) {
	n.Delete(field)
	between, own := n.Get("separator")
	if between = r.part(between); !own {
		between = nbt.NewCompound().Put("text", ", ").Put("color", "gray")
	}
	n.Delete("separator")
	list := &nbt.List{}
	add := func(v any) {
		if _, ok := v.(*nbt.Compound); !ok {
			v = wrap(text.Text{Value: v})
		}
		list.Append(v)
	}
	if len(parts) == 1 {
		only, ok := parts[0].(*nbt.Compound)
		if !ok {
			only = wrap(text.Text{Value: parts[0]})
		}
		if more, ok := only.List("extra"); ok {
			for _, v := range more.Items {
				list.Append(v)
			}
		}
		for k, v := range only.All() {
			if k != "extra" && !n.Has(k) {
				n.Put(k, v)
			}
		}
		parts = nil
	} else {
		n.Put("text", "")
	}
	for i, part := range parts {
		if i > 0 {
			add(between)
		}
		add(part)
	}
	if extra, ok := n.List("extra"); ok {
		more, _ := command.Elements(extra)
		for _, v := range more {
			add(r.part(v))
		}
		n.Delete("extra")
	}
	if list.Len() > 0 {
		n.Put("extra", list)
	}
}

func (r *reading) names(n *nbt.Compound) {
	written, _ := n.String("selector")
	var parts []any
	if who, ok := command.ReadSelector(r.c.env.Data, written, r.src); ok && r.c.env.Entities != nil {
		for _, e := range r.c.search(r.src, who).run(r.src) {
			parts = append(parts, r.c.nameOf(e).Value)
		}
	}
	r.separated(n, parts, "selector")
}

// owner returns under which name somebody has scores. It is false when a selector finds several.
func (r *reading) owner(name string) (e *entity.Entity, holder string, ok bool) {
	if name == "*" {
		r.own = true
		return r.reader, name, true
	}
	who, ok := command.ReadSelector(r.c.env.Data, name, r.src)
	if !ok || r.c.env.Entities == nil {
		return nil, name, true
	}
	switch found := r.c.search(r.src, who).run(r.src); len(found) {
	case 0:
		return nil, name, true
	case 1:
		return found[0], name, true
	}
	return nil, "", false
}

func (r *reading) score(n *nbt.Compound) {
	about, _ := n.Compound("score")
	objective, _ := about.String("objective")
	name, _ := about.String("name")
	said := ""
	if e, holder, ok := r.owner(name); ok {
		points, has := int32(0), false
		if e != nil {
			points, has = r.c.env.Entities.Score(e, objective)
		} else {
			points, has = r.c.ScoreOf(holder, objective)
		}
		if has {
			said = strconv.Itoa(int(points))
		}
	}
	n.Delete("score")
	n.Put("text", said)
}

// ScoreOf returns the score of a name that needs to belong to nobody.
func (c *Commands) ScoreOf(holder, objective string) (int32, bool) {
	if c.env.Scoreboard == nil {
		return 0, false
	}
	if o := c.board().Objective(objective); o != nil {
		if s := o.Score(holder); s != nil {
			return s.Value, true
		}
	}
	return 0, false
}

// Storage returns the data under a name, or nil. Nobody may change it.
func (c *Commands) Storage(name key.Key) *nbt.Compound {
	if c.env.Saved == nil {
		return nil
	}
	data, err := c.storageHolder(name).read()
	if err != nil {
		return nil
	}
	return data
}

func (r *reading) roots(n *nbt.Compound) (roots []*nbt.Compound) {
	c := r.c
	if name, ok := n.String("storage"); ok {
		if data := c.Storage(key.Key(item.Canonical(name))); data != nil {
			roots = append(roots, data)
		}
	} else if written, ok := n.String("block"); ok && r.src.Level != nil && c.env.BlockData != nil {
		if p, ok := command.ReadWhole[command.Position](command.BlockPos(), written, r.src); ok {
			at := command.BlockAt(p.Resolve(r.src.origin()))
			if _, loaded := r.src.Level.Blocks.Get(at); loaded {
				if h, err := c.blockHolder(r.src, at); err == nil {
					if data, err := h.read(); err == nil {
						roots = append(roots, data)
					}
				}
			}
		}
	} else if written, ok := n.String("entity"); ok && c.env.Entities != nil {
		if who, ok := command.ReadSelector(c.env.Data, written, r.src); ok {
			for _, e := range c.search(r.src, who).run(r.src) {
				if data, err := c.entityHolder(r.src, e).read(); err == nil {
					roots = append(roots, data)
				}
			}
		}
	}
	return roots
}

func (r *reading) data(n *nbt.Compound) {
	written, _ := n.String("nbt")
	interpret, _ := n.Bool("interpret")
	plain, _ := n.Bool("plain")
	var parts []any
	if path, err := command.ParsePath(written); err == nil {
		for _, root := range r.roots(n) {
			for _, v := range path.Find(root) {
				if !interpret {
					parts = append(parts, r.shown(v, plain))
				} else if command.IsText(v) {
					parts = append(parts, r.part(nbt.Clone(v)))
				}
			}
		}
	}
	for _, field := range [...]string{"interpret", "block", "entity", "storage", "source", "plain"} {
		n.Delete(field)
	}
	if !n.Has("separator") {
		n.Put("separator", ", ")
	}
	r.separated(n, parts, "nbt")
}

// shown is a piece of data in a text. Since 26.1 it has the colours of /data, unless it is to be plain.
func (r *reading) shown(v any, plain bool) any {
	if r.c.env.Data.Version.Protocol >= protocol26_1 {
		return (&dataPrinter{gap: " ", plain: plain}).print(v).Value
	}
	if said, ok := v.(string); ok {
		return said
	}
	return nbt.Sorted(v)
}
