package gopher.live.event;

import gopher.gen.BlockSet;
import gopher.gen.Err;
import gopher.gen.Events;
import gopher.gen.Ignition;
import gopher.gen.Item;
import gopher.gen.OpException;
import gopher.gen.Pos;
import gopher.gen.Tree;
import gopher.gen.Vec;
import gopher.live.Enums;
import gopher.live.entity.Entities;
import gopher.live.player.HostPlayer;
import gopher.live.terrain.Populating;
import gopher.live.terrain.Terrain;
import gopher.live.terrain.Terrains;
import gopher.live.world.HostWorld;
import gopher.live.world.Places;
import gopher.value.block.BlockForms;
import gopher.value.item.Stacks;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.NamespacedKey;
import org.bukkit.TreeType;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.block.sign.Side;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.event.block.BlockBreakEvent;
import org.bukkit.event.block.BlockBurnEvent;
import org.bukkit.event.block.BlockCookEvent;
import org.bukkit.event.block.BlockDamageEvent;
import org.bukkit.event.block.BlockDispenseArmorEvent;
import org.bukkit.event.block.BlockDispenseEvent;
import org.bukkit.event.block.BlockExplodeEvent;
import org.bukkit.event.block.BlockFadeEvent;
import org.bukkit.event.block.BlockFertilizeEvent;
import org.bukkit.event.block.BlockFormEvent;
import org.bukkit.event.block.BlockFromToEvent;
import org.bukkit.event.block.BlockGrowEvent;
import org.bukkit.event.block.BlockIgniteEvent;
import org.bukkit.event.block.BlockMultiPlaceEvent;
import org.bukkit.event.block.BlockPhysicsEvent;
import org.bukkit.event.block.BlockPistonExtendEvent;
import org.bukkit.event.block.BlockPistonRetractEvent;
import org.bukkit.event.block.BlockPlaceEvent;
import org.bukkit.event.block.BlockRedstoneEvent;
import org.bukkit.event.block.BlockSpreadEvent;
import org.bukkit.event.block.EntityBlockFormEvent;
import org.bukkit.event.block.LeavesDecayEvent;
import org.bukkit.event.block.SignChangeEvent;
import org.bukkit.event.world.ChunkLoadEvent;
import org.bukkit.event.world.ChunkPopulateEvent;
import org.bukkit.event.world.ChunkUnloadEvent;
import org.bukkit.event.world.EntitiesLoadEvent;
import org.bukkit.event.world.EntitiesUnloadEvent;
import org.bukkit.event.world.StructureGrowEvent;
import org.bukkit.event.world.WorldLoadEvent;
import org.bukkit.event.world.WorldUnloadEvent;
import org.bukkit.inventory.CookingRecipe;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.Recipe;
import org.bukkit.util.Vector;

/** What happens to blocks, chunks and worlds. */
final class BlockEvents {
    private static final BlockIgniteEvent.IgniteCause[] IGNITIONS = Enums.table(
            BlockIgniteEvent.IgniteCause.class, Ignition.values(), BlockIgniteEvent.IgniteCause.SPREAD);
    private static final TreeType[] TREES = Enums.table(TreeType.class, Tree.values(), TreeType.TREE);

