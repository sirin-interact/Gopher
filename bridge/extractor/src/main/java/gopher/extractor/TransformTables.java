package gopher.extractor;

import static gopher.extractor.Reflect.allocate;
import static gopher.extractor.Reflect.asBool;
import static gopher.extractor.Reflect.asInt;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.constant;
import static gopher.extractor.Reflect.construct;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.gameOrNull;
import static gopher.extractor.Reflect.getStatic;
import static gopher.extractor.Reflect.ordinal;
import static gopher.extractor.Reflect.read;
import static gopher.extractor.Reflect.set;

import java.lang.reflect.Field;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.TreeMap;
import java.util.function.Predicate;
import java.util.function.Supplier;

/** Tools that turn one block into another: stripping, scraping, waxing, tilling and path making. */
final class TransformTables {
    private static final int FACE_DOWN = 1;
    private static final int EVENT_WAX_ON = 3003, EVENT_WAX_OFF = 3004, EVENT_SCRAPE = 3005;

    private final Game game;
    private final Pack pack;
    private final BlockProbe probe;

    TransformTables(Game game, Pack pack, BlockProbe probe) {
        this.game = game;
        this.pack = pack;
        this.probe = probe;
    }

    void write() {
        Class<?> axe = gameOrNull("world.item.AxeItem");
        if (axe != null) {
            fromCode(axe);
        } else {
            fromRegistry();
        }
    }

    private record Change(String tool, int entry, Object from, Object to, boolean copiesProperties, boolean needsAirAbove) {
    }

    private record Effect(int sound, int event, int blockedFaces, String loot, String drop, String type) {
        static Effect simple(int sound, int event) {
            return new Effect(sound, event, 0, "", "", "default");
        }
    }

    private void change(Change c) {
        pack.table("block_transform")
            .string("tool", c.tool)
            .uint("entry", c.entry)
            .uint("from", Game.id(game.blocks, c.from))
            .uint("to_state", game.stateId(c.to))
            .bool("copy_properties", c.copiesProperties)
            .bool("needs_air_above", c.needsAirAbove)
            .end();
    }

    private void entry(String tool, int entry, Effect effect, boolean fromNeighbours, boolean consume, int damage) {
        pack.table("block_transform_entry")
            .string("tool", tool)
            .uint("entry", entry)
            .uint("sound", effect.sound)
            .uint("level_event", effect.event)
            .uint("disallowed_faces", effect.blockedFaces)
            .string("loot_table", effect.loot)
            .string("drop_strategy", effect.drop)
            .string("type", effect.type)
            .bool("update_from_neighbors", fromNeighbours)
            .bool("consume_item", consume)
            .uint("item_damage", damage)
            .end();
    }

    private void codeEntry(String tool, int entry, Effect effect) {
        entry(tool, entry, effect, false, true, 1);
    }

    private void fromCode(Class<?> axe) {
        Class<?> copper = game("world.level.block.WeatheringCopper");
        Class<?> comb = game("world.item.HoneycombItem");
        int next = pairs("axe", 0, staticMap(axe, "STRIPPABLES"), Effect.simple(game.namedSound("item.axe.strip"), 0));
        next = pairs("axe", next, staticMap(copper, "PREVIOUS_BY_BLOCK"), Effect.simple(game.namedSound("item.axe.scrape"), EVENT_SCRAPE));
        pairs("axe", next, staticMap(comb, "WAX_OFF_BY_BLOCK"), Effect.simple(game.namedSound("item.axe.wax_off"), EVENT_WAX_OFF));
        paths();
        tilling();
        waxing();
    }

    private void waxing() {
        pairs("honeycomb", 0, staticMap(game("world.item.HoneycombItem"), "WAXABLES"), Effect.simple(0, EVENT_WAX_ON));
    }

    private static Map<?, ?> staticMap(Class<?> owner, String field) {
        Object value = getStatic(owner, field);
        return (Map<?, ?>) (value instanceof Map ? value : ((Supplier<?>) value).get());
    }

    private TreeMap<Integer, Map.Entry<?, ?>> byBlockId(Map<?, ?> map) {
        TreeMap<Integer, Map.Entry<?, ?>> out = new TreeMap<>();
        map.entrySet().forEach(e -> out.put(Game.id(game.blocks, e.getKey()), e));
        return out;
    }

    /** Writes one map of the old code. Chests change both halves and therefore get an entry of their own, as in newer versions. */
    private int pairs(String tool, int entry, Map<?, ?> map, Effect effect) {
        Class<?> chest = game("world.level.block.ChestBlock");
        TreeMap<Integer, Map.Entry<?, ?>> ordered = byBlockId(map);
        for (Map.Entry<?, ?> pair : ordered.values()) {
            if (!chest.isInstance(pair.getKey())) {
                boolean hasProperties = Game.statesOf(pair.getKey()).size() > 1;
                change(new Change(tool, entry, pair.getKey(), Game.defaultState(pair.getValue()), hasProperties, false));
            }
        }
        codeEntry(tool, entry, effect);
        List<Map.Entry<?, ?>> chests = ordered.values().stream().filter(pair -> chest.isInstance(pair.getKey())).toList();
        if (chests.isEmpty()) {
            return entry + 1;
        }
        chests.forEach(pair -> change(new Change(tool, entry + 1, pair.getKey(), Game.defaultState(pair.getValue()), true, false)));
        codeEntry(tool, entry + 1, new Effect(effect.sound, effect.event, 0, "", "", "copper_chest"));
        return entry + 2;
    }

