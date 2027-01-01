package plugapi

import (
	"fmt"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/boards"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// panels are the boards that plugins hold, by their number. The one of the server is 0.
type panels struct {
	byID map[int32]*boards.Board
	last int32
}

func (a *API) board(id int32) (*boards.Board, error) {
	b := a.panels.byID[id]
	if id == 0 {
		b = a.game.Boards.Main()
	}
	if b == nil {
		return nil, ErrGone
	}
	return b, nil
}

func (a *API) objective(id int32, name string) (*boards.Board, *scoreboard.Objective, error) {
	b, err := a.board(id)
	if err != nil {
		return nil, nil, err
	}
	o := b.Objective(name)
	if o == nil {
		return nil, nil, ErrGone
	}
	return b, o, nil
}

func (a *API) team(id int32, name string) (*boards.Board, *scoreboard.Team, error) {
	b, err := a.board(id)
	if err != nil {
		return nil, nil, err
	}
	t := b.Team(name)
	if t == nil {
		return nil, nil, ErrGone
	}
	return b, t, nil
}

func (o ops) BoardCreate() (int32, error) {
	t := &o.api.panels
	t.last++
	t.byID[t.last] = o.api.game.Boards.Create()
	return t.last, nil
}

func (o ops) BoardFree(id int32) error {
	if b := o.api.panels.byID[id]; b != nil {
		delete(o.api.panels.byID, id)
		o.api.game.Boards.Free(b)
	}
	return nil
}

// PlayerBoard shows a board to a player.
func (o ops) PlayerBoard(player, id int32) error {
	p, _, err := o.api.player(player)
	if err != nil {
		return err
	}
	b, err := o.api.board(id)
	if err == nil {
		o.api.game.Boards.Show(o.api.game.Seat(p), b)
	}
	return err
}

func tagOf(c *nbt.Compound) any {
	if c == nil {
		return nil
	}
	return c
}

// lookIn reads the format of a number, nil for the usual one.
func lookIn(v any) (*nbt.Compound, error) {
	c, ok := v.(*nbt.Compound)
	if v == nil || ok && c.Len() == 0 {
		return nil, nil
	}
	if !ok {
		return nil, fmt.Errorf("%w: a number does not look like %T", ErrArgument, v)
	}
	if err := scoreboard.CheckFormat(c); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrArgument, err)
	}
	return c, nil
}

func objectiveOf(o *scoreboard.Objective) Objective {
	return Objective{Name: o.Name, Criterion: o.Criterion.String(), Title: o.Title, Hearts: o.Hearts, Updates: o.Updates, Format: tagOf(o.Format)}
}

func (o ops) BoardObjectives(id int32) ([]Objective, error) {
	b, err := o.api.board(id)
	if err != nil {
		return nil, err
	}
	list := make([]Objective, len(b.Objectives()))
	for i, x := range b.Objectives() {
		list[i] = objectiveOf(x)
	}
	return list, nil
}

func (o ops) BoardObjective(id int32, name string) (*Objective, error) {
	b, err := o.api.board(id)
	if err != nil {
		return nil, err
	}
	x := b.Objective(name)
	if x == nil {
		return nil, nil
	}
	found := objectiveOf(x)
	return &found, nil
}

func (o ops) BoardAddObjective(id int32, x Objective) (bool, error) {
	b, err := o.api.board(id)
	if err != nil {
		return false, err
	}
	look, err := lookIn(x.Format)
	if err != nil {
		return false, err
	}
	return b.Add(scoreboard.Objective{Name: x.Name, Criterion: scoreboard.CriterionOf(x.Criterion), Title: written(x.Title), Hearts: x.Hearts,
		Updates: x.Updates, Format: look}) != nil, nil
}

// written turns a missing text into an empty one, which files can hold.
func written(t text.Text) text.Text {
	if t.Value == nil {
		return text.Plain("")
	}
	return t
}

func (o ops) BoardSetObjective(id int32, x Objective, what uint8) error {
	b, now, err := o.api.objective(id, x.Name)
	if err != nil {
		return err
	}
	look, err := lookIn(x.Format)
	if err != nil {
		return err
	}
	was := *now
	for part, set := range [...]func(){
		ObjectivePartTitle:   func() { now.Title = written(x.Title) },
		ObjectivePartHearts:  func() { now.Hearts = x.Hearts },
		ObjectivePartUpdates: func() { now.Updates = x.Updates },
		ObjectivePartFormat:  func() { now.Format = look },
	} {
		if what>>part&1 != 0 {
			set()
		}
	}
	if !now.Alike(&was) { // many plugins set the same again and again
		b.Changed(now)
	}
	return nil
}

