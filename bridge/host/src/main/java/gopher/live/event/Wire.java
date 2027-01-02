package gopher.live.event;

import gopher.gen.BlockSet;
import gopher.gen.Item;
import gopher.gen.Loc;
import gopher.gen.OpException;
import gopher.gen.Pos;
import gopher.gen.Vec;
import gopher.live.Fields;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.entity.Entities;
import gopher.live.player.HostPlayer;
import gopher.live.world.HostWorld;
import gopher.live.world.Places;
import gopher.live.world.state.BlockStates;
import gopher.value.block.BlockForms;
import gopher.value.damage.DamageSources;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.text.Texts;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.List;
import net.kyori.adventure.text.Component;
import org.bukkit.Location;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.block.BlockState;
import org.bukkit.damage.DamageSource;
import org.bukkit.damage.DamageType;
import org.bukkit.entity.Entity;
import org.bukkit.event.Event.Result;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.util.Vector;

/** Values of events in both forms. */
final class Wire {
    /** Where a block could be named but is not. */
    static final int DENIED = 0;
    private static final int NOWHERE = Integer.MIN_VALUE;
    private static final int OFF_HAND = 1;
    private static final int NO_HAND = 255;
    private static final int NO_FACE = 255;
    private static final Result[] RESULTS = {Result.DENY, Result.DEFAULT, Result.ALLOW};

    private Wire() {}

    /** The event is about somebody or something that is not there any more, so that there is nothing to tell. */
    static final class Gone extends RuntimeException {
        private static final long serialVersionUID = 1L;

        private Gone(int id) {
            super(id + " is gone", null, false, false);
        }
    }

    private static Entity find(int id) {
        HostPlayer leaver = Live.onServerThread() ? Live.leavers().byId(id) : null;
        return leaver == null ? Live.entities().byId(id) : leaver;
    }

    private static Entity present(int id) {
        Entity entity = find(id);
        if (entity == null && id >= 0) {
            throw new Gone(id);
        }
        return entity;
    }

    static HostPlayer player(int id) {
        if (present(id) instanceof HostPlayer player) {
            return player;
        }
        throw new IllegalStateException("the core named an unknown player " + id);
    }

    /** An entity that has to exist while the event runs. */
    static <T> T entity(int id, Class<T> type) {
        Entity entity = present(id);
        if (!type.isInstance(entity)) {
            throw new IllegalStateException("the core named " + entity + " where a " + type.getSimpleName() + " belongs");
        }
        return type.cast(entity);
    }

    static <T extends Entity> List<T> entities(int[] ids, Class<T> type) {
        List<T> entities = new ArrayList<>(ids.length);
        for (int id : ids) {
            entities.add(entity(id, type));
        }
        return entities;
    }

    /** The numbers of entities. A plugin may have put null among them, which is nobody. */
    static int[] ids(Collection<? extends Entity> entities) {
        return entities.stream().mapToInt(Entities::idOf).toArray();
    }

    /** An entity that may be missing. */
    static Entity entity(int id) {
        return id == Entities.NOBODY ? null : find(id);
    }

    static HostWorld world(int id) {
        HostWorld world = Live.worlds().byId(id);
        if (world != null) {
            return world;
        }
        try {
            Live.core().worldLoaded(id, 0, 0);
        } catch (OpException e) {
            Live.requireGone(e);
            throw new Gone(id);
        }
        throw new IllegalStateException("the core named an unknown world " + id);
    }

    static Block block(int world, Pos at) {
        return at.y() == NOWHERE ? null : world(world).getBlockAt(at.x(), at.y(), at.z());
    }

    /** The side of a block that something has hit, or null. */
    static BlockFace face(int face) {
        return face == NO_FACE ? null : Places.face(face);
    }

    static Block block(Entity where, Pos at) {
        return at.y() == NOWHERE ? null : where.getWorld().getBlockAt(at.x(), at.y(), at.z());
    }

    static List<Block> blocks(HostWorld world, List<Pos> places) {
        List<Block> blocks = new ArrayList<>(places.size());
        for (Pos at : places) {
            blocks.add(world.getBlockAt(at.x(), at.y(), at.z()));
        }
        return blocks;
    }

