package gopher.value.meta;

import gopher.value.nbt.Compound;
import org.bukkit.entity.EntitySnapshot;

/** Converts between entities in disk form and those of the API. The live objects supply it. */
public interface EntitySnapshots {
    EntitySnapshot toJava(Compound entity);

    Compound stored(EntitySnapshot snapshot);

    static EntitySnapshots current() {
        return Holder.current;
    }

    static void install(EntitySnapshots snapshots) {
        Holder.current = snapshots;
    }

    /** Refuses to answer until somebody can. */
    final class Holder {
        private static volatile EntitySnapshots current = new EntitySnapshots() {
            @Override
            public EntitySnapshot toJava(Compound entity) {
                throw new UnsupportedOperationException("Gopher does not implement entity snapshots yet");
            }

            @Override
            public Compound stored(EntitySnapshot snapshot) {
                throw new UnsupportedOperationException("Gopher does not implement entity snapshots yet");
            }
        };

        private Holder() {}
    }
}
