package gopher.live.entity;

import gopher.live.FieldTable;
import gopher.live.world.Effects;
import gopher.value.nbt.Compound;
import java.util.UUID;
import org.bukkit.NamespacedKey;
import org.bukkit.Particle;
import org.bukkit.Registry;

/** What a cloud looks like, and whose it is. */
public final class CloudTraits {
    private static final String PARTICLE = "DATA_PARTICLE";

    private CloudTraits() {}

    public static Particle getParticle(HostEntity self) {
        return self.field(PARTICLE) instanceof Compound shown && shown.string("type") instanceof String name
                ? Registry.PARTICLE_TYPE.get(NamespacedKey.fromString(name)) : Particle.ENTITY_EFFECT;
    }

    public static void setParticle(HostEntity self, Particle particle) {
        setParticle(self, particle, null);
    }

    public static <T> void setParticle(HostEntity self, Particle particle, T data) {
        self.field(PARTICLE, Effects.stored(particle, data));
    }

    public static void setOwnerUniqueId(HostEntity self, UUID owner) {
        self.field("Owner", FieldTable.stored(owner));
    }
}
