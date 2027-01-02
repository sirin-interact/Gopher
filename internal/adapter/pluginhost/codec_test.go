package pluginhost

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/gen"
	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

var everyEvent = []event.Event{
	&event.PlayerJoin{}, &event.PlayerQuit{}, &event.PlayerInteract{}, &event.PlayerMove{}, &event.InventoryClick{}, &event.BlockBreak{},
	&event.BlockPlace{}, &event.PlayerTeleport{}, &event.PlayerChangedWorld{}, &event.InventoryClose{}, &event.PlayerDeath{},
	&event.PlayerCommandPreprocess{}, &event.EntityDamage{}, &event.InventoryOpen{}, &event.PlayerRespawn{}, &event.PistonMove{},
	&event.EntityExplode{}, &event.PlayerLogin{}, &event.EntityChangeBlock{}, &event.InventoryDrag{}, &event.PlayerDropItem{}, &event.BlockBurn{},
	&event.AsyncChat{}, &event.BlockExplode{}, &event.EntityPickupItem{}, &event.PlayerInteractEntity{}, &event.WorldLoad{}, &event.AsyncTabComplete{},
	&event.AsyncPlayerPreLogin{}, &event.EntityDeath{}, &event.SignChange{}, &event.InventoryMoveItem{}, &event.PlayerFish{},
	&event.PlayerGameModeChange{}, &event.BlockDispense{}, &event.BlockFade{}, &event.BlockIgnite{}, &event.FoodLevelChange{},
	&event.ProjectileLaunch{}, &event.PlayerBucket{}, &event.ChunkLoad{}, &event.StructureGrow{}, &event.CreatureSpawn{}, &event.BlockDamage{},
	&event.BlockFromTo{}, &event.LeavesDecay{}, &event.EntityRegainHealth{}, &event.ProjectileHit{}, &event.PlayerCommandSend{},
	&event.PlayerItemHeld{}, &event.PlayerSwapHands{}, &event.WorldUnload{}, &event.PluginMessage{}, &event.BlockFertilize{}, &event.PlayerKick{}, &event.VehicleDamage{},
	&event.ChunkUnload{}, &event.BlockForm{}, &event.BlockGrow{}, &event.BlockPhysics{}, &event.BlockSpread{}, &event.EntityInteract{},
	&event.EntityTarget{}, &event.PotionSplash{}, &event.HangingPlace{}, &event.HangingBreak{}, &event.InventoryPickupItem{}, &event.EntityCombust{},
	&event.EntityShootBow{}, &event.ItemSpawn{}, &event.CraftItem{}, &event.PlayerBedEnter{}, &event.PlayerItemConsume{}, &event.PlayerPortal{},
	&event.ServerQuery{}, &event.LootRefill{}, &event.BlockLock{}, &event.PlayerToggle{}, &event.VehicleMove{}, &event.UnknownCommand{}, &event.ServerListPing{}, &event.BlockRedstone{}, &event.EntityPortal{},
	&event.FireworkExplode{}, &event.PlayerElytraBoost{},
	&event.AdvancementGrant{}, &event.AdvancementDone{}, &event.RecipeDiscover{}, &event.RecipeClick{}, &event.RecipeSettings{}, &event.CrafterCraft{},
	&event.LecternTake{}, &event.LecternInsert{}, &event.LecternPage{},
	&event.MapBegin{}, &event.MapRender{}, &event.MapFill{},
	&event.ExplosionPrime{}, &event.PrepareAnvil{}, &event.VehicleEnter{}, &event.LightningStrike{}, &event.PlayerCustomClick{}, &event.WorldSave{}, &event.ChunkGenerate{}, &event.EntityResurrect{},
	&event.PlayerFrameChange{}, &event.PlayerArmorStand{}, &event.EntityLeash{}, &event.EntityUnleash{},
	&event.PlayerSettings{}, &event.PlayerChunk{}, &event.Shatter{}, &event.EntityShear{}, &event.Animal{}, &event.EntityTransform{},
	&event.VehicleDestroy{}, &event.EntityPlace{}, &event.ItemWear{}, &event.PlayerExperience{}, &event.EntityEffect{}, &event.Cloud{}, &event.Weather{},
	&event.PrepareResult{}, &event.Enchant{}, &event.PlayerSwing{}, &event.ItemFate{}, &event.EntityPose{}, &event.PlayerOpenSign{}, &event.Cook{},
	&event.Brew{}, &event.PortalCreate{}, &event.ClientState{}, &event.PlayerBedLeave{}, &event.CauldronLevel{}, &event.EntityPush{},
	&event.PlayerJump{}, &event.GearChange{}, &event.PlayerSpawnPlace{}, &event.PlayerConfigured{}, &event.PlayerVelocity{},
	&event.SpawnerSpawn{}, &event.BlockCook{}, &event.EntityZap{}, &event.GameNoise{}, &event.BlockHears{}, &event.SculkBloom{},
	&event.PlayerPick{}, &event.BellRing{}, &event.BeaconEffect{}, &event.PlayerEditBook{}, &event.PlayerNameEntity{},
	&event.DataRenewed{}, &event.PlayerSpectate{}, &event.GuestArrival{}, &event.GuestGone{}, &event.GuestClick{}, &event.GuestMessage{},
	&event.GuestPack{}, &event.CookieAnswer{}, &event.GuestSettings{}, &event.LinksSend{},
	&event.BucketEntity{}, &event.SmashAttack{}, &event.SpinAttack{}, &event.Riptide{},
	&event.BlockDrops{}, &event.BlockFits{}, &event.DigAborted{}, &event.DigStage{}, &event.BlockDestroyed{}, &event.BlockOusted{}, &event.Moisture{}, &event.FluidLevel{},
	&event.SpongeSoaks{}, &event.NotePlays{}, &event.TntLit{}, &event.WorkBegins{}, &event.TargetHit{}, &event.Compost{}, &event.BeaconShines{},
	&event.DispenserPicks{}, &event.LootEjected{}, &event.VaultShows{}, &event.VaultTurns{},
	&event.EntityEnters{}, &event.EntityLeaves{}, &event.EntitySheds{}, &event.PortalTouch{}, &event.PortalExit{}, &event.PortalReady{}, &event.SpawnPlan{},
	&event.VehicleEntityCollision{}, &event.VehicleTick{}, &event.EntityAirChange{}, &event.EntityMove{}, &event.InsideBlock{}, &event.OrbMerge{}, &event.PoseChange{},
	&event.ArrowBodyCount{}, &event.VehicleBlockCollision{},
	&event.TimeSkips{}, &event.SpawnMoved{}, &event.LootMade{}, &event.WhitelistSwitch{}, &event.WhitelistEntry{},
	&event.DifficultyChange{}, &event.RuleChange{}, &event.BorderMove{}, &event.BorderRest{}, &event.BorderCenter{},
	&event.SlotChange{}, &event.TradeDone{}, &event.TradeSelect{}, &event.VillagerOffer{}, &event.VillagerJob{}, &event.Tame{}, &event.Barter{}, &event.MountJump{},
	&event.GoesInside{}, &event.SpellCast{}, &event.PiglinRage{}, &event.WardenRage{}, &event.BatSleeps{}, &event.StriderShivers{}, &event.DragonPhase{},
	&event.MobHops{}, &event.CreeperLit{}, &event.FuseLit{}, &event.TrapSprings{}, &event.GolemVisits{},
	&event.EndermanEscapes{}, &event.TurtleGoes{}, &event.TurtleDigs{}, &event.TurtleLays{}, &event.WitchPotion{}, &event.FishPuffs{},
	&event.DragonSpits{}, &event.DragonBallHits{}, &event.DragonBreathes{}, &event.ElderAppears{}, &event.ShulkerSplits{}, &event.CubeSwallows{},
	&event.EggFertilized{}, &event.SitsDown{}, &event.HookState{}, &event.PetMourned{}, &event.BeingBuilt{}, &event.GolemSorts{}, &event.BellHums{},
	&event.BellReveals{}, &event.DragonEgg{}, &event.Clash{}, &event.Lands{}, &event.EffectWorks{}, &event.ItemScuffs{}, &event.WaterSplash{},
	&event.TradeQuote{}, &event.GeyserLifts{}, &event.StructureSearch{}, &event.RulesSend{},
	&event.MobPath{}, &event.Lunge{}, &event.SlimeHops{}, &event.PhantomPlan{}, &event.EndermanDares{}, &event.AgeLock{},
	&event.MobPath{}, &event.Lunge{}, &event.SlimeHops{}, &event.PhantomPlan{}, &event.EndermanDares{}, &event.AgeLock{}, &event.PlayerLures{},
	&event.RaidCalled{}, &event.RaidWave{}, &event.RaidDecided{}, &event.RaidEnds{}, &event.TakeMade{}, &event.ItemCrafted{}, &event.WindowChoice{}, &event.BeaconChoice{},
	&event.HopperSearch{}, &event.HopperChoice{}, &event.PlaylistTurn{},
	&event.FurnaceExtract{}, &event.AnvilWear{}, &event.BundleChoice{}, &event.PlayerInput{}, &event.StatisticGrow{}, &event.PlayerHome{},
	&event.DeepSleep{}, &event.StopUsing{}, &event.Cooldown{}, &event.ShieldDisable{}, &event.ReadyArrow{}, &event.PlayerThrow{}, &event.PreAttack{},
	&event.AttackReset{}, &event.ClientOptions{}, &event.BedFail{}, &event.Harvest{}, &event.FlowerPot{}, &event.ShearBlock{}, &event.OrbPause{},
	&event.FailMove{}, &event.GearSwap{}, &event.Exhaustion{}, &event.LoadCrossbow{}, &event.ChatDecorate{}, &event.Tracking{},
	&event.PlayerHandshake{}, &event.AdvancementRevoke{}, &event.AdvancementUndone{}, &event.SignText{}, &event.ClientTick{}, &event.WordsSend{},
	&event.TickEnd{}, &event.HostReport{},
}

