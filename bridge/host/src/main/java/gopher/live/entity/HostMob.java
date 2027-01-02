package gopher.live.entity;

import com.destroystokyo.paper.entity.Pathfinder;
import gopher.gen.Flag;
import gopher.gen.Num;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.util.List;
import org.bukkit.Location;
import org.bukkit.Sound;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Mob;

/** A creature that decides for itself. */
public abstract class HostMob extends HostLiving implements Mob {
    private static final int HEAD_SPEED = 10;
    private static final int QUICK_SPEED = 25;
    private static final int QUICKEST_SPEED = 35;
    private static final int HEAD_PITCH = 40;
    private static final int MOST_PITCH = 180;

    private Pathfinder pathfinder;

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
        change(core -> core.entityTarget(getEntityId(), Entities.idOf(target)));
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
        return switch (getType().name()) {
            case "BREEZE" -> QUICK_SPEED;
            case "FROG" -> QUICKEST_SPEED;
            default -> HEAD_SPEED;
        };
    }

    @Override
    public int getMaxHeadPitch() {
        return switch (getType().name()) {
            case "SLIME", "MAGMA_CUBE", "SULFUR_CUBE" -> 0;
            case "AXOLOTL", "DOLPHIN" -> 1;
            case "GUARDIAN", "ELDER_GUARDIAN", "SHULKER" -> MOST_PITCH;
            default -> HEAD_PITCH;
        };
    }

    @Override
    public Sound getAmbientSound() {
        return Voices.of(getType(), "ambient");
    }

    @Override
    public void lookAt(Location at, float speed, float mostPitch) {
        lookAt(at.getX(), at.getY(), at.getZ(), speed, mostPitch);
    }

    @Override
    public void lookAt(Entity at, float speed, float mostPitch) {
        lookAt(at instanceof LivingEntity living ? living.getEyeLocation() : at.getLocation(), speed, mostPitch);
    }

    /** Turns the head for the next ticks, as goals do that say so again and again. */
    @Override
    public void lookAt(double x, double y, double z, float speed, float mostPitch) {
        order("gaze", Compound.of("to", List.of(x, y, z)).with("turn", (double) speed).with("lift", (double) mostPitch));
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
        lookAt(x, y, z, getHeadRotationSpeed(), getMaxHeadPitch());
    }

    @Override
    public boolean isInDaylight() {
        Location eyes = getEyeLocation();
        return getWorld().isDayTime() && eyes.getBlock().getLightFromSky() == 15;
    }
}
