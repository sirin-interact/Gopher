package gopher.extractor;

import static gopher.extractor.Reflect.asBool;
import static gopher.extractor.Reflect.asDouble;
import static gopher.extractor.Reflect.asFloat;
import static gopher.extractor.Reflect.asInt;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.callRenamed;
import static gopher.extractor.Reflect.construct;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.gameOrNull;
import static gopher.extractor.Reflect.get;
import static gopher.extractor.Reflect.getStatic;
import static gopher.extractor.Reflect.hasField;
import static gopher.extractor.Reflect.hierarchy;
import static gopher.extractor.Reflect.read;
import static gopher.extractor.Reflect.simpleName;

import java.lang.reflect.Field;
import java.util.ArrayList;
import java.util.Collection;
import java.util.Collections;
import java.util.Comparator;
import java.util.HashMap;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeMap;
import java.util.function.Supplier;

/** Blocks, their properties and the static maps from one block to another. */
final class BlockTables {
    private static final int OFFSET_NONE = 0, OFFSET_XZ = 1, OFFSET_XYZ = 2;

    private record Range(int min, int max) {
    }

    private final Game game;
    private final Pack pack;
    private final Describer describer;
    private final BlockProbe probe;
    private final Map<String, Integer> propertyRows = new HashMap<>();

    BlockTables(Game game, Pack pack, Describer describer, BlockProbe probe) {
        this.game = game;
        this.pack = pack;
        this.describer = describer;
        this.probe = probe;
    }

    void blocks() {
        Object blockEntities = game.registry("block_entity_type");
        Map<Object, Integer> blockEntityOf = new IdentityHashMap<>();
        for (Object type : Game.values(blockEntities)) {
            ((Set<?>) get(type, "validBlocks")).forEach(b -> blockEntityOf.put(b, Game.id(blockEntities, type) + 1));
        }
        Object fire = getStatic(game("world.level.block.Blocks"), "FIRE");
        Map<?, ?> igniteOdds = (Map<?, ?>) get(fire, "igniteOdds");
        Map<?, ?> burnOdds = (Map<?, ?>) get(fire, "burnOdds");

        Pack.Table t = pack.table("block");
        for (Object block : Game.values(game.blocks)) {
            Object state = Game.defaultState(block);
            int offset = offsetKind(state);
            BlockProbe.Landing landing = probe.land(block, state);
            Range experience = experience(block);
            t.string("name", Game.name(game.blocks, block))
                .uint("first_state", firstState(block))
                .uint("state_count", Game.statesOf(block).size())
                .uint("default_state", game.stateId(state))
                .uints("properties", properties(call(block, "getStateDefinition")))
                .uint("item", Game.id(game.items, call(block, "asItem")))
                .uint("block_entity", blockEntityOf.getOrDefault(block, 0))
                .float32("explosion_resistance", asFloat(call(block, "getExplosionResistance")))
                .float32("friction", asFloat(call(block, "getFriction")))
                .float32("speed_factor", asFloat(call(block, "getSpeedFactor")))
                .float32("jump_factor", asFloat(call(block, "getJumpFactor")))
                .float32("bounce_restitution", landing.bounce())
                .float32("fall_distance_reduction", landing.distanceReduction())
                .float32("fall_damage_multiplier", landing.damageMultiplier())
                .bool("has_collision", asBool(get(block, "hasCollision")))
                .bool("dynamic_shape", asBool(call(block, "hasDynamicShape")))
                .uint("ignite_odds", odds(igniteOdds, block))
                .uint("burn_odds", odds(burnOdds, block))
                .string("loot_table", Game.optionalKeyName(call(block, "getLootTable")))
                .string("translation", (String) call(block, "getDescriptionId"))
                .float32("max_offset_xz", offset == OFFSET_NONE ? 0 : asFloat(call(block, "getMaxHorizontalOffset")))
                .float32("max_offset_y", offset == OFFSET_XYZ ? asFloat(call(block, "getMaxVerticalOffset")) : 0)
                .uint("offset", offset)
                .strings("classes", hierarchy(block.getClass(), game.blockType))
                .strings("features", Game.features(block))
                .uint("xp_min", experience.min)
                .uint("xp_max", experience.max)
                .string("extra", describer.fieldsBelow(block, game.blockType))
                .end();
        }
    }

    private int firstState(Object block) {
        List<?> states = Game.statesOf(block);
        int first = game.stateId(states.getFirst());
        for (int i = 0; i < states.size(); i++) {
            if (game.stateId(states.get(i)) != first + i) {
                throw new IllegalStateException("states of " + block + " are not contiguous");
            }
        }
        return first;
    }

