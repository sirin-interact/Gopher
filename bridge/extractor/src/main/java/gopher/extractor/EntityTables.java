package gopher.extractor;

import static gopher.extractor.Reflect.allocate;
import static gopher.extractor.Reflect.asBool;
import static gopher.extractor.Reflect.asDouble;
import static gopher.extractor.Reflect.asFloat;
import static gopher.extractor.Reflect.asInt;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.callStatic;
import static gopher.extractor.Reflect.constants;
import static gopher.extractor.Reflect.construct;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.gameOrNull;
import static gopher.extractor.Reflect.get;
import static gopher.extractor.Reflect.getStatic;
import static gopher.extractor.Reflect.hierarchy;
import static gopher.extractor.Reflect.ordinal;
import static gopher.extractor.Reflect.read;
import static gopher.extractor.Reflect.set;
import static gopher.extractor.Reflect.simpleName;

import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.lang.reflect.ParameterizedType;
import java.lang.reflect.Type;
import java.util.ArrayList;
import java.util.Collection;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;

/** Entity types with sizes, attributes and synchronised data. */
final class EntityTables {
    /** Extra instances of each entity, to notice defaults that are drawn at random. */
    private static final int REPEATS = 4;

    private final Game game;
    private final Pack pack;
    private final Describer describer;
    private final Wire wire;
    private final HollowLevel hollow;
    private final Class<?> entityBase = game("world.entity.Entity");
    private final Class<?> playerType = game("server.level.ServerPlayer");
    private final Map<Object, Integer> accessorRows = new IdentityHashMap<>();
    private final Map<Object, Integer> serializerIds = new IdentityHashMap<>();
    private final Map<Object, Class<?>> declaredClasses = new IdentityHashMap<>();
    private final Object player;
    private Object firstEntity;

    EntityTables(Game game, Pack pack, Describer describer, Wire wire, HollowLevel hollow) {
        this.game = game;
        this.pack = pack;
        this.describer = describer;
        this.wire = wire;
        this.hollow = hollow;
        player = game.value(game.entityTypes, "player");
        findDeclaredClasses();
    }

    private void findDeclaredClasses() {
        Class<?> entityType = game("world.entity.EntityType");
        for (Class<?> holder : new Class<?>[]{gameOrNull("world.entity.EntityTypes"), entityType}) {
            if (holder == null) {
                continue;
            }
            for (Field field : holder.getDeclaredFields()) {
                if (Reflect.isStatic(field.getModifiers()) && field.getType() == entityType && field.getGenericType() instanceof ParameterizedType p) {
                    Type argument = p.getActualTypeArguments()[0];
                    Type raw = argument instanceof ParameterizedType nested ? nested.getRawType() : argument;
                    if (raw instanceof Class<?> c) {
                        declaredClasses.put(read(field, null), c);
                    }
                }
            }
        }
    }

    void serializers() {
        Class<?> holder = game("network.syncher.EntityDataSerializers");
        Pack.Table t = pack.table("data_serializer");
        for (Object serializer : serializerList()) {
            serializerIds.put(serializer, t.rows);
            t.string("name", ConstantNames.of(holder, serializer)).end();
        }
    }

    static List<Object> serializerList() {
        List<Object> out = new ArrayList<>();
        for (int id = 0; ; id++) {
            Object serializer = callStatic(game("network.syncher.EntityDataSerializers"), "getSerializer", id);
            if (serializer == null) {
                return out;
            }
            out.add(serializer);
        }
    }

    void categories() {
        Pack.Table t = pack.table("mob_category");
        for (Object category : constants(game("world.entity.MobCategory"))) {
            t.string("name", Game.enumName(category))
                .int32("max_per_chunk", asInt(call(category, "getMaxInstancesPerChunk")))
                .bool("friendly", asBool(call(category, "isFriendly")))
                .bool("persistent", asBool(call(category, "isPersistent")))
                .uint("despawn_distance", asInt(call(category, "getDespawnDistance")))
                .uint("no_despawn_distance", asInt(call(category, "getNoDespawnDistance")))
                .end();
        }
    }

    void entities() {
        for (Object type : Game.values(game.entityTypes)) {
            if (type == player) {
                accessors(playerType);
                entity(type, declaredClasses.get(type));
            } else {
                Object instance = hollow.instantiate(type);
                firstEntity = firstEntity == null ? instance : firstEntity;
                accessors(instance.getClass());
                entity(type, instance.getClass());
            }
            attachments(type);
            attributes(type);
        }
        for (Object type : Game.values(game.entityTypes)) {
            Object instance = newInstance(type);
            synchronisedData(type, instance);
            poses(type, instance);
        }
    }

