package game

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// packs are the datapacks of the world: which there are, which count, and what happens when they are read again.
type packs struct {
	*Game
	store port.DatapackStore
	known []cmds.Pack
	busy  bool
	next  []renewal // that wait until the present one is over
}

type renewal struct {
	names []string // nil for those in use and all new ones
	done  func(error)
}

const (
	findsSoon  = 20 * time.Millisecond
	datapacks  = "DataPacks" // in level.dat
	enabledIn  = "Enabled"
	disabledIn = "Disabled"
	inFolder   = "file/"
)

// packsOf returns nil when nobody keeps the datapacks.
func (g *Game) packsOf() cmds.Packs {
	if g.packs == nil {
		return nil
	}
	return g.packs
}

func (p *packs) Known() []cmds.Pack { return p.known }

func namesIn(c *nbt.Compound, list string) (names []string) {
	l, _ := c.List(list)
	for i := range l.Len() {
		if name, ok := l.Items[i].(string); ok {
			names = append(names, name)
		}
	}
	return names
}

// chosen returns what level.dat says.
func (p *packs) chosen() (enabled, disabled []string) {
	c, _ := p.levels.info.Raw.Compound(datapacks)
	return namesIn(c, enabledIn), namesIn(c, disabledIn)
}

// choose writes it down. What is in none of the lists is new. Packs that belong to other servers stay as they are.
func (p *packs) choose(enabled []string, found []port.Datapack) {
	was, off := p.chosen()
	off = slices.DeleteFunc(off, func(name string) bool { return slices.Contains(enabled, name) })
	for _, x := range found {
		if !slices.Contains(enabled, x.Name) && (x.Problem == "" || slices.Contains(was, x.Name)) {
			off = append(off, x.Name)
		}
	}
	slices.Sort(off)
	enabled = slices.Clone(enabled)
	for _, name := range was {
		if !strings.HasPrefix(name, inFolder) && !slices.Contains(enabled, name) {
			enabled = append(enabled, name)
		}
	}
	list := func(names []string) *nbt.List {
		l := nbt.NewList(nbt.String)
		for _, name := range names {
			l.Append(name)
		}
		return l
	}
	p.levels.info.Raw.Put(datapacks, nbt.NewCompound().Put(enabledIn, list(enabled)).Put(disabledIn, list(slices.Compact(off))))
}

// order returns the names in use that are there, and then all new ones.
func order(found []port.Datapack, enabled, disabled []string) (names []string) {
	for _, name := range enabled {
		if slices.ContainsFunc(found, func(x port.Datapack) bool { return x.Name == name }) {
			names = append(names, name)
		}
	}
	for i, x := range found {
		if slices.Contains(names, x.Name) {
			continue
		}
		if x.Own {
			names = slices.Insert(names, min(i, len(names)), x.Name)
		} else if x.Problem == "" && !slices.Contains(disabled, x.Name) {
			names = append(names, x.Name)
		}
	}
	return names
}

func (p *packs) listed(found []port.Datapack, inUse []string) []cmds.Pack {
	list := make([]cmds.Pack, 0, len(found))
	add := func(x *port.Datapack, enabled bool) {
		list = append(list, cmds.Pack{Name: x.Name, Description: x.Description, Own: x.Own, Enabled: enabled, Problem: x.Problem})
	}
	for _, name := range inUse {
		if i := slices.IndexFunc(found, func(x port.Datapack) bool { return x.Name == name }); i >= 0 {
			add(&found[i], true)
		}
	}
	for i := range found {
		if !slices.Contains(inUse, found[i].Name) {
			add(&found[i], false)
		}
	}
	return list
}

// begin takes over what was read at the start.
func (p *packs) begin() {
	go func() {
		found, err := p.store.Datapacks()
		if err != nil {
			p.log.Warnf("The datapacks cannot be listed: %v", err)
			return
		}
		p.opt.Engine.Post(func() {
			enabled, disabled := p.chosen()
			names := order(found, enabled, disabled)
			p.known = p.listed(found, names)
			p.choose(names, found)
		})
	}()
}

func (p *packs) Find(done func([]cmds.Pack, error)) {
	aside(p.opt.Engine, findsSoon, p.store.Datapacks, func(found []port.Datapack, err error) {
		if err == nil {
			enabled, _ := p.chosen()
			p.known = p.listed(found, enabled)
		}
		done(p.known, err)
	})
}

// Packs, Begin and Enable are for plugins.
func (p *packs) Packs(look bool) []cmds.Pack {
	if look {
		p.Find(func([]cmds.Pack, error) {})
	}
	return p.known
}

