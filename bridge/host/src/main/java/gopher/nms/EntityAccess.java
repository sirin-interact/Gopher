package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.set;

import gopher.gen.EntityInfo;
import gopher.gen.Flag;
import gopher.gen.Loc;
import gopher.live.Live;
import gopher.live.entity.HostEntity;
import gopher.value.text.Texts;
import org.bukkit.entity.LivingEntity;

/** What plugins read from the official object behind an entity that is no player. */
final class EntityAccess {
    private EntityAccess() {}

    /** The object follows the core once per tick while somebody asks for it. */
    static void refresh(Object official, HostEntity entity) {
        EntityInfo now = entity.info();
        Loc at = now.at();
        call(official, "setId", now.id());
        set(official, "level", Internals.hollow().levels().of(Live.worlds().byId(at.w())));
        call(official, "absSnapTo", at.x(), at.y(), at.z(), at.yaw(), at.pitch());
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
    }

    private static boolean has(EntityInfo info, Flag flag) {
        return (info.flags() & 1 << flag.ordinal()) != 0;
    }
}
