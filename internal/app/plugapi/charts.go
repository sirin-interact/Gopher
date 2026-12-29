package plugapi

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/cartography"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/chart"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Charts tells the plugins about maps and lets them draw. Hand it to the atlas as its listener.
type Charts struct{ api *API }

var _ cartography.Listener = Charts{}

func (a *API) Charts() Charts { return Charts{a} }

func (c Charts) Began(m *chart.Map) {
	if c.api.bus.Wants(event.KindMapBegin) {
		c.api.bus.Fire(&event.MapBegin{Info: c.api.mapInfo(m)})
	}
}

func (c Charts) Render(looks []cartography.Look) {
	if !c.api.bus.Wants(event.KindMapRender) {
		return
	}
	x := event.MapRender{Looks: make([]event.MapLook, len(looks))}
	for i, l := range looks {
		x.Looks[i] = event.MapLook{ID: l.ID, All: playerNumbers(l.All), Fresh: playerNumbers(l.Fresh)}
	}
	c.api.bus.Fire(&x)
}

func playerNumbers(ids []entity.ID) []int32 {
	list := make([]int32, len(ids))
	for i, id := range ids {
		list[i] = int32(id)
	}
	return list
}

// Filled tells of an empty map that somebody has turned into a real one. Plugins may exchange that.
func (a *API) Filled(p *entities.Player, blank, made item.Stack) item.Stack {
	if !a.bus.Wants(event.KindMapFill) {
		return made
	}
	x := event.MapFill{P: idOf(p.Entity), It: blank, Made: made}
	a.bus.Fire(&x)
	return x.Made
}

func (a *API) mapInfo(m *chart.Map) MapInfo {
	info := MapInfo{ID: m.ID, W: -1, X: m.X, Z: m.Z, Scale: m.Scale, Tracking: m.Tracking, Unlimited: m.Unlimited, Locked: m.Locked}
	for _, l := range *a.levels.Load() {
		if l != nil && l.Dim.Key == m.Dim {
			info.W = int32(l.Index)
		}
	}
	return info
}

func (o ops) atlas() (*cartography.Atlas, error) {
	if o.api.game.Atlas == nil {
		return nil, ErrUnsupported
	}
	return o.api.game.Atlas, nil
}

func (o ops) MapCreate(w int32, x, z float64, scale uint8) (MapInfo, error) {
	maps, err := o.atlas()
	if err != nil {
		return MapInfo{}, err
	}
	var l *tick.Level
	if l, err = o.api.level(w); err != nil {
		return MapInfo{}, err
	}
	return o.api.mapInfo(maps.Create(l.Dim.Key, x, z, scale, false, false)), nil
}

func (o ops) MapInfo(id int32) (*MapInfo, error) {
	maps, err := o.atlas()
	if err != nil {
		return nil, err
	}
	m := maps.Map(id)
	if m == nil {
		return nil, nil
	}
	info := o.api.mapInfo(m)
	return &info, nil
}

func (o ops) MapSet(info MapInfo) error {
	maps, err := o.atlas()
	if err != nil {
		return err
	}
	if info.Scale > chart.Coarse {
		return fmt.Errorf("%w: a map with the scale %d", ErrArgument, info.Scale)
	}
	var l *tick.Level
	if info.W >= 0 {
		if l, err = o.api.level(info.W); err != nil {
			return err
		}
	}
	if !maps.Change(info.ID, func(m *chart.Map) {
		m.X, m.Z, m.Scale, m.Tracking, m.Unlimited, m.Locked = info.X, info.Z, info.Scale, info.Tracking, info.Unlimited, info.Locked
		if l != nil {
			m.Dim = l.Dim.Key
		}
	}) {
		return ErrGone
	}
	return nil
}

