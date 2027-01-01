package gopher.live.entity;

import com.destroystokyo.paper.entity.Pathfinder;
import gopher.gen.Flag;
import gopher.gen.Num;
import gopher.value.nbt.Nbt;
import org.bukkit.Location;
import org.bukkit.Sound;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Mob;
import org.bukkit.event.entity.EntityTargetEvent.TargetReason;
import org.bukkit.util.Vector;

/** A creature that decides for itself. */
public abstract class HostMob extends HostLiving implements Mob {
    private static final int HEAD_SPEED = 10;
    private static final int HEAD_PITCH = 40;

    private Pathfinder pathfinder;
    private TargetReason targetReason;

    @Override
    public Pathfinder getPathfinder() {
        if (pathfinder == null) {
            pathfinder = HostPathfinder.of(this);
        }
        return pathfinder;
    }

    @Override
    public boolean isPersistenceRequired() {
        return !getRemoveWhenFarAway();
    }

    @Override
    public void setPersistenceRequired(boolean required) {
        setRemoveWhenFarAway(!required);
    }

    @Override
    public LivingEntity getTarget() {
        return entity(Num.TARGET) instanceof LivingEntity target ? target : null;
    }

    @Override
    public void setTarget(LivingEntity target) {
        setTarget(target, null);
    }

    /** The core fires the event synchronously. Keep the plugin's reason for that event only. */
    public void setTarget(LivingEntity target, TargetReason reason) {
        TargetReason previous = targetReason;
        targetReason = reason;
        try {
            change(core -> core.entityTarget(getEntityId(), Entities.idOf(target)));
        } finally {
            targetReason = previous;
        }
    }

    public TargetReason targetReason(TargetReason fallback) {
        return targetReason == null ? fallback : targetReason;
    }

    @Override
    public boolean isAware() {
        return flag("Bukkit.Aware", true);
    }

    @Override
    public void setAware(boolean aware) {
        field("Bukkit.Aware", Nbt.flag(aware));
    }

    @Override
    public boolean isAggressive() {
        return flag(Flag.AGGRESSIVE);
    }

    @Override
    public void setAggressive(boolean aggressive) {
        flag(Flag.AGGRESSIVE, aggressive);
    }

    @Override
    public boolean isLeftHanded() {
        return flag(Flag.LEFTHANDED);
    }

    @Override
    public void setLeftHanded(boolean leftHanded) {
        flag(Flag.LEFTHANDED, leftHanded);
    }

    @Override
    public int getHeadRotationSpeed() {
        return HEAD_SPEED;
    }

    @Override
    public int getMaxHeadPitch() {
        return HEAD_PITCH;
    }

    @Override
    public Sound getAmbientSound() {
        return Voices.of(getType(), "ambient");
    }

    /** The head is there at once, whatever the speed. */
    @Override
    public void lookAt(Location at, float speed, float mostPitch) {
        lookAt(at);
    }

    @Override
    public void lookAt(Entity at, float speed, float mostPitch) {
        lookAt(at);
    }

    @Override
    public void lookAt(Location at) {
        lookAt(at.getX(), at.getY(), at.getZ());
    }

    @Override
    public void lookAt(Entity at) {
        lookAt(at instanceof LivingEntity living ? living.getEyeLocation() : at.getLocation());
    }

    @Override
    public void lookAt(double x, double y, double z) {
        Location eyes = getEyeLocation();
        eyes.setDirection(new Vector(x - eyes.getX(), y - eyes.getY(), z - eyes.getZ()));
        setRotation(eyes.getYaw(), eyes.getPitch());
    }

    @Override
    public boolean isInDaylight() {
        Location eyes = getEyeLocation();
        return getWorld().isDayTime() && eyes.getBlock().getLightFromSky() == 15;
    }
}
