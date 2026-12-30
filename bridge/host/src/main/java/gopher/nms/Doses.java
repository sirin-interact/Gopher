package gopher.nms;

import org.bukkit.entity.LivingEntity;
import org.bukkit.event.entity.EntityPotionEffectEvent;

/** An effect that a plugin gives through the official object of somebody in the game is as real as through the API. */
public final class Doses {
    private Doses() {}

    public static boolean give(Object official, Object effect, Object from) {
        if (!Newcomers.isInGame(official)) {
            return (boolean) Official.call(official, Grafts.REPLACED + "addEffect", effect, from);
        }
        return Handles.entityOf(official) instanceof LivingEntity being && being.addPotionEffect(Constants.effect(effect));
    }

    public static boolean give(Object official, Object effect, EntityPotionEffectEvent.Cause cause) {
        return give(official, effect, null, cause);
    }

    public static boolean give(Object official, Object effect, Object from, EntityPotionEffectEvent.Cause cause) {
        return give(official, effect, from);
    }

    public static boolean give(Object official, Object effect, Object from, EntityPotionEffectEvent.Cause cause, boolean tellsPlugins) {
        return give(official, effect, from);
    }
}