    private static int odds(Map<?, ?> table, Object block) {
        return table.containsKey(block) ? asInt(table.get(block)) : 0;
    }

    private static int offsetKind(Object state) {
        if (!asBool(call(state, "hasOffsetFunction"))) {
            return OFFSET_NONE;
        }
        for (int x = 0; x < 8; x++) {
            Object offset = call(state, "getOffset", construct(game("core.BlockPos"), x, 0, 5));
            if (asDouble(get(offset, "y")) != 0) {
                return OFFSET_XYZ;
            }
        }
        return OFFSET_XZ;
    }

    private static Range experience(Object block) {
        if (hasField(block.getClass(), "xpRange")) {
            Object range = get(block, "xpRange");
            return new Range(asInt(callRenamed(range, List.of("minInclusive", "getMinValue"))),
                asInt(callRenamed(range, List.of("maxInclusive", "getMaxValue"))));
        }
        for (String name : hierarchy(block.getClass(), Object.class)) {
            // Up to 26.3 these classes carry their range as literals inside a method.
            switch (name) {
                case "RedStoneOreBlock":
                    return new Range(1, 5);
                case "SculkSensorBlock", "SculkShriekerBlock":
                    return new Range(5, 5);
                default:
            }
        }
        return new Range(0, 0);
    }

    List<Integer> properties(Object stateDefinition) {
        List<Integer> rows = new ArrayList<>();
        for (Object property : (Collection<?>) call(stateDefinition, "getProperties")) {
            rows.add(propertyRow(property));
        }
        return rows;
    }

    private int propertyRow(Object property) {
        String name = (String) call(property, "getName");
        List<String> values = new ArrayList<>();
        for (Object value : (Collection<?>) call(property, "getPossibleValues")) {
            values.add((String) call(property, "getName", value));
        }
        return propertyRows.computeIfAbsent(name + values, k -> {
            Class<?> type = (Class<?>) call(property, "getValueClass");
            Pack.Table t = pack.table("property");
            t.string("name", name)
                .uint("kind", type == Boolean.class ? 0 : type == Integer.class ? 1 : 2)
                .string("class", type.isEnum() ? simpleName(type) : "")
                .strings("values", values)
                .end();
            return t.rows - 1;
        });
    }

    /** Copper ageing, waxing, potted plants and similar pairs, found as static maps in block and item classes. */
    void blockMaps() {
        Set<Class<?>> types = Collections.newSetFromMap(new IdentityHashMap<>());
        Game.values(game.blocks).forEach(b -> addAncestors(b.getClass(), types));
        Game.values(game.items).forEach(i -> addAncestors(i.getClass(), types));
        for (String name : List.of("world.level.block.WeatheringCopper", "world.item.HoneycombItem", "world.item.AxeItem",
            "world.item.ShovelItem", "world.item.HoeItem")) {
            Class<?> type = gameOrNull(name);
            if (type != null) {
                types.add(type);
            }
        }
        List<Class<?>> ordered = new ArrayList<>(types);
        ordered.sort(Comparator.comparing(Class::getName));
        for (Class<?> type : ordered) {
            for (Field field : type.getDeclaredFields()) {
                blockMap(type, field);
            }
        }
    }

    private static void addAncestors(Class<?> type, Set<Class<?>> out) {
        if (type == null || !type.getName().startsWith(Reflect.GAME) || !out.add(type)) {
            return;
        }
        addAncestors(type.getSuperclass(), out);
        for (Class<?> parent : type.getInterfaces()) {
            addAncestors(parent, out);
        }
    }

    private void blockMap(Class<?> owner, Field field) {
        boolean candidate = Map.class.isAssignableFrom(field.getType()) || Supplier.class.isAssignableFrom(field.getType());
        if (!Reflect.isStatic(field.getModifiers()) || !candidate || !field.getGenericType().getTypeName().contains("Block")) {
            return;
        }
        Object value = read(field, null);
        if (!(value instanceof Map) && value instanceof Supplier<?> supplier) {
            value = supplier.get();
        }
        if (!(value instanceof Map<?, ?> map) || map.isEmpty()) {
            return;
        }
        Map.Entry<?, ?> sample = map.entrySet().iterator().next();
        if (!game.blockType.isInstance(sample.getKey()) || !game.blockType.isInstance(sample.getValue())) {
            return;
        }
        TreeMap<Integer, Integer> pairs = new TreeMap<>();
        map.forEach((from, to) -> pairs.put(Game.id(game.blocks, from), Game.id(game.blocks, to)));
        String name = simpleName(owner) + "." + field.getName();
        pairs.forEach((from, to) -> pack.table("block_map").string("map", name).uint("from", from).uint("to", to).end());
    }
}