func testData() *registry.Data {
	return &registry.Data{
		States: make([]registry.StateInfo, 1000),
		Items:  make([]registry.Item, 100),
		Reg: map[key.Key]*registry.Registry{
			key.MC("data_component_type"): {Keys: []key.Key{key.MC("custom_data"), key.MC("max_damage"), key.MC("lore"), key.MC("unbreakable")}},
		},
	}
}

// fill sets every field of v to a random value that survives a round trip.
func fill(r *rand.Rand, v reflect.Value) {
	switch v.Interface().(type) {
	case event.Cancel:
		return
	case registry.State:
		v.SetUint(r.Uint64N(1000))
		return
	case text.Text:
		t := text.Plain("ein Text, 글자, \x00")
		if r.IntN(2) == 0 {
			t.Value = nbt.NewCompound().Put("text", "a").PutBool("bold", true)
		}
		v.Set(reflect.ValueOf(t))
		return
	case item.Stack:
		v.Set(reflect.ValueOf(randomItem(r)))
		return
	case []byte:
		v.SetBytes([]byte{1, 2, 3})
		return
	}
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(r.IntN(2) == 0)
	case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(r.Int64() >> (64 - v.Type().Bits()))
	case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(r.Uint64() >> (64 - v.Type().Bits()))
	case reflect.Float32, reflect.Float64:
		v.SetFloat(float64(float32(r.NormFloat64())))
	case reflect.String:
		v.SetString([]string{"", "plain, 한글, 🐹"}[r.IntN(2)])
	case reflect.Array:
		for i := range v.Len() {
			fill(r, v.Index(i))
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), r.IntN(4), 4))
		for i := range v.Len() {
			fill(r, v.Index(i))
		}
	case reflect.Pointer:
		if r.IntN(3) > 0 {
			v.Set(reflect.New(v.Type().Elem()))
			fill(r, v.Elem())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			fill(r, v.Field(i))
		}
	case reflect.Interface:
		v.Set(reflect.ValueOf(nbt.NewCompound().Put("n", int32(r.Int32()))))
	default:
		panic(v.Type().String())
	}
}

