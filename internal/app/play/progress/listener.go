package progress

import (
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Listener is told what is about to happen and forbids it by returning false. It may change what it is given by pointer.
type Listener interface {
	// Granting is asked when the criterion counts already. After a refusal it does not.
	Granting(p *entities.Player, advancement key.Key, criterion string) bool
	// Done is told before the rewards are paid, and after the recipes were learned. message is nil when nobody is told, and may be set to nil or to something else.
	Done(p *entities.Player, advancement key.Key, message **text.Text)
	// Revoking is asked before a criterion does not count any more.
	Revoking(p *entities.Player, advancement key.Key, criterion string) bool
	// Undone is told when an advancement is not done any more.
	Undone(p *entities.Player, advancement key.Key)
	// Discovering is asked before a player learns a recipe. toast tells whether the client shows it.
	Discovering(p *entities.Player, recipe key.Key, toast *bool) bool
	// Choosing is asked when a player clicks a recipe in its book.
	Choosing(p *entities.Player, recipe *key.Key, all *bool) bool
	// Configured is told when a player opened, closed or filtered a book: 0 crafting, 1 furnace, 2 blast furnace, 3 smoker.
	Configured(p *entities.Player, book uint8, open, filtering bool)
	// Carrying is told when something else lies in a place of what a player carries, with the slot where the open window shows it. It returns
	// whether advancements hear of that.
	Carrying(p *entities.Player, slot int, was, now item.Stack) bool
}

// Quiet is a listener that lets everything happen.
type Quiet struct{}

func (Quiet) Granting(*entities.Player, key.Key, string) bool   { return true }
func (Quiet) Done(*entities.Player, key.Key, **text.Text)       {}
func (Quiet) Revoking(*entities.Player, key.Key, string) bool   { return true }
func (Quiet) Undone(*entities.Player, key.Key)                  {}
func (Quiet) Discovering(*entities.Player, key.Key, *bool) bool { return true }
func (Quiet) Choosing(*entities.Player, *key.Key, *bool) bool   { return true }
func (Quiet) Configured(*entities.Player, uint8, bool, bool)    {}
func (Quiet) Carrying(*entities.Player, int, item.Stack, item.Stack) bool {
	return true
}
