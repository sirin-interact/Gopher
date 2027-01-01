package gopher.value;

import gopher.boot.HostContext;
import gopher.boot.pack.Pack;
import gopher.boot.pack.PackTables;
import gopher.gen.AddedBlock;
import gopher.gen.AddedItem;
import gopher.value.block.BlockKinds;
import gopher.value.component.ComponentShapes;
import gopher.value.component.Vocabulary;
import gopher.value.item.ItemKinds;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

/** What all value types share: the names, forms and tables of the running version. */
public final class Values {
    /** The protocol of the newest version, for packs in tests that do not name theirs. */
    private static final int NEWEST_PROTOCOL = 779;
    private static final int NEWEST_DATA_VERSION = 5141;
    private static volatile Values current;

    private final HostContext host;
    private final int protocol;
    private final int dataVersion;
    private final Map<String, List<String>> enums;
    private final ComponentShapes shapes;
    private final ItemKinds items;
    private final BlockKinds blocks;

    private Values(HostContext host) {
        this.host = host;
        Pack pack = host.pack();
        Map<String, String> meta = meta(pack);
        protocol = number(meta, "protocol", NEWEST_PROTOCOL);
        dataVersion = number(meta, "data_version", NEWEST_DATA_VERSION);
        enums = enums(pack);
        Vocabulary vocabulary = new Vocabulary(pack);
        shapes = new ComponentShapes(vocabulary, protocol);
        items = new ItemKinds(pack, shapes, host.loader());
        blocks = new BlockKinds(pack, vocabulary, host.loader());
    }

    static void install(HostContext host) {
        current = new Values(host);
    }

    private Values(Values base, List<AddedBlock> newBlocks, List<AddedItem> newItems) {
        host = base.host;
        protocol = base.protocol;
        dataVersion = base.dataVersion;
        enums = base.enums;
        shapes = base.shapes;
        Pack pack = host.pack();
        pack.append("block", newBlocks.stream().map(AddedBlock::name).toList());
        pack.append("item", newItems.stream().map(AddedItem::name).toList());
        shapes.vocabulary().renew();
        items = newItems.isEmpty() ? base.items : new ItemKinds(base.items, newItems);
        blocks = newBlocks.isEmpty() ? base.blocks : new BlockKinds(base.blocks, newBlocks, newItems);
    }

    /** Once, on the bootstrap thread, before any world is exposed. */
    public static void extend(List<AddedBlock> blocks, List<AddedItem> items) {
        current = new Values(current, blocks, items);
    }

    public static Values current() {
        return current;
    }

    private static Map<String, String> meta(Pack pack) {
        PackTables.Table table = pack.tables().table("meta");
        Map<String, String> meta = new HashMap<>();
        if (table.rows() > 0) {
            String[] keys = table.strings("key");
            String[] values = table.strings("value");
            for (int i = 0; i < keys.length; i++) {
                meta.put(keys[i], values[i]);
            }
        }
        return meta;
    }

    /** The names of an enum of the game in the order of their numbers, which differ between versions. */
    public List<String> constants(String enumName) {
        return enums.getOrDefault(enumName, List.of());
    }

    private static Map<String, List<String>> enums(Pack pack) {
        Columns table = new Columns(pack.tables().table("enum"));
        String[] names = table.strings("name", null);
        String[][] constants = table.stringLists("values");
        Map<String, List<String>> enums = new HashMap<>();
        for (int i = 0; i < names.length; i++) {
            enums.putIfAbsent(names[i], List.of(constants[i]));
        }
        return enums;
    }

    private static int number(Map<String, String> meta, String key, int absent) {
        return meta.containsKey(key) ? Integer.parseInt(meta.get(key)) : absent;
    }

    public HostContext host() {
        return host;
    }

    public int protocol() {
        return protocol;
    }

    public int dataVersion() {
        return dataVersion;
    }

    public ComponentShapes shapes() {
        return shapes;
    }

    public ItemKinds items() {
        return items;
    }

    public BlockKinds blocks() {
        return blocks;
    }
}