func (o ops) MapLand(id int32, edition int64) (MapLand, error) {
	maps, err := o.atlas()
	if err != nil {
		return MapLand{}, err
	}
	m, marks := maps.Land(id)
	if m == nil {
		return MapLand{}, ErrGone
	}
	land := MapLand{Edition: int64(m.Edition)}
	if land.Edition != edition {
		land.Pixels = append([]byte(nil), m.Pixels[:]...)
	}
	for _, x := range marks {
		mark := MapMark{Type: int32(x.Type), X: x.X, Y: x.Y, Turn: x.Turn}
		if x.Name != nil {
			mark.Name = &text.Text{Value: x.Name}
		}
		land.Marks = append(land.Marks, mark)
	}
	return land, nil
}

func (o ops) MapPut(info MapInfo, pixels []byte) error {
	maps, err := o.atlas()
	if err != nil {
		return err
	}
	if info.ID < 0 || info.Scale > chart.Coarse || len(pixels) != 0 && len(pixels) != chart.Side*chart.Side {
		return fmt.Errorf("%w: a map %d with the scale %d and %d pixels", ErrArgument, info.ID, info.Scale, len(pixels))
	}
	l, err := o.api.level(info.W)
	if err != nil {
		return err
	}
	m := &chart.Map{ID: info.ID, Dim: l.Dim.Key, X: info.X, Z: info.Z, Scale: info.Scale, Tracking: info.Tracking, Unlimited: info.Unlimited, Locked: info.Locked}
	copy(m.Pixels[:], pixels)
	maps.Put(m)
	return nil
}

func (o ops) MapLast() (int32, error) {
	maps, err := o.atlas()
	if err != nil {
		return 0, err
	}
	return maps.Last(), nil
}

func (o ops) MapCrowds() (list []MapCrowd, err error) {
	maps, err := o.atlas()
	if err != nil {
		return nil, err
	}
	maps.Crowds(func(id int32, crowd []entity.ID) {
		list = append(list, MapCrowd{ID: id, Players: playerNumbers(crowd)})
	})
	return list, nil
}

const (
	byServer uint8 = iota
	byPlugins
	forEach
)

func (o ops) MapCover(id int32, how uint8, land bool) error {
	maps, err := o.atlas()
	switch {
	case err != nil:
		return err
	case how == byServer:
		maps.Uncover(id)
		return nil
	case how > forEach:
		return fmt.Errorf("%w: nobody draws maps in the way %d", ErrArgument, how)
	case !maps.Cover(id, land, how == forEach):
		return ErrGone
	}
	return nil
}

func (o ops) MapPaint(id, player int32, x, y, width, height uint8, pixels []byte, marked bool, marks []MapMark) error {
	maps, err := o.atlas()
	if err != nil {
		return err
	}
	area := chart.Area{X: x, Y: y, W: width, H: height}
	if int(x)+int(width) > chart.Side || int(y)+int(height) > chart.Side || len(pixels) != int(width)*int(height) {
		return fmt.Errorf("%w: %d pixels for an area of %dx%d at %d,%d", ErrArgument, len(pixels), width, height, x, y)
	}
	list := make([]chart.Mark, 0, len(marks))
	types := o.api.data.Reg["minecraft:map_decoration_type"]
	for _, m := range marks {
		if m.Type < 0 || types == nil || int(m.Type) >= len(types.Keys) {
			return fmt.Errorf("%w: no mark of the type %d", ErrArgument, m.Type)
		}
		mark := chart.Mark{Type: registry.ID(m.Type), X: m.X, Y: m.Y, Turn: m.Turn}
		if m.Name != nil {
			mark.Name = m.Name.Value
		}
		list = append(list, mark)
	}
	if player < 0 {
		if !maps.Paint(id, area, pixels, marked, list) {
			return ErrGone
		}
		return nil
	}
	p, _, err := o.api.player(player)
	if err != nil {
		return err
	}
	maps.PaintFor(p, id, area, pixels, marked, list)
	return nil
}

func (o ops) PlayerMap(player, id int32) error {
	maps, err := o.atlas()
	if err != nil {
		return err
	}
	p, _, err := o.api.player(player)
	if err == nil {
		maps.Show(p, id)
	}
	return err
}