    static List<Pos> places(List<Block> blocks) {
        List<Pos> places = new ArrayList<>(blocks.size());
        for (Block block : blocks) {
            places.add(new Pos(block.getX(), block.getY(), block.getZ()));
        }
        return places;
    }

    static BlockState state(Block block, int state) {
        return BlockStates.planned(block, BlockForms.of(state));
    }

    static List<BlockState> states(HostWorld world, List<BlockSet> blocks) {
        List<BlockState> states = new ArrayList<>(blocks.size());
        for (BlockSet block : blocks) {
            states.add(state(world.getBlockAt(block.x(), block.y(), block.z()), block.s()));
        }
        return states;
    }

    static List<BlockSet> sets(List<BlockState> states) {
        List<BlockSet> blocks = new ArrayList<>(states.size());
        for (BlockState state : states) {
            blocks.add(new BlockSet(state.getX(), state.getY(), state.getZ(), BlockForms.stateOf(state.getBlockData())));
        }
        return blocks;
    }

    /** The one to blame has hit by himself unless the core names somebody else. */
    static DamageSource source(int type, int by, int direct, Loc at) {
        Entity culprit = entity(by);
        return DamageSources.of(Registries.DAMAGE.get(type), culprit, direct == Entities.NOBODY ? culprit : entity(direct),
                at == null ? null : location(at));
    }

    /** What takes an entity down at this moment. Something without a kind when it was no damage. */
    static DamageSource harm(Entity hit, Entity by) {
        if (!(((Fields) hit).field("harm") instanceof Compound harm)) {
            return DamageSources.of(DamageType.GENERIC, by, by, null);
        }
        Location at = null;
        if (!harm.list("at").isEmpty()) {
            List<Object> place = harm.list("at");
            at = new Location(hit.getWorld(), (double) place.get(0), (double) place.get(1), (double) place.get(2));
        }
        Entity culprit = entity(harm.integer("by", Entities.NOBODY));
        Entity direct = entity(harm.integer("direct", Entities.NOBODY));
        return DamageSources.of(Registries.DAMAGE.get(harm.integer("type", 0)), culprit, direct == null ? culprit : direct, at);
    }

    static Location location(Loc place) {
        return Places.toJava(place);
    }

    static Vector vector(Vec vec) {
        return new Vector(vec.x(), vec.y(), vec.z());
    }

    static Component text(byte[] text) {
        return text == null ? null : Texts.fromBytes(text);
    }

    static byte[] text(Component text) {
        return text == null ? null : Texts.toBytes(text);
    }

    static ItemStack item(Item item) {
        return Stacks.fromWire(item);
    }

    /** Nothing is null for old events. */
    static ItemStack itemOrNull(Item item) {
        return item == null || item.id() < 0 ? null : Stacks.fromWire(item);
    }

    static List<ItemStack> items(List<Item> items) {
        List<ItemStack> stacks = new ArrayList<>(items.size());
        for (Item item : items) {
            stacks.add(Stacks.fromWire(item));
        }
        return stacks;
    }

    static List<Item> wire(List<ItemStack> stacks) {
        List<Item> items = new ArrayList<>(stacks.size());
        for (ItemStack stack : stacks) {
            Item item = Stacks.toWire(stack);
            if (item.id() >= 0) {
                items.add(item);
            }
        }
        return items;
    }

    static boolean same(Item one, Item other) {
        return one == other || one != null && other != null && one.id() == other.id() && one.count() == other.count()
                && Arrays.equals(one.patch(), other.patch());
    }

    static EquipmentSlot hand(int hand) {
        return hand == NO_HAND ? null : hand == OFF_HAND ? EquipmentSlot.OFF_HAND : EquipmentSlot.HAND;
    }

    static Result result(int number) {
        return RESULTS[number];
    }

    static int number(Result result) {
        return switch (result) {
            case DENY -> 0;
            case DEFAULT -> 1;
            case ALLOW -> 2;
        };
    }
}
