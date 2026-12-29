package plugapi

import (
	"errors"
	"fmt"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/progress"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Feats tells the plugins about advancements and recipe books. Hand it to the progress of players as its listener.
type Feats struct{ api *API }

var _ progress.Listener = Feats{}

func (a *API) Feats() Feats { return Feats{a} }

func (f Feats) Granting(p *entities.Player, advancement key.Key, criterion string) bool {
	if !f.api.bus.Wants(event.KindAdvancementGrant) {
		return true
	}
	e := event.AdvancementGrant{P: idOf(p.Entity), Advancement: string(advancement), Criterion: criterion}
	f.api.bus.Fire(&e)
	return !e.Cancelled
}

func (f Feats) Done(p *entities.Player, advancement key.Key, message **text.Text) {
	if !f.api.bus.Wants(event.KindAdvancementDone) {
		return
	}
	e := event.AdvancementDone{P: idOf(p.Entity), Advancement: string(advancement), Message: *message}
	f.api.bus.Fire(&e)
	*message = e.Message
}

func (f Feats) Revoking(p *entities.Player, advancement key.Key, criterion string) bool {
	if !f.api.bus.Wants(event.KindAdvancementRevoke) {
		return true
	}
	e := event.AdvancementRevoke{P: idOf(p.Entity), Advancement: string(advancement), Criterion: criterion}
	f.api.bus.Fire(&e)
	return !e.Cancelled
}

func (f Feats) Undone(p *entities.Player, advancement key.Key) {
	if f.api.bus.Wants(event.KindAdvancementUndone) {
		f.api.bus.Fire(&event.AdvancementUndone{P: idOf(p.Entity), Advancement: string(advancement)})
	}
}

func (f Feats) Discovering(p *entities.Player, recipe key.Key, toast *bool) bool {
	if !f.api.bus.Wants(event.KindRecipeDiscover) {
		return true
	}
	e := event.RecipeDiscover{P: idOf(p.Entity), Recipe: string(recipe), Toast: *toast}
	f.api.bus.Fire(&e)
	*toast = e.Toast
	return !e.Cancelled
}

func (f Feats) Choosing(p *entities.Player, recipe *key.Key, all *bool) bool {
	if !f.api.bus.Wants(event.KindRecipeClick) {
		return true
	}
	e := event.RecipeClick{P: idOf(p.Entity), Recipe: string(*recipe), All: *all}
	f.api.bus.Fire(&e)
	*recipe, *all = key.Key(e.Recipe), e.All
	return !e.Cancelled
}

func (f Feats) Configured(p *entities.Player, book uint8, open, filtering bool) {
	if f.api.bus.Wants(event.KindRecipeSettings) {
		f.api.bus.Fire(&event.RecipeSettings{P: idOf(p.Entity), Book: book, Open: open, Filtering: filtering})
	}
}

func (w windows) Turning(v *container.Window, old int32, page *int32) bool {
	x := w.peer()
	if x == nil || !w.bus.Wants(event.KindLecternPage) {
		return true
	}
	e := event.LecternPage{P: x.id, View: v.ID(), Block: blockOf(v), Old: old, Now: *page}
	w.bus.Fire(&e)
	*page = e.Now
	return !e.Cancelled
}

func (w windows) Removing(v *container.Window) bool {
	x := w.peer()
	if x == nil || !w.bus.Wants(event.KindLecternTake) {
		return true
	}
	e := event.LecternTake{P: x.id, View: v.ID(), Block: blockOf(v)}
	w.bus.Fire(&e)
	return !e.Cancelled
}

func (o ops) feats() (*progress.Service, error) {
	if o.api.game.Progress == nil {
		return nil, ErrUnsupported
	}
	return o.api.game.Progress, nil
}

// feat finds a player and the service for an op about an advancement.
func (o ops) feat(id int32, advancement string) (*progress.Service, *entities.Player, error) {
	p, _, err := o.api.player(id)
	if err != nil {
		return nil, nil, err
	}
	s, err := o.feats()
	if err == nil && advancement != "" && !s.Exists(key.Key(advancement)) {
		err = fmt.Errorf("%w: no advancement %q", ErrArgument, advancement)
	}
	return s, p, err
}

func words(list []key.Key) []string {
	out := make([]string, len(list))
	for i, k := range list {
		out[i] = string(k)
	}
	return out
}

func names(list []string) []key.Key {
	out := make([]key.Key, len(list))
	for i, s := range list {
		out[i] = key.Key(s)
	}
	return out
}

func (o ops) AdvancementGet(name string) (*AdvancementInfo, error) {
	s, err := o.feats()
	if err != nil {
		return nil, err
	}
	a, ok := s.About(key.Key(name))
	if !ok {
		return nil, nil
	}
	info := &AdvancementInfo{Key: string(a.Name), Parent: string(a.Parent), Children: words(a.Children), Criteria: a.Criteria}
	info.Name, _ = s.Title(a.Name)
	for _, group := range a.Requirements {
		info.Needs = append(info.Needs, AnyOf{Criteria: group})
	}
	if d := a.Display; d != nil {
		info.Look = &AdvancementLook{
			Title: d.Title, About: d.Description, Icon: d.Icon, Frame: d.Frame, Toast: d.Toast, Announced: a.Announced, Hidden: d.Hidden,
			Background: string(d.Background), X: a.X, Y: a.Y,
		}
	}
	return info, nil
}

func (o ops) AdvancementList() ([]string, error) {
	s, err := o.feats()
	if err != nil {
		return nil, err
	}
	return words(s.Advancements()), nil
}

func (o ops) AdvancementAdd(files []AdvancementFile) error {
	s, err := o.feats()
	if err != nil {
		return err
	}
	list := map[key.Key][]byte{}
	for _, f := range files {
		list[key.Key(f.Key)] = []byte(f.Json)
	}
	if err = s.Add(list); err != nil {
		return fmt.Errorf("%w: %w", ErrArgument, err)
	}
	return nil
}

func (o ops) AdvancementRemove(name string) (bool, error) {
	s, err := o.feats()
	return err == nil && s.Remove(key.Key(name)), err
}

func (o ops) PlayerProgress(id int32, advancement string) (AdvancementState, error) {
	s, p, err := o.feat(id, advancement)
	if err != nil {
		return AdvancementState{}, err
	}
	at, done, ok := s.Met(p.Entity, key.Key(advancement))
	if !ok {
		return AdvancementState{}, ErrGone
	}
	return AdvancementState{Done: done, At: at}, nil
}

func (o ops) PlayerAward(id int32, advancement, criterion string, on bool) (bool, error) {
	s, p, err := o.feat(id, advancement)
	if err != nil || !slices.Contains(s.Criteria(key.Key(advancement)), criterion) {
		return false, err
	}
	if on {
		return s.Grant(p.Entity, key.Key(advancement), criterion, true), nil
	}
	return s.Revoke(p.Entity, key.Key(advancement), criterion), nil
}

func (o ops) PlayerRecipes(id int32) ([]string, error) {
	s, p, err := o.feat(id, "")
	if err != nil {
		return nil, err
	}
	return words(s.Learned(p.Entity)), nil
}

func (o ops) PlayerKnows(id int32, recipe string) (bool, error) {
	s, p, err := o.feat(id, "")
	return err == nil && s.Knows(p.Entity, key.Key(recipe)), err
}

func (o ops) PlayerLearn(id int32, recipes []string, on bool) (int32, error) {
	s, p, err := o.feat(id, "")
	switch {
	case err != nil:
		return 0, err
	case on:
		return int32(s.Learn(p.Entity, names(recipes))), nil
	}
	return int32(s.Forget(p.Entity, names(recipes))), nil
}

var errNoLectern = errors.New("the player does not look at a lectern")

func (o ops) lectern(id int32) (*container.Lectern, error) {
	p, _, err := o.api.player(id)
	if err != nil {
		return nil, err
	}
	if l := o.api.game.Screen(p).Window().Book(); l != nil {
		return l, nil
	}
	return nil, fmt.Errorf("%w: %w", ErrState, errNoLectern)
}

func (o ops) ViewPage(id int32) (int32, error) {
	l, err := o.lectern(id)
	if err != nil {
		return 0, err
	}
	return l.Page(), nil
}

func (o ops) ViewTurn(id, page int32) error {
	l, err := o.lectern(id)
	if err == nil {
		l.Turn(page)
	}
	return err
}
