package gopher.live.world.state;

import gopher.live.Fields;
import gopher.live.entity.Snapshots;
import gopher.value.nbt.Compound;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.entity.EntitySnapshot;
import org.bukkit.entity.EntityType;

/** What a spawner brings out. */
public final class SpawnerTraits {
    private static final String NEXT = "SpawnData";
    private static final String CHOICE = "SpawnPotentials";
    private static final String ENTITY = "entity";

    private SpawnerTraits() {}

    private static Compound entity(Fields self) {
        Compound entity = ((Compound) self.field(NEXT)).compound(ENTITY);
        return entity == null ? Compound.EMPTY : entity;
    }

    public static EntityType getSpawnedType(Fields self) {
        String id = entity(self).string("id");
        return id == null ? null : Registry.ENTITY_TYPE.get(NamespacedKey.fromString(id));
    }

    public static void setSpawnedType(Fields self, EntityType type) {
        spawn(self, type == null ? Compound.EMPTY : Compound.of("id", type.getKey().toString()));
    }

    private static void spawn(Fields self, Compound entity) {
        self.field(CHOICE, Compound.EMPTY);
        self.field(NEXT, Compound.of(ENTITY, entity));
    }

    public static EntitySnapshot getSpawnedEntity(Fields self) {
        Compound entity = entity(self);
        return entity.isEmpty() ? null : new Snapshots().toJava(entity);
    }

    public static void setSpawnedEntity(Fields self, EntitySnapshot entity) {
        spawn(self, entity == null ? Compound.EMPTY : new Snapshots().stored(entity));
    }

    @SuppressWarnings("deprecation")
    public static String getCreatureTypeName(Fields self) {
        EntityType type = getSpawnedType(self);
        return type == null ? null : type.getName();
    }

    @SuppressWarnings("deprecation")
    public static void setCreatureTypeByName(Fields self, String name) {
        setSpawnedType(self, name == null ? null : EntityType.fromName(name));
    }
}
