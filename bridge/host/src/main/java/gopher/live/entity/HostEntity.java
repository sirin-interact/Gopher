package gopher.live.entity;

import gopher.boot.HostSender;
import gopher.gen.Core;
import gopher.gen.EntityInfo;
import gopher.gen.Err;
import gopher.gen.Flag;
import gopher.gen.Loc;
import gopher.gen.Num;
import gopher.gen.OpException;
import gopher.gen.Vec;
import gopher.gen.Why;
import gopher.live.Enums;
import gopher.live.Fields;
import gopher.live.Live;
import gopher.live.inventory.Mirrors;
import gopher.live.schedule.EntityTasks;
import gopher.live.world.Places;
import gopher.nms.Handles;
import gopher.synth.Missing;
import gopher.value.UnsafeMethods;
import gopher.value.data.DataComponents;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.nbt.Snbt;
import gopher.value.persistent.DataContainer;
import gopher.value.text.Texts;
import io.papermc.paper.datacomponent.DataComponentType;
import io.papermc.paper.entity.TeleportFlag;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.function.Consumer;
import java.util.function.IntFunction;
import java.util.function.Predicate;
import java.util.function.Supplier;
import java.util.function.UnaryOperator;
import net.kyori.adventure.identity.Identity;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.pointer.Pointers;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.event.HoverEvent;
import org.bukkit.EntityEffect;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.block.BlockFace;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntitySnapshot;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Player;
import org.bukkit.entity.Pose;
import org.bukkit.entity.SpawnCategory;
import org.bukkit.entity.minecart.CommandMinecart;
import org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason;
import org.bukkit.event.entity.EntityDamageEvent;
import org.bukkit.event.player.PlayerTeleportEvent.TeleportCause;
import org.bukkit.metadata.MetadataValue;
import org.bukkit.permissions.PermissibleBase;
import org.bukkit.persistence.PersistentDataContainer;
import org.bukkit.plugin.Plugin;
import org.bukkit.util.BoundingBox;
import org.bukkit.util.Vector;

/**
 * An entity of the core. Everything that can change is asked for at every call. Once the entity is gone, its last state
 * answers and changes do nothing.
 */
public abstract class HostEntity extends HostSender implements Entity, Fields {
    private static final BlockFace[] QUARTERS = {BlockFace.SOUTH, BlockFace.WEST, BlockFace.NORTH, BlockFace.EAST};
    private static final int MAX_FIRE_TICKS = 20;
    private static final int TICKS_TO_FREEZE = 140;
    private static final double TINY = 1e-7;

    /** Of the cursor of a player and of an item on the ground, next to the places of the equipment. */
    public static final int OWN_STACK = -1;

    private volatile int id;
    /** What getHandle returns. Only plugins that use server internals set it. */
    private volatile Object official;
    private UUID uuid;
    private EntityType type;
    /** What the core said when the object was made, in case nobody ever tells how the entity ended. */
    private volatile EntityInfo first;
    private volatile EntityInfo last;
    /** Where it was in the end, also when that world is closed by now. */
    private volatile World lastWorld;
    /** Null as long as it is there. */
    private volatile Why ended;
    /** What plugins call friends of this entity besides its team. Each change makes a new map. */
    private volatile Map<Key, Predicate<Entity>> allies = Map.of();
    private boolean outside;
    private PermissibleBase permissions;
    private DataContainer data;
    private EntityDamageEvent lastDamage;
    private volatile EntityTasks tasks;
    /** What other threads have read in this tick. */
    private volatile Glance glance;
    /** What the server thread has read since anything can have changed. No other thread uses it. */
    private Glance look;

    private Supplier<EntityInfo> sketch;
    private Mirrors.Handles handles;

    /** The stacks of this entity that plugins hold. */
    public final Mirrors.Handles handles() {
        if (handles == null) {
            handles = new Mirrors.Handles();
        }
        return handles;
    }

    protected final void describe(EntityInfo info, EntityType type) {
        id = info.id();
        uuid = info.uuid();
        this.type = type;
        first = info;
        last = null;
        ended = null;
        glance = null;
    }