    private BlockEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.BlockBreak.NUMBER, BlockEvents::broken, BlockBreakEvent.class);
        bridge.on(Events.BlockPlace.NUMBER, BlockEvents::placed, BlockPlaceEvent.class);
        bridge.on(Events.PistonMove.NUMBER, BlockEvents::piston, BlockPistonExtendEvent.class,
                BlockPistonRetractEvent.class);
        bridge.on(Events.BlockBurn.NUMBER, BlockEvents::burnt, BlockBurnEvent.class);
        bridge.on(Events.BlockExplode.NUMBER, BlockEvents::exploded, BlockExplodeEvent.class);
        bridge.on(Events.WorldLoad.NUMBER, BlockEvents::worldLoaded, WorldLoadEvent.class);
        bridge.on(Events.WorldUnload.NUMBER, BlockEvents::worldUnloaded, WorldUnloadEvent.class);
        bridge.on(Events.SignChange.NUMBER, BlockEvents::written, SignChangeEvent.class);
        bridge.on(Events.BlockDispense.NUMBER, BlockEvents::dispensed, BlockDispenseEvent.class);
        bridge.on(Events.BlockFade.NUMBER, BlockEvents::faded, BlockFadeEvent.class);
        bridge.on(Events.BlockCook.NUMBER, BlockEvents::cooked, BlockCookEvent.class);
        bridge.on(Events.BlockIgnite.NUMBER, BlockEvents::ignited, BlockIgniteEvent.class);
        bridge.on(Events.ChunkLoad.NUMBER, BlockEvents::chunkLoaded, ChunkLoadEvent.class,
                ChunkPopulateEvent.class, EntitiesLoadEvent.class);
        bridge.on(Events.ChunkGenerate.NUMBER, BlockEvents::generated);
        bridge.when(Events.ChunkGenerate.NUMBER, Terrains::makeLand);
        bridge.when(Events.ChunkLoad.NUMBER, Terrains::populate);
        bridge.on(Events.ChunkUnload.NUMBER, BlockEvents::chunkUnloaded, ChunkUnloadEvent.class,
                EntitiesUnloadEvent.class);
        bridge.on(Events.StructureGrow.NUMBER, BlockEvents::treeGrown, StructureGrowEvent.class);
        bridge.on(Events.BlockDamage.NUMBER, BlockEvents::damaged, BlockDamageEvent.class);
        bridge.on(Events.BlockFromTo.NUMBER, BlockEvents::flowed, BlockFromToEvent.class);
        bridge.on(Events.LeavesDecay.NUMBER, BlockEvents::decayed, LeavesDecayEvent.class);
        bridge.on(Events.BlockFertilize.NUMBER, BlockEvents::fertilized, BlockFertilizeEvent.class);
        bridge.on(Events.BlockForm.NUMBER, BlockEvents::formed, BlockFormEvent.class);
        bridge.on(Events.BlockGrow.NUMBER, BlockEvents::grown, BlockGrowEvent.class);
        bridge.on(Events.BlockPhysics.NUMBER, BlockEvents::updated, BlockPhysicsEvent.class);
        bridge.on(Events.BlockSpread.NUMBER, BlockEvents::spread, BlockSpreadEvent.class);
        bridge.on(Events.BlockRedstone.NUMBER, BlockEvents::powered, BlockRedstoneEvent.class);
    }

    private static void broken(Events.BlockBreak e) {
        BlockBreakEvent event = new BlockBreakEvent(Wire.block(e.w(), e.block()), Wire.player(e.p()));
        event.setExpToDrop(e.xp());
        event.setDropItems(e.drops());
        EventBridge.call(e, event);
        if (event.getExpToDrop() != e.xp()) {
            e.xp(event.getExpToDrop());
        }
        if (event.isDropItems() != e.drops()) {
            e.drops(event.isDropItems());
        }
    }

    private static void placed(Events.BlockPlace e) {
        HostPlayer player = Wire.player(e.p());
        HostWorld world = Wire.world(e.w());
        Block block = Wire.block(e.w(), e.block());
        BlockState replaced = Wire.state(block, e.old());
        BlockPlaceEvent event;
        ItemStack held = player.getInventory().held(e.hand(), e.held());
        if (e.more().isEmpty()) {
            event = new BlockPlaceEvent(block, replaced, Wire.block(e.w(), e.against()), held, player, e.build(), Wire.hand(e.hand()));
        } else {
            List<BlockState> all = new ArrayList<>(List.of(replaced));
            all.addAll(Wire.states(world, e.more()));
            event = new BlockMultiPlaceEvent(all, Wire.block(e.w(), e.against()), held, player, e.build(), Wire.hand(e.hand()));
        }
        EventBridge.call(e, event);
        if (event.canBuild() != e.build()) {
            e.build(event.canBuild());
        }
    }

    private static void piston(Events.PistonMove e) {
        Block block = Wire.block(e.w(), e.block());
        List<Block> moved = Wire.blocks(Wire.world(e.w()), e.blocks());
        EventBridge.call(e, e.extend() ? new BlockPistonExtendEvent(block, moved, Places.face(e.face()))
                : new BlockPistonRetractEvent(block, moved, Places.face(e.face())));
    }

    private static void burnt(Events.BlockBurn e) {
        EventBridge.call(e, new BlockBurnEvent(Wire.block(e.w(), e.block()), Wire.block(e.w(), e.from())));
    }

    private static void exploded(Events.BlockExplode e) {
        Block block = Wire.block(e.w(), e.block());
        List<Block> blocks = Wire.blocks(Wire.world(e.w()), e.blocks());
        BlockExplodeEvent event = new BlockExplodeEvent(
                block, Wire.state(block, e.s()), blocks, e.yield(), EntityEvents.BLASTS[e.result()]);
        EventBridge.call(e, event);
        List<Pos> left = Wire.places(event.blockList());
        if (!left.equals(e.blocks())) {
            e.blocks(left);
        }
        if (event.getYield() != e.yield()) {
            e.yield(event.getYield());
        }
    }

    private static void worldLoaded(Events.WorldLoad e) {
        EventBridge.call(e, new WorldLoadEvent(Wire.world(e.w())));
    }

    private static void worldUnloaded(Events.WorldUnload e) {
        EventBridge.call(e, new WorldUnloadEvent(Wire.world(e.w())));
    }

    private static void written(Events.SignChange e) {
        List<Component> lines = new ArrayList<>();
        e.lines().forEach(line -> lines.add(Wire.text(line)));
        SignChangeEvent event = new SignChangeEvent(Wire.block(e.w(), e.block()), Wire.player(e.p()),
                new ArrayList<>(lines), e.front() ? Side.FRONT : Side.BACK);
        if (EventBridge.call(e, event) && !event.lines().equals(lines)) {
            e.lines(event.lines().stream().map(line -> Wire.text(line == null ? Component.empty() : line)).toList());
        }
    }

    private static void dispensed(Events.BlockDispense e) {
        Vector velocity = Wire.vector(e.vel());
        Block block = Wire.block(e.w(), e.block());
        BlockDispenseEvent event = Wire.entity(e.onto()) instanceof LivingEntity wearer
                ? new BlockDispenseArmorEvent(block, Wire.item(e.it()), wearer)
                : new BlockDispenseEvent(block, Wire.item(e.it()), velocity);
        EventBridge.call(e, event);
        Item item = Stacks.toWire(event.getItem());
        if (!Wire.same(item, e.it())) {
            e.it(item);
        }
        Vector now = event.getVelocity();
        if (e.onto() == Entities.NOBODY && !now.equals(velocity)) {
            e.vel(new Vec(now.getX(), now.getY(), now.getZ()));
        }
    }

    private static void faded(Events.BlockFade e) {
        Block block = Wire.block(e.w(), e.block());
        EventBridge.call(e, new BlockFadeEvent(block, Wire.state(block, e.to())));
    }

    private static void cooked(Events.BlockCook e) {
        NamespacedKey name = e.recipe().isEmpty() ? null : NamespacedKey.fromString(e.recipe());
        Recipe recipe = name == null ? null : Bukkit.getRecipe(name);
        BlockCookEvent event = new BlockCookEvent(Wire.block(e.w(), e.block()), Wire.item(e.source()),
                Wire.item(e.result()), recipe instanceof CookingRecipe<?> cooking ? cooking : null);
        EventBridge.call(e, event);
        Item result = Stacks.toWire(event.getResult());
        if (!Wire.same(e.result(), result)) {
            e.result(result);
        }
    }

    private static void ignited(Events.BlockIgnite e) {
        BlockIgniteEvent.IgniteCause cause = IGNITIONS[e.cause()];
        Entity by = Wire.entity(e.by());
        boolean fromBlock = by == null && cause != BlockIgniteEvent.IgniteCause.EXPLOSION;
        EventBridge.call(e, new BlockIgniteEvent(Wire.block(e.w(), e.block()), cause, by,
                fromBlock ? Wire.block(e.w(), e.from()) : null));
    }

    private static void chunkLoaded(Events.ChunkLoad e) {
        HostWorld world = Wire.world(e.w());
        Chunk chunk = world.getChunkAt(e.x(), e.z(), false);
        EventBridge.call(e, new ChunkLoadEvent(chunk, e.fresh()));
        if (EventBridge.hasListener(EntitiesLoadEvent.getHandlerList())) {
            EventBridge.call(e, new EntitiesLoadEvent(chunk, Arrays.asList(chunk.getEntities())));
        }
        if (e.fresh()) {
            Populating.populate(world, chunk);
            EventBridge.call(e, new ChunkPopulateEvent(chunk));
        }
    }

    /** Runs on a thread of its own. */
    private static void generated(Events.ChunkGenerate e) {
        Terrain terrain = Wire.world(e.w()).terrain();
        if (terrain == null) {
            throw new OpException(Err.STATE, "no plugin makes the chunks of this world");
        }
        terrain.make(e);
    }

    private static void chunkUnloaded(Events.ChunkUnload e) {
        Chunk chunk = Wire.world(e.w()).getChunkAt(e.x(), e.z(), false);
        if (EventBridge.hasListener(EntitiesUnloadEvent.getHandlerList())) {
            EventBridge.call(e, new EntitiesUnloadEvent(chunk, Arrays.asList(chunk.getEntities())));
        }
        ChunkUnloadEvent event = new ChunkUnloadEvent(chunk, e.save());
        EventBridge.call(e, event);
        if (event.isSaveChunk() != e.save()) {
            e.save(event.isSaveChunk());
        }
    }

    private static List<BlockSet> changed(List<BlockState> blocks, List<BlockSet> before) {
        List<BlockSet> now = Wire.sets(blocks);
        return now.equals(before) ? null : now;
    }

    private static void treeGrown(Events.StructureGrow e) {
        HostWorld world = Wire.world(e.at().w());
        List<BlockState> blocks = Wire.states(world, e.blocks());
        Player player = Wire.entity(e.p()) instanceof Player grower ? grower : null;
        EventBridge.call(e, new StructureGrowEvent(
                Wire.location(e.at()), TREES[e.species()], e.bonemeal(), player, blocks));
        List<BlockSet> now = changed(blocks, e.blocks());
        if (now != null) {
            e.blocks(now);
        }
    }

    private static void fertilized(Events.BlockFertilize e) {
        List<BlockState> blocks = Wire.states(Wire.world(e.w()), e.blocks());
        Player player = Wire.entity(e.p()) instanceof Player gardener ? gardener : null;
        EventBridge.call(e, new BlockFertilizeEvent(Wire.block(e.w(), e.block()), player, blocks));
        List<BlockSet> now = changed(blocks, e.blocks());
        if (now != null) {
            e.blocks(now);
        }
    }

    private static void damaged(Events.BlockDamage e) {
        HostPlayer player = Wire.player(e.p());
        BlockDamageEvent event = new BlockDamageEvent(player, Wire.block(player, e.block()), Places.face(e.face()),
                Wire.item(e.held()), e.instant());
        EventBridge.call(e, event);
        if (event.getInstaBreak() != e.instant()) {
            e.instant(event.getInstaBreak());
        }
    }

    private static void flowed(Events.BlockFromTo e) {
        EventBridge.call(e, new BlockFromToEvent(Wire.block(e.w(), e.block()), Wire.block(e.w(), e.to())));
    }

    private static void decayed(Events.LeavesDecay e) {
        EventBridge.call(e, new LeavesDecayEvent(Wire.block(e.w(), e.block())));
    }

    private static void formed(Events.BlockForm e) {
        Block block = Wire.block(e.w(), e.block());
        BlockState planned = Wire.state(block, e.to());
        Entity by = Wire.entity(e.by());
        EventBridge.call(e, by == null ? new BlockFormEvent(block, planned) : new EntityBlockFormEvent(by, block, planned));
    }

    private static void grown(Events.BlockGrow e) {
        Block block = Wire.block(e.w(), e.block());
        EventBridge.call(e, new BlockGrowEvent(block, Wire.state(block, e.to())));
    }

    private static void updated(Events.BlockPhysics e) {
        EventBridge.call(e, new BlockPhysicsEvent(
                Wire.block(e.w(), e.block()), BlockForms.of(e.changed()), Wire.block(e.w(), e.from())));
    }

    private static void spread(Events.BlockSpread e) {
        Block block = Wire.block(e.w(), e.block());
        EventBridge.call(e, new BlockSpreadEvent(block, Wire.block(e.w(), e.from()), Wire.state(block, e.to())));
    }

    private static void powered(Events.BlockRedstone e) {
        BlockRedstoneEvent event = new BlockRedstoneEvent(Wire.block(e.w(), e.block()), e.old(), e.now());
        EventBridge.call(e, event);
        int now = Math.clamp(event.getNewCurrent(), 0, 15);
        if (now != e.now()) {
            e.now(now);
        }
    }
}
