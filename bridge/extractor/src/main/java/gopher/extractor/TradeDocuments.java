package gopher.extractor;

import static gopher.extractor.Reflect.asBool;
import static gopher.extractor.Reflect.asInt;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.callStatic;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.gameOrNull;
import static gopher.extractor.Reflect.get;
import static gopher.extractor.Reflect.getStatic;
import static gopher.extractor.Reflect.hasField;
import static gopher.extractor.Reflect.simpleName;

import java.math.BigDecimal;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashSet;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.TreeMap;

/** Villager trades that are Java code in 1.21.11, written as the datapack files that later versions use. */
final class TradeDocuments {
    private static final String EMERALD = "minecraft:emerald";
    private static final int DEFAULT_USES = 12;
    private static final int USES_LEFT_OUT = 4;
    private static final int EXPERIENCE_LEFT_OUT = 1;
    private static final float LOW_DISCOUNT = 0.05f;
    private static final float HIGH_DISCOUNT = 0.2f;
    private static final List<String> WANDERING_TRADER_SETS = List.of("buying", "uncommon", "common");

    private final Game game;
    private final Pack pack;

    TradeDocuments(Game game, Pack pack) {
        this.game = game;
        this.pack = pack;
    }

    void write() {
        Class<?> trades = gameOrNull("world.entity.npc.villager.VillagerTrades");
        if (trades == null) {
            return;
        }
        document("tags/potion/tradeable", Json.object("values", brewablePotions()));
        TreeMap<String, Object> professions = new TreeMap<>();
        ((Map<?, ?>) getStatic(trades, "TRADES")).forEach((key, levels) -> professions.put(Game.keyName(key), levels));
        professions.forEach((profession, levels) -> new TreeMap<>((Map<?, ?>) levels).forEach((level, listings) ->
            tradeSet(profession + "/level_" + level, (Object[]) listings, 2)));
        List<?> wandering = (List<?>) getStatic(trades, "WANDERING_TRADER_TRADES");
        if (wandering.size() != WANDERING_TRADER_SETS.size()) {
            throw new IllegalStateException("the wandering trader has " + wandering.size() + " groups of trades");
        }
        for (int i = 0; i < wandering.size(); i++) {
            Object group = wandering.get(i);
            tradeSet("wandering_trader/" + WANDERING_TRADER_SETS.get(i), (Object[]) call(group, "getLeft"), asInt(call(group, "getRight")));
        }
    }

    private void document(String path, Object content) {
        pack.table("document").string("path", "data/minecraft/" + path + ".json").string("json", Json.text(content)).end();
    }

    private List<String> brewablePotions() {
        Object brewing = callStatic(game("world.item.alchemy.PotionBrewing"), "bootstrap", Game.allFeatures());
        List<String> out = new ArrayList<>();
        for (Object potion : Game.values(game.potions)) {
            boolean hasEffects = !((List<?>) call(potion, "getEffects")).isEmpty();
            if (hasEffects && asBool(call(brewing, "isBrewablePotion", call(game.potions, "wrapAsHolder", potion)))) {
                out.add(Game.key(game.potions, potion));
            }
        }
        return out;
    }

    private void tradeSet(String name, Object[] listings, int amount) {
        List<String> ids = new ArrayList<>();
        Set<String> used = new HashSet<>();
        for (Object listing : listings) {
            for (Trade trade : trades(listing)) {
                String base = name.replace("level_", "") + "/" + Game.shortName(trade.wants.id) + "_" + Game.shortName(trade.gives.id);
                String id = base;
                for (int n = 2; !used.add(id); n++) {
                    id = base + "_" + n;
                }
                document("villager_trade/" + id, trade.json());
                ids.add("minecraft:" + id);
            }
        }
        document("tags/villager_trade/" + name, Json.object("values", ids));
        document("trade_set/" + name, Json.object("amount", amount, "random_sequence", "minecraft:trade_set/" + name, "trades", "#minecraft:" + name));
    }

    private record Stack(String id, Map<String, Object> json) {
        static Stack of(String id, int count) {
            return new Stack(id, Json.object("id", id, "count", count == 1 ? null : count));
        }

        static Stack emeralds(int count) {
            return of(EMERALD, count);
        }
    }

    private final class Trade {
        Stack wants;
        Stack alsoWants;
        Stack gives;
        int uses = DEFAULT_USES;
        int experience;
        Object discount = LOW_DISCOUNT;
        List<Object> modifiers;
        String doubledBy;
        List<String> variants;

        Object json() {
            return Json.object(
                "wants", wants.json,
                "additional_wants", alsoWants == null ? null : alsoWants.json,
                "gives", gives.json,
                "max_uses", uses == USES_LEFT_OUT ? null : uses,
                "xp", experience == EXPERIENCE_LEFT_OUT ? null : experience,
                "reputation_discount", discount,
                "given_item_modifiers", modifiers,
                "double_trade_price_enchantments", doubledBy,
                "merchant_predicate", variants == null ? null : villagerFrom(variants));
        }
    }