    /** The entity only exists in a class of a plugin, which has to be asked until the core knows it. */
    public final void sketch(int id, UUID uuid, EntityType type, Supplier<EntityInfo> now) {
        this.id = id;
        this.uuid = uuid;
        this.type = type;
        sketch = now;
    }

    /** From now on this is the object of an entity that had another one so far. */
    public final void standFor(HostEntity other) {
        describe(other.first, other.type);
        outside = other.outside;
        Live.entities().replace(this);
    }

    /** In another world the entity goes on under another number. Answers whether it is still the one that a plugin has made in a class of its own. */
    final boolean moved(EntityInfo now) {
        first = now;
        id = now.id();
        glance = null;
        look = null;
        return official != null && Handles.moved(this);
    }

    /** The core does not have the entity yet. It is described the first time and again when it is there. */
    protected final void notYet(EntityInfo expected) {
        last = expected;
    }

    /** Called when the core has no such entity any more. */
    protected void gone(EntityInfo last, Why why) {
        ended = why;
        this.last = last;
        lastWorld = Live.worlds().byId(last.at().w());
        glance = null;
        look = null;
        EntityTasks pending = tasks;
        if (pending != null) {
            pending.retire();
        }
    }

    /** Why it is gone, null while it is there. */
    final Why ended() {
        return isDead() ? ended : null;
    }

    final Map<Key, Predicate<Entity>> allies() {
        return allies;
    }

    final synchronized void allies(Consumer<Map<Key, Predicate<Entity>>> change) {
        Map<Key, Predicate<Entity>> changed = new HashMap<>(allies);
        change.accept(changed);
        allies = Map.copyOf(changed);
    }

    /** Whether the entity is still being prepared and nobody but a plugin knows of it. */
    final void outside(boolean outside) {
        this.outside = outside;
    }

    public final boolean isGone() {
        return last != null;
    }

    public Object official() {
        return official;
    }

    public void official(Object official) {
        this.official = official;
    }

    @Override
    public PermissibleBase field$perm() {
        if (permissions == null) {
            permissions = new PermissibleBase(this);
        }
        return permissions;
    }

    @Override
    public void field$perm(PermissibleBase replacement) {
        permissions = replacement;
    }

    // ---- access to the core ----

    /** What this thread knows already, null for who is gone. */
    final Glance glance() {
        if (last != null) {
            return null;
        }
        if (Live.onServerThread()) {
            if (look == null) {
                look = new Glance();
            }
            look.begin(Live.core().moment());
            return look;
        }
        Glance now = glance;
        if (now == null || now.isOver()) {
            now = new Glance();
            glance = now;
        }
        return now;
    }

    /**
     * Runs an op about the entity. The answer is null when there is no such entity any more, or when the core does not
     * know such a thing yet. The number is asked for again when it has changed under way.
     */
    public final <T> T ask(IntFunction<T> op) {
        while (last == null) {
            int now = id;
            try {
                return op.apply(now);
            } catch (OpException e) {
                if (e.code == Err.UNSUPPORTED) {
                    Missing.refused(e);
                    return null;
                }
                Live.requireGone(e);
                glance = null;
                if (id == now) {
                    return null;
                }
            }
        }
        return null;
    }

    /** Like ask, for an op that changes the entity. */
    public final <T> T act(IntFunction<T> op) {
        glance = null;
        try {
            return ask(op);
        } finally {
            glance = null; // somebody may have looked meanwhile
        }
    }

    /** Everything that the core tells about any entity, in one answer. */
    public final EntityInfo info() {
        Glance seen = glance();
        EntityInfo now = seen == null ? null : seen.info();
        if (now != null) {
            return now;
        }
        now = ask(Live.core()::entityInfo);
        if (now == null) {
            return lastSeen();
        }
        if (seen != null) {
            seen.info(now);
        }
        return now;
    }