    private void paths() {
        for (Map.Entry<?, ?> pair : byBlockId(staticMap(game("world.item.ShovelItem"), "FLATTENABLES")).values()) {
            change(new Change("shovel", 0, pair.getKey(), pair.getValue(), false, true));
        }
        codeEntry("shovel", 0, new Effect(game.namedSound("item.shovel.flatten"), 0, FACE_DOWN, "", "", "default"));
    }

    @SuppressWarnings("unchecked")
    private void tilling() {
        for (Map.Entry<?, ?> pair : byBlockId(staticMap(game("world.item.HoeItem"), "TILLABLES")).values()) {
            Object block = pair.getKey();
            Predicate<Object> condition = (Predicate<Object>) call(pair.getValue(), "getFirst");
            Object action = call(pair.getValue(), "getSecond");
            Object result = captured(action, game.stateType);
            Object drop = captured(action, game("world.level.ItemLike"));
            if (result == null) {
                throw new IllegalStateException("tilling result of " + block + " not found");
            }
            boolean needsAir = condition.test(useOn("air", "UP")) && !condition.test(useOn("stone", "UP"));
            boolean notFromBelow = !condition.test(useOn("air", "DOWN"));
            if (needsAir != notFromBelow) {
                pack.warn("tilling " + block + " has an unknown condition");
            }
            if (drop != null && !Game.name(game.items, call(drop, "asItem")).equals("hanging_roots")) {
                pack.warn("tilling " + block + " has an unknown drop");
            }
            change(new Change("hoe", drop == null ? 0 : 1, block, result, false, needsAir));
        }
        int sound = game.namedSound("item.hoe.till");
        codeEntry("hoe", 0, new Effect(sound, 0, FACE_DOWN, "", "", "default"));
        codeEntry("hoe", 1, new Effect(sound, 0, 0, "till/rooted_dirt", "clicked_face", "default"));
    }

    private static Object captured(Object lambda, Class<?> type) {
        for (Field field : lambda.getClass().getDeclaredFields()) {
            Object value = read(field, lambda);
            if (type.isInstance(value)) {
                return value;
            }
        }
        return null;
    }

    private Object useOn(String above, String face) {
        BlockProbe.place(null, game.defaultStateOf(above));
        Object hit = construct(game("world.phys.BlockHitResult"), getStatic(game("world.phys.Vec3"), "ZERO"),
            constant(game("core.Direction"), face), game.origin, false);
        Object context = allocate(game("world.item.context.UseOnContext"));
        set(context, "level", probe.level);
        set(context, "hitResult", hit);
        return context;
    }

    private void fromRegistry() {
        Object registry = game.registry("block_transformer");
        if (game.value(registry, "honeycomb") == null) {
            waxing();
        }
        for (Object transformer : Game.values(registry)) {
            String tool = Game.name(registry, transformer);
            List<?> transforms = (List<?>) call(transformer, "transforms");
            for (int n = 0; n < transforms.size(); n++) {
                Object transform = transforms.get(n);
                Object provider = Game.holderValue(call(transform, "blockStateProvider"));
                for (Object block : Game.values(game.blocks)) {
                    probeChange(tool, n, block, provider);
                }
                registryEntry(tool, n, transform);
            }
        }
    }

    private Object provide(Object provider, Object ground, String above) {
        BlockProbe.place(ground, game.defaultStateOf(above));
        return call(provider, "getOptionalState", probe.level, Game.newRandom(), game.origin);
    }

    private void probeChange(String tool, int entry, Object block, Object provider) {
        Object plain = Game.defaultState(block);
        Object result = provide(provider, plain, "air");
        if (result == null || result == plain) {
            return;
        }
        Object blocked = provide(provider, plain, "stone");
        boolean needsAir = blocked == null || blocked == plain;
        List<?> states = Game.statesOf(block);
        if (states.stream().allMatch(state -> provide(provider, state, "air") == result)) {
            change(new Change(tool, entry, block, result, false, needsAir));
            return;
        }
        Object target = Game.defaultState(call(result, "getBlock"));
        if (!states.stream().allMatch(state -> provide(provider, state, "air") == copyProperties(state, target))) {
            pack.warn("transform " + tool + " of " + block + " does not copy properties");
        }
        change(new Change(tool, entry, block, target, true, needsAir));
    }

    private static Object copyProperties(Object from, Object to) {
        Collection<?> known = (Collection<?>) call(to, "getProperties");
        Object out = to;
        for (Object property : (Collection<?>) call(from, "getProperties")) {
            if (known.contains(property)) {
                out = call(out, "setValue", property, call(from, "getValue", property));
            }
        }
        return out;
    }

    private void registryEntry(String tool, int entry, Object transform) {
        int faces = 0;
        for (Object face : (List<?>) call(transform, "disallowedFaces")) {
            faces |= 1 << ordinal(face);
        }
        Optional<?> loot = (Optional<?>) call(transform, "loot");
        Effect effect = new Effect(game.soundReference(call(transform, "sound")), asInt(call(call(transform, "particle"), "getLevelEvent")), faces,
            Game.optionalKeyName(loot), loot.isPresent() ? Game.enumName(call(transform, "dropStrategy")) : "", Game.enumName(call(transform, "transformType")));
        entry(tool, entry, effect, asBool(call(transform, "updateFromNeighbors")), asBool(call(transform, "consumeOnUse")),
            asInt(call(transform, "itemDamagePerUse")));
    }
}
