package plugapi

import (
	"math"
	"net/netip"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestOrders(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	cow := int32(0)
	r.do(func() { cow = r.spawnCow(r.here(9, 1, 9)) })
	r.ticks(3)
	c.forget()
	r.do(func() {
		core := r.api.Core()
		for field, v := range map[string]any{"effect": int32(35), "swing": int32(1)} {
			if err := core.EntitySetMeta(cow, field, v); err != nil {
				t.Errorf("%s: %v", field, err)
			}
		}
		if err := core.EntitySetMeta(c.id, "swing", int32(0)); err != nil {
			t.Error(err)
		}
		for field, v := range map[string]any{"effect": int32(300), "swing": int32(2), "respawn": "home"} {
			r.wantErr(field, core.EntitySetMeta(cow, field, v), ErrArgument)
		}
		if err := core.EntitySetMeta(cow, "explode", int8(1)); err != nil {
			t.Error(err)
		}
		if r.blocks.blasts != 1 {
			t.Errorf("%d explosions", r.blocks.blasts)
		}
		_, err := core.EntityInfo(cow)
		r.wantErr("what has exploded", err, ErrGone)
	})
	r.ticks(2)
	if m := last[*out.EntityStatus](c); m.ID != cow || m.Code.Number != 35 {
		t.Errorf("the client sees the effect %+v", m)
	}
	if n := count[*out.Animation](c); n != 2 {
		t.Errorf("the client sees %d arms swing", n)
	}
}

// TestStillEntities: a plugin moves a being that does nothing by itself.
func TestStillEntities(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	cow, high := int32(0), Loc{}
	r.do(func() {
		cow, high = r.spawnCow(r.here(9, 1, 9)), r.here(9, 5, 9)
		core := r.api.Core()
		if err := core.EntitySetMeta(cow, "still", int8(1)); err != nil {
			t.Fatal(err)
		}
		if err := core.EntitySetMeta(cow, "place", nbt.NewList(nbt.Double, high.X, high.Y, high.Z, 90.0, 0.0)); err != nil {
			t.Fatal(err)
		}
		r.wantErr("a place without a turn", core.EntitySetMeta(cow, "place", nbt.NewList(nbt.Double, 1.0, 2.0, 3.0)), ErrArgument)
		r.wantErr("a still player", core.EntitySetMeta(c.id, "still", int8(1)), ErrArgument)
	})
	r.ticks(20)
	r.do(func() {
		core := r.api.Core()
		if at, err := core.EntityLoc(cow); err != nil || at.X != high.X || at.Y != high.Y || at.Yaw != 90 {
			t.Errorf("the cow is at %+v instead of %+v, %v", at, high, err)
		}
		if err := core.EntitySetMeta(cow, "still", int8(0)); err != nil {
			t.Error(err)
		}
	})
	r.ticks(20)
	r.do(func() {
		if at, err := r.api.Core().EntityLoc(cow); err != nil || at.Y > high.Y-1 {
			t.Errorf("the cow does not fall from %+v, %v", at, err)
		}
	})
}

func TestHomeOfPlayer(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		home := nbt.NewCompound().Put("dimension", "minecraft:the_nether").Put("pos", []int32{1, 2, 3}).Put("yaw", float32(90)).PutBool("forced", true)
		if err := core.EntitySetMeta(c.id, "respawn", home); err != nil {
			t.Fatal(err)
		}
		if at, err := core.PlayerRespawnAt(c.id, false); err != nil || at == nil || *at != (Loc{W: 1, X: 1, Y: 2, Z: 3, Yaw: 90}) {
			t.Errorf("home %+v, %v", at, err)
		}
		free := true
		r.api.game.Home = func(p *entities.Player) (entities.Place, bool) {
			return entities.Place{Level: r.levels[1], Pos: p.Home.Pos.Foot(), Rot: geom.Rot{Yaw: 90}}, free
		}
		if at, err := core.PlayerRespawnAt(c.id, true); err != nil || at == nil || *at != (Loc{W: 1, X: 1.5, Y: 2, Z: 3.5, Yaw: 90}) {
			t.Errorf("the player would stand at %+v, %v", at, err)
		}
		if free = false; true {
			if at, err := core.PlayerRespawnAt(c.id, true); err != nil || at != nil {
				t.Errorf("without room the player would stand at %+v, %v", at, err)
			}
		}
		r.wantErr("a home in no world", core.EntitySetMeta(c.id, "respawn", home.Clone().Put("dimension", "a:b")), ErrArgument)
		if err := core.EntitySetMeta(c.id, "respawn", nbt.NewCompound()); err != nil {
			t.Error(err)
		}
		if at, _ := core.PlayerRespawnAt(c.id, false); at != nil {
			t.Errorf("home %+v", at)
		}
		if at, _ := core.PlayerRespawnAt(c.id, true); at != nil {
			t.Error("there is a home")
		}
	})
}

