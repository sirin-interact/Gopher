package gopher.nms;

import gopher.value.nbt.Compound;
import gopher.value.persistent.DataContainer;
import java.util.HashMap;
import java.util.Map;

/** The map of official tags that plugins expect inside a data container. Changes of it reach the container. */
final class DataEntries extends HashMap<String, Object> {
    private static final long serialVersionUID = 1L;

    private final transient DataContainer container;

    DataEntries(DataContainer container, Map<String, Object> tags) {
        super(tags);
        this.container = container;
    }

    @Override
    public Object put(String key, Object tag) {
        Object holder = Official.create(Official.type("nbt.CompoundTag"));
        Official.call(holder, "put", key, tag);
        container.putAll(Bridges.fromTag(holder));
        return super.put(key, tag);
    }

    @Override
    public Object remove(Object key) {
        container.replaceAll(container.toNbt().without((String) key));
        return super.remove(key);
    }

    @Override
    public void clear() {
        container.replaceAll(Compound.EMPTY);
        super.clear();
    }
}