    private static Object villagerFrom(List<String> variants) {
        Object which = variants.size() == 1 ? variants.getFirst() : variants;
        return Json.object("condition", "minecraft:entity_properties", "entity", "this",
            "predicate", Json.object("predicates", Json.object("minecraft:villager/variant", which)));
    }

    private Stack stack(Object codecOwnerValue, String codecOwner) {
        @SuppressWarnings("unchecked")
        Map<String, Object> json = (Map<String, Object>) Json.encode(game, getStatic(game(codecOwner), "CODEC"), codecOwnerValue);
        json.remove("count", BigDecimal.ONE);
        return new Stack((String) json.get("id"), json);
    }

    private Stack itemStack(Object listing, String field) {
        return stack(get(listing, field), "world.item.ItemStack");
    }

    private Stack cost(Object listing, String field) {
        return stack(get(listing, field), "world.item.trading.ItemCost");
    }

    private String itemId(Object item) {
        return Game.key(game.items, item);
    }

    private static int number(Object listing, String field) {
        return asInt(get(listing, field));
    }

    private Trade newTrade(Object listing) {
        Class<?> type = listing.getClass();
        if (hasField(type, "enchantmentProvider") && ((Optional<?>) get(listing, "enchantmentProvider")).isPresent()) {
            pack.warn("a trade uses an enchantment provider");
        }
        Trade trade = new Trade();
        if (hasField(type, "maxUses")) {
            trade.uses = number(listing, "maxUses");
        }
        for (String field : List.of("villagerXp", "xp")) {
            if (hasField(type, field)) {
                trade.experience = number(listing, field);
            }
        }
        if (hasField(type, "priceMultiplier")) {
            trade.discount = get(listing, "priceMultiplier");
        }
        return trade;
    }

    private List<Trade> trades(Object listing) {
        String kind = simpleName(listing.getClass()).replaceFirst(".*\\$", "");
        return switch (kind) {
            case "FailureItemListing" -> List.of();
            case "TypeSpecificTrade" -> tradesByVillagerType(listing);
            case "EmeraldsForVillagerTypeItem" -> purchasesByVillagerType(listing);
            default -> List.of(trade(kind, listing));
        };
    }

    private Trade trade(String kind, Object listing) {
        Trade t = newTrade(listing);
        switch (kind) {
            case "EmeraldForItems" -> {
                t.wants = cost(listing, "itemStack");
                t.gives = Stack.emeralds(number(listing, "emeraldAmount"));
            }
            case "ItemsForEmeralds" -> {
                t.wants = Stack.emeralds(number(listing, "emeraldCost"));
                t.gives = itemStack(listing, "itemStack");
            }
            case "ItemsAndEmeraldsToItems" -> {
                t.wants = Stack.emeralds(number(listing, "emeraldCost"));
                t.alsoWants = cost(listing, "fromItem");
                t.gives = itemStack(listing, "toItem");
            }
            case "SuspiciousStewForEmerald" -> stew(t, listing);
            case "EnchantedItemForEmeralds" -> enchantedItem(t, listing);
            case "EnchantBookForEmeralds" -> enchantedBook(t, listing);
            case "TippedArrowForItemsAndEmeralds" -> tippedArrow(t, listing);
            case "TreasureMapForEmeralds" -> treasureMap(t, listing);
            case "DyedArmorForEmeralds" -> dyedArmor(t, listing);
            default -> throw new IllegalStateException("unknown trade class " + kind);
        }
        return t;
    }

    private static Object discardUnless(String item, String predicate, Object value) {
        return Json.object("function", "minecraft:filtered",
            "item_filter", Json.object("items", item, "predicates", Json.object(predicate, value)),
            "on_fail", Json.object("function", "minecraft:discard"));
    }

    private static void stew(Trade t, Object listing) {
        List<Object> effects = new ArrayList<>();
        for (Object effect : (List<?>) call(get(listing, "effects"), "effects")) {
            effects.add(Json.object("type", Game.holderId(call(effect, "effect")), "duration", asInt(call(effect, "duration")) / 20f));
        }
        t.wants = Stack.emeralds(1);
        t.gives = Stack.of("minecraft:suspicious_stew", 1);
        t.modifiers = List.of(Json.object("function", "minecraft:set_stew_effect", "effects", effects));
    }

    private void enchantedItem(Trade t, Object listing) {
        String item = itemId(Game.itemOf(get(listing, "itemStack")));
        t.wants = Stack.emeralds(number(listing, "baseEmeraldCost"));
        t.gives = Stack.of(item, 1);
        t.modifiers = List.of(
            Json.object("function", "minecraft:enchant_with_levels",
                "include_additional_cost_component", true,
                "levels", Json.object("type", "minecraft:uniform", "min", 5, "max", 19),
                "options", "#minecraft:on_traded_equipment"),
            discardUnless(item, "minecraft:enchantments", List.of(Json.object())));
    }

