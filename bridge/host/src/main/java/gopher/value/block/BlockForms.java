package gopher.value.block;

import gopher.boot.HostContext;
import gopher.boot.pack.Pack;
import gopher.value.Factories;
import gopher.value.Values;
import gopher.value.nbt.Compound;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.bukkit.Material;
import org.bukkit.block.data.BlockData;
import org.bukkit.block.data.type.PointedDripstone;

/** Makes block data from the ids the core uses and from the text plugins use. */
public final class BlockForms {
    private static final Factories FACTORIES = new Factories(type -> HostContext.current().synthesizer()
            .familyMember(type.getName(), HostBlockData.class.getName(), PropertyAccess.class.getName()));

    private BlockForms() {}

    private static BlockKinds kinds() {
        return Values.current().blocks();
    }

    public static BlockData of(int state) {
        return create(kinds().ofState(state), state, null);
    }

    public static int stateOf(BlockData data) {
        return ((HostBlockData) data).state();
    }

    /** The API gives dripstone a more general type since there are other spikes. Plugins still ask for its own one. */
    static HostBlockData create(BlockKind kind, int state, Set<String> named) {
        Class<?> type = kind.name().equals("minecraft:pointed_dripstone") ? PointedDripstone.class : kind.dataType();
        HostBlockData data = (HostBlockData) FACTORIES.create(type);
        data.fill(kind, state, named);
        return data;
    }

    public static BlockData of(Material material) {
        BlockKind kind = material == null ? null : kinds().of(material);
        if (kind == null) {
            throw new IllegalArgumentException(material + " is not a block");
        }
        return create(kind, kind.defaultState(), null);
    }

    public static List<BlockData> all(BlockKind kind) {
        List<BlockData> states = new ArrayList<>();
        for (int i = 0; i < kind.stateCount(); i++) {
            states.add(create(kind, kind.firstState() + i, null));
        }
        return List.copyOf(states);
    }

    /** Reads text such as minecraft:oak_stairs[facing=east]. With a material the text only holds the properties. */
    public static BlockData parse(Material material, String text) {
        if (material == null) {
            return parse(text);
        }
        return text == null || text.isEmpty() ? of(material)
                : parse(((HostBlockData) of(material)).kind().name() + text);
    }

    /** A name, or a name with properties. Their keys have changed. A list with both has names in compounds as well. */
    public static BlockData saved(Object stored) {
        if (stored instanceof String name) {
            return parse(name);
        }
        Compound form = (Compound) stored;
        if (form.string("") != null) {
            return parse(form.string(""));
        }
        String name = form.string("Name") == null ? form.string("id") : form.string("Name");
        Compound properties = form.compound("Properties") == null ? form.compound("properties") : form.compound("Properties");
        if (properties == null) {
            return parse(name);
        }
        List<String> pairs = new ArrayList<>();
        properties.forEach((key, value) -> pairs.add(key + "=" + value));
        return parse(name + "[" + String.join(",", pairs) + "]");
    }

    public static BlockData parse(String text) {
        if (text == null) {
            throw new IllegalArgumentException("block data is null");
        }
        int bracket = text.indexOf('[');
        String name = (bracket < 0 ? text : text.substring(0, bracket)).trim();
        BlockKind kind = kinds().byName(Pack.qualified(name));
        if (kind == null) {
            throw new IllegalArgumentException("Could not parse block data " + text + ": there is no block " + name);
        }
        if (bracket < 0) {
            return create(kind, kind.defaultState(), Set.of());
        }
        String end = text.trim();
        if (!end.endsWith("]")) {
            throw new IllegalArgumentException("Could not parse block data " + text + ": the bracket is not closed");
        }
        int state = kind.defaultState();
        Set<String> named = new LinkedHashSet<>();
        String properties = end.substring(end.indexOf('[') + 1, end.length() - 1).trim();
        for (String pair : properties.isEmpty() ? new String[0] : properties.split(",")) {
            int equals = pair.indexOf('=');
            String property = equals < 0 ? pair.trim() : pair.substring(0, equals).trim();
            if (equals < 0 || kind.property(property) == null || !named.add(property)) {
                throw new IllegalArgumentException("Could not parse block data " + text + ": property " + property
                        + " has no value, does not exist or is given twice");
            }
            state = kind.with(state, kind.property(property), pair.substring(equals + 1).trim());
        }
        return create(kind, state, named);
    }

    /** Applies properties stored in an item to a block. Unknown ones are left out. */
    public static BlockData with(BlockData data, Map<String, Object> properties) {
        HostBlockData result = (HostBlockData) data.clone();
        properties.forEach((name, value) -> {
            BlockKind.Property property = result.kind().property(name);
            if (property != null && property.values().contains(value)) {
                result.set(name, (String) value);
            }
        });
        return result;
    }

    /** All properties by name. */
    public static Map<String, Object> properties(BlockData data) {
        HostBlockData block = (HostBlockData) data;
        Map<String, Object> properties = new LinkedHashMap<>();
        for (BlockKind.Property property : block.kind().properties()) {
            properties.put(property.name(), block.get(property.name()));
        }
        return properties;
    }
}
