package gopher.extractor;

import static gopher.extractor.Reflect.allocate;
import static gopher.extractor.Reflect.asFloat;
import static gopher.extractor.Reflect.asInt;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.callStatic;
import static gopher.extractor.Reflect.construct;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.gameOrNull;
import static gopher.extractor.Reflect.get;
import static gopher.extractor.Reflect.getStatic;
import static gopher.extractor.Reflect.set;

import java.io.IOException;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.IdentityHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.TreeMap;
import java.util.TreeSet;
import java.util.stream.Stream;

/** Fuel, composting and brewing. Java code up to 26.2, data from 26.3 on, one table shape for both. */
final class CookingTables {
    private static final int ANY = 0;

    private final Game game;
    private final Pack pack;

    CookingTables(Game game, Pack pack) {
        this.game = game;
        this.pack = pack;
    }

    void cooking() {
        Class<?> fuelValues = gameOrNull("world.level.block.entity.FuelValues");
        if (fuelValues != null) {
            cookingFromCode(fuelValues);
        } else {
            cookingFromComponents();
        }
    }

    private void fuel(int item, int ticks, int ticksFast, float speed, float speedFast) {
        pack.table("fuel").uint("item", item).uint("ticks", ticks).uint("ticks_fast", ticksFast)
            .float32("speed", speed).float32("speed_fast", speedFast).end();
    }

    private void compostable(int item, float chance) {
        pack.table("compostable").uint("item", item).float32("chance", chance).end();
    }

    private void brewingFuel(int item, int uses, float speed) {
        pack.table("brewing_fuel").uint("item", item).uint("uses", uses).float32("speed", speed).end();
    }

    private void cookingFromCode(Class<?> fuelValues) {
        TreeMap<Integer, Integer> burnTimes = new TreeMap<>();
        Map<?, ?> burning = (Map<?, ?>) get(callStatic(fuelValues, "vanillaBurnTimes", game.access, Game.allFeatures()), "values");
        burning.forEach((item, ticks) -> burnTimes.put(Game.id(game.items, item), asInt(ticks)));
        burnTimes.forEach((item, ticks) -> fuel(item, ticks, ticks / 2, 1, 1));

        TreeMap<Integer, Float> chances = new TreeMap<>();
        Map<?, ?> composting = (Map<?, ?>) getStatic(game("world.level.block.ComposterBlock"), "COMPOSTABLES");
        composting.forEach((item, chance) -> chances.put(Game.id(game.items, call(item, "asItem")), asFloat(chance)));
        chances.forEach(this::compostable);

        int uses = asInt(getStatic(game("world.level.block.entity.BrewingStandBlockEntity"), "FUEL_USES"));
        List<Object> fuels = game.tagged(game.items, getStatic(game("tags.ItemTags"), "BREWING_FUEL"));
        Game.ids(game.items, fuels).forEach(item -> brewingFuel(item, uses, 1));
    }

    private void cookingFromComponents() {
        Object resolver = numberProviders();
        Object furnace = lootContext(resolver, game.defaultStateOf("furnace"));
        Object blastFurnace = lootContext(resolver, game.defaultStateOf("blast_furnace"));
        Object brewingStand = lootContext(resolver, game.defaultStateOf("brewing_stand"));
        for (Object item : Game.values(game.items)) {
            int id = Game.id(game.items, item);
            Object cookingFuel = game.component(item, "cooking_fuel");
            Object compostable = game.component(item, "compostable");
            Object brewingFuel = game.component(item, "brewing_fuel");
            if (cookingFuel != null) {
                Object time = call(cookingFuel, "burnTime");
                Object speed = call(cookingFuel, "speedMultiplier");
                fuel(id, integer(time, furnace), integer(time, blastFurnace), decimal(speed, furnace), decimal(speed, blastFurnace));
            }
            if (compostable != null) {
                compostable(id, layerChance(call(compostable, "layers"), resolver));
            }
            if (brewingFuel != null) {
                brewingFuel(id, integer(call(brewingFuel, "uses"), brewingStand), decimal(call(brewingFuel, "speedMultiplier"), brewingStand));
            }
        }
    }

    private static int integer(Object provider, Object context) {
        return asInt(call(provider, "get", context, -1));
    }

    private static float decimal(Object provider, Object context) {
        return asFloat(call(provider, "get", context, -1f));
    }

    @SuppressWarnings("unchecked")
    private Object numberProviders() {
        Class<?> loader = game("resources.RegistryDataLoader");
        Object layer = getStatic(game("server.RegistryLayer"), "RELOADABLE");
        Set<String> needed = Set.of("context_int_provider", "context_float_provider", "predicate");
        List<Object> wanted = ((List<Object>) getStatic(loader, "RELOADABLE_REGISTRIES")).stream()
            .filter(data -> needed.contains(Game.registryName(data)))
            .toList();
        Object lookups = callStatic(game("tags.TagLoader"), "buildUpdatedLookups", call(game.layers, "getAccessForLoading", layer), List.of());
        return call(call(game.layers, "replaceFrom", layer, List.of(game.load(lookups, wanted))), "compositeAccess");
    }

    private static Object lootContext(Object resolver, Object state) {
        Object blockState = getStatic(game("world.level.storage.loot.parameters.LootContextParams"), "BLOCK_STATE");
        Object params = allocate(game("world.level.storage.loot.LootParams"));
        set(params, "params", construct(game("util.context.ContextMap"), new IdentityHashMap<>(Map.of(blockState, state))));
        Object context = allocate(game("world.level.storage.loot.LootContext"));
        set(context, "params", params);
        set(context, "random", callStatic(game("util.RandomSource"), "create", 42L));
        set(context, "lootDataResolver", resolver);
        set(context, "visitedElements", new LinkedHashSet<>());
        return context;
    }