// TestToldFields asks for what clients say about themselves. None of it, and nothing the game cannot do, ends up in a file.
func TestToldFields(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		number, err := core.ViewOpenBlock(c.id, int32(r.data.ID(menuRegistry, "minecraft:anvil")), r.here(1, 2, 3))
		if err != nil || number <= 0 {
			t.Fatalf("anvil: %d, %v", number, err)
		}
		r.screen(c).Rename(in.Rename{Name: "Excalibur"})
		for field, want := range map[string]any{"locale": "de_de", "brand": "", "host": "play.example", "clientViewDistance": int32(3), "anvilText": "Excalibur"} {
			if v, err := core.EntityMeta(c.id, field); v != want || err != nil {
				t.Errorf("%s is %v, %v", field, v, err)
			}
			r.wantErr(field, core.EntitySetMeta(c.id, field, "x"), ErrUnsupported)
		}
		for _, ticks := range []int32{40, math.MaxInt32, 0} {
			if err := core.EntitySetMeta(c.id, "cooldown:minecraft:shield", ticks); err != nil {
				t.Error(err)
			}
			if v, err := core.EntityMeta(c.id, "cooldown:minecraft:shield"); err != nil || ticks == 40 && v != ticks || (v.(int32) > 0) != (ticks > 0) {
				t.Errorf("a shield that waits for %d ticks waits for %v, %v", ticks, v, err)
			}
		}
		for _, field := range []string{"hurtDirection"} {
			r.wantErr(field, core.EntitySetMeta(c.id, field, int32(5)), ErrUnsupported)
			if v, err := core.EntityMeta(c.id, field); err != nil || v.(*nbt.Compound).Len() != 0 {
				t.Errorf("%s is %v, %v", field, v, err)
			}
		}
		if err := core.EntitySetMeta(c.id, "sleepingIgnored", int8(1)); err != nil {
			t.Error(err)
		}
		saved, _ := core.EntityMeta(c.id, "")
		for name := range saved.(*nbt.Compound).All() {
			if undone(name) || told[name] != nil || orders[name] != nil {
				t.Errorf("%s is saved", name)
			}
		}
	})
}

// walker is the connection of somebody whose client is still being configured.
type walker struct{ at netip.AddrPort }

func (w walker) Remote() netip.AddrPort { return w.at }
func (walker) Send(out.Message) error   { return nil }
func (walker) Close(text.Text)          {}

