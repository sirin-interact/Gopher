package gopher.live.entity;

import gopher.gen.Err;
import gopher.gen.OpException;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.world.HostWorld;
import gopher.live.world.Places;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtWriter;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ThreadLocalRandom;
import java.util.function.Consumer;
import org.bukkit.Location;
import org.bukkit.World;
import org.bukkit.entity.AbstractArrow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Item;
import org.bukkit.entity.Mob;
import org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason;
import org.bukkit.inventory.ItemStack;

/** Brings new entities into the worlds. */
public final class Spawner {
    /** General types of the API and the kind that is meant. */
    private static final Map<String, EntityType> USUAL = Map.of(
            AbstractArrow.class.getName(), EntityType.ARROW,
            "org.bukkit.entity.TippedArrow", EntityType.ARROW,
            "org.bukkit.entity.Boat", EntityType.OAK_BOAT,
            "org.bukkit.entity.ChestBoat", EntityType.OAK_CHEST_BOAT,
            "org.bukkit.entity.Minecart", EntityType.MINECART,
            "org.bukkit.entity.ThrownPotion", EntityType.SPLASH_POTION,
            "org.bukkit.entity.SizedFireball", EntityType.FIREBALL,
            "org.bukkit.entity.Fireball", EntityType.FIREBALL,
            "org.bukkit.entity.Hanging", EntityType.ITEM_FRAME,
            "org.bukkit.entity.LingeringPotion", EntityType.LINGERING_POTION);

    /** How things fall, as the core lets them fall when no function wants to see them first. */
    private static final int DROP_DELAY = 10;
    private static final double DROP_SPEED = 0.2;
    private static final double DROP_SPREAD = 0.1;
    private static final double INSIDE_BLOCK = 0.25;

    private static final Compound NAMELESS_ITEM = Compound.builder()
            .put("Item", Compound.builder().put("id", "minecraft:stone").put("count", 1).build())
            .put("PickupDelay", (short) DROP_DELAY).build();
    private static final Compound VARIED = Compound.of("varied", Nbt.flag(true));

    private Spawner() {}

    public static EntityType typeOf(Class<? extends Entity> wanted) {
        EntityType usual = USUAL.get(wanted.getName());
        if (usual != null) {
            return usual;
        }
        EntityType general = null;
        for (EntityType type : EntityType.values()) {
            Class<?> api = type.getEntityClass();
            if (api == wanted) {
                return type;
            }
            if (general == null && api != null && wanted.isAssignableFrom(api) && type != EntityType.PLAYER) {
                general = type;
            }
        }
        if (general == null) {
            throw new IllegalArgumentException("no type of entity is a " + wanted.getName());
        }
        return general;
    }

    /** An entity that is not in the world yet, so that a plugin can change it before anybody sees it. */
    public static Entity make(Location at, EntityType type, Compound data) {
        HostEntity entity = (HostEntity) Live.entities().byId(
                Live.core().worldMake(Places.toWire(at), Registries.ENTITIES.of(type), NbtWriter.network(whole(type, data))));
        entity.outside(true);
        return entity;
    }

    /** Make defaults visible to the consumer before the entity is added to the world. */
    private static Compound whole(EntityType type, Compound data) {
        if (type == EntityType.EXPERIENCE_ORB && !data.has("Paper.ExpData")) {
            return data.with("Paper.ExpData", Compound.of("reason", "CUSTOM"));
        }
        return type == EntityType.ITEM && data.get("Item") == null ? NAMELESS_ITEM : data;
    }

    /** Whether nobody has forbidden it. Some plugins remove an entity before it is there, because they only want to measure it. */
    public static boolean add(Entity entity, SpawnReason reason) {
        ((HostEntity) entity).outside(false);
        try {
            return Live.core().worldAdd(entity.getEntityId(), reason.name());
        } catch (OpException e) {
            if (e.code == Err.GONE) {
                return false;
            }
            throw e;
        }
    }

    /** The API promises an entity even when somebody has forbidden it. That one is in no world and never will be. */
    static Entity present(int id, Location at, EntityType type, Compound data) {
        Entity entity = Live.entities().byId(id);
        if (entity == null) {
            entity = make(at, type, data);
            entity.remove();
        }
        return entity;
    }

    private static boolean isClosed(World world) {
        return world instanceof HostWorld host && !host.isOpen();
    }

    /** Nobody comes into a closed world. The entity that the API promises is made for an open one, and never is there. */
    private static Entity nowhere(Location at, EntityType type, Compound data, Consumer<Entity> change) {
        Location open = at.clone();
        open.setWorld(Live.worlds().all().getFirst());
        Entity entity = make(open, type, data.without("varied")); // or the core loads the land there for its looks
        if (change != null) {
            change.accept(entity);
        }
        entity.remove();
        return entity;
    }

    public static Entity spawn(
            Location at, EntityType type, Compound data, Consumer<Entity> change, SpawnReason reason) {
        if (at.getWorld() == null) {
            throw new IllegalArgumentException("the location has no world");
        }
        if (isClosed(at.getWorld())) {
            return nowhere(at, type, data, change);
        }
        if (change == null) {
            return present(Live.core().worldSpawn(
                    Places.toWire(at), Registries.ENTITIES.of(type), NbtWriter.network(whole(type, data)), reason.name()), at, type, data);
        }
        Entity entity = make(at, type, data);
        change.accept(entity);
        add(entity, reason);
        return entity;
    }

    public static <T extends Entity> T spawn(
            Location at, Class<T> type, boolean varied, Consumer<? super T> change, SpawnReason reason) {
        Consumer<Entity> typed = change == null ? null : entity -> change.accept(type.cast(entity));
        return type.cast(spawn(at, typeOf(type), varied, typed, reason));
    }

    /** Only mobs come in many varieties. Theirs are there before a plugin changes them. */
    public static Entity spawn(Location at, EntityType type, boolean varied, Consumer<Entity> change, SpawnReason reason) {
        Class<?> api = type.getEntityClass();
        return spawn(at, type, varied && api != null && Mob.class.isAssignableFrom(api) ? VARIED : Compound.EMPTY, change, reason);
    }

    public static Item drop(Location at, ItemStack item, boolean scattered, Consumer<? super Item> change) {
        if (item == null || item.isEmpty()) {
            throw new IllegalArgumentException("cannot drop nothing");
        }
        Compound data = Compound.builder().put("Item", Stacks.toTemplate(item)).put("PickupDelay", (short) DROP_DELAY)
                .put("Motion", List.of(around(DROP_SPREAD), DROP_SPEED, around(DROP_SPREAD))).build();
        if (change == null && !isClosed(at.getWorld())) {
            return (Item) present(
                    Live.core().worldDropItem(Places.toWire(at), Stacks.toWire(item), scattered), at, EntityType.ITEM, data);
        }
        Location place = scattered
                ? at.clone().add(around(INSIDE_BLOCK), around(INSIDE_BLOCK), around(INSIDE_BLOCK)) : at;
        Consumer<Entity> typed = change == null ? null : entity -> change.accept((Item) entity);
        return (Item) spawn(place, EntityType.ITEM, data, typed, SpawnReason.CUSTOM);
    }

    private static double around(double spread) {
        return ThreadLocalRandom.current().nextDouble(-spread, spread);
    }
}
