package gopher.extractor;

import static gopher.extractor.Reflect.asBool;
import static gopher.extractor.Reflect.asDouble;
import static gopher.extractor.Reflect.asFloat;
import static gopher.extractor.Reflect.asInt;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.callRenamed;
import static gopher.extractor.Reflect.callStatic;
import static gopher.extractor.Reflect.constants;
import static gopher.extractor.Reflect.external;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.get;
import static gopher.extractor.Reflect.getStatic;
import static gopher.extractor.Reflect.hasField;
import static gopher.extractor.Reflect.hasMethod;
import static gopher.extractor.Reflect.hierarchy;
import static gopher.extractor.Reflect.ordinal;
import static gopher.extractor.Reflect.read;

import java.lang.reflect.Field;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.TreeMap;
import java.util.function.Predicate;

/** The many small registries: effects, potions, rules, sounds, villagers and so on. */
final class GameplayTables {
    private static final int EFFECT_LEVELS = 6;
    private static final int LONGEST_EFFECT_PERIOD = 400;

    private final Game game;
    private final Pack pack;
    private final Describer describer;
    private final BlockTables blockTables;

    GameplayTables(Game game, Pack pack, Describer describer, BlockTables blockTables) {
        this.game = game;
        this.pack = pack;
        this.describer = describer;
        this.blockTables = blockTables;
    }

    void attributes() {
        Object registry = game.registry("attribute");
        Pack.Table t = pack.table("attribute");
        for (Object attribute : Game.values(registry)) {
            boolean ranged = hasMethod(attribute.getClass(), "getMinValue", 0);
            t.string("name", Game.name(registry, attribute))
                .float64("default", asDouble(call(attribute, "getDefaultValue")))
                .float64("min", ranged ? asDouble(call(attribute, "getMinValue")) : Double.NEGATIVE_INFINITY)
                .float64("max", ranged ? asDouble(call(attribute, "getMaxValue")) : Double.POSITIVE_INFINITY)
                .bool("synced", asBool(call(attribute, "isClientSyncable")))
                .string("sentiment", Game.lowerName(get(attribute, "sentiment")))
                .string("translation", (String) call(attribute, "getDescriptionId"))
                .end();
        }
    }

    void effects() {
        Object registry = game.registry("mob_effect");
        Class<?> base = game("world.effect.MobEffect");
        Pack.Table t = pack.table("mob_effect");
        for (Object effect : Game.values(registry)) {
            t.string("name", Game.name(registry, effect))
                .string("category", Game.lowerName(call(effect, "getCategory")))
                .uint("color", Integer.toUnsignedLong(asInt(call(effect, "getColor"))))
                .bool("instant", asBool(callRenamed(effect, List.of("isInstantaneous", "isInstantenous"))))
                .uint("blend_in", asInt(call(effect, "getBlendInDurationTicks")))
                .uint("blend_out", asInt(call(effect, "getBlendOutDurationTicks")))
                .uint("blend_out_advance", asInt(call(effect, "getBlendOutAdvanceTicks")))
                .uint("sound_on_added", game.soundReference(get(effect, "soundOnAdded")))
                .strings("classes", hierarchy(effect.getClass(), base))
                .strings("features", Game.features(effect))
                .uints("tick_period", tickPeriods(effect))
                .string("extra", describer.fieldsBelow(effect, base))
                .end();
            effectModifiers(t.rows - 1, effect);
        }
    }

    private void effectModifiers(int effectId, Object effect) {
        TreeMap<Integer, Object> modifiers = new TreeMap<>();
        ((Map<?, ?>) get(effect, "attributeModifiers")).forEach((attribute, modifier) ->
            modifiers.put(Game.id(game.registry("attribute"), Game.holderValue(attribute)), modifier));
        modifiers.forEach((attribute, modifier) -> pack.table("mob_effect_modifier")
            .uint("effect", effectId)
            .uint("attribute", attribute)
            .string("id", Game.shortName(call(modifier, "id").toString()))
            .float64("amount", asDouble(call(modifier, "amount")))
            .uint("operation", ordinal(call(modifier, "operation")))
            .end());
    }

    private static List<Integer> tickPeriods(Object effect) {
        List<Integer> periods = new ArrayList<>();
        for (int amplifier = 0; amplifier < EFFECT_LEVELS; amplifier++) {
            periods.add(tickPeriod(effect, amplifier));
        }
        return periods;
    }