func randomItem(r *rand.Rand) item.Stack {
	if r.IntN(4) == 0 {
		return item.Stack{}
	}
	s := item.Stack{Item: registry.ID(r.IntN(100)), Count: 1 + r.Int32N(99)}
	if r.IntN(2) == 0 {
		s.Patch = &item.Patch{
			Set: []item.Value{
				{Type: 0, Data: nbt.NewCompound().Put("PublicBukkitValues", nbt.NewCompound().Put("a:b", "c"))},
				{Type: 1, Data: r.Int32()},
				{Type: 2, Data: item.Opaque{9, 8, 7}},
			},
			Removed: []registry.ID{3},
		}
	}
	return s
}

func TestEveryEventComesBackUnchanged(t *testing.T) {
	j, o := peerOptions(t, &core{})
	j.create(o)
	j.boot.Data = testData()
	if err := j.Load(t.Context(), j.boot); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(j.stop)
	r := rand.New(rand.NewPCG(1, 2))
	for k := range event.Kind(ring.WantedBits) {
		listed := slices.ContainsFunc(everyEvent, func(e event.Event) bool { return e.Kind() == k })
		if (gen.FindEvent(k) != nil) != listed {
			t.Errorf("event %d is missing in this test", k)
		}
	}
	for _, blank := range everyEvent {
		def := gen.FindEvent(blank.Kind())
		switch blank.(type) {
		case *event.BlockBreak, *event.PlayerMove:
			continue // the peer treats these specially
		}
		for range 5 {
			sent := reflect.New(reflect.TypeOf(blank).Elem())
			fill(r, sent.Elem())
			if chat, ok := sent.Interface().(*event.AsyncChat); ok {
				chat.P = max(chat.P, 0)
			}
			want := reflect.New(sent.Elem().Type())
			want.Elem().Set(sent.Elem())
			_, cancellable := blank.(interface{ SetCancelled(bool) })
			if cancellable {
				want.Interface().(interface{ SetCancelled(bool) }).SetCancelled(true)
			}
			e := sent.Interface().(event.Event)
			if def.Async {
				if err := j.FireAsync(t.Context(), e); err != nil {
					t.Fatal(def.Name, err)
				}
			} else {
				j.Fire(e)
			}
			if j.Err() != nil {
				t.Fatal(def.Name, j.Err())
			}
			if !same(sent.Elem(), want.Elem()) {
				t.Errorf("%s changed on the way:\n%+v\n%+v", def.Name, sent.Elem(), want.Elem())
			}
		}
	}
	if log := j.log.String(); log != "" {
		t.Error(log)
	}
}

