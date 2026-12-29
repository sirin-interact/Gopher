package client

import (
	"fmt"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Escape stands for closing a dialog without one of its buttons.
const Escape = -1

// DialogInput is something that a player can fill in or choose.
type DialogInput struct {
	Key     string
	Type    string // such as minecraft:text
	Label   any
	initial any
}

// Dialog is what the server shows.
type Dialog struct {
	Data    *nbt.Compound
	Inputs  []DialogInput
	Buttons []*nbt.Compound // in the order in which they are shown
	exit    *nbt.Compound
}

// Answer is what a player does with a dialog. Inputs that Fields does not name keep the value they had at first.
type Answer struct {
	Button int
	Fields map[string]any
	After  time.Duration // the player needs to type
}

func readDialog(d *nbt.Compound) Dialog {
	r := Dialog{Data: d}
	if inputs, ok := d.List("inputs"); ok {
		for _, x := range inputs.Items {
			if c, ok := x.(*nbt.Compound); ok {
				r.Inputs = append(r.Inputs, readInput(c))
			}
		}
	}
	add := func(names ...string) {
		for _, name := range names {
			if c, ok := d.Compound(name); ok {
				r.Buttons = append(r.Buttons, c)
			}
		}
	}
	r.exit, _ = d.Compound("exit_action")
	switch kind, _ := d.String("type"); kind {
	case "minecraft:notice":
		add("action")
		r.exit, _ = d.Compound("action")
	case "minecraft:confirmation":
		add("yes", "no")
		r.exit, _ = d.Compound("no")
	case "minecraft:multi_action":
		if actions, ok := d.List("actions"); ok {
			for _, x := range actions.Items {
				if c, ok := x.(*nbt.Compound); ok {
					r.Buttons = append(r.Buttons, c)
				}
			}
		}
		add("exit_action")
	default:
		add("exit_action")
	}
	return r
}

func readInput(c *nbt.Compound) DialogInput {
	i := DialogInput{}
	i.Key, _ = c.String("key")
	i.Type, _ = c.String("type")
	i.Label, _ = c.Get("label")
	i.initial, _ = c.Get("initial")
	switch i.Type {
	case "minecraft:text":
		if i.initial == nil {
			i.initial = ""
		}
	case "minecraft:boolean":
		if i.initial == nil {
			i.initial = int8(0)
		}
	case "minecraft:number_range":
		if i.initial == nil {
			start, _ := c.Float64("start")
			end, _ := c.Float64("end")
			i.initial = float32((start + end) / 2)
		}
	case "minecraft:single_option":
		options, _ := c.List("options")
		for n, x := range options.Items {
			name, _ := x.(string)
			chosen := false
			if o, ok := x.(*nbt.Compound); ok {
				name, _ = o.String("id")
				chosen, _ = o.Bool("initial")
			}
			if n == 0 || chosen {
				i.initial = name
			}
		}
	}
	return i
}

// shown answers a dialog as the player wants, which sends something only when the button is made for that.
func (b *Bot) shown(d *nbt.Compound) {
	if b.options.Dialog == nil {
		return
	}
	dialog := readDialog(d)
	answer := b.options.Dialog(dialog)
	if answer == nil {
		return // it stays open
	}
	button := dialog.exit
	if answer.Button != Escape && answer.Button < len(dialog.Buttons) {
		button = dialog.Buttons[answer.Button]
	}
	if button == nil {
		return
	}
	if answer.After == 0 {
		b.press(button, dialog, answer)
		return
	}
	time.AfterFunc(answer.After, func() {
		b.mu.Lock()
		if b.err == nil {
			b.press(button, dialog, answer)
		}
		b.mu.Unlock()
		if err := b.flush(); err != nil {
			b.fail(fmt.Errorf("write: %w", err))
		}
	})
}

func (b *Bot) press(button *nbt.Compound, dialog Dialog, answer *Answer) {
	action, ok := button.Compound("action")
	if !ok {
		return
	}
	id, _ := action.String("id")
	switch kind, _ := action.String("type"); kind {
	case "minecraft:custom":
		payload, _ := action.Get("payload")
		b.click(id, payload)
	case "minecraft:dynamic/custom":
		payload := nbt.NewCompound()
		if more, ok := action.Compound("additions"); ok {
			payload = more.Clone()
		}
		for _, i := range dialog.Inputs {
			value, given := answer.Fields[i.Key]
			if !given {
				value = i.initial
			}
			payload.Put(i.Key, value)
		}
		b.click(id, payload)
	}
}

// click sends a custom click. The caller holds the mutex.
func (b *Bot) click(id string, payload any) {
	var data wire.Writer
	data.NBT(payload)
	b.send("custom_click_action", func(w *wire.Writer) {
		w.String(id)
		w.Bytes(data.B)
	})
}

// ClickCustom uses something clickable that belongs to a plugin.
func (b *Bot) ClickCustom(id string, payload any) error {
	return b.act(func() error { b.click(id, payload); return nil })
}