// TestModsAreTold asks for the mods of somebody before and after he comes into the world.
func TestModsAreTold(t *testing.T) {
	r := newRig(t)
	who, link, _ := r.admit("Steve")
	who.Mods = []port.Mod{{Name: "loader:api", Properties: []port.ModProperty{{Name: "loader:version", Value: "1.2"}}}, {Name: "a:b"}}
	visitor := r.sessions.Receive(walker{link.Addr}, false).(*session.Visitor)
	visitor.Rules(r.Context(), who, "")
	guest := r.api.visitors.meet(visitor)
	if _, err := r.sessions.Join(r.Context(), link, who); err != nil {
		t.Fatal(err)
	}
	other := r.join("Alex")
	r.do(func() {
		core := r.api.Core()
		for what, id := range map[string]int32{"guest": guest, "player": int32(r.sessions.ByName("Steve").Body().ID)} {
			v, err := core.EntityMeta(id, "mods")
			if err != nil {
				t.Errorf("%s: %v", what, err)
				continue
			}
			all := v.(*nbt.Compound)
			about, _ := all.Compound("loader:api")
			if version, _ := about.String("loader:version"); version != "1.2" || all.Len() != 2 {
				t.Errorf("the mods of a %s are %s", what, nbt.Format(all))
			}
		}
		if v, err := core.EntityMeta(other.id, "mods"); err != nil || v.(*nbt.Compound).Len() != 0 {
			t.Errorf("a client without mods has %v, %v", v, err)
		}
		_, err := core.EntityMeta(guest-1, "mods")
		r.wantErr("the mods of nobody", err, ErrGone)
	})
}

func TestBlocksThatFall(t *testing.T) {
	r := newRig(t)
	stone := r.state("minecraft:stone")
	r.do(func() {
		core := r.api.Core()
		id, err := core.WorldMake(r.here(3, 1, 3), r.typeOf("cow"), nbt.NewCompound().Put("BlockState", int32(stone)))
		if err != nil {
			t.Fatal(err)
		}
		saved, _ := core.EntityMeta(id, "")
		c, _ := saved.(*nbt.Compound).Compound("BlockState")
		if name, _ := c.String("Name"); key.Key(name) != "minecraft:stone" {
			t.Errorf("the block is saved as %v", c)
		}
		if v, err := core.EntityMeta(id, "BlockState"); v != int32(stone) || err != nil {
			t.Errorf("the block is %v, %v", v, err)
		}
		if err := core.EntitySetMeta(id, "BlockState", int32(0)); err != nil {
			t.Error(err)
		}
		if v, _ := core.EntityMeta(id, "BlockState"); v != int32(0) {
			t.Errorf("the block is %v", v)
		}
		for _, form := range []any{"minecraft:stone", nbt.NewCompound().Put("id", "minecraft:stone")} {
			if s, ok := r.api.stateOf(form); !ok || s != stone {
				t.Errorf("%v is the state %d, %v", form, s, ok)
			}
		}
		for _, form := range []any{"a:b", int32(3), nil, nbt.NewCompound()} {
			if _, ok := r.api.stateOf(form); ok {
				t.Errorf("%v is a state", form)
			}
		}
	})
}

// TestWindowsOfPlugins makes the window of each table first and shows it afterwards.
func TestWindowsOfPlugins(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		for name := range tables {
			menu := r.data.ID(menuRegistry, name)
			if menu < 0 {
				continue
			}
			top, err := core.ViewMake(c.id, int32(menu), nil, nobody)
			if err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
			number, err := core.ViewShow(c.id, top, text.Plain("Made"))
			if err != nil || number <= 0 {
				t.Errorf("%s has the number %d, %v", name, number, err)
			}
			if now, err := core.ViewInfo(c.id); err != nil || now.View != number || now.Top != top || now.Menu != int32(menu) {
				t.Errorf("%s is open as %+v, %v", name, now, err)
			}
		}
	})
}

