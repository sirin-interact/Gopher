package gopher.nms;

import static gopher.nms.Official.call;

import gopher.live.Live;
import java.lang.reflect.InvocationHandler;
import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;
import java.util.function.Consumer;
import org.bukkit.Bukkit;
import org.bukkit.World;
import org.bukkit.entity.Entity;
import org.bukkit.util.BoundingBox;

/** What the official code asks a level about its entities: the ones of the core. */
public final class LevelEntities implements InvocationHandler {
    private static final String LOOKUP = "ca.spottedleaf.moonrise.patches.chunk_system.level.entity.EntityLookup";
    private static final Class<?> BOX = Official.type("world.phys.AABB");

    private final World world;

    private LevelEntities(World world) {
        this.world = world;
    }

    static Object of(Object level) {
        Class<?> type = Official.type("world.level.entity.LevelEntityGetter");
        return Proxy.newProxyInstance(type.getClassLoader(), new Class<?>[] {type}, new LevelEntities(LevelAccess.world(level)));
    }

    /** The same with the type that Paper has for it. */
    public static Object lookup(Object level) {
        Object lookup = Official.allocate(Official.named(LOOKUP));
        Official.set(lookup, "entities", of(level));
        return lookup;
    }

    private static LevelEntities behind(Object lookup) {
        return (LevelEntities) Proxy.getInvocationHandler(Official.get(lookup, "entities"));
    }

    public static Object get(Object lookup, int number) {
        return behind(lookup).get(new Object[] {number});
    }

    public static Object get(Object lookup, UUID id) {
        return behind(lookup).get(new Object[] {id});
    }

    public static Iterable<?> all(Object lookup) {
        return officials(behind(lookup).world.getEntities());
    }

    public static void each(Object lookup, Object kind, Object consumer) {
        behind(lookup).get(new Object[] {kind, consumer});
    }

    public static void each(Object lookup, Object box, Consumer<?> consumer) {
        behind(lookup).get(new Object[] {box, consumer});
    }

    public static void each(Object lookup, Object kind, Object box, Object consumer) {
        behind(lookup).get(new Object[] {kind, box, consumer});
    }

    @Override
    public Object invoke(Object self, Method method, Object[] arguments) {
        return switch (method.getName()) {
            case "get" -> get(arguments);
            case "getAll" -> officials(world.getEntities());
            case "toString" -> "entities of " + world.getName();
            case "hashCode" -> world.hashCode();
            case "equals" -> self == arguments[0];
            default -> throw new UnsupportedOperationException(method.toString());
        };
    }

    private static List<Object> officials(Iterable<Entity> entities) {
        List<Object> all = new ArrayList<>();
        entities.forEach(entity -> all.add(Handles.entity(entity)));
        return all;
    }

    /** By number, by id, or all that fit the type and the box, each given to the last argument until that has enough. */
    private Object get(Object[] arguments) {
        if (arguments.length == 1) {
            Entity found = arguments[0] instanceof UUID id ? Bukkit.getEntity(id) : Live.entities().byId((int) arguments[0]);
            return found == null || found.getWorld() != world ? null : Handles.entity(found);
        }
        Object kind = null;
        List<Entity> candidates = null;
        for (Object argument : arguments) {
            if (BOX.isInstance(argument)) {
                candidates = List.copyOf(world.getNearbyEntities(box(argument)));
            } else if (argument != arguments[arguments.length - 1]) {
                kind = argument;
            }
        }
        for (Object official : officials(candidates == null ? world.getEntities() : candidates)) {
            Object fitting = kind == null ? official : call(kind, "tryCast", official);
            if (fitting != null && !accept(arguments[arguments.length - 1], fitting)) {
                break;
            }
        }
        return null;
    }

    @SuppressWarnings("unchecked")
    private static boolean accept(Object consumer, Object official) {
        if (consumer instanceof Consumer<?> all) {
            ((Consumer<Object>) all).accept(official);
            return true;
        }
        return !(boolean) call(call(consumer, "accept", official), "shouldAbort");
    }

    private static BoundingBox box(Object box) {
        return new BoundingBox((double) Official.get(box, "minX"), (double) Official.get(box, "minY"), (double) Official.get(box, "minZ"),
                (double) Official.get(box, "maxX"), (double) Official.get(box, "maxY"), (double) Official.get(box, "maxZ"));
    }
}
