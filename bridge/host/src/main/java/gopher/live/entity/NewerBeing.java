package gopher.live.entity;

import gopher.live.Enums;
import gopher.live.Live;
import gopher.value.nbt.NbtReader;
import io.papermc.paper.entity.RemovalReason;
import io.papermc.paper.math.Angle;
import java.util.Map;
import java.util.function.Predicate;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.key.Namespaced;
import org.bukkit.Location;
import org.bukkit.entity.Entity;
import org.bukkit.event.entity.EntityRemoveEvent;

/** Methods of entities that name a type which older versions of the API do not have. */
public final class NewerBeing {
    private static final float STEEPEST = 90;

    private NewerBeing() {}

    public static void setRotation(HostEntity self, Angle yaw, Angle pitch) {
        Location at = self.getLocation();
        self.turn(yaw.relative() ? at.getYaw() + yaw.degrees() : yaw.degrees(),
                pitch.relative() ? Math.clamp(at.getPitch() + pitch.degrees(), -STEEPEST, STEEPEST) : pitch.degrees(),
                Teleports.turn(yaw.relative(), pitch.relative()));
    }

    public static RemovalReason getRemovalReason(HostEntity self) {
        return switch (self.ended()) {
            case null -> null;
            case KILLED -> RemovalReason.KILLED;
            case DISCARDED -> RemovalReason.DISCARDED;
            case UNLOADED -> RemovalReason.UNLOADED_TO_CHUNK;
            case WORLD -> RemovalReason.CHANGED_DIMENSION;
            case QUIT -> RemovalReason.UNLOADED_WITH_PLAYER;
        };
    }

    /** The core remembers it for the last ones that went. */
    public static EntityRemoveEvent.Cause getRemoveEventCause(HostEntity self) {
        return NbtReader.network(Live.core().entityMeta(self.getEntityId(), "exit")) instanceof String why
                ? Enums.named(EntityRemoveEvent.Cause.class, why, EntityRemoveEvent.Cause.DESPAWN) : null;
    }

    public static float getAirDrag(HostEntity self) {
        return self.field("airDrag") instanceof Number drag ? drag.floatValue() : 1;
    }

    public static Map<Key, Predicate<Entity>> getAdditionalAlliedRules(HostEntity self) {
        return self.allies();
    }

    public static void addAdditionalAlliedRule(HostEntity self, Key name, Predicate<Entity> rule) {
        self.allies(rules -> rules.put(name, rule));
    }

    public static void removeAdditionalAlliedRule(HostEntity self, Key name) {
        self.allies(rules -> rules.remove(name));
    }

    public static void removeAdditionalAlliedRule(HostEntity self, Namespaced plugin) {
        self.allies(rules -> rules.keySet().removeIf(name -> name.namespace().equals(plugin.namespace())));
    }
}