func (p *packs) Begin() (<-chan struct{}, func() error) {
	enabled, disabled := p.chosen()
	ready := make(chan struct{})
	var (
		data *readData
		err  error
	)
	go func() {
		defer close(ready)
		data, err = p.read(nil, enabled, disabled)
	}()
	return ready, func() error {
		if err == nil {
			p.apply(data)
		}
		return err
	}
}

func (p *packs) Enable(name string, on bool) error {
	i := slices.IndexFunc(p.known, func(x cmds.Pack) bool { return x.Name == name })
	switch {
	case i < 0:
		return fmt.Errorf("there is no datapack %q", name)
	case p.known[i].Enabled == on:
		return nil
	case p.known[i].Own:
		return fmt.Errorf("the datapack %q always counts", name)
	}
	var names []string
	for _, x := range p.known {
		if x.Enabled && x.Name != name || x.Name == name && on {
			names = append(names, x.Name)
		}
	}
	p.Use(names, func(err error) {
		if err != nil {
			p.log.Warnf("The datapacks stay as they are: %v", err)
		}
	})
	return nil
}

func (g *Game) packsForPlugins() plugapi.DataFiles {
	if g.packs == nil {
		return nil
	}
	return g.packs
}

func (p *packs) Make(name string, about text.Text, done func(error)) {
	aside(p.opt.Engine, findsSoon, func() (struct{}, error) { return struct{}{}, p.store.MakeDatapack(name, about) }, func(_ struct{}, err error) { done(err) })
}

func (p *packs) Use(names []string, done func(error)) {
	p.next = append(p.next, renewal{names, done})
	p.advance()
}

// readData is everything that takes long, made on another goroutine.
type readData struct {
	found []port.Datapack
	names []string
	fresh *registry.Fresh
	take  []func()

	bundle []byte // for plugins
}

func (p *packs) advance() {
	if p.busy || len(p.next) == 0 {
		return
	}
	p.busy = true
	job := p.next[0]
	p.next = slices.Delete(p.next, 0, 1)
	enabled, disabled := p.chosen()
	go func() {
		data, err := p.read(job.names, enabled, disabled)
		p.opt.Engine.Post(func() {
			if err == nil {
				p.apply(data)
			}
			p.busy = false
			job.done(err)
			p.advance()
		})
	}()
}

func (p *packs) read(names, enabled, disabled []string) (d *readData, err error) {
	defer func() {
		if r := recover(); r != nil { // the files are of others
			err = fmt.Errorf("reading them has failed: %v", r)
		}
	}()
	d = &readData{names: names}
	if d.found, err = p.store.Datapacks(); err != nil {
		return nil, err
	}
	if names == nil {
		d.names = order(d.found, enabled, disabled)
	}
	for _, x := range d.found {
		switch {
		case x.Problem == "":
		case slices.Contains(d.names, x.Name):
			return nil, errors.New(x.Name + ": " + x.Problem)
		case !slices.Contains(disabled, x.Name):
			p.log.Warnf("The datapack %s stays out: %s", x.Name, x.Problem)
		}
	}
	if d.fresh, err = p.store.ReadDatapacks(d.names, func(err error) { p.log.Warnf("%v", err) }); err != nil {
		return nil, err
	}
	view := p.data.With(d.fresh)
	goods, take, err := p.goods.Prepare(view)
	if err != nil {
		return nil, err
	}
	if p.api != nil {
		d.bundle = p.store.Bundle(view)
	}
	d.take = []func(){take, p.progress.Prepare(goods.Items, goods.Loot)}
	return d, nil
}

// apply runs between two ticks, when no worker is busy.
func (p *packs) apply(d *readData) {
	began := time.Now()
	p.data.Renew(d.fresh)
	for _, take := range d.take {
		take()
	}
	p.entities.Renew()
	p.blocks.Renew()
	p.beings.Renew()
	p.shapes.Renew()
	p.templates.forget()
	p.commands.Renew()
	p.known = p.listed(d.found, d.names)
	p.choose(d.names, d.found)
	p.levels.saveLater(p.levels.complain)

	p.sessions.Greet(append([]out.Message{&out.Tags{Tags: d.fresh.Tags}}, p.greetings()...))
	for _, m := range [...]out.Message{&out.Tags{Tags: d.fresh.Tags}, p.greetings()[0]} {
		p.publisher.Everyone(m)
	}
	if p.api != nil {
		p.api.DataRenewed(d.bundle)
	}
	for _, x := range slices.Clone(p.people) {
		x.session.Promoted() // the commands have changed
	}
	own := 0
	for _, name := range d.names {
		if strings.HasPrefix(name, inFolder) {
			own++
		}
	}
	p.log.Infof("%d datapacks were read again, which took %v of a tick", own, time.Since(began).Round(time.Millisecond))
}