    private static int tickPeriod(Object effect, int amplifier) {
        int first = 0;
        for (int tick = 1; tick <= LONGEST_EFFECT_PERIOD; tick++) {
            if (!asBool(call(effect, "shouldApplyEffectTickThisTick", tick, amplifier))) {
                continue;
            }
            if (first != 0) {
                return tick - first;
            }
            first = tick;
        }
        return first == 0 ? 0 : LONGEST_EFFECT_PERIOD;
    }

    void potions() {
        Object effects = game.registry("mob_effect");
        Pack.Table t = pack.table("potion");
        for (Object potion : Game.values(game.potions)) {
            t.string("name", Game.name(game.potions, potion))
                .string("base_name", (String) call(potion, "name"))
                .strings("features", Game.features(potion))
                .end();
            for (Object effect : (List<?>) call(potion, "getEffects")) {
                pack.table("potion_effect")
                    .uint("potion", t.rows - 1)
                    .uint("effect", Game.id(effects, Game.holderValue(call(effect, "getEffect"))))
                    .int32("duration", asInt(call(effect, "getDuration")))
                    .uint("amplifier", asInt(call(effect, "getAmplifier")))
                    .bool("ambient", asBool(call(effect, "isAmbient")))
                    .bool("visible", asBool(call(effect, "isVisible")))
                    .bool("icon", asBool(call(effect, "showIcon")))
                    .end();
            }
        }
    }

    void sounds() {
        Pack.Table t = pack.table("sound_event");
        for (Object sound : Game.values(game.sounds)) {
            Object range = ((Optional<?>) call(sound, "fixedRange")).orElse(null);
            t.string("name", Game.name(game.sounds, sound))
                .float32("fixed_range", range == null ? -1 : asFloat(range))
                .end();
        }
    }

    void gameRules() {
        Object registry = game.registry("game_rule");
        Pack.Table t = pack.table("game_rule");
        for (Object rule : Game.values(registry)) {
            Object value = call(rule, "defaultValue");
            int min = 0;
            int max = 1;
            int initial;
            if (value instanceof Boolean on) {
                initial = on ? 1 : 0;
            } else {
                Object range = integerArgument(call(rule, "argument"), 3);
                if (range == null) {
                    throw new Reflect.Missing("limits of game rule " + Game.name(registry, rule));
                }
                initial = asInt(value);
                min = asInt(call(range, "getMinimum"));
                max = asInt(call(range, "getMaximum"));
            }
            t.string("name", Game.name(registry, rule))
                .string("type", Game.enumName(call(rule, "gameRuleType")))
                .string("category", describer.describe(call(call(rule, "category"), "id"), 1))
                .int32("default", initial)
                .int32("min", min)
                .int32("max", max)
                .string("translation", (String) call(rule, "getDescriptionId"))
                .strings("features", Game.features(rule))
                .end();
        }
    }

    /** Finds the command parser's integer type, which 26.4 wraps in other objects. */
    private static Object integerArgument(Object value, int depth) {
        if (value == null || external("com.mojang.brigadier.arguments.IntegerArgumentType").isInstance(value)) {
            return value;
        }
        if (depth == 0) {
            return null;
        }
        for (Class<?> type = value.getClass(); type != Object.class; type = type.getSuperclass()) {
            for (Field field : type.getDeclaredFields()) {
                Class<?> fieldType = field.getType();
                if (Reflect.isStatic(field.getModifiers()) || fieldType.isPrimitive() || fieldType.getName().startsWith("java.")) {
                    continue;
                }
                Object found = integerArgument(read(field, value), depth - 1);
                if (found != null) {
                    return found;
                }
            }
        }
        return null;
    }

    void particles() {
        Object registry = game.registry("particle_type");
        Class<?> simple = game("core.particles.SimpleParticleType");
        Pack.Table t = pack.table("particle_type");
        for (Object particle : Game.values(registry)) {
            t.string("name", Game.name(registry, particle))
                .bool("override_limiter", asBool(call(particle, "getOverrideLimiter")))
                .bool("simple", simple.isInstance(particle))
                .end();
        }
    }

    void gameEvents() {
        Object registry = game.registry("game_event");
        Class<?> vibrations = game("world.level.gameevent.vibrations.VibrationSystem");
        Pack.Table t = pack.table("game_event");
        for (Object event : Game.values(registry)) {
            Object key = ((Optional<?>) call(registry, "getResourceKey", event)).orElseThrow();
            t.string("name", Game.name(registry, event))
                .uint("radius", asInt(call(event, "notificationRadius")))
                .uint("vibration_frequency", asInt(callStatic(vibrations, "getGameEventFrequency", key)))
                .end();
        }
    }