    /**
     * The last state. The core tells it on the server thread, so other threads can be ahead of it. Objects that are
     * younger than the end of their entity never hear of it.
     */
    private EntityInfo lastSeen() {
        EntityInfo known = last;
        if (known != null) {
            return known;
        }
        EntityInfo then = first;
        if (then == null && sketch != null) {
            return sketch.get();
        }
        known = new EntityInfo(then.id(), uuid, then.type(), then.at(), then.vel(),
                then.flags() | 1 << Flag.DEAD.ordinal(), then.name());
        if (Live.onServerThread()) {
            gone(known, Why.DISCARDED);
        }
        return known;
    }

    protected Loc place() {
        return info().at();
    }

    /** The number, or 0 when entities of this kind have none. */
    public double number(Num what) {
        if (what == Num.FLAGS && last == null) {
            return Integer.toUnsignedLong(info().flags());
        }
        Glance seen = glance();
        if (seen != null) {
            double known = seen.number(what);
            if (!Double.isNaN(known)) {
                return known;
            }
        }
        while (last == null) {
            int now = id;
            try {
                double answer = Live.core().entityGetNumber(now, what.ordinal());
                if (seen != null) {
                    seen.number(what, answer);
                }
                return answer;
            } catch (OpException e) {
                if (e.code == Err.ARGUMENT) {
                    if (seen != null) {
                        seen.number(what, 0);
                    }
                    return 0;
                }
                Live.requireGone(e);
                if (id == now) {
                    break;
                }
            }
        }
        return lastNumber(what, lastSeen());
    }

    /** What a number was in the end. */
    protected double lastNumber(Num what, EntityInfo last) {
        return switch (what) {
            case FLAGS -> last.flags();
            case VEHICLE, KILLER, TARGET, LEASHHOLDER, SPECTATED -> Entities.NOBODY;
            case WIDTH, HEIGHT, EYEHEIGHT -> Live.entities().size(last.type(), what);
            default -> 0;
        };
    }

    /**
     * Runs an op that changes the entity. It does nothing when the entity is gone, or when the core cannot do such a
     * thing yet.
     */
    public final void change(Consumer<Core> op) {
        act(now -> {
            op.accept(Live.core());
            return null;
        });
    }

    /**
     * Like change, for what the official object shows as well. What a plugin has changed in that one comes before this, and it
     * has to follow afterwards.
     */
    protected final void changeShown(Consumer<Core> op) {
        shown(() -> {
            change(op);
            return null;
        });
    }

    private <T> T shown(Supplier<T> change) {
        if (official == null || !Live.onServerThread()) {
            return change.get();
        }
        Handles.settle(this);
        try {
            return change.get();
        } finally {
            Handles.outdated(this);
        }
    }

    public final void number(Num what, double value) {
        if (what == Num.HEALTH) {
            changeShown(core -> core.entitySetNumber(id, what.ordinal(), value));
        } else {
            change(core -> core.entitySetNumber(id, what.ordinal(), value));
        }
    }

    protected final int integer(Num what) {
        return (int) number(what);
    }

    /** The entity that a number names. */
    protected final Entity entity(Num what) {
        return Live.entities().byId(integer(what));
    }

    public final boolean flag(Flag flag) {
        return (integer(Num.FLAGS) & 1 << flag.ordinal()) != 0;
    }

    public final void flag(Flag flag, boolean on) {
        int bit = 1 << flag.ordinal();
        changeShown(core -> core.entitySetFlags(id, bit, on ? bit : 0));
    }

    @Override
    public final Object field(String name) {
        byte[] stored = ask(now -> Live.core().entityMeta(now, name));
        return stored == null ? Compound.EMPTY : NbtReader.network(stored);
    }

    @Override
    public final void field(String name, Object value) {
        byte[] written = NbtWriter.network(value);
        change(core -> core.entitySetMeta(id, name, written));
    }

    private Object component(String name) {
        return ((Compound) field("component:" + name)).get("value");
    }

    @Override
    @SuppressWarnings("unchecked")
    public <T> T getData(DataComponentType.Valued<T> type) {
        String name = DataComponents.name(type);
        Object stored = component(name);
        return stored == null ? null : (T) DataComponents.read(name, stored);
    }

    @Override
    public <T> T getDataOrDefault(DataComponentType.Valued<? extends T> type, T fallback) {
        T value = getData(type);
        return value == null ? fallback : value;
    }