    private void accessors(Class<?> entityClass) {
        Pack.Table t = pack.table("accessor");
        for (Class<?> type = entityClass; type != null && type != Object.class; type = type.getSuperclass()) {
            for (Field field : type.getDeclaredFields()) {
                Object accessor = accessorIn(field);
                if (accessor == null || accessorRows.containsKey(accessor)) {
                    continue;
                }
                accessorRows.put(accessor, t.rows);
                t.string("owner", accessorOwner(type, field))
                    .string("name", field.getName())
                    .uint("id", asInt(call(accessor, "id")))
                    .uint("serializer", serializerIds.get(call(accessor, "serializer")))
                    .end();
            }
        }
    }

    /** Slimes and magma cubes got a common base class in 26.2. */
    private static String accessorOwner(Class<?> type, Field field) {
        String name = Reflect.currentName(type);
        return name.equals("Slime") && field.getName().equals("ID_SIZE") ? "AbstractCubeMob" : name;
    }

    private static Object accessorIn(Field field) {
        boolean isAccessor = Reflect.isStatic(field.getModifiers()) && field.getType().getSimpleName().equals("EntityDataAccessor");
        return isAccessor ? read(field, null) : null;
    }

    private void entity(Object type, Class<?> entityClass) {
        Object size = call(type, "getDimensions");
        Object immune = get(type, "immuneTo");
        Collection<?> immuneBlocks = game.tagType.isInstance(immune) ? game.tagged(game.blocks, immune) : (Collection<?>) immune;
        Object placement = ((Map<?, ?>) getStatic(game("world.entity.SpawnPlacements"), "DATA_BY_TYPE")).get(type);
        pack.table("entity_type")
            .string("name", Game.name(game.entityTypes, type))
            .float32("width", asFloat(call(size, "width")))
            .float32("height", asFloat(call(size, "height")))
            .float32("eye_height", asFloat(call(size, "eyeHeight")))
            .bool("fixed_size", asBool(call(size, "fixed")))
            .float32("spawn_scale", asFloat(get(type, "spawnDimensionsScale")))
            .uint("category", ordinal(call(type, "getCategory")))
            .uint("tracking_range", asInt(call(type, "clientTrackingRange")))
            .uint("update_interval", asInt(call(type, "updateInterval")))
            .bool("track_deltas", asBool(call(type, "trackDeltas")))
            .bool("fire_immune", asBool(call(type, "fireImmune")))
            .bool("saveable", asBool(call(type, "canSerialize")))
            .bool("summonable", asBool(call(type, "canSummon")))
            .bool("spawn_far", asBool(call(type, "canSpawnFarFromPlayer")))
            .bool("peaceful", asBool(call(type, "isAllowedInPeaceful")))
            .bool("op_nbt", asBool(call(type, "onlyOpCanSetNbt")))
            .string("immune_to", describer.describe(immune, 2))
            .uints("immune_blocks", Game.ids(game.blocks, immuneBlocks))
            .string("translation", (String) call(type, "getDescriptionId"))
            .string("loot_table", Game.optionalKeyName(call(type, "getDefaultLootTable")))
            .strings("features", Game.features(type))
            .strings("classes", hierarchy(entityClass, entityBase))
            .string("spawn_placement", placement == null ? "" : ConstantNames.of(game("world.entity.SpawnPlacementTypes"), call(placement, "placement")))
            .string("spawn_heightmap", placement == null ? "" : ((Enum<?>) call(placement, "heightMap")).name())
            .bool("living", isLiving(type))
            .end();
    }

    private static boolean isLiving(Object type) {
        return asBool(callStatic(game("world.entity.ai.attributes.DefaultAttributes"), "hasSupplier", type));
    }

    private void attachments(Object type) {
        Map<?, ?> points = (Map<?, ?>) get(call(call(type, "getDimensions"), "attachments"), "attachments");
        Pack.Table t = pack.table("entity_attachment");
        for (Object kind : constants(game("world.entity.EntityAttachment"))) {
            int index = 0;
            for (Object point : (Collection<?>) (points.containsKey(kind) ? points.get(kind) : List.of())) {
                t.uint("entity_type", Game.id(game.entityTypes, type))
                    .string("attachment", Game.lowerName(kind))
                    .uint("index", index++)
                    .float64("x", asDouble(get(point, "x")))
                    .float64("y", asDouble(get(point, "y")))
                    .float64("z", asDouble(get(point, "z")))
                    .end();
            }
        }
    }