func TestWindowsOfBlocks(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	refuse := false
	r.host.On(event.KindInventoryOpen, func(e event.Event) { e.(*event.InventoryOpen).Cancelled = refuse })
	r.do(func() {
		core := r.api.Core()
		menu := func(name key.Key) int32 { return int32(r.data.ID(menuRegistry, name)) }
		for name, table := range tables {
			c.forget()
			number, err := core.ViewOpenBlock(c.id, menu(name), r.here(1, 2, 3))
			if err != nil || number <= 0 {
				t.Errorf("%s: %d, %v", name, number, err)
				continue
			}
			view, _ := core.ViewInfo(c.id)
			info, err := core.InvInfo(view.Top)
			if view.View != number || view.Menu != menu(name) || err != nil || info.Kind != menus[name].kind || int(info.Size) != menus[name].slots {
				t.Errorf("%s: view %+v of %+v, %v", name, view, info, err)
			}
			if info.At == nil || *info.At != r.here(1, 2, 3) {
				t.Errorf("%s is at %+v", name, info.At)
			}
			if title := last[*out.OpenScreen](c).Title; translationOf(title) != "container."+table.title {
				t.Errorf("%s is called %v", name, title)
			}
		}
		refuse = true
		if number, err := core.ViewOpenBlock(c.id, menu("minecraft:crafting"), r.here(1, 2, 3)); number != noView || err != nil {
			t.Errorf("a refused window: %d, %v", number, err)
		}
		_, err := core.ViewOpenBlock(c.id, menu("minecraft:beacon"), r.here(1, 2, 3))
		r.wantErr("a beacon", err, ErrUnsupported)
		_, err = core.ViewOpenBlock(c.id, -5, r.here(1, 2, 3))
		r.wantErr("no menu", err, ErrUnsupported)
		if n := len(r.api.shelves.byContent); n != len(r.api.shelves.byID) {
			t.Errorf("%d inventories have %d contents", len(r.api.shelves.byID), n)
		}
	})
}

func TestLaunch(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	var shots []event.ProjectileLaunch
	refuse := false
	r.host.On(event.KindProjectileLaunch, func(e event.Event) {
		x := e.(*event.ProjectileLaunch)
		shots = append(shots, *x)
		x.Cancelled = refuse
	})
	r.do(func() {
		core := r.api.Core()
		usual := geom.Vec3{X: math.NaN(), Y: math.NaN(), Z: math.NaN()}
		if _, err := core.EntityTeleport(c.id, Loc{X: 8.5, Y: 1, Z: 8.5, Yaw: 90}, "PLUGIN", 0); err != nil {
			t.Fatal(err)
		}
		id, err := core.EntityLaunch(c.id, r.typeOf("cow"), usual)
		if err != nil {
			t.Fatal(err)
		}
		if info, err := core.EntityInfo(id); err != nil || math.Abs(info.Vel.X+usualSpeed) > 1e-9 || math.Abs(info.Vel.Z) > 1e-9 || info.At.Y < 2 {
			t.Errorf("it flies as %+v, %v", info, err)
		}
		if by, _ := core.EntityShooter(id); by != c.id || len(shots) != 1 || shots[0].ID != id || shots[0].By != c.id {
			t.Errorf("shot by %d, the plugins heard %+v", by, shots)
		}
		if id, _ := core.EntityLaunch(c.id, r.typeOf("cow"), geom.Vec3{Y: 2}); id == nobody {
			t.Error("no shot")
		} else if info, _ := core.EntityInfo(id); info.Vel != (geom.Vec3{Y: 2}) {
			t.Errorf("it flies at %v", info.Vel)
		}
		refuse = true
		if id, err := core.EntityLaunch(c.id, r.typeOf("cow"), usual); id != nobody || err != nil {
			t.Errorf("a refused shot: %d, %v", id, err)
		}
		_, err = core.EntityLaunch(c.id, r.typeOf("cow"), geom.Vec3{X: math.Inf(1)})
		r.wantErr("a shot into nowhere", err, ErrArgument)
	})
}

