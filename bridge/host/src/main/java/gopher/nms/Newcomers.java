package gopher.nms;

import static gopher.nms.EntityAccess.get;
import static gopher.nms.EntityAccess.set;
import static gopher.nms.Official.call;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.type;

import com.google.common.collect.ImmutableList;
import gopher.gen.EntityInfo;
import gopher.gen.Vec;
import gopher.live.Registries;
import gopher.live.entity.HostEntity;
import gopher.live.entity.Spawner;
import gopher.live.player.HostPlayer;
import gopher.live.world.Places;
import gopher.value.nbt.Compound;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import java.util.function.Consumer;
import java.util.function.Supplier;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Registry;
import org.bukkit.World;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Item;
import org.bukkit.entity.LivingEntity;
import org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason;
import org.bukkit.event.entity.EntityRemoveEvent;

/**
 * Entities that plugins make from official classes or from their own subclasses. As soon as one is added to a level, there is
 * a real one in the core behind it. Until then it exists only for the packets of the plugin.
 */
public final class Newcomers {
    private static final String PASSENGERS = "passengers";
    private static final String VEHICLE = "vehicle";
    /** Those that nobody could make again, because their classes belong to plugins. Only the server thread touches them. */
    private static final List<Own> OWN = new ArrayList<>();

    private record Own(Object official, HostEntity host, boolean ticks) {}

    private Newcomers() {}

    public static Object tracker(Object entity) {
        return get(entity, "trackedEntity");
    }

    public static void track(Object entity, Object tracker) {
        set(entity, "trackedEntity", tracker);
    }

    /** Give placement handlers a chance to cancel or adjust the shot before adding it to the level. */
    public static Object delayedShot(Object projectile, Object level, Object stack, double x, double y, double z,
            float speed, float spread) {
        call(projectile, "shoot", x, y, z, speed, spread);
        Object delayed = Official.allocate(type("world.entity.projectile.Projectile$Delayed"));
        Supplier<Object> launch = () -> Official.callStatic(type("world.entity.projectile.Projectile"),
                "spawnProjectile", projectile, level, stack);
        Official.set(delayed, "launch", launch);
        return delayed;
    }

    public static Object launch(Object delayed) {
        return ((Supplier<?>) Official.get(delayed, "launch")).get();
    }

    public static Object drop(Object self, Object stack, boolean scattered, Object prediction, boolean trace,
            boolean fireEvent, Consumer<Item> change) {
        return drop(self, stack, scattered, trace, fireEvent, change);
    }

    public static Object drop(Object self, Object stack, boolean scattered, boolean trace, boolean fireEvent,
            Consumer<Item> change) {
        LivingEntity from = (LivingEntity) Handles.entityOf(self);
        if (from == null || (boolean) call(stack, "isEmpty")) {
            return null;
        }
        Item dropped = Spawner.drop(from.getEyeLocation(), Bridges.fromOfficial(stack), scattered, item -> {
            if (trace) {
                item.setThrower(from.getUniqueId());
            }
            if (change != null) {
                change.accept(item);
            }
        });
        if (fireEvent && from instanceof org.bukkit.entity.Player player
                && !new org.bukkit.event.player.PlayerDropItemEvent(player, dropped).callEvent()) {
            dropped.remove();
            return null;
        }
        return Handles.entity(dropped);
    }

    private static HostEntity host(Object official) {
        return get(official, "bukkitEntity") instanceof HostEntity host ? host : null;
    }

    /** Whether the core has it in a world, and not only a plugin. */
    static boolean isInGame(Object official) {
        HostEntity host = host(official);
        return host != null && !host.isGone() && (boolean) get(official, "valid");
    }

    /** Makes the entity of the core, which is in no world yet. */
    static HostEntity prepare(Object official) {
        HostEntity known = host(official);
        if (known != null) {
            return known;
        }
        HostEntity host = (HostEntity) Spawner.make(placeOf(official), typeOf(official), saved(official));
        if (viewOf(official) instanceof HostEntity own) {
            own.standFor(host);
            host = own;
        }
        host.official(official);
        set(official, "bukkitEntity", host);
        call(official, "setId", host.getEntityId());
        return host;
    }

    private static EntityType typeOf(Object official) {
        return Constants.ofEntityType(call(official, "getType"));
    }

    private static Location placeOf(Object official) {
        World world = LevelAccess.world(call(official, "level"));
        return new Location(world, (double) call(official, "getX"), (double) call(official, "getY"),
                (double) call(official, "getZ"), (float) call(official, "getYRot"), (float) call(official, "getXRot"));
    }