    @Override
    public boolean hasData(DataComponentType type) {
        return component(DataComponents.name(type)) != null;
    }

    /** Lets the entity do something at once. The answer is an empty compound for nothing. */
    public final Object order(String what, Object value) {
        byte[] written = NbtWriter.network(value);
        byte[] answer = act(now -> Live.core().entityOrder(now, what, written));
        return answer == null ? Compound.EMPTY : NbtReader.network(answer);
    }

    public final boolean did(String what, Object value) {
        return order(what, value) instanceof Number done && done.intValue() != 0;
    }

    // ---- identity ----

    @Override
    public final int getEntityId() {
        return id;
    }

    @Override
    public final UUID getUniqueId() {
        return uuid;
    }

    @Override
    public final EntityType getType() {
        return type;
    }

    @Override
    public boolean isDead() {
        return last != null || flag(Flag.DEAD);
    }

    @Override
    public boolean isValid() {
        return !outside && !isDead();
    }

    @Override
    public boolean isVisibleByDefault() {
        return !Live.entities().isUnseen(id);
    }

    @Override
    public void setVisibleByDefault(boolean visible) {
        if (last == null) {
            Live.entities().unseen(this, !visible);
        }
    }

    @Override
    public boolean isInWorld() {
        return last == null && !outside;
    }

    @Override
    public boolean isTicking() {
        return last == null;
    }

    @Override
    public void remove() {
        if (outside && !Live.onServerThread()) {
            change(core -> core.landTake(id));
            return;
        }
        change(core -> core.entityRemove(id));
    }

    @Override
    public boolean spawnAt(Location at, SpawnReason reason) {
        teleport(at);
        return Spawner.add(this, reason);
    }

    // Only creatures and boats have these methods in the API.

    public boolean isLeashed() {
        return integer(Num.LEASHHOLDER) != Entities.NOBODY;
    }

    public Entity getLeashHolder() {
        Entity holder = entity(Num.LEASHHOLDER);
        if (holder == null) {
            throw new IllegalStateException(getName() + " is not on a leash");
        }
        return holder;
    }

    public boolean setLeashHolder(Entity holder) {
        return Boolean.TRUE.equals(act(id -> Live.core().entityLead(id, Entities.idOf(holder))));
    }

    @Override
    public SpawnCategory getSpawnCategory() {
        return UnsafeMethods.getSpawnCategory(this, type);
    }

    @Override
    public EntityTasks getScheduler() {
        synchronized (this) {
            if (tasks == null) {
                tasks = new EntityTasks(this);
            }
            return tasks;
        }
    }

    // ---- place ----

    @Override
    public Location getLocation() {
        return here(Places.toJava(place()));
    }

    @Override
    public Location getLocation(Location target) {
        return target == null ? null : here(Places.into(target, place()));
    }

    /** Whoever has gone with a world was in that one, although nobody finds it by its number any more. */
    private Location here(Location at) {
        World former = lastWorld;
        if (former != null && at.getWorld() == null) {
            at.setWorld(former);
        }
        return at;
    }

    @Override
    public World getWorld() {
        World world = Live.worlds().byId(place().w());
        return world == null ? lastWorld : world;
    }

    @Override
    public double getX() {
        return place().x();
    }

    @Override
    public double getY() {
        return place().y();
    }

    @Override
    public double getZ() {
        return place().z();
    }

    @Override
    public float getYaw() {
        return place().yaw();
    }

    @Override
    public float getPitch() {
        return place().pitch();
    }

    @Override
    public BlockFace getFacing() {
        return QUARTERS[Math.round(getYaw() / 90) & 3];
    }

    @Override
    public void setRotation(float yaw, float pitch) {
        if (outside && !Live.onServerThread()) { // in land that is still being made
            field("turn", List.of(yaw, pitch));
            return;
        }
        turn(yaw, pitch, Teleports.TURN);
    }

    final void turn(float yaw, float pitch, int flags) {
        Loc at = place();
        changeShown(core -> core.entityTeleport(id, new Loc(at.w(), at.x(), at.y(), at.z(), yaw, pitch),
                TeleportCause.PLUGIN.name(), flags));
    }