    private void enchantedBook(Trade t, Object listing) {
        if (number(listing, "minLevel") != 0 || number(listing, "maxLevel") != Integer.MAX_VALUE) {
            pack.warn("a book trade limits enchantment levels");
        }
        t.wants = new Stack(EMERALD, Json.object("id", EMERALD, "count", 0));
        t.alsoWants = Stack.of("minecraft:book", 1);
        t.gives = Stack.of("minecraft:enchanted_book", 1);
        t.discount = HIGH_DISCOUNT;
        t.doubledBy = "#minecraft:double_trade_price";
        t.modifiers = List.of(
            Json.object("function", "minecraft:enchant_randomly",
                "include_additional_cost_component", true,
                "only_compatible", false,
                "options", "#" + call(get(listing, "tradeableEnchantments"), "location")),
            discardUnless("minecraft:enchanted_book", "minecraft:stored_enchantments", List.of(Json.object())));
    }

    private void tippedArrow(Trade t, Object listing) {
        t.wants = Stack.emeralds(number(listing, "emeraldCost"));
        t.alsoWants = Stack.of(itemId(get(listing, "fromItem")), number(listing, "fromCount"));
        t.gives = Stack.of(itemId(Game.itemOf(get(listing, "toItem"))), number(listing, "toCount"));
        t.modifiers = List.of(Json.object("function", "minecraft:set_random_potion", "options", "#minecraft:tradeable"));
    }

    private static void treasureMap(Trade t, Object listing) {
        String decoration = Game.holderId(get(listing, "destinationType"));
        t.wants = Stack.emeralds(number(listing, "emeraldCost"));
        t.alsoWants = Stack.of("minecraft:compass", 1);
        t.gives = Stack.of("minecraft:map", 1);
        t.discount = HIGH_DISCOUNT;
        t.modifiers = List.of(
            Json.object("function", "minecraft:exploration_map",
                "decoration", decoration.equals("minecraft:mansion") ? null : decoration,
                "destination", call(get(listing, "destination"), "location").toString(),
                "search_radius", 100),
            Json.object("function", "minecraft:set_name",
                "name", Json.object("translate", get(listing, "displayName")),
                "target", "item_name"),
            discardUnless("minecraft:filled_map", "minecraft:map_id", Json.object()));
    }

    private void dyedArmor(Trade t, Object listing) {
        String item = itemId(get(listing, "item"));
        t.wants = Stack.emeralds(number(listing, "value"));
        t.gives = Stack.of(item, 1);
        t.discount = HIGH_DISCOUNT;
        t.modifiers = List.of(
            Json.object("function", "minecraft:set_random_dyes",
                "number_of_dyes", Json.object("type", "minecraft:sum", "summands", List.of(1, oneMoreDye(0.3f), oneMoreDye(0.2f)))),
            discardUnless(item, "minecraft:dyed_color", Json.object()));
    }

    private static Object oneMoreDye(float chance) {
        return Json.object("type", "minecraft:binomial", "n", 1, "p", chance);
    }

    private List<Trade> purchasesByVillagerType(Object listing) {
        TreeMap<String, List<String>> villagersByItem = new TreeMap<>();
        ((Map<?, ?>) get(listing, "trades")).forEach((villager, item) ->
            villagersByItem.computeIfAbsent(itemId(item), k -> new ArrayList<>()).add(Game.keyId(villager)));
        List<Trade> out = new ArrayList<>();
        villagersByItem.forEach((item, villagers) -> {
            villagers.sort(null);
            Trade t = newTrade(listing);
            t.wants = Stack.of(item, number(listing, "cost"));
            t.gives = Stack.emeralds(1);
            t.discount = LOW_DISCOUNT;
            t.variants = villagers;
            out.add(t);
        });
        return out;
    }

    private List<Trade> tradesByVillagerType(Object listing) {
        Map<Object, List<String>> villagersByTrade = new IdentityHashMap<>();
        ((Map<?, ?>) get(listing, "trades")).forEach((villager, nested) ->
            villagersByTrade.computeIfAbsent(nested, k -> new ArrayList<>()).add(Game.keyId(villager)));
        villagersByTrade.values().forEach(villagers -> villagers.sort(null));
        List<Trade> out = new ArrayList<>();
        villagersByTrade.entrySet().stream()
            .sorted(Comparator.comparing(entry -> entry.getValue().getFirst()))
            .forEach(entry -> trades(entry.getKey()).forEach(t -> {
                t.variants = entry.getValue();
                out.add(t);
            }));
        return out;
    }
}