    private void attributes(Object type) {
        if (!isLiving(type)) {
            return;
        }
        Object supplier = callStatic(game("world.entity.ai.attributes.DefaultAttributes"), "getSupplier", type);
        TreeMap<Integer, Double> bases = new TreeMap<>();
        ((Map<?, ?>) get(supplier, "instances")).forEach((attribute, value) ->
            bases.put(Game.id(game.registry("attribute"), Game.holderValue(attribute)), asDouble(call(value, "getBaseValue"))));
        bases.forEach((attribute, base) -> pack.table("entity_attribute")
            .uint("entity_type", Game.id(game.entityTypes, type))
            .uint("attribute", attribute)
            .float64("base", base)
            .end());
    }

    private Object newInstance(Object type) {
        return type == player ? hollowPlayer() : hollow.instantiate(type);
    }

    /** Builds only the synchronised data of a player, whose real constructor needs a running server. */
    private Object hollowPlayer() {
        Object entity = allocate(playerType);
        set(entity, "type", player);
        set(entity, "level", hollow.level);
        set(entity, "dimensions", call(player, "getDimensions"));
        set(entity, "random", Game.newRandom());
        set(entity, "position", getStatic(game("world.phys.Vec3"), "ZERO"));
        set(entity, "blockPosition", game.origin);
        Object builder = construct(game("network.syncher.SynchedEntityData$Builder"), entity);
        Object air = getStatic(entityBase, "DATA_AIR_SUPPLY_ID");
        for (Object item : dataItems(firstEntity)) {
            Object accessor = get(item, "accessor");
            if (isBaseAccessor(accessor)) {
                call(builder, "define", accessor, accessor == air ? call(entity, "getMaxAirSupply") : get(item, "initialValue"));
            }
        }
        call(entity, "defineSynchedData", builder);
        set(entity, "entityData", call(builder, "build"));
        return entity;
    }

    private boolean isBaseAccessor(Object accessor) {
        for (Field field : entityBase.getDeclaredFields()) {
            if (accessorIn(field) == accessor) {
                return true;
            }
        }
        return false;
    }

    private static Object[] dataItems(Object entity) {
        return (Object[]) get(get(entity, "entityData"), "itemsById");
    }

    private void synchronisedData(Object type, Object entity) {
        Object[] items = dataItems(entity);
        boolean[] random = new boolean[items.length];
        for (int n = 0; n < REPEATS; n++) {
            Object[] others = dataItems(newInstance(type));
            for (int i = 0; i < items.length; i++) {
                String text = describer.describe(get(items[i], "initialValue"), 3);
                random[i] |= text != null && !text.equals(describer.describe(get(others[i], "initialValue"), 3));
            }
        }
        Pack.Table t = pack.table("entity_data");
        for (int i = 0; i < items.length; i++) {
            Object accessor = get(items[i], "accessor");
            Object value = get(items[i], "initialValue");
            String text = describer.describe(value, 3);
            t.uint("entity_type", Game.id(game.entityTypes, type))
                .uint("accessor", accessorRows.get(accessor))
                .bytes("wire", random[i] ? new byte[0] : wire.encode(call(call(accessor, "serializer"), "codec"), value))
                .string("text", random[i] ? "random" : text == null ? "<" + simpleName(value.getClass()) + ">" : text)
                .bool("random", random[i])
                .end();
        }
    }

    private void poses(Object type, Object entity) {
        Object[] all = constants(game("world.entity.Pose"));
        Object standing = all[0];
        Object adult = call(entity, "getDimensions", standing);
        pose(type, standing, false, adult);
        for (Object pose : all) {
            Object size = call(entity, "getDimensions", pose);
            if (!size.equals(adult)) {
                pose(type, pose, false, size);
            }
        }
        if (!becomesBaby(entity)) {
            return;
        }
        Object baby = call(entity, "getDimensions", standing);
        for (Object pose : all) {
            Object size = call(entity, "getDimensions", pose);
            if (pose == standing || !size.equals(baby)) {
                pose(type, pose, true, size);
            }
        }
    }

    private static boolean becomesBaby(Object entity) {
        if (!game("world.entity.LivingEntity").isInstance(entity)) {
            return false;
        }
        List<Method> setters = Reflect.methods(entity.getClass(), "setBaby", 1, false);
        if (setters.isEmpty()) {
            return false;
        }
        Reflect.invoke(setters.getFirst(), entity, true);
        return asBool(call(entity, "isBaby"));
    }

    private void pose(Object type, Object pose, boolean baby, Object size) {
        pack.table("entity_pose")
            .uint("entity_type", Game.id(game.entityTypes, type))
            .uint("pose", ordinal(pose))
            .bool("baby", baby)
            .float32("width", asFloat(call(size, "width")))
            .float32("height", asFloat(call(size, "height")))
            .float32("eye_height", asFloat(call(size, "eyeHeight")))
            .end();
    }
}
