package gopher.scenario;

import gopher.boot.ApiBridge;
import gopher.boot.HostContext;
import gopher.synth.HostObject;
import org.bukkit.Location;
import org.bukkit.damage.DamageSource;
import org.bukkit.damage.DamageType;
import org.bukkit.entity.Entity;
import org.bukkit.inventory.ItemStack;

/** Value factories that plugins ask for while they are enabled. */
public abstract class FakeBridge extends ApiBridge {
    @Override
    public ItemStack createEmptyStack() {
        return FakeItems.empty();
    }

    @Override
    public DamageSource.Builder createDamageSourceBuilder(DamageType type) {
        return damageSource(type);
    }

    static DamageSource.Builder damageSource(DamageType type) {
        return HostContext.current().synthesizer().create(
                DamageSource.Builder.class.getName(), type, BuilderTraits.class.getName());
    }

    public static final class BuilderTraits {
        private BuilderTraits() {}

        public static DamageSource.Builder withCausingEntity(Object self, Entity entity) {
            return (DamageSource.Builder) self;
        }

        public static DamageSource.Builder withDirectEntity(Object self, Entity entity) {
            return (DamageSource.Builder) self;
        }

        public static DamageSource.Builder withDamageLocation(Object self, Location location) {
            return (DamageSource.Builder) self;
        }

        public static DamageSource build(Object self) {
            return HostContext.current().synthesizer().create(DamageSource.class.getName(), HostObject.stateOf(self));
        }
    }
}
