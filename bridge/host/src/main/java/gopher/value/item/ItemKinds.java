package gopher.value.item;

import gopher.boot.launch.ApiLoader;
import gopher.boot.pack.Pack;
import gopher.boot.pack.PackTables;
import gopher.gen.AddedItem;
import gopher.relink.LegacyMaterials;
import gopher.value.ApiSignatures;
import gopher.value.Columns;
import gopher.value.component.ComponentShapes;
import gopher.value.nbt.Compound;
import java.util.Arrays;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicReferenceArray;
import org.bukkit.Material;
import org.bukkit.inventory.meta.ItemMeta;

/** All items of the running version. */
public final class ItemKinds {
    private static final String REGISTRY = "item";

    private final ComponentShapes shapes;
    private final ApiLoader loader;
    private final ItemKind[] byId;
    private final Map<String, ItemKind> byName = new HashMap<>();
    private final ItemKind[] byMaterial = new ItemKind[Material.values().length];
    private final int[][] components;
    private final List<AddedItem> added;
    private final int[] componentTypes;
    private final int[] componentBytes;
    private final int[] componentOffsets;
    private final AtomicReferenceArray<Object> componentValues;
    private final String[] translations;
    private final int[] remainders;
    private final int[] blocks;
    private final int[] blockEntities;
    private final int[] entities;
    private final String[][] classes;
    private final Map<Integer, Integer> burnTimes = new HashMap<>();
    private final Map<Integer, Float> compostChances = new HashMap<>();
    private volatile Map<String, String> metaTypes;
    private final Map<String, ItemKind> byMeta = new ConcurrentHashMap<>();

    public ItemKinds(Pack pack, ComponentShapes shapes, ApiLoader loader) {
        this.shapes = shapes;
        this.loader = loader;
        List<String> names = shapes.vocabulary().names(REGISTRY);
        byId = new ItemKind[names.size()];
        for (int id = 0; id < byId.length; id++) {
            byId[id] = new ItemKind(this, id, names.get(id));
            byName.put(names.get(id), byId[id]);
        }
        Columns items = new Columns(pack.tables().table("item"), byId.length);
        components = items.intLists("components");
        added = List.of();
        translations = items.strings("translation", "");
        remainders = items.ints("craft_remainder");
        blocks = items.ints("block");
        blockEntities = new Columns(pack.tables().table("block"), shapes.vocabulary().names("block").size())
                .ints("block_entity");
        entities = items.ints("entity");
        classes = items.stringLists("classes");

        PackTables.Table values = pack.tables().table("component_value");
        boolean known = values.rows() > 0;
        componentTypes = known ? values.ints("type") : new int[0];
        componentBytes = known ? values.ints("wire") : new int[0];
        componentOffsets = known ? values.offsets("wire") : new int[1];
        componentValues = new AtomicReferenceArray<>(componentTypes.length);
        readUses(pack);
        for (Material material : Material.values()) {
            if (!material.isLegacy() && byName.get(material.getKey().toString()) instanceof ItemKind kind) {
                byMaterial[material.ordinal()] = kind;
                kind.material(material);
            }
        }
    }

    /** Keep decoded component values and the old kinds, even for stacks already held by plugins. */
    public ItemKinds(ItemKinds base, List<AddedItem> extra) {
        shapes = base.shapes;
        loader = base.loader;
        metaTypes = base.metaTypes;
        int count = base.byId.length + extra.size();
        byId = Arrays.copyOf(base.byId, count);
        byName.putAll(base.byName);
        System.arraycopy(base.byMaterial, 0, byMaterial, 0, byMaterial.length);
        components = base.components;
        added = List.copyOf(extra);
        translations = Arrays.copyOf(base.translations, count);
        remainders = Arrays.copyOf(base.remainders, count);
        blocks = Arrays.copyOf(base.blocks, count);
        blockEntities = Arrays.copyOf(base.blockEntities, shapes.vocabulary().names("block").size());
        entities = Arrays.copyOf(base.entities, count);
        classes = Arrays.copyOf(base.classes, count);
        componentTypes = base.componentTypes;
        componentBytes = base.componentBytes;
        componentOffsets = base.componentOffsets;
        componentValues = base.componentValues;
        burnTimes.putAll(base.burnTimes);
        compostChances.putAll(base.compostChances);
        int id = base.byId.length;
        for (AddedItem item : extra) {
            int display = item.display();
            if (display <= 0 || display >= base.byId.length || item.block() < -1 || item.block() >= blockEntities.length) {
                throw new IllegalArgumentException("Invalid display or block for " + item.name());
            }
            byId[id] = new ItemKind(this, id, item.name());
            byName.put(item.name(), byId[id]);
            byId[id].material(byId[display].material());
            translations[id] = translations[display];
            classes[id] = classes[display];
            blocks[id] = item.block() + 1;
            id++;
        }
    }