    void pointsOfInterest() {
        Object registry = game.registry("point_of_interest_type");
        Pack.Table t = pack.table("poi_type");
        for (Object poi : Game.values(registry)) {
            t.string("name", Game.name(registry, poi))
                .uint("max_tickets", asInt(call(poi, "maxTickets")))
                .uint("valid_range", asInt(call(poi, "validRange")))
                .uints("states", ((Set<?>) call(poi, "matchingStates")).stream().map(game::stateId).sorted().toList())
                .end();
        }
    }

    void chunkTickets() {
        Object registry = game.registry("ticket_type");
        Pack.Table t = pack.table("ticket_type");
        for (Object ticket : Game.values(registry)) {
            t.string("name", Game.name(registry, ticket))
                .int64("timeout", ((Number) call(ticket, "timeout")).longValue())
                .uint("flags", asInt(call(ticket, "flags")))
                .end();
        }
    }

    void mapColors() {
        Pack.Table t = pack.table("map_color");
        for (Object color : (Object[]) getStatic(game("world.level.material.MapColor"), "MATERIAL_COLORS")) {
            t.uint("rgb", color == null ? 0 : asInt(get(color, "col"))).bool("defined", color != null).end();
        }
    }

    void chunkStatuses() {
        Object registry = game.registry("chunk_status");
        Pack.Table t = pack.table("chunk_status");
        for (Object status : Game.values(registry)) {
            List<String> heightmaps = new ArrayList<>();
            ((Collection<?>) call(status, "heightmapsAfter")).forEach(h -> heightmaps.add(((Enum<?>) h).name()));
            t.string("name", Game.name(registry, status))
                .uint("index", asInt(call(status, "getIndex")))
                .string("type", Game.lowerName(call(status, "getChunkType")))
                .strings("heightmaps", heightmaps)
                .end();
        }
    }

    void blockEntities() {
        Object registry = game.registry("block_entity_type");
        Pack.Table t = pack.table("block_entity_type");
        for (Object type : Game.values(registry)) {
            t.string("name", Game.name(registry, type))
                .bool("op_nbt", asBool(call(type, "onlyOpCanSetNbt")))
                .uints("blocks", Game.ids(game.blocks, (Set<?>) get(type, "validBlocks")))
                .end();
        }
    }

    void fluids() {
        Pack.Table t = pack.table("fluid");
        for (Object fluid : Game.values(game.fluids)) {
            Object bucket = call(fluid, "getBucket");
            t.string("name", Game.name(game.fluids, fluid))
                .string("bucket", game.keyType.isInstance(bucket) ? Game.keyName(bucket) : Game.name(game.items, bucket))
                .uints("properties", blockTables.properties(call(fluid, "getStateDefinition")))
                .string("extra", describer.fieldsBelow(fluid, null))
                .end();
        }
    }

    void villagers() {
        Object registry = game.registry("villager_profession");
        Pack.Table t = pack.table("villager_profession");
        for (Object profession : Game.values(registry)) {
            t.string("name", Game.name(registry, profession))
                .uints("held_job_site", jobSites(call(profession, "heldJobSite")))
                .uints("acquirable_job_site", jobSites(call(profession, "acquirableJobSite")))
                .string("requested_items", describer.describe(call(profession, "requestedItems"), 2))
                .string("secondary_poi", describer.describe(call(profession, "secondaryPoi"), 2))
                .uint("work_sound", game.soundReference(call(profession, "workSound")))
                .string("trade_sets", hasMethod(profession.getClass(), "tradeSetsByLevel", 0)
                    ? describer.describe(call(profession, "tradeSetsByLevel"), 2) : "")
                .end();
        }
    }

    @SuppressWarnings("unchecked")
    private List<Integer> jobSites(Object test) {
        Object registry = game.registry("point_of_interest_type");
        return Game.matching(registry, poi -> ((Predicate<Object>) test).test(call(registry, "wrapAsHolder", poi)));
    }