    /** What the class of a plugin wants everybody to see, or null. */
    private static Object viewOf(Object official) {
        for (Class<?> each = official.getClass(); !each.getName().startsWith("net.minecraft."); each = each.getSuperclass()) {
            if (Arrays.stream(each.getDeclaredMethods()).anyMatch(method -> method.getName().equals("getBukkitEntity"))) {
                return call(official, "getBukkitEntity");
            }
        }
        return null;
    }

    /** The constructor of a class that a plugin extends for its own entities. */
    public static void view(Object view, Object server, Object official) {
        if (view instanceof HostEntity host) {
            host.official(official);
            UUID id = (UUID) call(official, "getUUID");
            EntityType type = typeOf(official);
            host.sketch((int) call(official, "getId"), id, type, () -> new EntityInfo((int) call(official, "getId"), id, Registries.ENTITIES.of(type),
                    Places.toWire(placeOf(official)), new Vec(0, 0, 0), 0, null));
        }
    }

    /** What the game would write into the file of the world. */
    static Compound saved(Object official) {
        Object output = TileAccess.output(Internals.hollow().data().access);
        call(official, "saveWithoutId", output);
        return Bridges.fromTag(call(output, "buildResult"));
    }

    public static boolean add(Object entities, Object official) {
        return add(entities, official, SpawnReason.DEFAULT);
    }

    /** Answers whether it is in the world now. */
    public static boolean add(Object level, Object official, SpawnReason reason) {
        if (isInGame(official) || (boolean) call(official, "isRemoved")) {
            return false;
        }
        List<?> riders = (List<?>) get(official, PASSENGERS);
        Object vehicle = get(official, VEHICLE);
        riders.forEach(Newcomers::detach);
        detach(official);
        HostEntity host = prepare(official);
        EntityAccess.describe(official, host);
        host.setPersistent((boolean) get(official, "persist"));
        boolean own = isOwn(official);
        boolean ticks = own && declaresTick(official.getClass());
        if (ticks) {
            host.field("still", (byte) 1);
        }
        if (!Spawner.add(host, reason)) {
            return false;
        }
        inWorld(official, true);
        LevelEntities.added(official);
        if (own) {
            OWN.add(new Own(official, host, ticks));
        }
        if (!ticks) {
            Hollow.attempt(() -> MobMinds.adoptOwn(official, host));
        }
        riders.forEach(rider -> ride(rider, official, true, true));
        if (vehicle != null) {
            ride(official, vehicle, true, true);
        }
        return true;
    }

    public static void addAll(Object level, Object official) {
        addAll(level, official, SpawnReason.DEFAULT);
    }

    public static boolean addAll(Object level, Object official, SpawnReason reason) {
        List<?> riders = List.copyOf((List<?>) get(official, PASSENGERS));
        boolean added = add(level, official, reason);
        riders.stream().filter(rider -> !isInGame(rider)).forEach(rider -> addAll(level, rider, reason));
        return added;
    }

    /** Whether its class belongs to a plugin. */
    static boolean isOwn(Object official) {
        return !official.getClass().getName().startsWith("net.minecraft.");
    }

    private static boolean declaresTick(Class<?> type) {
        for (Class<?> each = type; !each.getName().startsWith("net.minecraft."); each = each.getSuperclass()) {
            try {
                each.getDeclaredMethod("tick");
                return true;
            } catch (NoSuchMethodException e) {
                continue;
            }
        }
        return false;
    }

    /**
     * The class of a plugin wants what the game does with such an entity in every tick, besides its own work. From then on the core
     * does it.
     */
    public static void live(Object official) {
        HostEntity host = host(official);
        if (host == null || host.isGone() || (boolean) get(official, "lively")) {
            return;
        }
        set(official, "lively", true);
        host.field("still", (byte) 0);
        Hollow.attempt(() -> MobMinds.adoptOwn(official, host));
    }

    /** What plugins have changed goes to the core, then the classes of plugins get their tick. */
    static void tick() {
        EntityAccess.settle();
        OWN.removeIf(own -> {
            boolean gone = own.host.isGone();
            if (gone) {
                farewell(own.official, "DISCARDED");
            }
            return gone;
        });
        for (Own own : List.copyOf(OWN)) {
            if (own.ticks && !own.host.isGone()) {
                Hollow.attempt(() -> {
                    Handles.entity(own.host);
                    set(own.official, PASSENGERS, ImmutableList.copyOf(passengers(own.official)));
                    set(own.official, "tickCount", (int) get(own.official, "tickCount") + 1);
                    call(own.official, "tick");
                });
            }
        }
        EntityAccess.settle();
    }

    static void inWorld(Object official, boolean present) {
        set(official, "valid", present);
        set(official, "inWorld", present);
    }