func (o ops) BoardRemoveObjective(id int32, name string) error {
	b, x, err := o.api.objective(id, name)
	if err == nil {
		b.Remove(x)
	}
	return err
}

// BoardDisplay empties the slot when the name is empty.
func (o ops) BoardDisplay(id int32, slot uint8, name string) error {
	if slot >= uint8(scoreboard.Slots) {
		return fmt.Errorf("%w: there is no slot %d", ErrArgument, slot)
	}
	b, err := o.api.board(id)
	if err != nil {
		return err
	}
	if name == "" {
		b.Show(scoreboard.Slot(slot), nil)
		return nil
	}
	_, x, err := o.api.objective(id, name)
	if err == nil {
		b.Show(scoreboard.Slot(slot), x)
	}
	return err
}

func (o ops) BoardDisplayed(id int32) ([]string, error) {
	b, err := o.api.board(id)
	if err != nil {
		return nil, err
	}
	names := make([]string, scoreboard.Slots)
	for s := range names {
		if x := b.In(scoreboard.Slot(s)); x != nil {
			names[s] = x.Name
		}
	}
	return names, nil
}

func (o ops) BoardOwners(id int32) ([]string, error) {
	b, err := o.api.board(id)
	if err != nil {
		return nil, err
	}
	return b.Owners(), nil
}

func scoreOf(x *scoreboard.Objective, owner string) *Score {
	s := x.Score(owner)
	if s == nil {
		return nil
	}
	return &Score{Owner: owner, Objective: x.Name, Value: s.Value, Open: s.Open, Shown: s.Shown, Format: tagOf(s.Format)}
}

func (o ops) BoardScore(id int32, objective, owner string) (*Score, error) {
	_, x, err := o.api.objective(id, objective)
	if err != nil {
		return nil, err
	}
	return scoreOf(x, owner), nil
}

func (o ops) BoardScores(id int32, owner string) ([]ObjectiveScore, error) {
	b, err := o.api.board(id)
	if err != nil {
		return nil, err
	}
	rows := make([]ObjectiveScore, len(b.Objectives()))
	for i, x := range b.Objectives() {
		rows[i] = ObjectiveScore{Objective: x.Name, Score: scoreOf(x, owner)}
	}
	return rows, nil
}

func (o ops) BoardSetScore(id int32, s Score, what uint8) error {
	b, x, err := o.api.objective(id, s.Objective)
	if err != nil {
		return err
	}
	look, err := lookIn(s.Format)
	if err != nil {
		return err
	}
	has := func(part ScorePart) bool { return what>>part&1 != 0 }
	if has(ScorePartValue) {
		if x.Criterion.Fixed() {
			return fmt.Errorf("%w: only the game sets scores for %s", ErrState, x.Criterion)
		}
		b.Put(x, s.Owner, s.Value)
	}
	if what&^(1<<ScorePartValue) == 0 {
		return nil
	}
	var now scoreboard.Score
	if old := x.Score(s.Owner); old != nil {
		now = *old
	}
	if has(ScorePartOpen) {
		now.Open = s.Open
	}
	if has(ScorePartShown) {
		now.Shown = s.Shown
	}
	if has(ScorePartFormat) {
		now.Format = look
	}
	b.SetScore(x, s.Owner, now)
	return nil
}

func (o ops) BoardResetScore(id int32, objective, owner string) error {
	b, err := o.api.board(id)
	if err != nil {
		return err
	}
	if objective == "" {
		b.Reset(nil, owner)
		return nil
	}
	_, x, err := o.api.objective(id, objective)
	if err == nil {
		b.Reset(x, owner)
	}
	return err
}

func teamOf(t *scoreboard.Team) Team {
	x := Team{Name: t.Name, Title: t.Title, Prefix: t.Prefix, Suffix: t.Suffix, Color: t.Color, Tags: uint8(t.Tags), Deaths: uint8(t.Deaths),
		Collision: uint8(t.Collision)}
	if t.FriendlyFire {
		x.Options |= 1 << TeamOptionFriendlyFire
	}
	if t.SeeInvisible {
		x.Options |= 1 << TeamOptionSeeInvisible
	}
	return x
}

