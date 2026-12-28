package gopher.value.damage;

import gopher.boot.HostContext;
import gopher.synth.HostObject;
import java.util.function.Consumer;
import net.kyori.adventure.pointer.Pointers;
import org.bukkit.Location;
import org.bukkit.damage.DamageScaling;
import org.bukkit.damage.DamageSource;
import org.bukkit.damage.DamageType;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;

/** What hurt somebody. */
public final class DamageSources {
    /** Everything a source knows. The causing entity shot the arrow that is the direct entity. */
    private record Source(DamageType type, Entity causing, Entity direct, Location location, Pointers context) {}

    /** What a builder holds. */
    private static final class Draft {
        private final DamageType type;
        private Entity causing;
        private Entity direct;
        private Location location;
        private Pointers.Builder context;

        private Draft(DamageType type) {
            this.type = type;
        }
    }

    private DamageSources() {}

    public static DamageSource.Builder builder(DamageType type) {
        return HostContext.current().synthesizer().create(DamageSource.Builder.class.getName(),
                new Draft(type), Builder.class.getName());
    }

    public static DamageSource of(DamageType type, Entity causing, Entity direct, Location location) {
        return of(new Source(type, causing, direct, location, Pointers.empty()));
    }

    private static DamageSource of(Source source) {
        return HostContext.current().synthesizer().create(
                DamageSource.class.getName(), source, Traits.class.getName());
    }

    public static final class Builder {
        private Builder() {}

        private static Object change(Object self, Consumer<Draft> change) {
            change.accept(HostObject.stateOf(self));
            return self;
        }

        public static Object withCausingEntity(Object self, Entity entity) {
            return change(self, draft -> draft.causing = entity);
        }

        public static Object withDirectEntity(Object self, Entity entity) {
            return change(self, draft -> draft.direct = entity);
        }

        public static Object withDamageLocation(Object self, Location location) {
            return change(self, draft -> draft.location = location.clone());
        }

        public static Object withDamageContext(Object self, Consumer<Pointers.Builder> pointers) {
            return change(self, draft -> {
                draft.context = draft.context == null ? Pointers.builder() : draft.context;
                pointers.accept(draft.context);
            });
        }

        public static DamageSource build(Object self) {
            Draft draft = HostObject.stateOf(self);
            if (draft.causing != null && draft.direct == null) {
                throw new IllegalArgumentException("a causing entity needs a direct entity");
            }
            return of(new Source(draft.type, draft.causing, draft.direct, draft.location,
                    draft.context == null ? Pointers.empty() : draft.context.build()));
        }
    }

    public static final class Traits {
        private Traits() {}

        private static Source source(Object self) {
            return HostObject.stateOf(self);
        }

        public static DamageType getDamageType(Object self) {
            return source(self).type;
        }

        public static Entity getCausingEntity(Object self) {
            return source(self).causing;
        }

        public static Entity getDirectEntity(Object self) {
            return source(self).direct;
        }

        public static Location getDamageLocation(Object self) {
            return source(self).location == null ? null : source(self).location.clone();
        }

        public static Location getSourceLocation(Object self) {
            Source source = source(self);
            return source.location != null ? source.location.clone()
                    : source.direct == null ? null : source.direct.getLocation();
        }

        public static boolean isIndirect(Object self) {
            return source(self).causing != source(self).direct;
        }

        public static float getFoodExhaustion(Object self) {
            return source(self).type.getExhaustion();
        }

        public static boolean scalesWithDifficulty(Object self) {
            DamageScaling scaling = source(self).type.getDamageScaling();
            Entity causing = source(self).causing;
            return scaling == DamageScaling.ALWAYS || scaling == DamageScaling.WHEN_CAUSED_BY_LIVING_NON_PLAYER
                    && causing instanceof LivingEntity && !(causing instanceof Player);
        }

        public static Pointers getDamageContext(Object self) {
            return source(self).context;
        }

        public static boolean equals(Object self, Object other) {
            return other instanceof DamageSource && other instanceof HostObject object
                    && source(self).equals(object.gopher$state());
        }

        public static int hashCode(Object self) {
            return source(self).hashCode();
        }

        public static String toString(Object self) {
            return "DamageSource" + source(self);
        }
    }
}