    /** The core has no such entity any more. */
    static void farewell(Object official, String why) {
        inWorld(official, false);
        if (get(official, "removalReason") == null) {
            set(official, "removalReason", constant(type("world.entity.Entity$RemovalReason"), why));
        }
    }

    public static void remove(Object official, Object reason) {
        HostEntity host = host(official);
        if (host != null && !host.isGone() && !(host instanceof HostPlayer)) {
            host.remove();
            inWorld(official, false);
        }
        call(official, "setRemoved", reason);
    }

    public static void remove(Object official, Object reason, EntityRemoveEvent.Cause cause) {
        call(official, "remove", reason);
    }

    public static void discard(Object official, EntityRemoveEvent.Cause cause) {
        call(official, "discard");
    }

    // ---- riding ----

    public static Object vehicle(Object official) {
        Object own = get(official, VEHICLE);
        if (own != null || !isInGame(official)) {
            return own;
        }
        Entity real = host(official).getVehicle();
        return real == null ? null : Handles.entity(real);
    }

    /** The real ones, and those that a plugin only shows. */
    public static List<Object> passengers(Object official) {
        List<?> own = (List<?>) get(official, PASSENGERS);
        if (!isInGame(official)) {
            return new ArrayList<>(own);
        }
        List<Object> all = new ArrayList<>();
        host(official).getPassengers().forEach(rider -> all.add(Handles.entity(rider)));
        own.stream().filter(rider -> get(rider, VEHICLE) == official && !all.contains(rider)).forEach(all::add);
        return all;
    }

    public static Object firstPassenger(Object official) {
        List<Object> all = passengers(official);
        return all.isEmpty() ? null : all.getFirst();
    }

    public static boolean ride(Object rider, Object vehicle) {
        return ride(rider, vehicle, false, true);
    }

    /** Between two real ones the core decides. Otherwise it stays among the plugins until both of them are real. */
    public static boolean ride(Object rider, Object vehicle, boolean force, boolean told) {
        if (rider == vehicle || vehicle(rider) == vehicle) {
            return false;
        }
        if (isInGame(rider) && isInGame(vehicle)) {
            detach(rider);
            return host(vehicle).addPassenger(host(rider));
        }
        stopRiding(rider);
        set(rider, VEHICLE, vehicle);
        set(vehicle, PASSENGERS, ImmutableList.builder().addAll((List<?>) get(vehicle, PASSENGERS)).add(rider).build());
        return true;
    }

    private static void detach(Object rider) {
        Object vehicle = get(rider, VEHICLE);
        if (vehicle != null) {
            set(rider, VEHICLE, null);
            set(vehicle, PASSENGERS, ((List<?>) get(vehicle, PASSENGERS)).stream().filter(other -> other != rider)
                    .collect(ImmutableList.toImmutableList()));
        }
    }

    public static void stopRiding(Object official) {
        detach(official);
        if (isInGame(official)) {
            host(official).leaveVehicle();
        }
    }

    public static void stopRiding(Object official, boolean forced) {
        call(official, "stopRiding");
    }

    /** The core finds the place for whoever gets off. */
    public static void gotOff(Object official, Object vehicle) {}

    // ---- players ----

    public static void teleport(Object listener, double x, double y, double z, float yaw, float pitch) {
        if (host(Official.get(listener, "player")) instanceof HostPlayer player) {
            player.teleport(new Location(player.getWorld(), x, y, z, yaw, pitch));
        }
    }

    public static void teleport(Object listener, Location to) {
        teleport(listener, to.getX(), to.getY(), to.getZ(), to.getYaw(), to.getPitch());
    }

    public static void teleport(Object listener, Object change, Set<?> relative) {
        Class<?> places = type("world.entity.PositionMoveRotation");
        Object player = Official.get(listener, "player");
        Object place = Official.callStatic(places, "calculateAbsolute",
                Official.callStatic(places, "of", player), change, relative);
        Object position = call(place, "position");
        teleport(listener, (double) Official.get(position, "x"), (double) Official.get(position, "y"), (double) Official.get(position, "z"),
                (float) call(place, "yRot"), (float) call(place, "xRot"));
    }

    /** Nobody listens to the noises of a hollow level. */
    public static void nothing(Object level, Object event, Object place, Object cause) {}

    static Object manager(Object level) {
        Object manager = Official.allocate(type("world.level.entity.PersistentEntitySectionManager"));
        Hollow.fillCollections(manager);
        Official.set(manager, "entityGetter", LevelEntities.create(level));
        return manager;
    }

    public static boolean isLoaded(Object manager, UUID id) {
        return Bukkit.getEntity(id) != null;
    }
}