    @Override
    public boolean teleport(Location to) {
        return teleport(to, TeleportCause.PLUGIN);
    }

    @Override
    public boolean teleport(Location to, TeleportCause cause) {
        return teleport(to, cause, Teleports.NO_FLAGS);
    }

    @Override
    public boolean teleport(Entity to) {
        return teleport(to.getLocation());
    }

    @Override
    public boolean teleport(Entity to, TeleportCause cause) {
        return teleport(to.getLocation(), cause);
    }

    @Override
    public boolean teleport(Location to, TeleportCause cause, TeleportFlag... flags) {
        to.checkFinite();
        Loc place = Places.toWire(to);
        int bits = Teleports.bits(flags);
        return Boolean.TRUE.equals(shown(() -> act(now -> Live.core().entityTeleport(now, place, cause.name(), bits))));
    }

    @Override
    public CompletableFuture<Boolean> teleportAsync(
            Location to, TeleportCause cause, TeleportFlag... flags) {
        to.checkFinite();
        if (last != null) {
            return CompletableFuture.completedFuture(false);
        }
        Loc place = Places.toWire(to);
        return Live.pending()
                .start(token -> Live.core().entityTeleportAsync(id, place, cause.name(), Teleports.bits(flags), token))
                .whenComplete((there, e) -> glance = null);
    }

    @Override
    public Vector getVelocity() {
        Vec velocity = info().vel();
        return new Vector(velocity.x(), velocity.y(), velocity.z());
    }

    @Override
    public void setVelocity(Vector velocity) {
        velocity.checkFinite();
        changeShown(core -> core.entityVelocity(id, velocity.getX(), velocity.getY(), velocity.getZ()));
    }

    @Override
    public double getWidth() {
        return number(Num.WIDTH);
    }

    @Override
    public double getHeight() {
        return number(Num.HEIGHT);
    }

    @Override
    public BoundingBox getBoundingBox() {
        Loc at = place();
        double half = getWidth() / 2;
        return new BoundingBox(at.x() - half, at.y(), at.z() - half, at.x() + half, at.y() + getHeight(), at.z() + half);
    }

    @Override
    public List<Entity> getNearbyEntities(double x, double y, double z) {
        return new ArrayList<>(getWorld().getNearbyEntities(
                getBoundingBox().expand(x, y, z), entity -> !entity.equals(this)));
    }

    @Override
    public boolean isOnGround() {
        return flag(Flag.ONGROUND);
    }

    @Override
    public boolean isInWater() {
        return flag(Flag.INWATER);
    }

    @Override
    public boolean isUnderWater() {
        return isInWater() && getWorld().getType(getLocation().add(0, number(Num.EYEHEIGHT), 0)) == Material.WATER;
    }

    @Override
    public boolean isInRain() {
        return flag(Flag.INRAIN);
    }

    @Override
    public boolean isInLava() {
        return flag(Flag.INLAVA);
    }

    @Override
    public boolean isInPowderedSnow() {
        return flag(Flag.INPOWDER);
    }

    @Override
    public boolean wouldCollideUsing(BoundingBox box) {
        return getWorld().hasCollisionsIn(box);
    }

    @Override
    public boolean collidesAt(Location at) {
        double half = getWidth() / 2 - TINY;
        return getWorld().hasCollisionsIn(new BoundingBox(at.getX() - half, at.getY() + TINY, at.getZ() - half,
                at.getX() + half, at.getY() + getHeight() - TINY, at.getZ() + half));
    }

    @Override
    public Set<Player> getTrackedBy() {
        Loc at = place();
        Collection<Player> near = getWorld().getPlayersSeeingChunk(
                (int) Math.floor(at.x()) >> 4, (int) Math.floor(at.z()) >> 4);
        Set<Player> seeing = new HashSet<>(near);
        seeing.removeIf(player -> player.equals(this) || !player.canSee(this));
        return seeing;
    }

    @Override
    public Set<Player> getTrackedPlayers() {
        return getTrackedBy();
    }

    @Override
    public boolean isTrackedBy(Player player) {
        return getTrackedBy().contains(player);
    }