    /** Chance that an item fills one more layer. The provider is random, so it is sampled until whole percentages separate. */
    private float layerChance(Object provider, Object resolver) {
        int samples = 60_000;
        Object empty = game.defaultStateOf("composter");
        Object started = call(empty, "setValue", Game.property(empty, "level"), 1);
        Object context = lootContext(resolver, started);
        int filled = 0;
        for (int i = 0; i < samples; i++) {
            int layers = integer(provider, context);
            if (layers < 0 || layers > 1) {
                throw new IllegalStateException("one item adds " + layers + " composter layers");
            }
            filled += layers;
        }
        double percent = 100d * filled / samples;
        if (Math.abs(percent - Math.rint(percent)) > 0.45) {
            pack.warn("compost chance " + percent + " is not close to a whole percentage");
        }
        return (float) (Math.rint(percent) / 100);
    }

    private record Brew(int container, int potion, int reagent, int resultContainer, int resultPotion) {
        int[] key() {
            return new int[]{container, potion, reagent, resultContainer, resultPotion};
        }
    }

    void brewing() throws IOException {
        Class<?> code = gameOrNull("world.item.alchemy.PotionBrewing");
        List<Brew> brews = new ArrayList<>(code != null ? brewsFromCode(code) : brewsFromRecipes());
        brews.sort((a, b) -> Arrays.compare(a.key(), b.key()));
        Pack.Table t = pack.table("brewing");
        for (Brew brew : brews) {
            t.uint("container", brew.container)
                .uint("potion", brew.potion)
                .uint("reagent", brew.reagent)
                .uint("result_container", brew.resultContainer)
                .uint("result_potion", brew.resultPotion)
                .end();
        }
    }

    private List<Integer> itemsIn(Object ingredient) {
        return Game.ids(game.items, ((Stream<?>) call(ingredient, "items")).map(Game::holderValue).toList());
    }

    private int potionReference(Object holder) {
        return Game.id(game.potions, Game.holderValue(holder)) + 1;
    }

    private List<Brew> brewsFromCode(Class<?> type) {
        Object brewing = callStatic(type, "bootstrap", Game.allFeatures());
        TreeSet<Integer> containers = new TreeSet<>();
        ((List<?>) get(brewing, "containers")).forEach(c -> containers.addAll(itemsIn(c)));
        List<Brew> out = new ArrayList<>();
        for (Object mix : (List<?>) get(brewing, "potionMixes")) {
            for (int reagent : itemsIn(call(mix, "ingredient"))) {
                for (int container : containers) {
                    out.add(new Brew(container, potionReference(call(mix, "from")), reagent, container, potionReference(call(mix, "to"))));
                }
            }
        }
        for (Object mix : (List<?>) get(brewing, "containerMixes")) {
            int from = Game.id(game.items, Game.holderValue(call(mix, "from")));
            int to = Game.id(game.items, Game.holderValue(call(mix, "to")));
            itemsIn(call(mix, "ingredient")).forEach(reagent -> out.add(new Brew(from, ANY, reagent, to, ANY)));
        }
        return out;
    }

    private List<Brew> brewsFromRecipes() throws IOException {
        Object codec = getStatic(game("world.item.crafting.Recipe"), "CODEC");
        Object operations = Json.operations(game);
        List<Brew> out = new ArrayList<>();
        for (Map.Entry<String, String> file : Game.dataFiles("data/minecraft/recipe/").entrySet()) {
            if (!file.getValue().contains("\"minecraft:brewing\"")) {
                continue;
            }
            Object parsed = Json.result(call(codec, "parse", operations, Json.parse(file.getValue())));
            Object recipe = game.holderType.isInstance(parsed) ? Game.holderValue(parsed) : parsed;
            if (!requiredPotions(call(recipe, "getReagent")).equals(List.of(ANY))) {
                pack.warn("brewing recipe " + file.getKey() + " has a potion as reagent");
            }
            out.addAll(brews(recipe));
        }
        return out;
    }

    private List<Brew> brews(Object recipe) {
        Object input = call(recipe, "getInput");
        Object output = call(recipe, "getOutput");
        Object contents = call(output, "get", game.value(game.registry("data_component_type"), "potion_contents"));
        Optional<?> potion = contents == null ? Optional.empty() : (Optional<?>) call(contents, "potion");
        int resultPotion = potion.isPresent() ? potionReference(potion.get()) : ANY;
        int resultContainer = Game.id(game.items, Game.itemOf(output));
        List<Brew> out = new ArrayList<>();
        for (int container : itemsIn(call(input, "ingredient"))) {
            for (int reagent : itemsIn(call(call(recipe, "getReagent"), "ingredient"))) {
                for (int from : requiredPotions(input)) {
                    out.add(new Brew(container, from, reagent, resultContainer, resultPotion));
                }
            }
        }
        return out;
    }

    private List<Integer> requiredPotions(Object ingredient) {
        Optional<?> predicate = (Optional<?>) call(ingredient, "potions");
        if (predicate.isEmpty()) {
            return List.of(ANY);
        }
        List<Integer> out = new ArrayList<>();
        ((Iterable<?>) ((Optional<?>) call(predicate.get(), "potions")).orElseThrow()).forEach(holder -> out.add(potionReference(holder)));
        return out;
    }
}
