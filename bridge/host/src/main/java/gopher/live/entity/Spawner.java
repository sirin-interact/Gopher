package gopher.live.entity;

import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.world.Places;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtWriter;
import java.util.Map;
import java.util.function.Consumer;
import org.bukkit.Location;
import org.bukkit.entity.AbstractArrow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Item;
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
            throw new IllegalArgumentException("Cannot spawn an entity for " + wanted.getName());
        }
        return general;
    }

    /** An entity that is not in the world yet, so that a plugin can change it before anybody sees it. */
    public static Entity make(Location at, EntityType type, Compound data) {
        HostEntity entity = (HostEntity) Live.entities().byId(
                Live.core().worldMake(Places.toWire(at), Registries.ENTITIES.of(type), NbtWriter.network(data)));
        entity.outside(true);
        return entity;
    }

    /** Whether nobody has forbidden it. */
    public static boolean add(Entity entity, SpawnReason reason) {
        ((HostEntity) entity).outside(false);
        return Live.core().worldAdd(entity.getEntityId(), reason.name());
    }

    public static Entity spawn(
            Location at, EntityType type, Compound data, Consumer<Entity> change, SpawnReason reason) {
        if (at.getWorld() == null) {
            throw new IllegalArgumentException("the location has no world");
        }
        if (change == null) {
            return Live.entities().byId(Live.core().worldSpawn(
                    Places.toWire(at), Registries.ENTITIES.of(type), NbtWriter.network(data), reason.name()));
        }
        Entity entity = make(at, type, data);
        change.accept(entity);
        add(entity, reason);
        return entity;
    }

    public static <T extends Entity> T spawn(
            Location at, Class<T> type, Consumer<? super T> change, SpawnReason reason) {
        Consumer<Entity> typed = change == null ? null : entity -> change.accept(type.cast(entity));
        return type.cast(spawn(at, typeOf(type), Compound.EMPTY, typed, reason));
    }

    public static Item drop(Location at, ItemStack item, boolean scattered, Consumer<? super Item> change) {
        if (item == null || item.isEmpty()) {
            throw new IllegalArgumentException("cannot drop nothing");
        }
        if (change == null) {
            return (Item) Live.entities().byId(
                    Live.core().worldDropItem(Places.toWire(at), Stacks.toWire(item), scattered));
        }
        Compound data = Compound.builder().put("Item", Stacks.toTemplate(item))
                .put("scattered", scattered ? true : null).build();
        return (Item) spawn(at, EntityType.ITEM, data, entity -> change.accept((Item) entity), SpawnReason.CUSTOM);
    }
}