    // ---- riding ----

    @Override
    public List<Entity> getPassengers() {
        int[] riders = ask(Live.core()::entityRiders);
        return riders == null ? List.of() : Live.entities().all(riders);
    }

    @Override
    public Entity getPassenger() {
        List<Entity> passengers = getPassengers();
        return passengers.isEmpty() ? null : passengers.getFirst();
    }

    @Override
    public boolean setPassenger(Entity passenger) {
        eject();
        return addPassenger(passenger);
    }

    @Override
    public boolean isEmpty() {
        return getPassengers().isEmpty();
    }

    private static void forget(Entity other) {
        if (other instanceof HostEntity changed) {
            changed.glance = null;
        }
    }

    private boolean ride(Entity passenger, boolean on) {
        boolean done = Boolean.TRUE.equals(act(now -> Live.core().entityRide(now, passenger.getEntityId(), on)));
        forget(passenger);
        return done;
    }

    @Override
    public boolean addPassenger(Entity passenger) {
        if (passenger.equals(this)) {
            throw new IllegalArgumentException("an entity cannot ride itself");
        }
        return ride(passenger, true);
    }

    @Override
    public boolean removePassenger(Entity passenger) {
        return ride(passenger, false);
    }

    @Override
    public boolean eject() {
        List<Entity> passengers = getPassengers();
        boolean done = Boolean.TRUE.equals(act(Live.core()::entityEject));
        passengers.forEach(HostEntity::forget);
        return done;
    }

    @Override
    public Entity getVehicle() {
        return entity(Num.VEHICLE);
    }

    @Override
    public boolean isInsideVehicle() {
        return integer(Num.VEHICLE) != Entities.NOBODY;
    }

    @Override
    public boolean leaveVehicle() {
        Entity vehicle = getVehicle();
        if (vehicle != null) {
            vehicle.removePassenger(this);
        }
        return vehicle != null;
    }

    // ---- state ----

    @Override
    public int getFireTicks() {
        return integer(Num.FIRE);
    }

    @Override
    public void setFireTicks(int ticks) {
        number(Num.FIRE, ticks);
    }

    @Override
    public int getMaxFireTicks() {
        return this instanceof Player ? MAX_FIRE_TICKS : 0;
    }

    @Override
    public boolean isVisualFire() {
        return flag("alight", false);
    }

    @Override
    public void setVisualFire(boolean fire) {
        field("alight", Nbt.flag(fire));
    }

    @Override
    public int getFreezeTicks() {
        return integer(Num.FROZEN);
    }

    @Override
    public void setFreezeTicks(int ticks) {
        number(Num.FROZEN, ticks);
    }

    @Override
    public int getMaxFreezeTicks() {
        return TICKS_TO_FREEZE;
    }

    @Override
    public boolean isFrozen() {
        return getFreezeTicks() >= TICKS_TO_FREEZE;
    }

    @Override
    public boolean isInvisible() {
        return flag(Flag.INVISIBLE);
    }

    @Override
    public void setInvisible(boolean invisible) {
        flag(Flag.INVISIBLE, invisible);
    }

    @Override
    public boolean isGlowing() {
        return flag(Flag.GLOWING);
    }

    @Override
    public void setGlowing(boolean glowing) {
        flag(Flag.GLOWING, glowing);
    }

    @Override
    public boolean isPersistent() {
        return flag(Flag.PERSISTENT);
    }

    @Override
    public void setPersistent(boolean persistent) {
        flag(Flag.PERSISTENT, persistent);
    }

    @Override
    public boolean isInvulnerable() {
        return flag(Flag.INVULNERABLE);
    }

    @Override
    public boolean isMarkedInvulnerable() {
        return isInvulnerable();
    }

    @Override
    public void setInvulnerable(boolean invulnerable) {
        flag(Flag.INVULNERABLE, invulnerable);
    }

    @Override
    public int getInvulnerableTime() {
        return integer(Num.IMMUNEFOR);
    }

    @Override
    public void setInvulnerableTime(int ticks) {
        number(Num.IMMUNEFOR, ticks);
    }

    @Override
    public boolean isSilent() {
        return flag(Flag.SILENT);
    }

