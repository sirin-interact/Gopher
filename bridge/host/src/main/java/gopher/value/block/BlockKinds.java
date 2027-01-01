package gopher.value.block;

import gopher.boot.launch.ApiLoader;
import gopher.boot.pack.Pack;
import gopher.boot.pack.PackTables;
import gopher.gen.AddedBlock;
import gopher.gen.AddedItem;
import gopher.gen.AddedProperty;
import gopher.relink.LegacyMaterials;
import gopher.value.ApiSignatures;
import gopher.value.Columns;
import gopher.value.component.Vocabulary;
import java.util.Arrays;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.stream.IntStream;
import org.bukkit.Material;
import org.bukkit.block.data.BlockData;

/** All blocks of the running version and their states. */
public final class BlockKinds {
    private static final String REGISTRY = "block";

    private final ApiLoader loader;
    private final Vocabulary vocabulary;
    private final BlockKind[] byId;
    private final Map<String, BlockKind> byName = new HashMap<>();
    private final BlockKind[] byMaterial = new BlockKind[Material.values().length];
    private final char[] kindOfState;
    private final StateTable states;
    private final double[] blastResistances;
    private final double[] frictions;
    private final int[] igniteOdds;
    private final int[] collisions;
    private final int[] items;
    private final String[] translations;
    private final String[][] classes;
    private volatile Map<String, String> dataTypes;

    public BlockKinds(Pack pack, Vocabulary vocabulary, ApiLoader loader) {
        this.loader = loader;
        this.vocabulary = vocabulary;
        List<String> names = vocabulary.names(REGISTRY);
        byId = new BlockKind[names.size()];
        PackTables.Table table = pack.tables().table("block");
        boolean known = table.rows() > 0;
        int[] single = IntStream.range(0, byId.length).toArray();
        int[] first = known ? table.ints("first_state") : single;
        int[] defaults = known ? table.ints("default_state") : single;
        Columns blocks = new Columns(table, byId.length);
        int[] counts = blocks.ints("state_count");
        int[][] properties = blocks.intLists("properties");
        blastResistances = blocks.doubles("explosion_resistance");
        frictions = blocks.doubles("friction");
        igniteOdds = blocks.ints("ignite_odds");
        collisions = blocks.ints("has_collision");
        items = blocks.ints("item");
        translations = blocks.strings("translation", "");
        classes = blocks.stringLists("classes");

        PackTables.Table property = pack.tables().table("property");
        String[] propertyNames = property.rows() == 0 ? new String[0] : property.strings("name");
        String[][] propertyValues = property.rows() == 0 ? new String[0][] : property.stringLists("values");
        int stateCount = known ? pack.tables().table("state").rows() : byId.length;
        kindOfState = new char[stateCount];
        for (int id = 0; id < byId.length; id++) {
            int count = Math.max(1, counts[id]);
            BlockKind kind = new BlockKind(this, id, names.get(id), first[id], count, defaults[id],
                    properties(properties[id], propertyNames, propertyValues));
            byId[id] = kind;
            byName.put(kind.name(), kind);
            Arrays.fill(kindOfState, first[id], first[id] + count, (char) id);
        }
        states = new StateTable(pack, stateCount);
        for (Material material : Material.values()) {
            if (!material.isLegacy() && byName.get(material.getKey().toString()) instanceof BlockKind kind) {
                byMaterial[material.ordinal()] = kind;
                kind.material(material);
            }
        }
    }

