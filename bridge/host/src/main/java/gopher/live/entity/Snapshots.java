package gopher.live.entity;

import gopher.boot.HostContext;
import gopher.synth.HostObject;
import gopher.value.meta.EntitySnapshots;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Snbt;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.World;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntitySnapshot;
import org.bukkit.entity.EntityType;

/** Entities in the form in which they are saved. */
public final class Snapshots implements EntitySnapshots {
    static EntitySnapshot of(Compound saved) {
        return HostContext.current().synthesizer().create(
                EntitySnapshot.class.getName(), saved, Traits.class.getName());
    }

    /** Reads what somebody wrote as in a command. */
    public static EntitySnapshot parse(String text) {
        Compound saved = Snbt.parseCompound(text);
        if (typeOf(saved) == null) {
            throw new IllegalArgumentException("no entity type in " + text);
        }
        return of(saved);
    }

    private static EntityType typeOf(Compound saved) {
        String id = saved.string("id");
        return id == null ? null : Registry.ENTITY_TYPE.get(NamespacedKey.fromString(id));
    }

    @Override
    public EntitySnapshot toJava(Compound entity) {
        return of(entity);
    }

    @Override
    public Compound stored(EntitySnapshot snapshot) {
        return HostObject.stateOf(snapshot);
    }

    public static final class Traits {
        private Traits() {}

        private static Compound saved(Object self) {
            return HostObject.stateOf(self);
        }

        public static EntityType getEntityType(Object self) {
            return typeOf(saved(self));
        }

        public static String getAsString(Object self) {
            return Snbt.print(saved(self));
        }

        public static Entity createEntity(Object self, World world) {
            return createEntity(self, new Location(world, 0, 0, 0));
        }

        /** The copy gets an identity of its own. */
        public static Entity createEntity(Object self, Location at) {
            return Spawner.make(at, getEntityType(self), saved(self).without("UUID").without("Pos"));
        }

        public static boolean equals(Object self, Object other) {
            return other instanceof EntitySnapshot && other instanceof HostObject object
                    && saved(self).equals(object.gopher$state());
        }

        public static int hashCode(Object self) {
            return saved(self).hashCode();
        }

        public static String toString(Object self) {
            return "CraftEntitySnapshot{" + getAsString(self) + "}";
        }
    }
}