func (o ops) BoardTeams(id int32) ([]string, error) {
	b, err := o.api.board(id)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(b.Teams()))
	for i, t := range b.Teams() {
		names[i] = t.Name
	}
	return names, nil
}

func (o ops) BoardTeam(id int32, name string) (*Team, error) {
	b, err := o.api.board(id)
	if err != nil {
		return nil, err
	}
	t := b.Team(name)
	if t == nil {
		return nil, nil
	}
	x := teamOf(t)
	return &x, nil
}

// BoardTeamOf returns nil for somebody without a team.
func (o ops) BoardTeamOf(id int32, member string) (*string, error) {
	b, err := o.api.board(id)
	if err != nil {
		return nil, err
	}
	t := b.TeamOf(member)
	if t == nil {
		return nil, nil
	}
	name := t.Name
	return &name, nil
}

func (o ops) BoardEntries(id int32, team string) ([]string, error) {
	b, err := o.api.board(id)
	if err != nil {
		return nil, err
	}
	t := b.Team(team)
	if t == nil {
		return nil, nil
	}
	return slices.Clone(t.Members()), nil
}

func (o ops) BoardAddTeam(id int32, name string) (bool, error) {
	b, err := o.api.board(id)
	return err == nil && b.AddTeam(name) != nil, err
}

func (o ops) BoardSetTeam(id int32, x Team, what uint8) error {
	b, t, err := o.api.team(id, x.Name)
	if err != nil {
		return err
	}
	if x.Color < scoreboard.Colorless || int(x.Color) >= len(scoreboard.Colors) || max(x.Tags, x.Deaths, x.Collision) > uint8(scoreboard.Own) {
		return fmt.Errorf("%w: a team with the colour %d, tags %d, deaths %d and collision %d", ErrArgument, x.Color, x.Tags, x.Deaths, x.Collision)
	}
	was := *t
	for part, set := range [...]func(){
		TeamPartTitle:  func() { t.Title = written(x.Title) },
		TeamPartPrefix: func() { t.Prefix = written(x.Prefix) },
		TeamPartSuffix: func() { t.Suffix = written(x.Suffix) },
		TeamPartColor:  func() { t.Color = x.Color },
		TeamPartOptions: func() {
			t.FriendlyFire, t.SeeInvisible = x.Options>>TeamOptionFriendlyFire&1 != 0, x.Options>>TeamOptionSeeInvisible&1 != 0
		},
		TeamPartTags:      func() { t.Tags = scoreboard.Relation(x.Tags) },
		TeamPartDeaths:    func() { t.Deaths = scoreboard.Relation(x.Deaths) },
		TeamPartCollision: func() { t.Collision = scoreboard.Relation(x.Collision) },
	} {
		if what>>part&1 != 0 {
			set()
		}
	}
	if !t.Alike(&was) {
		b.ChangedTeam(t)
	}
	return nil
}

func (o ops) BoardRemoveTeam(id int32, name string) error {
	b, t, err := o.api.team(id, name)
	if err == nil {
		b.RemoveTeam(t)
	}
	return err
}

func (o ops) BoardMembers(id int32, team string, add, del []string) (int32, error) {
	b, t, err := o.api.team(id, team)
	if err != nil {
		return 0, err
	}
	return int32(b.Leave(t, del) + b.Join(t, add)), nil
}

const dialogs = "minecraft:dialog"

// PlayerDialog shows a dialog, by name or as a whole, or closes what is open.
func (v voice) PlayerDialog(id int32, d any) error {
	m, err := v.api.dialog(d)
	if err != nil {
		return err
	}
	return v.one(id, m)
}

func (a *API) dialog(d any) (*out.Dialog, error) {
	m := &out.Dialog{ID: registry.None}
	switch d := d.(type) {
	case string:
		if m.ID = a.data.ID(dialogs, key.Key(d)); m.ID == registry.None {
			return nil, fmt.Errorf("%w: no dialog %q", ErrArgument, d)
		}
	case *nbt.Compound:
		if d.Len() > 0 {
			m.Body = d
		}
	default:
		return nil, fmt.Errorf("%w: a dialog is no %T", ErrArgument, d)
	}
	return m, nil
}