    void dyes() {
        Pack.Table t = pack.table("dye");
        for (Object dye : constants(game("world.item.DyeColor"))) {
            t.string("name", Game.enumName(dye))
                .uint("texture_color", dyeColor(dye, "textureDiffuseColor", "util.CommonColors", "TEXTURE_TINT_COLORS") & 0xffffff)
                .uint("firework_color", dyeColor(dye, "fireworkColor", "world.item.component.FireworkExplosion", "DEFAULT_COLOR_TINTS") & 0xffffff)
                .uint("map_color", dyeColor(dye, "mapColor", "world.level.material.MapColor", "DYE_TO_DEFAULT_COLOR"))
                .uint("terracotta_map_color", terracottaColor(dye))
                .end();
        }
    }

    /** The colours are fields of the dye up to 26.3 and collections in other classes from 26.4 on. */
    private static int dyeColor(Object dye, String field, String holder, String collection) {
        Object color = hasField(dye.getClass(), field) ? get(dye, field) : call(getStatic(game(holder), collection), "pick", dye);
        return color instanceof Integer rgb ? rgb : asInt(get(color, "id"));
    }

    private int terracottaColor(Object dye) {
        if (hasField(dye.getClass(), "terracottaColor") || hasField(game("world.level.material.MapColor"), "DYE_TO_TERRACOTTA_COLOR")) {
            return dyeColor(dye, "terracottaColor", "world.level.material.MapColor", "DYE_TO_TERRACOTTA_COLOR");
        }
        Object state = game.defaultStateOf(Game.enumName(dye) + "_terracotta");
        return asInt(get(call(state, "getMapColor", game.emptyWorld, game.origin), "id"));
    }

    void menus(HollowLevel hollow) {
        Object registry = game.registry("menu");
        Object inventory = hollow.playerInventory();
        Pack.Table t = pack.table("menu");
        Pack.Table slotTable = pack.table("menu_slot");
        for (Object type : Game.values(registry)) {
            Object menu = call(type, "create", 1, inventory);
            List<?> slots = (List<?>) get(menu, "slots");
            t.string("name", Game.name(registry, type))
                .uint("slots", slots.size())
                .uint("data_slots", ((List<?>) get(menu, "dataSlots")).size())
                .strings("classes", hierarchy(menu.getClass(), game("world.inventory.AbstractContainerMenu")))
                .end();
            List<Object> containers = new ArrayList<>(List.of(inventory));
            for (int i = 0; i < slots.size(); i++) {
                Object slot = slots.get(i);
                slotTable.uint("menu", t.rows - 1)
                    .uint("slot", i)
                    .bool("player", get(slot, "container") == inventory)
                    .uint("container", indexOf(containers, get(slot, "container")))
                    .uint("index", asInt(get(slot, "slot")))
                    .string("class", Reflect.simpleName(slot.getClass()))
                    .end();
            }
        }
    }

    private static int indexOf(List<Object> containers, Object container) {
        for (int i = 0; i < containers.size(); i++) {
            if (containers.get(i) == container) {
                return i;
            }
        }
        containers.add(container);
        return containers.size() - 1;
    }

    void biomeParameters() {
        Object biomes = game.registry("worldgen/biome");
        TreeMap<String, Object> presets = new TreeMap<>();
        ((Map<?, ?>) callStatic(game("world.level.biome.MultiNoiseBiomeSourceParameterList"), "knownPresets")).forEach((preset, points) ->
            presets.put(Game.shortName(call(preset, "id").toString()), points));
        Pack.Table t = pack.table("biome_parameter");
        presets.forEach((preset, points) -> {
            for (Object pair : (List<?>) call(points, "values")) {
                Object point = call(pair, "getFirst");
                t.string("preset", preset).uint("biome", Game.id(biomes, call(biomes, "getValueOrThrow", call(pair, "getSecond"))));
                for (String axis : List.of("temperature", "humidity", "continentalness", "erosion", "depth", "weirdness")) {
                    Object range = call(point, axis);
                    t.int32(axis + "_min", asInt(call(range, "min"))).int32(axis + "_max", asInt(call(range, "max")));
                }
                t.int32("offset", asInt(call(point, "offset"))).end();
            }
        });
    }

    void recipePropertySets() {
        Class<?> holder = game("world.item.crafting.RecipePropertySet");
        Pack.Table t = pack.table("recipe_property_set");
        String keyOfSet = game.keyType.getName() + "<" + holder.getName() + ">";
        for (Field field : holder.getDeclaredFields()) {
            if (Reflect.isStatic(field.getModifiers()) && field.getGenericType().getTypeName().equals(keyOfSet)) {
                t.string("name", Game.keyName(read(field, null))).end();
            }
        }
    }
}
