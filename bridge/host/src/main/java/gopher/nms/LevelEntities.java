package gopher.nms;

import static gopher.nms.Official.call;

import gopher.live.Live;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.function.Consumer;
import java.util.function.Predicate;
import org.bukkit.Bukkit;
import org.bukkit.World;
import org.bukkit.entity.Entity;
import org.bukkit.util.BoundingBox;

/** What the official code and plugins ask a level about its entities: the ones of the core. */
public final class LevelEntities {
    private static final String LOOKUP = "ca.spottedleaf.moonrise.patches.chunk_system.level.entity.server.ServerEntityLookup";
    private static final String CHUNK = "ca.spottedleaf.moonrise.patches.chunk_system.level.entity.ChunkEntitySlices";
    private static final String WORLD = "world";
    private static final String HERE = "here";
    private static final String CALLBACK = "gopherLevelCallback";

    private static final Object DEFAULT_CALLBACK = Stand.in(Official.type("world.level.entity.LevelCallback"), Map.of());

    private LevelEntities() {}

    /** The lookup belongs to the level. Plugins may install callbacks on it. */
    public static Object of(Object level) {
        return Official.get(Official.get(level, "entityManager"), "entityGetter");
    }

    static Object create(Object level) {
        Object lookup = Official.allocate(Official.named(LOOKUP));
        Official.set(lookup, WORLD, LevelAccess.world(level));
        Official.set(lookup, "worldCallback", DEFAULT_CALLBACK);
        return lookup;
    }

    public static boolean canRemove(Object lookup, Object entity) {
        return Newcomers.isInGame(entity) && world(lookup) == LevelAccess.world(Official.get(entity, "level"));
    }

    /** The core owns the entities. Notify a plugin that wraps the level callback about official additions. */
    static void added(Object entity) {
        Object callback = Official.get(of(Official.get(entity, "level")), "worldCallback");
        if (callback != null && callback != DEFAULT_CALLBACK) {
            EntityAccess.set(entity, CALLBACK, callback);
            // The core has already accepted the entity. A plugin failure must not interrupt its setup.
            Hollow.attempt(() -> call(callback, "onCreated", entity));
            if (EntityAccess.get(entity, CALLBACK) != null) {
                Hollow.attempt(() -> call(callback, "onTrackingStart", entity));
            }
            if (EntityAccess.get(entity, CALLBACK) != null) {
                Hollow.attempt(() -> call(callback, "onTickingStart", entity));
            }
        }
    }

    /** Pair the notifications with the same listener even if a plugin has since replaced the level's callback. */
    public static void removed(Object entity, boolean destroyed) {
        Object callback = EntityAccess.get(entity, CALLBACK);
        if (callback != null) {
            EntityAccess.set(entity, CALLBACK, null);
            Hollow.attempt(() -> call(callback, "onTickingEnd", entity));
            Hollow.attempt(() -> call(callback, "onTrackingEnd", entity));
            if (destroyed) {
                Hollow.attempt(() -> call(callback, "onDestroyed", entity));
            }
        }
    }

    private static World world(Object lookup) {
        return (World) Official.get(lookup, WORLD);
    }

    private static Object official(Object lookup, Entity found) {
        return found == null || found.getWorld() != world(lookup) ? null : Handles.entity(found);
    }

    public static Object byNumber(Object lookup, int id) {
        return official(lookup, Live.entities().byId(id));
    }

    public static Object byId(Object lookup, UUID id) {
        return official(lookup, Bukkit.getEntity(id));
    }

    public static Iterable<Object> all(Object lookup) {
        return officials(world(lookup).getEntities());
    }

    public static Iterable<Object> inWorld(Object world) {
        return officials(((World) world).getEntities());
    }

    /** Those in a chunk, or null when it is not there. */
    public static Object chunk(Object lookup, int x, int z) {
        World world = world(lookup);
        if (!world.isChunkLoaded(x, z)) {
            return null;
        }
        Object chunk = Official.allocate(Official.named(CHUNK));
        Official.set(chunk, HERE, world.getChunkAt(x, z).getEntities());
        return chunk;
    }

    public static boolean isNobodyHere(Object chunk) {
        return ((Entity[]) Official.get(chunk, HERE)).length == 0;
    }

    public static List<Object> everybodyHere(Object chunk) {
        return officials(List.of((Entity[]) Official.get(chunk, HERE)));
    }

    public static Entity[] inChunk(Object level, int x, int z) {
        World world = LevelAccess.world(level);
        return world.isChunkLoaded(x, z) ? world.getChunkAt(x, z).getEntities() : new Entity[0];
    }

    private static List<Object> officials(Iterable<Entity> entities) {
        List<Object> all = new ArrayList<>();
        entities.forEach(entity -> all.add(Handles.entity(entity)));
        return all;
    }

    public static void ofKind(Object lookup, Object kind, Object consumer) {
        give(world(lookup).getEntities(), kind, official -> accept(consumer, official));
    }

    @SuppressWarnings("unchecked")
    public static void inside(Object lookup, Object box, Consumer<?> consumer) {
        give(near(lookup, box), null, official -> {
            ((Consumer<Object>) consumer).accept(official);
            return true;
        });
    }

    public static void ofKindInside(Object lookup, Object kind, Object box, Object consumer) {
        give(near(lookup, box), kind, official -> accept(consumer, official));
    }

    /** Gives all that fit the kind to a taker until that has enough. */
    private static void give(Iterable<Entity> candidates, Object kind, Predicate<Object> taker) {
        for (Object official : officials(candidates)) {
            Object fitting = kind == null ? official : call(kind, "tryCast", official);
            if (fitting != null && !taker.test(fitting)) {
                return;
            }
        }
    }

    private static boolean accept(Object consumer, Object official) {
        return !(boolean) call(call(consumer, "accept", official), "shouldAbort");
    }

    private static List<Entity> near(Object lookup, Object box) {
        return List.copyOf(world(lookup).getNearbyEntities(new BoundingBox(
                (double) Official.get(box, "minX"), (double) Official.get(box, "minY"), (double) Official.get(box, "minZ"),
                (double) Official.get(box, "maxX"), (double) Official.get(box, "maxY"), (double) Official.get(box, "maxZ"))));
    }
}