func TestRecipes(t *testing.T) {
	r := newRig(t)
	r.do(func() {
		core := r.api.Core()
		boots := nbt.NewCompound().Put("id", "minecraft:leather_boots").Put("count", int32(1))
		special := boots.Clone().Put("components", nbt.NewCompound().Put("minecraft:custom_name", "special"))
		stone := nbt.NewList(nbt.String, "minecraft:stone")
		form := func(kind string, fields ...any) *nbt.Compound {
			c := nbt.NewCompound().Put("type", "minecraft:"+kind).Put("result", boots)
			for i := 0; i < len(fields); i += 2 {
				c.Put(fields[i].(string), fields[i+1])
			}
			return c
		}
		for i, good := range []*nbt.Compound{
			form("crafting_shaped", "pattern", nbt.NewList(nbt.String, "A ", " A"), "key", nbt.NewCompound().Put("A", stone)),
			form("crafting_shapeless", "ingredients", nbt.NewList(nbt.ListKind, stone, stone)),
			form("crafting_shapeless", "ingredients", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("items", nbt.NewList(nbt.CompoundKind, special)))),
			form("crafting_shapeless", "ingredients", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("", stone), nbt.NewCompound().Put("items", nbt.NewList(nbt.CompoundKind, special)))),
			form("smelting", "ingredient", stone, "experience", float32(0.5), "cookingtime", int32(100)),
			form("campfire_cooking", "ingredient", nbt.NewCompound().Put("items", nbt.NewList(nbt.CompoundKind, special)), "cookingtime", int32(100)),
			form("stonecutting", "ingredient", stone),
			form("stonecutting", "ingredient", nbt.NewCompound().Put("items", nbt.NewList(nbt.CompoundKind, special))),
			form("smithing_transform", "base", stone, "addition", stone),
			form("smithing_transform", "base", nbt.NewCompound().Put("items", nbt.NewList(nbt.CompoundKind, special))),
			form("crafting_transmute", "input", stone, "material", stone),
		} {
			name := "my:" + string(rune('a'+i))
			if err := core.RecipeAdd(name, good); err != nil {
				t.Errorf("%v: %v", good, err)
				continue
			}
			r.wantErr("the same name again", core.RecipeAdd(name, good), ErrArgument)
			if err := core.RecipeRemove(name); err != nil {
				t.Error(err)
			}
			r.wantErr("a recipe that is gone", core.RecipeRemove(name), ErrArgument)
		}
		for range 2 { // every plugin host begins with the recipes of the game
			if err := core.RecipeAdd("my:cut", form("stonecutting", "ingredient", stone)); err != nil {
				t.Error(err)
			}
			r.api.Reset()
		}
		for _, bad := range []any{
			nil, "x", form("crafting_shaped"), form("crafting_shaped", "pattern", nbt.NewList(nbt.String, "AB"), "key", nbt.NewCompound().Put("A", stone)),
			form("crafting_shaped", "pattern", nbt.NewList(nbt.String, "A", "AA"), "key", nbt.NewCompound().Put("A", stone)),
			form("crafting_shapeless"), form("smelting", "ingredient", stone), form("stonecutting", "ingredient", nbt.NewList(nbt.String, "a:b")),
			form("smelting", "ingredient", nbt.NewCompound(), "cookingtime", int32(5)), form("stonecutting", "ingredient", stone, "result", "x"),
		} {
			r.wantErr("a broken recipe", core.RecipeAdd("my:bad", bad), ErrArgument)
		}
		r.wantErr("another type", core.RecipeAdd("my:bad", form("brewing")), ErrUnsupported)
		r.wantErr("a trim without a pattern", core.RecipeAdd("my:bad", form("smithing_trim", "base", stone)), ErrArgument)
		r.wantErr("one that was never gone", core.RecipeAdd("my:bad", form("usual")), ErrArgument)
		r.wantErr("a stonecutter that asks", core.RecipeAdd("my:bad", form("stonecutting", "ingredient", nbt.NewCompound().Put("test", int32(1)))), ErrUnsupported)

		mix := form("", "input", stone, "ingredient", nbt.NewCompound().Put("test", int32(1)))
		if err := core.RecipeMix("my:mix", mix); err != nil {
			t.Error(err)
		}
		r.wantErr("the same mix again", core.RecipeMix("my:mix", mix), ErrArgument)
		if err := core.RecipeMix("my:mix", nil); err != nil {
			t.Error(err)
		}
		r.wantErr("a mix that is gone", core.RecipeMix("my:mix", nil), ErrArgument)
		if err := core.RecipeMix("", nil); err != nil {
			t.Error(err)
		}
		r.wantErr("a grid of five", func() error { _, err := core.RecipeCraft(make([]item.Stack, 5)); return err }(), ErrArgument)
		if err := core.RecipeAdd("my:forged", form("smithing_transform", "base", stone, "addition", stone)); err != nil {
			t.Error(err)
		}
		one := r.stones(1)
		if made, err := core.RecipeCraft([]item.Stack{{}, one, one}); err != nil || made.Recipe != "my:forged" || made.Result.Item != r.item("minecraft:leather_boots") {
			t.Errorf("a smithing table makes %+v (%v)", made, err)
		}
		for _, table := range [][]item.Stack{{one, one, one}, {{}, one, {}}, make([]item.Stack, 3)} {
			if made, err := core.RecipeCraft(table); err != nil || made.Recipe != "" {
				t.Errorf("a smithing table makes %+v of %v (%v)", made, table, err)
			}
		}
		if made, err := core.RecipeCraft(make([]item.Stack, 9)); err != nil || made.Recipe != "" {
			t.Errorf("nothing becomes %+v (%v)", made, err)
		}
	})
}

