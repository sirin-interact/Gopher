package gopher.extractor;

import static gopher.extractor.Reflect.asBool;
import static gopher.extractor.Reflect.asInt;
import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.get;
import static gopher.extractor.Reflect.hasField;
import static gopher.extractor.Reflect.hierarchy;
import static gopher.extractor.Reflect.ordinal;
import static gopher.extractor.Reflect.simpleName;

import java.nio.ByteBuffer;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

/** Items and their default components in network form. */
final class ItemTables {
    private static final Map<String, String> TRANSFORMERS_BY_CLASS = Map.of("AxeItem", "axe", "HoeItem", "hoe", "ShovelItem", "shovel",
        "HoneycombItem", "honeycomb");

    private record ComponentValue(int type, ByteBuffer bytes) {
    }

    private final Game game;
    private final Pack pack;
    private final Describer describer;
    private final Wire wire;
    private final Object componentTypes;
    private final Map<ComponentValue, Integer> valueRows = new HashMap<>();

    ItemTables(Game game, Pack pack, Describer describer, Wire wire) {
        this.game = game;
        this.pack = pack;
        this.describer = describer;
        this.wire = wire;
        this.componentTypes = game.registry("data_component_type");
    }

    void components() {
        Pack.Table t = pack.table("component_type");
        for (Object type : Game.values(componentTypes)) {
            t.string("name", Game.name(componentTypes, type))
                .bool("persistent", call(type, "codec") != null)
                .bool("ignore_swap_animation", asBool(call(type, "ignoreSwapAnimation")))
                .end();
        }
    }

    void items() {
        Class<?> itemType = game("world.item.Item");
        Class<?> blockItem = game("world.item.BlockItem");
        Pack.Table t = pack.table("item");
        for (Object item : Game.values(game.items)) {
            Object remainder = call(item, "getCraftingRemainder");
            Object remaining = remainder == null ? null : Game.itemOf(remainder);
            t.string("name", Game.name(game.items, item))
                .uint("block", blockItem.isInstance(item) ? Game.id(game.blocks, call(item, "getBlock")) + 1 : 0)
                .string("translation", (String) call(item, "getDescriptionId"))
                .uint("craft_remainder", remaining == null ? 0 : Game.id(game.items, remaining) + 1)
                .uint("max_stack", asInt(call(item, "getDefaultMaxStackSize")))
                .uint("entity", entityReference(item))
                .uint("dye", dyeReference(item))
                .string("transformer", transformer(item))
                .bool("fits_in_containers", asBool(call(item, "canFitInsideContainerItems")))
                .strings("classes", hierarchy(item.getClass(), itemType))
                .strings("features", Game.features(item))
                .uints("components", componentRows(item))
                .string("extra", describer.fieldsBelow(item, itemType))
                .end();
        }
    }

    /** The entity that a boat, minecart or spawn egg places: a component, or a field in older versions. */
    private int entityReference(Object item) {
        Object type = null;
        Object data = game.component(item, "entity_data");
        if (data != null) {
            type = call(data, "type");
        } else {
            for (String field : List.of("entityType", "type")) {
                type = type == null && hasField(item.getClass(), field) ? get(item, field) : type;
            }
        }
        Object entity = game.holderType.isInstance(type) ? Game.holderValue(type) : type;
        return game("world.entity.EntityType").isInstance(entity) ? Game.id(game.entityTypes, entity) + 1 : 0;
    }

    private int dyeReference(Object item) {
        Object dye = game.component(item, "dye");
        if (dye == null && hasField(item.getClass(), "dyeColor")) {
            dye = get(item, "dyeColor");
        }
        return dye == null ? 0 : ordinal(dye) + 1;
    }

    private String transformer(Object item) {
        Object component = game.component(item, "block_transformer");
        if (component == null) {
            return TRANSFORMERS_BY_CLASS.getOrDefault(simpleName(item.getClass()), "");
        }
        if (game.holderType.isInstance(component)) {
            return Game.shortName(Game.holderId(component));
        }
        return Game.keyName(game.keyType.isInstance(component) ? component : call(component, "key"));
    }

    private List<Integer> componentRows(Object item) {
        List<Object> components = new ArrayList<>();
        ((Iterable<?>) call(item, "components")).forEach(components::add);
        components.sort(Comparator.comparingInt(c -> Game.id(componentTypes, call(c, "type"))));
        List<Integer> rows = new ArrayList<>();
        for (Object component : components) {
            Object type = call(component, "type");
            int typeId = Game.id(componentTypes, type);
            byte[] bytes = wire.encode(call(type, "streamCodec"), call(component, "value"));
            rows.add(valueRows.computeIfAbsent(new ComponentValue(typeId, ByteBuffer.wrap(bytes)), k -> {
                Pack.Table t = pack.table("component_value");
                t.uint("type", typeId).bytes("wire", bytes).end();
                return t.rows - 1;
            }));
        }
        return rows;
    }
}