// same compares like reflect.DeepEqual but treats nil and empty lists alike.
func same(a, b reflect.Value) bool {
	switch x := a.Interface().(type) {
	case *nbt.Compound:
		return nbt.Equal(x, b.Interface())
	case text.Text:
		return nbt.Equal(x.Value, b.Interface().(text.Text).Value)
	}
	switch a.Kind() {
	case reflect.Slice, reflect.Array:
		if a.Len() != b.Len() {
			return false
		}
		for i := range a.Len() {
			if !same(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Pointer, reflect.Interface:
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		return same(a.Elem(), b.Elem())
	case reflect.Struct:
		for i := range a.NumField() {
			if !same(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	}
	return a.Interface() == b.Interface()
}

func TestEveryOpIsUnderstood(t *testing.T) {
	j := startJVM(t, plugapi.Unsupported{})
	ops := 0
	for n := range uint16(1000) {
		if gen.FindOp(n) != nil {
			ops++
		}
	}
	if got, want := j.ask("every"), reflect.TypeFor[plugapi.Core]().NumMethod(); got != strconv.Itoa(want)+" []" || ops != want {
		t.Fatalf("%s, %d ops, %d methods", got, ops, want)
	}
}

func TestCallsAndNotes(t *testing.T) {
	c := &core{}
	j := startJVM(t, c)
	api := j.API()
	tree, err := api.Tree(4)
	if err != nil || len(tree) != 2 || tree[0].Children[0] != 1 || tree[1].Parser != "brigadier:integer" || *tree[1].Max != 64 || tree[0].Min != nil {
		t.Fatalf("%+v %v", tree, err)
	}
	for _, console := range []bool{true, false} {
		sender := int32(5)
		if console {
			sender = -2
		}
		if ok, err := api.Command(sender, "say hi"); ok != console || err != nil {
			t.Fatal(ok, err)
		}
	}
	if _, err := api.Command(-2, "throw"); err == nil || err.Error() != "plugin host: internal: java.lang.IllegalStateException" {
		t.Fatal(err)
	}
	if _, err := api.Command(-2, "refused"); err == nil {
		t.Fatal("the refused op did not surface")
	}
	info := plugapi.WorldInfo{W: 1, Key: "minecraft:overworld", Name: "world", UUID: [16]byte{15: 9}, MinY: -64, MaxY: 320, Seed: -5, Sea: 63}
	player := plugapi.PlayerInfo{Name: "Gopher", Base: plugapi.EntityInfo{UUID: [16]byte{0: 0xab}}, Profile: plugapi.Profile{Props: []plugapi.Prop{{Name: "textures", Value: "xyz"}}}}
	for _, err := range []error{
		api.WorldAdded(info), api.WorldRemoved(3), api.PlayerAdded(player), api.Done(1<<40, true),
		api.EntityGone(9, plugapi.WhyQuit, plugapi.EntityInfo{At: plugapi.Loc{X: 1.5}}, 7, 20),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if under, err := api.Generator("minecraft:void", "void", "Plots:big"); err != nil || under == nil || *under != "minecraft:void void Plots:big" {
		t.Fatal(under, err)
	}
	if line, err := api.SignCommand(7, geom.BlockPos{X: 1, Y: -5, Z: 3}, true, "say hi"); err != nil || line == nil || *line != "7 -5 say hi" {
		t.Errorf("the command of a sign: %v, %v", line, err)
	}
	if under, err := api.Generator("minecraft:void", "void", ""); err != nil || under != nil {
		t.Fatal(under, err)
	}
	want := "WorldInfo[w=1, key=minecraft:overworld, name=world, uuid=00000000-0000-0000-0000-000000000009, env=0, minY=-64, maxY=320, seed=-5, sea=63];" +
		"world gone 3;player Gopher ab000000-0000-0000-0000-000000000000 xyz;done 1099511627776 true;gone 9 QUIT 1.5 7.0 20.0;"
	if got := j.ask("notes"); got != want {
		t.Fatalf("\n%s\n%s", got, want)
	}
	if got := j.ask("item"); got[:16] != "Item[id=3, count" {
		t.Fatal(got)
	}
}

func TestInvalidValuesAreRefused(t *testing.T) {
	c := &core{}
	j, o := peerOptions(t, c)
	j.create(o)
	j.boot.Data = testData()
	if err := j.Load(t.Context(), j.boot); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(j.stop)
	if got := j.ask("badstate"); got != "refused ARGUMENT invalid value" || c.sets.Load() != 0 {
		t.Fatal(got, c.sets.Load())
	}
}