    @Override
    public void setSilent(boolean silent) {
        flag(Flag.SILENT, silent);
    }

    @Override
    public boolean hasGravity() {
        return !flag(Flag.NOGRAVITY);
    }

    @Override
    public void setGravity(boolean gravity) {
        flag(Flag.NOGRAVITY, !gravity);
    }

    @Override
    public boolean isSneaking() {
        return flag(Flag.SNEAKING);
    }

    @Override
    public void setSneaking(boolean sneaking) {
        flag(Flag.SNEAKING, sneaking);
    }

    @Override
    public float getFallDistance() {
        return (float) number(Num.FALLEN);
    }

    @Override
    public void setFallDistance(float distance) {
        number(Num.FALLEN, distance);
    }

    @Override
    public int getTicksLived() {
        return integer(Num.AGE);
    }

    @Override
    public void setTicksLived(int ticks) {
        if (ticks <= 0) {
            throw new IllegalArgumentException("an entity cannot have lived for " + ticks + " ticks");
        }
        number(Num.AGE, ticks);
    }

    @Override
    public int getPortalCooldown() {
        return integer(Num.PORTALCOOLDOWN);
    }

    @Override
    public void setPortalCooldown(int ticks) {
        number(Num.PORTALCOOLDOWN, ticks);
    }

    @Override
    public Pose getPose() {
        return Pose.values()[integer(Num.POSE)];
    }

    @Override
    @SuppressWarnings("deprecation")
    public void playEffect(EntityEffect effect) {
        field("effect", (int) effect.getData());
    }

    @Override
    public EntityDamageEvent getLastDamageCause() {
        return lastDamage;
    }

    @Override
    public void setLastDamageCause(EntityDamageEvent event) {
        lastDamage = event;
    }

    @Override
    @SuppressWarnings("unchecked")
    public Set<String> getScoreboardTags() {
        return field("Tags") instanceof List<?> tags ? new HashSet<>((List<String>) tags) : new HashSet<>();
    }

    @Override
    public boolean addScoreboardTag(String tag) {
        Set<String> tags = getScoreboardTags();
        return tags.add(tag) && saveTags(tags);
    }

    @Override
    public boolean removeScoreboardTag(String tag) {
        Set<String> tags = getScoreboardTags();
        return tags.remove(tag) && saveTags(tags);
    }

    private boolean saveTags(Set<String> tags) {
        field("Tags", List.copyOf(tags));
        return last == null;
    }

    @Override
    public String getScoreboardEntryName() {
        return uuid.toString();
    }

    @Override
    public SpawnReason getEntitySpawnReason() {
        if (field("Paper.SpawnReason") instanceof String reason) {
            return Enums.named(SpawnReason.class, reason, SpawnReason.DEFAULT);
        }
        return outside ? null : SpawnReason.DEFAULT;
    }

    @Override
    public boolean fromMobSpawner() {
        return flag("Paper.FromMobSpawner", false);
    }

    @Override
    public Location getOrigin() {
        List<Object> origin = Nbt.elements(field("Paper.Origin"));
        return origin == null || origin.size() < 3 ? null
                : new Location(getWorld(), decimal(origin.get(0)), decimal(origin.get(1)), decimal(origin.get(2)));
    }

    private static double decimal(Object number) {
        return ((Number) number).doubleValue();
    }

    @Override
    public EntitySnapshot createSnapshot() {
        return Snapshots.of(saved());
    }

    final Compound saved() {
        Compound saved = (Compound) field("");
        return saved.has("id") ? saved : saved.with("id", type.getKey().toString());
    }

    @Override
    public String getAsString() {
        return Snbt.print(saved());
    }

    @Override
    public Entity copy() {
        return createSnapshot().createEntity(getWorld());
    }

    @Override
    public Entity copy(Location to) {
        return createSnapshot().createEntity(to);
    }

    // ---- names and messages ----

    @Override
    public Component customName() {
        byte[] name = info().name();
        return name == null ? null : Texts.fromBytes(name);
    }

