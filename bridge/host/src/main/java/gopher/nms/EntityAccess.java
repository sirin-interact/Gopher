package gopher.nms;

import static gopher.nms.Official.call;

import gopher.gen.EntityInfo;
import gopher.gen.Flag;
import gopher.gen.Loc;
import gopher.live.Live;
import gopher.live.entity.HostEntity;
import gopher.value.text.Texts;
import java.lang.invoke.MethodHandle;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.bukkit.entity.LivingEntity;
import org.bukkit.util.Vector;

/** What plugins read from the official object behind an entity that is no player, and what they change in it. */
final class EntityAccess {
    private static final Class<?> ENTITY = Official.type("world.entity.Entity");
    private static final MethodHandle X = Official.handle(ENTITY, "getX");
    private static final MethodHandle Y = Official.handle(ENTITY, "getY");
    private static final MethodHandle Z = Official.handle(ENTITY, "getZ");
    private static final MethodHandle YAW = Official.handle(ENTITY, "getYRot");
    private static final MethodHandle PITCH = Official.handle(ENTITY, "getXRot");
    private static final MethodHandle MOTION = Official.handle(ENTITY, "getDeltaMovement");
    /** What both sides call the same. */
    private static final Map<Flag, MethodHandle> FLAGS = Map.of(Flag.GLOWING, Official.handle(ENTITY, "hasGlowingTag"),
            Flag.SILENT, Official.handle(ENTITY, "isSilent"), Flag.NOGRAVITY, Official.handle(ENTITY, "isNoGravity"),
            Flag.INVISIBLE, Official.handle(ENTITY, "isInvisible"), Flag.NAMESHOWN, Official.handle(ENTITY, "isCustomNameVisible"));
    /** Those that plugins got in this tick, with what they were like. */
    private static final Map<HostEntity, Loan> LOANS = new LinkedHashMap<>();

    private record State(double x, double y, double z, float yaw, float pitch, Object motion, int flags) {
        boolean isAt(State other) {
            return x == other.x && y == other.y && z == other.z && yaw == other.yaw && pitch == other.pitch;
        }
    }

    private record Loan(Object official, HostEntity host, State before) {}

    private EntityAccess() {}

    /** Reads a field of the official class, although a subclass of a plugin may have one of the same name. */
    static Object get(Object official, String field) {
        return Official.read(Official.field(ENTITY, field), official);
    }

    static void set(Object official, String field, Object value) {
        Official.write(Official.field(ENTITY, field), official, value);
    }

    /** The object follows the core once per tick while somebody asks for it. */
    static void refresh(Object official, HostEntity entity) {
        EntityInfo now = entity.info();
        Loc at = now.at();
        Object data = call(official, "getEntityData");
        boolean untouched = !(boolean) call(data, "isDirty");
        call(official, "setId", now.id());
        set(official, "level", Internals.hollow().levels().of(Live.worlds().byId(at.w())));
        call(official, "absSnapTo", at.x(), at.y(), at.z(), at.yaw(), at.pitch());
        call(official, "setDeltaMovement", now.vel().x(), now.vel().y(), now.vel().z());
        call(official, "setCustomName", now.name() == null ? null : Bridges.toOfficial(Texts.fromBytes(now.name())));
        call(official, "setCustomNameVisible", has(now, Flag.NAMESHOWN));
        call(official, "setOnGround", has(now, Flag.ONGROUND));
        call(official, "setGlowingTag", has(now, Flag.GLOWING));
        call(official, "setSilent", has(now, Flag.SILENT));
        call(official, "setNoGravity", has(now, Flag.NOGRAVITY));
        call(official, "setInvisible", has(now, Flag.INVISIBLE));
        if (entity instanceof LivingEntity living) {
            call(official, "setHealth", (float) living.getHealth());
        }
        if (untouched) { // what is marked as changed from here on has been changed by a plugin
            call(data, "packDirty");
        }
        LOANS.put(entity, new Loan(official, entity, stateOf(official)));
    }

    private static boolean has(EntityInfo info, Flag flag) {
        return (info.flags() & 1 << flag.ordinal()) != 0;
    }

    private static State stateOf(Object official) {
        try {
            int flags = 0;
            for (Map.Entry<Flag, MethodHandle> flag : FLAGS.entrySet()) {
                flags |= (boolean) flag.getValue().invokeExact(official) ? 1 << flag.getKey().ordinal() : 0;
            }
            return new State((double) X.invokeExact(official), (double) Y.invokeExact(official), (double) Z.invokeExact(official),
                    (float) YAW.invokeExact(official), (float) PITCH.invokeExact(official), MOTION.invokeExact(official), flags);
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    /** The entity gets another official object. */
    static void forget(HostEntity host) {
        LOANS.remove(host);
    }

    /** Changes that plugins have made to official objects reach the core at the end of the tick. */
    static void settle() {
        List<Loan> all = List.copyOf(LOANS.values());
        LOANS.clear();
        for (Loan loan : all) {
            if (!loan.host.isGone()) {
                Hollow.attempt(() -> {
                    MobMinds.settle(loan.official);
                    tell(loan.official, loan.host, loan.before);
                });
            }
        }
    }

    /** The same at once for one of them. */
    static void settle(HostEntity host) {
        Loan loan = LOANS.get(host);
        if (loan != null) {
            LOANS.put(host, new Loan(loan.official, host, stateOf(loan.official))); // first, because telling changes the entity again
            tell(loan.official, host, loan.before);
        }
    }

    /** Tells the core everything about an entity that a plugin has made. */
    static void describe(Object official, HostEntity host) {
        tell(official, host, null);
    }

    private static void tell(Object official, HostEntity host, State before) {
        State now = stateOf(official);
        if (now.equals(before)) {
            return;
        }
        if (before == null || !now.isAt(before) && !host.isInsideVehicle()) {
            host.field("place", List.of(now.x, now.y, now.z, (double) now.yaw, (double) now.pitch));
        }
        if (before == null || !now.motion.equals(before.motion)) {
            host.setVelocity(new Vector((double) Official.get(now.motion, "x"), (double) Official.get(now.motion, "y"),
                    (double) Official.get(now.motion, "z")));
        }
        for (Flag flag : FLAGS.keySet()) {
            int bit = 1 << flag.ordinal();
            if (before == null || ((now.flags ^ before.flags) & bit) != 0) {
                host.flag(flag, (now.flags & bit) != 0);
            }
        }
    }
}