    private void readUses(Pack pack) {
        PackTables.Table fuel = pack.tables().table("fuel");
        if (fuel.rows() > 0) {
            int[] items = fuel.ints("item");
            int[] ticks = fuel.ints("ticks");
            for (int i = 0; i < items.length; i++) {
                burnTimes.put(items[i], ticks[i]);
            }
        }
        PackTables.Table compost = pack.tables().table("compostable");
        if (compost.rows() > 0) {
            int[] items = compost.ints("item");
            double[] chances = compost.doubles("chance");
            for (int i = 0; i < items.length; i++) {
                compostChances.put(items[i], (float) chances[i]);
            }
        }
    }

    public ItemKind air() {
        return byMaterial[Material.AIR.ordinal()];
    }

    public ItemKind byId(int id) {
        if (id < 0 || id >= byId.length) {
            throw new IllegalArgumentException("no item has the id " + id);
        }
        return byId[id];
    }

    /** The item with this full name, or null. */
    public ItemKind byName(String name) {
        return byName.get(name);
    }

    /** The item of a material, or null for blocks without an item. */
    public ItemKind of(Material material) {
        return byMaterial[(material.isLegacy() ? LegacyMaterials.modern(material, 0) : material).ordinal()];
    }

    /** The first item whose meta has this simple class name, or extends a kind with this name. */
    public ItemKind withMeta(String metaType) {
        return byMeta.computeIfAbsent(metaType, this::searchMeta);
    }

    private ItemKind searchMeta(String metaType) {
        ItemKind extended = null;
        for (ItemKind kind : byId) {
            Class<?> type = kind.isAir() ? Object.class : kind.metaType();
            if (type.getSimpleName().equals(metaType)) {
                return kind;
            }
            boolean extending = Arrays.stream(type.getInterfaces())
                    .anyMatch(parent -> parent.getSimpleName().equals(metaType));
            extended = extended == null && extending ? kind : extended;
        }
        if (extended == null) {
            throw new IllegalArgumentException("no item has " + metaType);
        }
        return extended;
    }

    Compound defaults(int id) {
        if (id >= components.length) {
            AddedItem item = added.get(id - components.length);
            return byId[item.display()].defaults().with("minecraft:max_stack_size", item.stack());
        }
        Compound.Builder result = Compound.builder();
        for (int index : components[id]) {
            result.put(shapes.vocabulary().names(ComponentShapes.REGISTRY).get(componentTypes[index]), value(index));
        }
        return result.build();
    }

    private Object value(int index) {
        Object known = componentValues.get(index);
        if (known == null) {
            byte[] network = new byte[componentOffsets[index + 1] - componentOffsets[index]];
            for (int i = 0; i < network.length; i++) {
                network[i] = (byte) componentBytes[componentOffsets[index] + i];
            }
            String type = shapes.vocabulary().names(ComponentShapes.REGISTRY).get(componentTypes[index]);
            known = shapes.read(type, network);
            componentValues.set(index, known);
        }
        return known;
    }

    String translation(int id) {
        return translations[id];
    }

    ItemKind remainder(int id) {
        return remainders[id] == 0 ? null : byId[remainders[id] - 1];
    }

    String block(int id) {
        return blocks[id] == 0 ? null : shapes.vocabulary().names("block").get(blocks[id] - 1);
    }

    String blockEntity(int id) {
        int type = blocks[id] == 0 ? 0 : blockEntities[blocks[id] - 1];
        return type == 0 ? null : shapes.vocabulary().names("block_entity_type").get(type - 1);
    }

    String entity(int id) {
        return entities[id] == 0 ? null : shapes.vocabulary().names("entity_type").get(entities[id] - 1);
    }

    List<String> classes(int id) {
        return List.of(classes[id]);
    }

    int burnTime(int id) {
        return burnTimes.getOrDefault(id, 0);
    }

    float compostChance(int id) {
        return compostChances.getOrDefault(id, 0f);
    }

    /** The API declares it: ItemType.Typed&lt;BannerMeta&gt; WHITE_BANNER. */
    Class<? extends ItemMeta> metaType(String name) {
        Map<String, String> types = metaTypes;
        if (types == null) {
            metaTypes = types = ApiSignatures.typeArguments(loader, "org.bukkit.inventory.ItemType");
        }
        String type = name.startsWith("minecraft:") ? types.get(name.substring("minecraft:".length())) : null;
        try {
            return type == null ? ItemMeta.class
                    : Class.forName(type, false, loader).asSubclass(ItemMeta.class);
        } catch (ClassNotFoundException e) {
            throw new IllegalStateException(e);
        }
    }
}