    @Override
    public void customName(Component name) {
        byte[] text = name == null ? null : Texts.toBytes(name);
        changeShown(core -> core.entitySetName(id, text, isCustomNameVisible()));
    }

    @Override
    public String getCustomName() {
        Component name = customName();
        return name == null ? null : Texts.toLegacy(name);
    }

    @Override
    public void setCustomName(String name) {
        customName(name == null || name.isEmpty() ? null : Texts.lineOfLegacy(name));
    }

    @Override
    public boolean isCustomNameVisible() {
        return flag(Flag.NAMESHOWN);
    }

    @Override
    public void setCustomNameVisible(boolean visible) {
        flag(Flag.NAMESHOWN, visible);
    }

    @Override
    protected Pointers.Builder describe() {
        return super.describe().withDynamic(Identity.UUID, this::getUniqueId);
    }

    @Override
    public Component name() {
        Component name = customName();
        return name == null ? Component.translatable(type.translationKey()) : name;
    }

    @Override
    public Component teamDisplayName() {
        return name();
    }

    @Override
    public String getName() {
        String name = getCustomName();
        if (name != null) {
            return name;
        }
        if (this instanceof CommandMinecart) {
            return "@";
        }
        StringBuilder words = new StringBuilder();
        for (String word : type.getKey().getKey().split("_")) {
            words.append(words.isEmpty() ? "" : " ").append(word.substring(0, 1).toUpperCase(Locale.ROOT))
                    .append(word.substring(1));
        }
        return words.toString();
    }

    @Override
    public HoverEvent<HoverEvent.ShowEntity> asHoverEvent(UnaryOperator<HoverEvent.ShowEntity> change) {
        return HoverEvent.showEntity(change.apply(HoverEvent.ShowEntity.showEntity(
                Key.key(type.getKey().toString()), uuid, name())));
    }

    @Override
    public void sendMessage(String message) {
        // Only players read messages.
    }

    @Override
    public void sendMessage(String... messages) {
        for (String message : messages) {
            sendMessage(message);
        }
    }

    @Override
    public void sendMessage(UUID source, String message) {
        sendMessage(message);
    }

    @Override
    public void sendMessage(UUID source, String... messages) {
        sendMessage(messages);
    }

    @Override
    public Entity.Spigot spigot() {
        return new Entity.Spigot() {};
    }

    /** Commands in minecarts have all rights, like those in blocks. */
    @Override
    public boolean isOp() {
        return this instanceof CommandMinecart;
    }

    @Override
    public void setOp(boolean op) {
        throw new UnsupportedOperationException("only players can be operators");
    }

    // ---- data of plugins ----

    /** All callers share one container, so that none of them overwrites what another one has added. */
    @Override
    public synchronized PersistentDataContainer getPersistentDataContainer() {
        if (data == null) {
            data = DataContainer.of(storedData()).onChange(changed ->
                    change(core -> core.entitySetPdc(id, NbtWriter.network(changed))));
        }
        return data;
    }

    /** The holder has only now got what is stored of it. Who looked before saw nothing, and must not overwrite it later. */
    protected final synchronized void addStoredData() {
        if (data != null) {
            data.putAll(storedData());
        }
    }

    private Compound storedData() {
        byte[] stored = persistentBytes();
        return stored == null ? Compound.EMPTY : (Compound) NbtReader.network(stored);
    }

    protected byte[] persistentBytes() {
        return ask(Live.core()::entityPdc);
    }

    @Override
    public void setMetadata(String name, MetadataValue value) {
        Live.metadata().set(uuid, name, value);
    }

    @Override
    public List<MetadataValue> getMetadata(String name) {
        return Live.metadata().get(uuid, name);
    }

    @Override
    public boolean hasMetadata(String name) {
        return Live.metadata().has(uuid, name);
    }

    @Override
    public void removeMetadata(String name, Plugin plugin) {
        Live.metadata().remove(uuid, name, plugin);
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostEntity entity && entity.id == id;
    }

    @Override
    public int hashCode() {
        return uuid.hashCode();
    }

    @Override
    public String toString() {
        return getClass().getSimpleName() + "{name=" + getName() + ", uuid=" + uuid + ", id=" + id + "}";
    }
}
