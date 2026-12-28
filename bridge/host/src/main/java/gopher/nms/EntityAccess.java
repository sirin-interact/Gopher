package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.set;

import gopher.live.entity.HostEntity;
import net.kyori.adventure.text.Component;
import org.bukkit.Location;
import org.bukkit.entity.LivingEntity;

/** What plugins read from the official object behind an entity that is no player. */
final class EntityAccess {
    private EntityAccess() {}

    /** The object follows the core once per tick while somebody asks for it. */
    static void refresh(Object official, HostEntity entity) {
        Location at = entity.getLocation();
        call(official, "setId", entity.getEntityId());
        set(official, "level", Internals.hollow().levels().of(entity.getWorld()));
        call(official, "absSnapTo", at.getX(), at.getY(), at.getZ(), at.getYaw(), at.getPitch());
        call(official, "setOnGround", entity.isOnGround());
        Component name = entity.customName();
        call(official, "setCustomName", name == null ? null : Bridges.toOfficial(name));
        call(official, "setCustomNameVisible", entity.isCustomNameVisible());
        call(official, "setGlowingTag", entity.isGlowing());
        call(official, "setSilent", entity.isSilent());
        call(official, "setNoGravity", !entity.hasGravity());
        call(official, "setInvisible", entity.isInvisible());
        if (entity instanceof LivingEntity living) {
            call(official, "setHealth", (float) living.getHealth());
        }
    }
}
