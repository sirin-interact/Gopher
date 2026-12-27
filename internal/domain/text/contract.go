// Package text holds chat components in their NBT form.
package text

// Text is a component tree: a string, or an *nbt.Compound with modern keys (click_event, hover_event).
// It is immutable once built.
type Text struct{ Value any }

func Plain(s string) Text { return Text{s} }
