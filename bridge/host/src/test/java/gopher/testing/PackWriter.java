package gopher.testing;

import java.io.ByteArrayOutputStream;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.zip.CRC32;

/** Writes small version packs. Their tables hold the registries and the blocks of the block entities. */
public final class PackWriter {
    private static final int HEADER = 32;
    private static final int NUMBER = 3;
    private static final int STRING_INDEX = 8;
    private static final int LIST = 0x80;

    private PackWriter() {}

    /** A table with a name and a list in each row. */
    private record Table(String name, String column, int type, List<Integer> names, List<Integer> offsets, List<Integer> values) {
        Table(String name, String column, int type) {
            this(name, column, type, new ArrayList<>(), new ArrayList<>(List.of(0)), new ArrayList<>());
        }

        void add(int row, List<Integer> list) {
            names.add(row);
            values.addAll(list);
            offsets.add(values.size());
        }
    }

    public static byte[] join(byte[]... archives) {
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        for (byte[] archive : archives) {
            out.writeBytes(archive);
        }
        return out.toByteArray();
    }

    public static byte[] tables(Map<String, List<String>> registries) {
        return tables(registries, Map.of());
    }

    /** With the numbers of the blocks that have each block entity. */
    public static byte[] tables(Map<String, List<String>> registries, Map<String, List<Integer>> blockEntities) {
        List<String> strings = new ArrayList<>();
        Table keys = new Table("registry", "entries", STRING_INDEX);
        registries.forEach((registry, names) ->
                keys.add(index(strings, registry), names.stream().map(name -> index(strings, name)).toList()));
        Table entities = new Table("block_entity_type", "blocks", NUMBER);
        blockEntities.forEach((name, blocks) -> entities.add(index(strings, name), blocks));
        List<Table> tables = List.of(keys, entities);
        ByteBuffer out = ByteBuffer.allocate(1 << 22).order(ByteOrder.LITTLE_ENDIAN).position(HEADER);
        List<int[]> columns = new ArrayList<>();
        for (Table table : tables) {
            columns.add(new int[] {put(out, table.names), put(out, table.offsets), put(out, table.values)});
        }
        int stringTable = out.position();
        putStrings(out, strings);
        int directory = out.position();
        out.putInt(tables.size());
        for (int i = 0; i < tables.size(); i++) {
            Table table = tables.get(i);
            int[] places = columns.get(i);
            putName(out, table.name);
            out.putInt(table.names.size()).putInt(2);
            putName(out, "name");
            out.put((byte) STRING_INDEX).putLong(0).putLong(places[0]).putInt(table.names.size());
            putName(out, table.column);
            out.put((byte) (table.type | LIST)).putLong(places[1]).putLong(places[2]).putInt(table.values.size());
        }
        int length = out.position();
        out.put(0, "GVPK".getBytes(StandardCharsets.US_ASCII));
        out.putInt(4, 1).putInt(8, stringTable).putInt(12, directory).putInt(16, length);
        CRC32 checksum = new CRC32();
        checksum.update(out.array(), HEADER, length - HEADER);
        out.putInt(20, (int) checksum.getValue());
        byte[] result = new byte[length];
        out.get(0, result);
        return result;
    }

    private static int index(List<String> strings, String text) {
        strings.add(text);
        return strings.size() - 1;
    }

    private static int put(ByteBuffer out, List<Integer> values) {
        int start = out.position();
        values.forEach(out::putInt);
        return start;
    }

    private static void putStrings(ByteBuffer out, List<String> strings) {
        ByteArrayOutputStream text = new ByteArrayOutputStream();
        out.putInt(strings.size()).putInt(0);
        for (String string : strings) {
            text.writeBytes(string.getBytes(StandardCharsets.UTF_8));
            out.putInt(text.size());
        }
        out.put(text.toByteArray());
    }

    private static void putName(ByteBuffer out, String name) {
        out.put((byte) name.length()).put(name.getBytes(StandardCharsets.US_ASCII));
    }

    public static byte[] datapack(Map<String, String> files) {
        ByteArrayOutputStream names = new ByteArrayOutputStream();
        ByteArrayOutputStream bodies = new ByteArrayOutputStream();
        ByteBuffer index = ByteBuffer.allocate(12 + 8 * (files.size() + 1)).order(ByteOrder.LITTLE_ENDIAN);
        index.put("GVPD".getBytes(StandardCharsets.US_ASCII)).putInt(1).putInt(files.size()).putInt(0).putInt(0);
        files.forEach((path, content) -> {
            names.writeBytes(path.getBytes(StandardCharsets.UTF_8));
            bodies.writeBytes(content.getBytes(StandardCharsets.UTF_8));
            index.putInt(names.size()).putInt(bodies.size());
        });
        return join(index.array(), names.toByteArray(), bodies.toByteArray());
    }
}