    /** Preserve the identity of types already handed to plugins. New types share the material lookup. */
    public BlockKinds(BlockKinds base, List<AddedBlock> extra, List<AddedItem> newItems) {
        loader = base.loader;
        vocabulary = base.vocabulary;
        dataTypes = base.dataTypes;
        int vanilla = base.byId.length;
        int count = vanilla + extra.size();
        int stateCount = base.stateCount();
        for (AddedBlock block : extra) {
            if (block.first() != stateCount || block.states().isEmpty() || block.states().size() > 65536 - stateCount
                    || block.usual() < stateCount || block.usual() >= stateCount + block.states().size()) {
                throw new IllegalArgumentException("Invalid state range for " + block.name());
            }
            stateCount += block.states().size();
        }
        byId = Arrays.copyOf(base.byId, count);
        byName.putAll(base.byName);
        System.arraycopy(base.byMaterial, 0, byMaterial, 0, byMaterial.length);
        kindOfState = Arrays.copyOf(base.kindOfState, stateCount);
        states = new StateTable(base.states, stateCount);
        blastResistances = Arrays.copyOf(base.blastResistances, count);
        frictions = Arrays.copyOf(base.frictions, count);
        igniteOdds = Arrays.copyOf(base.igniteOdds, count);
        collisions = Arrays.copyOf(base.collisions, count);
        items = Arrays.copyOf(base.items, count);
        translations = Arrays.copyOf(base.translations, count);
        classes = Arrays.copyOf(base.classes, count);
        for (int i = 0; i < extra.size(); i++) {
            AddedBlock block = extra.get(i);
            int id = vanilla + i;
            BlockKind kind = new BlockKind(this, id, block.name(), block.first(), block.states().size(),
                    block.usual(), properties(block));
            BlockKind displayed = base.ofState(block.states().get(block.usual() - block.first()).display());
            kind.material(displayed.material());
            byId[id] = kind;
            byName.put(kind.name(), kind);
            Arrays.fill(kindOfState, block.first(), block.first() + block.states().size(), (char) id);
            blastResistances[id] = blastResistances[displayed.id()];
            frictions[id] = frictions[displayed.id()];
            collisions[id] = collisions[displayed.id()];
            translations[id] = translations[displayed.id()];
            classes[id] = new String[] {"Block"};
            states.add(block, base.stateCount());
        }
        int item = vocabulary.names("item").size() - newItems.size();
        for (AddedItem added : newItems) {
            if (added.block() >= vanilla && items[added.block()] == 0) {
                items[added.block()] = item;
            }
            item++;
        }
    }

    private static BlockKind.Property[] properties(AddedBlock block) {
        BlockKind.Property[] result = new BlockKind.Property[block.properties().size()];
        int stride = 1;
        for (int i = result.length - 1; i >= 0; i--) {
            AddedProperty property = block.properties().get(i);
            result[i] = new BlockKind.Property(property.name(), property.values(), stride);
            stride = Math.multiplyExact(stride, property.values().size());
        }
        if (stride != block.states().size()) {
            throw new IllegalArgumentException("Properties do not match the states of " + block.name());
        }
        return result;
    }

    /** The last property changes fastest. */
    private static BlockKind.Property[] properties(int[] ids, String[] names, String[][] values) {
        BlockKind.Property[] properties = new BlockKind.Property[ids.length];
        int stride = 1;
        for (int i = ids.length - 1; i >= 0; i--) {
            properties[i] = new BlockKind.Property(names[ids[i]], List.of(values[ids[i]]), stride);
            stride *= values[ids[i]].length;
        }
        return properties;
    }

    public int stateCount() {
        return kindOfState.length;
    }

    public StateTable states() {
        return states;
    }

    public BlockKind ofState(int state) {
        if (state < 0 || state >= kindOfState.length) {
            throw new IllegalArgumentException("no block state has the id " + state);
        }
        return byId[kindOfState[state]];
    }

    public BlockKind byId(int id) {
        if (id < 0 || id >= byId.length) {
            throw new IllegalArgumentException("no block has the id " + id);
        }
        return byId[id];
    }

    /** The block with this full name, or null. */
    public BlockKind byName(String name) {
        return byName.get(name);
    }

    /** The block of a material, or null for items that place none. */
    public BlockKind of(Material material) {
        return byMaterial[(material.isLegacy() ? LegacyMaterials.modern(material, 0) : material).ordinal()];
    }

    BlockTraits traits(int id) {
        return new BlockTraits(blastResistances[id], frictions[id], igniteOdds[id] > 0, collisions[id] != 0,
                translations[id], items[id] == 0 ? null : vocabulary.names("item").get(items[id]), List.of(classes[id]));
    }

    /** The API declares it: BlockType.Typed&lt;Stairs&gt; OAK_STAIRS. */
    Class<? extends BlockData> dataType(String name) {
        Map<String, String> types = dataTypes;
        if (types == null) {
            dataTypes = types = ApiSignatures.typeArguments(loader, "org.bukkit.block.BlockType");
        }
        String type = name.startsWith("minecraft:") ? types.get(name.substring("minecraft:".length())) : null;
        try {
            return type == null ? BlockData.class : Class.forName(type, false, loader).asSubclass(BlockData.class);
        } catch (ClassNotFoundException e) {
            throw new IllegalStateException(e);
        }
    }
}
