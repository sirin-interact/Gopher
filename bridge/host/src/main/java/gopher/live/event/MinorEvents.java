package gopher.live.event;

import com.destroystokyo.paper.event.block.BlockDestroyEvent;
import gopher.gen.BlockSet;
import gopher.gen.Events;
import gopher.gen.Fuse;
import gopher.live.Enums;
import gopher.live.player.HostPlayer;
import gopher.live.world.HostWorld;
import gopher.live.world.Places;
import gopher.synth.Constructors;
import gopher.value.block.BlockForms;
import gopher.value.item.Stacks;
import io.papermc.paper.event.block.BeaconActivatedEvent;
import io.papermc.paper.event.block.BeaconDeactivatedEvent;
import io.papermc.paper.event.block.BlockBreakBlockEvent;
import io.papermc.paper.event.block.BlockBreakProgressUpdateEvent;
import io.papermc.paper.event.block.BlockFailedDispenseEvent;
import io.papermc.paper.event.block.BlockPreDispenseEvent;
import io.papermc.paper.event.block.CompostItemEvent;
import io.papermc.paper.event.block.TargetHitEvent;
import io.papermc.paper.event.block.VaultChangeStateEvent;
import io.papermc.paper.event.entity.EntityCompostItemEvent;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.util.Arrays;
import java.util.List;
import java.util.Objects;
import org.bukkit.Bukkit;
import org.bukkit.NamespacedKey;
import org.bukkit.block.Beacon;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.block.BrewingStand;
import org.bukkit.block.data.BlockData;
import org.bukkit.block.data.type.NoteBlock;
import org.bukkit.block.data.type.Vault;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Item;
import org.bukkit.entity.Player;
import org.bukkit.entity.Projectile;
import org.bukkit.event.block.BlockCanBuildEvent;
import org.bukkit.event.block.BlockDamageAbortEvent;
import org.bukkit.event.block.BlockDispenseLootEvent;
import org.bukkit.event.block.BlockDropItemEvent;
import org.bukkit.event.block.BrewingStartEvent;
import org.bukkit.event.block.CampfireStartEvent;
import org.bukkit.event.block.FluidLevelChangeEvent;
import org.bukkit.event.block.MoistureChangeEvent;
import org.bukkit.event.block.NotePlayEvent;
import org.bukkit.event.block.SpongeAbsorbEvent;
import org.bukkit.event.block.TNTPrimeEvent;
import org.bukkit.event.block.VaultDisplayItemEvent;
import org.bukkit.inventory.CampfireRecipe;
import org.bukkit.inventory.ItemStack;

/** What blocks do beside the large events. */
final class MinorEvents {
    private static final TNTPrimeEvent.PrimeCause[] FUSES = Enums.table(
            TNTPrimeEvent.PrimeCause.class, Fuse.values(), TNTPrimeEvent.PrimeCause.REDSTONE);
    /** Paper 26.4.1 no longer calls the older event of its own. */
    private static final boolean OLD_FUSES = !Bukkit.getMinecraftVersion().equals("26.4.1");
    private static final Vault.State[] VAULTS = Vault.State.values();
    /** Newer versions count layers, older ones only know whether there is one more. */
    private static final MethodHandle COMPOST = Constructors.of(MethodType.methodType(
            CompostItemEvent.class, Block.class, ItemStack.class, int.class, boolean.class));
    private static final MethodHandle COMPOST_BY = Constructors.of(MethodType.methodType(
            EntityCompostItemEvent.class, Entity.class, Block.class, ItemStack.class, int.class, boolean.class));
    private static final MethodHandle LAYERS = layers();

