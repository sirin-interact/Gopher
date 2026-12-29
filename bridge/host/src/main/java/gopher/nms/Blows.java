package gopher.nms;

import static gopher.nms.Official.call;

import gopher.live.entity.HostLiving;
import gopher.value.damage.DamageSources;
import org.bukkit.Location;
import org.bukkit.damage.DamageSource;
import org.bukkit.entity.Entity;

/** Plugins may hurt somebody through the official object behind it. That is as real as through the API, with all events. */
public final class Blows {
    private Blows() {}

    public static boolean hurt(Object official, Object level, Object source, float amount) {
        return hurt(official, source, amount);
    }

    public static boolean hurt(Object official, Object source, float amount) {
        if (!(Handles.entityOf(official) instanceof HostLiving being)) {
            return false;
        }
        double before = being.getHealth() + being.getAbsorptionAmount();
        being.damage(amount, sourceOf(source, being));
        return being.isDead() || being.getHealth() + being.getAbsorptionAmount() < before;
    }

    public static void hurtOnly(Object official, Object source, float amount) {
        hurt(official, source, amount);
    }

    private static DamageSource sourceOf(Object source, HostLiving being) {
        Object place = call(source, "sourcePositionRaw");
        Location from = place == null ? null
                : new Location(being.getWorld(), (double) call(place, "x"), (double) call(place, "y"), (double) call(place, "z"));
        return DamageSources.of(Constants.damageType(call(source, "typeHolder")), entity(call(source, "getEntity")),
                entity(call(source, "getDirectEntity")), from);
    }

    private static Entity entity(Object official) {
        return official == null ? null : (Entity) Handles.entityOf(official);
    }
}
