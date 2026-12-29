package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.construct;
import static gopher.helper.Reflect.game;
import static gopher.helper.Reflect.get;
import static gopher.helper.Reflect.set;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Random;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Function;
import java.util.function.Supplier;

/**
 * Seeds of the owner's choice for structures and features of one dimension. Nobody who learns the seed of the world finds them then.
 * The registries belong to all dimensions, so what changes is copied.
 */
final class Seeds {
    private static final String STRUCTURES = "structures";
    private static final String FEATURES = "features";
    private static final long NONE = -1;
    /** What the game itself adds where the rarity of a structure depends on a fixed number, as for buried treasures. */
    private static final int USUAL_RARITY = 10387320;

    private final Object chosen;

    /** Takes a compound with the seeds by the names of structure sets and features. */
    Seeds(Object chosen) {
        this.chosen = chosen;
    }

    /** Must run before the dimension makes its first chunk. */
    void sow(Object level) {
        Object chunks = call(level, "getChunkSource");
        Map<String, Long> structures = read(STRUCTURES);
        if (!structures.isEmpty()) {
            place(call(chunks, "getGeneratorState"), structures);
        }
        Map<String, Long> features = read(FEATURES);
        if (!features.isEmpty()) {
            decorate(call(chunks, "getGenerator"), features);
        }
    }

    private Map<String, Long> read(String group) {
        Map<String, Long> seeds = new HashMap<>();
        Object found = Nbt.compound(chosen, group);
        for (Object name : found == null ? Set.of() : (Set<?>) call(found, "keySet")) {
            seeds.put((String) name, (Long) call(found, "getLongOr", name, 0L));
        }
        return seeds;
    }

    private static String nameOf(Object holder) {
        return ((Optional<?>) call(holder, "unwrapKey")).map(key -> call(key, "identifier").toString()).orElse("");
    }

    private static void place(Object state, Map<String, Long> seeds) {
        call(state, "ensureStructuresGenerated");
        Map<Object, Object> changed = new IdentityHashMap<>();
        List<Object> sets = new ArrayList<>();
        for (Object holder : (List<?>) call(state, "possibleStructureSets")) {
            Long seed = seeds.get(nameOf(holder));
            Object set = call(holder, "value");
            Object placement = call(set, "placement");
            if (seed != null && game("world.level.levelgen.structure.placement.ConcentricRingsStructurePlacement").isInstance(placement)) {
                turnRings(state, holder, placement, seed);
            } else if (seed != null && Reflect.hasField(placement.getClass(), "salt")) {
                Object moved = salted(placement, seed.intValue());
                changed.put(placement, moved);
                sets.add(callStatic(game("core.Holder"), "direct", construct(set.getClass(), call(set, "structures"), moved)));
                continue;
            }
            sets.add(holder);
        }
        set(state, "possibleStructureSets", List.copyOf(sets));
        @SuppressWarnings("unchecked")
        Map<Object, List<Object>> placements = (Map<Object, List<Object>>) get(state, "placementsForStructure");
        placements.replaceAll((structure, all) -> all.stream().map(p -> changed.getOrDefault(p, p)).toList());
    }

    private static void turnRings(Object state, Object holder, Object placement, long seed) {
        Object usual = get(state, "concentricRingsSeed");
        set(state, "concentricRingsSeed", seed);
        call(get(state, "ringPositions"), "put", placement, call(state, "generateRingPositions", holder, placement));
        set(state, "concentricRingsSeed", usual);
    }

    private static Object salted(Object placement, int salt) {
        Object moved = Reflect.twin(placement);
        set(moved, "salt", salt);
        Object rarity = get(placement, "frequencyReductionMethod");
        Object usual = get(rarity, "reducer");
        Reflect.Answer other = switch (rarity.toString()) {
            case "LEGACY_TYPE_2" -> asked -> call(usual, "shouldGenerate", (Long) asked[0] + salt - USUAL_RARITY, asked[1], asked[2], asked[3], asked[4]);
            case "LEGACY_TYPE_3" -> asked -> isChosen((Long) asked[0] + salt, (Integer) asked[2], (Integer) asked[3], (Float) asked[4]);
            default -> null;
        };
        if (other != null) {
            Object method = Reflect.twin(rarity);
            set(method, "reducer", Reflect.implement(Reflect.type(rarity.getClass().getDeclaringClass().getName() + "$FrequencyReducer"), other));
            set(moved, "frequencyReductionMethod", method);
        }
        return moved;
    }

    /** The numbers with which the game tells apart the regions of structures. */
    private static boolean isChosen(long seed, int x, int z, float share) {
        return new Random(x * 341873128712L + z * 132897987541L + seed).nextDouble() < share;
    }

    private static void decorate(Object generator, Map<String, Long> seeds) {
        Map<Object, List<Object>> changed = new HashMap<>();
        List<Object> steps = new ArrayList<>();
        List<?> usual = (List<?>) ((Supplier<?>) get(generator, "featuresPerStep")).get();
        for (int step = 0; step < usual.size(); step++) {
            List<Object> features = new ArrayList<>((List<?>) call(usual.get(step), "features"));
            for (int i = 0; i < features.size(); i++) {
                Object placed = features.get(i);
                Object feature = call(placed, "feature");
                long seed = seeds.getOrDefault(nameOf(feature), NONE);
                if (seed == NONE) {
                    continue;
                }
                List<Object> placement = new ArrayList<>(List.of(Sower.create(seed, i, step)));
                placement.addAll((List<?>) call(placed, "placement"));
                features.set(i, construct(placed.getClass(), feature, placement));
                changed.computeIfAbsent(placed, p -> new ArrayList<>()).add(features.get(i));
            }
            steps.add(construct(usual.get(step).getClass(), features, call(usual.get(step), "indexMapping")));
        }
        set(generator, "featuresPerStep", (Supplier<?>) () -> steps);
        @SuppressWarnings("unchecked")
        Function<Object, Object> biomes = (Function<Object, Object>) get(generator, "generationSettingsGetter");
        Map<Object, Object> known = new ConcurrentHashMap<>();
        set(generator, "generationSettingsGetter", (Function<Object, Object>) biome -> known.computeIfAbsent(biomes.apply(biome), s -> allow(s, changed)));
    }

    /** A feature asks the biome whether it belongs there, and the biome only knows the original. */
    private static Object allow(Object settings, Map<Object, List<Object>> changed) {
        Set<Object> all = new HashSet<>();
        for (Object feature : (Set<?>) ((Supplier<?>) get(settings, "featureSet")).get()) {
            all.add(feature);
            all.addAll(changed.getOrDefault(feature, List.of()));
        }
        Object other = Reflect.twin(settings);
        set(other, "featureSet", (Supplier<?>) () -> all);
        return other;
    }
}