    private MinorEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.BlockDrops.NUMBER, MinorEvents::dropped, BlockDropItemEvent.class);
        bridge.on(Events.BlockFits.NUMBER, MinorEvents::fitted, BlockCanBuildEvent.class);
        bridge.on(Events.DigAborted.NUMBER, MinorEvents::aborted, BlockDamageAbortEvent.class);
        bridge.on(Events.DigStage.NUMBER, MinorEvents::cracked, BlockBreakProgressUpdateEvent.class);
        bridge.on(Events.BlockDestroyed.NUMBER, MinorEvents::destroyed, BlockDestroyEvent.class);
        bridge.on(Events.BlockOusted.NUMBER, MinorEvents::ousted, BlockBreakBlockEvent.class);
        bridge.on(Events.Moisture.NUMBER, MinorEvents::dried, MoistureChangeEvent.class);
        bridge.on(Events.FluidLevel.NUMBER, MinorEvents::levelled, FluidLevelChangeEvent.class);
        bridge.on(Events.SpongeSoaks.NUMBER, MinorEvents::soaked, SpongeAbsorbEvent.class);
        bridge.on(Events.NotePlays.NUMBER, MinorEvents::played, NotePlayEvent.class);
        bridge.on(Events.TntLit.NUMBER, MinorEvents::lit, TNTPrimeEvent.class);
        if (OLD_FUSES) {
            bridge.on(Events.TntLit.NUMBER, MinorEvents::lit, com.destroystokyo.paper.event.block.TNTPrimeEvent.class);
        }
        bridge.on(Events.WorkBegins.NUMBER, MinorEvents::begun, CampfireStartEvent.class, BrewingStartEvent.class);
        bridge.on(Events.TargetHit.NUMBER, MinorEvents::hit, TargetHitEvent.class);
        bridge.on(Events.Compost.NUMBER, MinorEvents::composted, CompostItemEvent.class, EntityCompostItemEvent.class);
        bridge.on(Events.BeaconShines.NUMBER, MinorEvents::shone, BeaconActivatedEvent.class, BeaconDeactivatedEvent.class);
        bridge.on(Events.DispenserPicks.NUMBER, MinorEvents::picked, BlockPreDispenseEvent.class, BlockFailedDispenseEvent.class);
        bridge.on(Events.LootEjected.NUMBER, MinorEvents::ejected, BlockDispenseLootEvent.class);
        bridge.on(Events.VaultShows.NUMBER, MinorEvents::displayed, VaultDisplayItemEvent.class);
        bridge.on(Events.VaultTurns.NUMBER, MinorEvents::turned, VaultChangeStateEvent.class);
    }

    private static MethodHandle layers() {
        try {
            return MethodHandles.publicLookup().findVirtual(
                    CompostItemEvent.class, "getLevelsToRaise", MethodType.methodType(int.class));
        } catch (NoSuchMethodException e) {
            return null;
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }

    private static Player someone(int id) {
        return Wire.entity(id) instanceof Player player ? player : null;
    }

    private static void dropped(Events.BlockDrops e) {
        Block block = Wire.block(e.w(), e.block());
        BlockDropItemEvent event = new BlockDropItemEvent(
                block, Wire.state(block, e.s()), Wire.player(e.p()), Wire.entities(e.items(), Item.class));
        if (EventBridge.call(e, event)) {
            int[] left = Wire.ids(event.getItems().stream().filter(Objects::nonNull).toList());
            if (!Arrays.equals(left, e.items())) {
                e.items(left);
            }
        }
    }

    private static void fitted(Events.BlockFits e) {
        BlockCanBuildEvent event = new BlockCanBuildEvent(Wire.block(e.w(), e.block()), Wire.player(e.p()),
                BlockForms.of(e.s()), e.fits(), Wire.hand(e.hand()));
        EventBridge.call(e, event);
        if (event.isBuildable() != e.fits()) {
            e.fits(event.isBuildable());
        }
    }

    private static void aborted(Events.DigAborted e) {
        HostPlayer player = Wire.player(e.p());
        EventBridge.call(e, new BlockDamageAbortEvent(player, Wire.block(player, e.block()), Wire.item(e.it())));
    }

    private static void cracked(Events.DigStage e) {
        HostPlayer player = Wire.player(e.p());
        EventBridge.call(e, new BlockBreakProgressUpdateEvent(Wire.block(player, e.block()), e.stage() / 10f, player));
    }

    private static void destroyed(Events.BlockDestroyed e) {
        BlockData effect = BlockForms.of(e.effect());
        BlockDestroyEvent event = new BlockDestroyEvent(Wire.block(e.w(), e.block()), BlockForms.of(e.to()), effect, e.xp(), e.drops());
        event.setPlayEffect(e.shows());
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (event.getEffectBlock() != effect) {
            e.effect(BlockForms.stateOf(event.getEffectBlock()));
        }
        if (event.getExpToDrop() != e.xp()) {
            e.xp(event.getExpToDrop());
        }
        if (event.willDrop() != e.drops()) {
            e.drops(event.willDrop());
        }
        if (event.playEffect() != e.shows()) {
            e.shows(event.playEffect());
        }
    }

    private static void ousted(Events.BlockOusted e) {
        List<ItemStack> drops = Wire.items(e.drops());
        BlockBreakBlockEvent event = new BlockBreakBlockEvent(Wire.block(e.w(), e.block()), Wire.block(e.w(), e.source()), drops);
        event.setExpToDrop(e.xp());
        EventBridge.call(e, event);
        e.drops(Wire.wire(event.getDrops()));
        if (event.getExpToDrop() != e.xp()) {
            e.xp(event.getExpToDrop());
        }
    }

    private static void dried(Events.Moisture e) {
        Block block = Wire.block(e.w(), e.block());
        EventBridge.call(e, new MoistureChangeEvent(block, Wire.state(block, e.to())));
    }

    private static void levelled(Events.FluidLevel e) {
        BlockData now = BlockForms.of(e.to());
        FluidLevelChangeEvent event = new FluidLevelChangeEvent(Wire.block(e.w(), e.block()), now);
        if (EventBridge.call(e, event)) {
            int state = BlockForms.stateOf(event.getNewData());
            if (state != e.to()) {
                e.to(state);
            }
        }
    }

    private static void soaked(Events.SpongeSoaks e) {
        HostWorld world = Wire.world(e.w());
        List<BlockState> blocks = Wire.states(world, e.blocks());
        SpongeAbsorbEvent event = new SpongeAbsorbEvent(Wire.block(e.w(), e.block()), blocks);
        if (EventBridge.call(e, event)) {
            List<BlockSet> left = Wire.sets(event.getBlocks());
            if (!left.equals(e.blocks())) {
                e.blocks(left);
            }
        }
    }

    private static void played(Events.NotePlays e) {
        if (!(BlockForms.of(e.now()) instanceof NoteBlock sound)) {
            return;
        }
        NotePlayEvent event = new NotePlayEvent(Wire.block(e.w(), e.block()), sound.getInstrument(), sound.getNote());
        if (EventBridge.call(e, event)
                && (event.getInstrument() != sound.getInstrument() || !event.getNote().equals(sound.getNote()))) {
            sound.setInstrument(event.getInstrument());
            sound.setNote(event.getNote());
            e.now(BlockForms.stateOf(sound));
        }
    }

    /** The event of Paper has no word for some of the reasons. */
    @SuppressWarnings("deprecation")
    private static void lit(Events.TntLit e) {
        Block block = Wire.block(e.w(), e.block());
        Entity by = Wire.entity(e.by());
        TNTPrimeEvent.PrimeCause why = FUSES[e.why()];
        if (EventBridge.hasListener(TNTPrimeEvent.getHandlerList())
                && !EventBridge.call(e, new TNTPrimeEvent(block, why, by, Wire.block(e.w(), e.from())))) {
            return;
        }
        if (!OLD_FUSES) {
            return;
        }
        com.destroystokyo.paper.event.block.TNTPrimeEvent.PrimeReason reason = switch (why) {
            case FIRE -> com.destroystokyo.paper.event.block.TNTPrimeEvent.PrimeReason.FIRE;
            case REDSTONE -> com.destroystokyo.paper.event.block.TNTPrimeEvent.PrimeReason.REDSTONE;
            case PLAYER -> com.destroystokyo.paper.event.block.TNTPrimeEvent.PrimeReason.ITEM;
            case EXPLOSION -> com.destroystokyo.paper.event.block.TNTPrimeEvent.PrimeReason.EXPLOSION;
            case PROJECTILE -> com.destroystokyo.paper.event.block.TNTPrimeEvent.PrimeReason.PROJECTILE;
            default -> null;
        };
        if (reason != null
                && EventBridge.hasListener(com.destroystokyo.paper.event.block.TNTPrimeEvent.getHandlerList())) {
            EventBridge.call(e, new com.destroystokyo.paper.event.block.TNTPrimeEvent(block, reason, by));
        }
    }

    private static void begun(Events.WorkBegins e) {
        Block block = Wire.block(e.w(), e.block());
        int ticks;
        if (e.recipe().isEmpty() && block.getState(false) instanceof BrewingStand stand) {
            BrewingStartEvent event = new BrewingStartEvent(block, Wire.item(e.it()), e.ticks());
            EventBridge.call(e, event);
            ticks = event.getBrewingTime();
            if (event.getRecipeBrewTime() != e.ticks()) {
                stand.setRecipeBrewTime(event.getRecipeBrewTime());
            }
        } else if (Bukkit.getRecipe(NamespacedKey.fromString(e.recipe())) instanceof CampfireRecipe recipe) {
            CampfireStartEvent event = new CampfireStartEvent(block, Wire.item(e.it()), recipe);
            event.setTotalCookTime(e.ticks());
            EventBridge.call(e, event);
            ticks = event.getTotalCookTime();
        } else {
            return;
        }
        if (ticks != e.ticks()) {
            e.ticks(ticks);
        }
    }

    private static void hit(Events.TargetHit e) {
        Projectile projectile = Wire.entity(e.id(), Projectile.class);
        TargetHitEvent event = new TargetHitEvent(projectile, Wire.block(projectile, e.block()), Places.face(e.face()), e.power());
        if (EventBridge.call(e, event) && event.getSignalStrength() != e.power()) {
            e.power(event.getSignalStrength());
        }
    }

    private static void composted(Events.Compost e) {
        Block block = Wire.block(e.w(), e.block());
        Entity by = Wire.entity(e.by());
        boolean raises = e.layers() > 0;
        try {
            CompostItemEvent event = by == null
                    ? (CompostItemEvent) COMPOST.invokeExact(block, Wire.item(e.it()), e.layers(), raises)
                    : (EntityCompostItemEvent) COMPOST_BY.invokeExact(by, block, Wire.item(e.it()), e.layers(), raises);
            if (!EventBridge.call(e, event)) {
                return;
            }
            int layers = LAYERS != null ? (int) LAYERS.invokeExact(event)
                    : event.willRaiseLevel() == raises ? e.layers() : event.willRaiseLevel() ? 1 : 0;
            if (layers != e.layers()) {
                e.layers(layers);
            }
        } catch (Throwable failure) {
            throw Failures.unchecked(failure);
        }
    }

    private static void shone(Events.BeaconShines e) {
        Block block = Wire.block(e.w(), e.block());
        if (!e.on()) {
            EventBridge.call(e, new BeaconDeactivatedEvent(block));
        } else if (block.getState(false) instanceof Beacon) {
            EventBridge.call(e, new BeaconActivatedEvent(block));
        }
    }

    private static void picked(Events.DispenserPicks e) {
        Block block = Wire.block(e.w(), e.block());
        if (e.slot() >= 0) {
            EventBridge.call(e, new BlockPreDispenseEvent(block, Wire.item(e.it()), e.slot()));
            return;
        }
        BlockFailedDispenseEvent event = new BlockFailedDispenseEvent(block);
        EventBridge.call(e, event);
        if (event.shouldPlayEffect() != e.clicks()) {
            e.clicks(event.shouldPlayEffect());
        }
    }

    private static void ejected(Events.LootEjected e) {
        NamespacedKey table = NamespacedKey.fromString(e.table());
        BlockDispenseLootEvent event = new BlockDispenseLootEvent(someone(e.p()), Wire.block(e.w(), e.block()),
                Wire.items(e.items()), table == null ? null : Bukkit.getLootTable(table));
        if (EventBridge.call(e, event)) {
            e.items(Wire.wire(event.getDispensedLoot()));
        }
    }

    private static void displayed(Events.VaultShows e) {
        VaultDisplayItemEvent event = new VaultDisplayItemEvent(Wire.block(e.w(), e.block()), Wire.item(e.it()));
        if (EventBridge.call(e, event)) {
            gopher.gen.Item now = Stacks.toWire(event.getDisplayItem());
            if (!Wire.same(now, e.it())) {
                e.it(now);
            }
        }
    }

    private static void turned(Events.VaultTurns e) {
        EventBridge.call(e, new VaultChangeStateEvent(
                Wire.block(e.w(), e.block()), someone(e.p()), VAULTS[e.was()], VAULTS[e.now()]));
    }
}
