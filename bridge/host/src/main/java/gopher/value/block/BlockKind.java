package gopher.value.block;

import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.BiFunction;
import org.bukkit.Material;
import org.bukkit.block.data.BlockData;

/** One type of block and the numbering of its states. */
public final class BlockKind {
    /** Neighbouring values of a property are this many states apart. */
    record Property(String name, List<String> values, int stride) {}

    private final BlockKinds kinds;
    private final int id;
    private final String name;
    private final int firstState;
    private final int stateCount;
    private final int defaultState;
    private final Property[] properties;
    private volatile Class<? extends BlockData> dataType;
    private volatile BlockTraits traits;
    private Material material;

    BlockKind(BlockKinds kinds, int id, String name, int firstState, int stateCount, int defaultState,
            Property[] properties) {
        this.kinds = kinds;
        this.id = id;
        this.name = name;
        this.firstState = firstState;
        this.stateCount = stateCount;
        this.defaultState = defaultState;
        this.properties = properties;
    }

    void material(Material material) {
        this.material = material;
    }

    /** Network id. */
    public int id() {
        return id;
    }

    public String name() {
        return name;
    }

    /** The constant of the API, or null for a block that the API does not know. */
    public Material material() {
        return material;
    }

    public int firstState() {
        return firstState;
    }

    public int stateCount() {
        return stateCount;
    }

    public int defaultState() {
        return defaultState;
    }

    Property[] properties() {
        return properties;
    }

    /** Something for every property, made from its name and its values. */
    public <T> Map<String, T> propertiesBy(BiFunction<String, List<String>, T> maker) {
        Map<String, T> made = new LinkedHashMap<>();
        for (Property property : properties) {
            made.put(property.name, maker.apply(property.name, property.values));
        }
        return made;
    }

    /** The property with this name, or null. */
    Property property(String wanted) {
        for (Property property : properties) {
            if (property.name.equals(wanted)) {
                return property;
            }
        }
        return null;
    }

    Property require(String wanted) {
        Property property = property(wanted);
        if (property == null) {
            throw new IllegalArgumentException(name + " has no property " + wanted);
        }
        return property;
    }

    private int index(int state, Property property) {
        return (state - firstState) / property.stride % property.values.size();
    }

    String value(int state, Property property) {
        return property.values.get(index(state, property));
    }

    /** The state that differs only in this property. */
    int with(int state, Property property, String value) {
        int wanted = property.values.indexOf(value);
        if (wanted < 0) {
            throw new IllegalArgumentException(name + " has no " + property.name + " " + value
                    + ", only " + property.values);
        }
        return state + (wanted - index(state, property)) * property.stride;
    }

    public BlockTraits traits() {
        BlockTraits known = traits;
        if (known == null) {
            traits = known = kinds.traits(id);
        }
        return known;
    }

    /** The interface of its data, which is BlockData itself for blocks without properties. */
    public Class<? extends BlockData> dataType() {
        Class<? extends BlockData> known = dataType;
        if (known == null) {
            dataType = known = kinds.dataType(name);
        }
        return known;
    }

    @Override
    public String toString() {
        return name;
    }
}
