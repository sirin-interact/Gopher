package gopher.live.entity;

import gopher.boot.HostContext;
import gopher.synth.HostObject;
import gopher.value.meta.EntitySnapshots;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.nbt.Snbt;
import java.util.List;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.World;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntitySnapshot;
import org.bukkit.entity.EntityType;
import org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason;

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

    public static byte[] write(Entity entity) {
        return NbtWriter.file(saved(entity));
    }

    public static Compound saved(Entity entity) {
        return ((HostEntity) entity).saved();
    }

    /** The entity that is described there, at its old place but not in the world yet. */
    public static Entity read(byte[] data, World world, boolean keepId) {
        Compound saved = NbtReader.file(data);
        List<Object> at = saved.list("Pos");
        Location place = at.size() < 3 ? new Location(world, 0, 0, 0) : new Location(world,
                ((Number) at.get(0)).doubleValue(), ((Number) at.get(1)).doubleValue(), ((Number) at.get(2)).doubleValue());
        return Spawner.make(place, typeOf(saved), (keepId ? saved : saved.without("UUID")).without("Pos"));
    }

    /** One that is not in the world yet. It gets an identity of its own. */
    public static Entity copy(Compound saved, Location at) {
        return Spawner.make(at, typeOf(saved), saved.without("UUID").without("Pos"));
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
            return copy(saved(self), new Location(world, 0, 0, 0));
        }

        /** Unlike the one above, this one also brings it into the world. */
        public static Entity createEntity(Object self, Location at) {
            Entity entity = copy(saved(self), at);
            Spawner.add(entity, SpawnReason.CUSTOM);
            return entity;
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