// TestWhoStays tells what is saved with its chunk from what a plugin wants to be gone with it.
func TestWhoStays(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		cow := r.spawnCow(r.here(3, 1, 3))
		dropped, _ := core.WorldDropItem(r.here(5, 1, 3), r.stones(1), false)
		for _, id := range []int32{cow, dropped} {
			for _, stays := range []bool{true, false, true} {
				if err := core.EntitySetFlags(id, 1<<FlagPersistent, uint32(truth(stays))<<FlagPersistent); err != nil {
					t.Error(err)
				}
				if info, _ := core.EntityInfo(id); info.Flags>>FlagPersistent&1 != 0 != stays || entities.Fleeting(r.api.find(entity.ID(id))) == stays {
					t.Errorf("%d stays: %v", id, !stays)
				}
			}
		}
		r.wantErr("a player who is not saved", core.EntitySetFlags(c.id, 1<<FlagPersistent, 0), ErrUnsupported)
	})
}

func TestItemsThatAreLeft(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	set := func(on bool) {
		r.do(func() {
			core := r.api.Core()
			if err := core.EntitySetFlags(c.id, 1<<FlagPicksUp, uint32(truth(on))<<FlagPicksUp); err != nil {
				t.Error(err)
			}
			if info, _ := core.EntityInfo(c.id); info.Flags>>FlagPicksUp&1 != 0 != on {
				t.Errorf("the player picks things up: %v", !on)
			}
			if saved, _ := core.EntityMeta(c.id, savedPicksUp); saved.(*nbt.Compound).Len() != 0 {
				t.Error("it is remembered for the next time")
			}
		})
	}
	set(false)
	r.do(func() {
		if _, err := r.api.Core().WorldDropItem(r.here(8.5, 0, 8.5), r.stones(3), false); err != nil {
			t.Fatal(err)
		}
	})
	r.ticks(2*dropDelay + 5)
	held := func() (n int32) {
		r.do(func() {
			all, _ := r.api.Core().PlayerInvAll(c.id)
			for _, it := range all {
				n += it.Count
			}
		})
		return n
	}
	if n := held(); n != 0 {
		t.Errorf("the player has picked up %d stones", n)
	}
	set(true)
	r.until("the stones", func() bool { return held() == 3 })
}
