package gopher.boot.pack;

import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.zip.CRC32;

/** Reader for the columnar static part of a version pack. */
public final class PackTables {
    private static final int MAGIC = 0x4B505647;
    private static final int VERSION = 1;
    private static final int HEADER = 32;
    private static final int LIST = 0x80;

    private final ByteBuffer data;
    private final String[] strings;
    private final Map<String, Table> tables = new LinkedHashMap<>();

    private record Column(int type, int offsets, int values, int count) {
        boolean isList() {
            return (type & LIST) != 0;
        }
    }

    static boolean startsAt(ByteBuffer archive, int position) {
        return archive.remaining() - position >= HEADER && archive.getInt(position) == MAGIC;
    }

    static int length(ByteBuffer archive, int position) {
        return archive.getInt(position + 16);
    }

    PackTables(ByteBuffer slice) {
        data = slice.order(ByteOrder.LITTLE_ENDIAN);
        if (data.getInt(4) != VERSION) {
            throw new IllegalArgumentException("version pack format " + data.getInt(4) + " is not supported");
        }
        CRC32 checksum = new CRC32();
        checksum.update(data.slice(HEADER, data.capacity() - HEADER));
        if ((int) checksum.getValue() != data.getInt(20)) {
            throw new IllegalArgumentException("version pack is damaged: checksum mismatch");
        }
        strings = readStrings(data.getInt(8));
        readDirectory(data.getInt(12));
    }

    private String[] readStrings(int position) {
        int count = data.getInt(position);
        int offsets = position + 4;
        int text = offsets + 4 * (count + 1);
        String[] result = new String[count];
        for (int i = 0; i < count; i++) {
            int start = data.getInt(offsets + 4 * i);
            result[i] = text(text + start, data.getInt(offsets + 4 * i + 4) - start);
        }
        return result;
    }

    private void readDirectory(int position) {
        ByteBuffer directory = data.duplicate().order(ByteOrder.LITTLE_ENDIAN).position(position);
        for (int left = directory.getInt(); left > 0; left--) {
            Table table = new Table(name(directory), directory.getInt());
            for (int columns = directory.getInt(); columns > 0; columns--) {
                String name = name(directory);
                int type = directory.get() & 0xFF;
                table.columns.put(name, new Column(type,
                        Math.toIntExact(directory.getLong()), Math.toIntExact(directory.getLong()), directory.getInt()));
            }
            tables.put(table.name, table);
        }
    }

    private String name(ByteBuffer directory) {
        int length = directory.get() & 0xFF;
        String name = text(directory.position(), length);
        directory.position(directory.position() + length);
        return name;
    }

    private String text(int position, int length) {
        byte[] bytes = new byte[length];
        data.get(position, bytes);
        return new String(bytes, StandardCharsets.UTF_8);
    }

    /** The table, or an empty one when this version has none. */
    public Table table(String name) {
        Table table = tables.get(name);
        return table == null ? new Table(name, 0) : table;
    }

    /** Columns are decoded on every call: read them once and keep the array. */
    public final class Table {
        private final String name;
        private final int rows;
        private final Map<String, Column> columns = new LinkedHashMap<>();

        private Table(String name, int rows) {
            this.name = name;
            this.rows = rows;
        }

        public int rows() {
            return rows;
        }

        public boolean has(String column) {
            return columns.containsKey(column);
        }

        public int[] ints(String column) {
            Column c = column(column);
            int[] result = new int[c.count];
            for (int i = 0; i < c.count; i++) {
                result[i] = intAt(c, i);
            }
            return result;
        }

        public double[] doubles(String column) {
            Column c = column(column);
            double[] result = new double[c.count];
            for (int i = 0; i < c.count; i++) {
                result[i] = switch (c.type & ~LIST) {
                    case 6 -> data.getFloat(c.values + 4 * i);
                    case 7 -> data.getDouble(c.values + 8 * i);
                    default -> intAt(c, i);
                };
            }
            return result;
        }

        public String[] strings(String column) {
            Column c = column(column);
            String[] result = new String[c.count];
            for (int i = 0; i < c.count; i++) {
                result[i] = strings[intAt(c, i)];
            }
            return result;
        }

        /** Row i of a list column covers the elements from offsets[i] up to offsets[i + 1]. */
        public int[] offsets(String column) {
            Column c = column(column);
            if (!c.isList()) {
                throw new IllegalArgumentException("column " + name + "." + column + " is not a list");
            }
            int[] result = new int[rows + 1];
            for (int i = 0; i <= rows; i++) {
                result[i] = data.getInt(c.offsets + 4 * i);
            }
            return result;
        }

        public String[][] stringLists(String column) {
            String[] elements = strings(column);
            int[] offsets = offsets(column);
            String[][] result = new String[rows][];
            for (int i = 0; i < rows; i++) {
                result[i] = Arrays.copyOfRange(elements, offsets[i], offsets[i + 1]);
            }
            return result;
        }

        private Column column(String column) {
            Column c = columns.get(column);
            if (c == null) {
                throw new IllegalArgumentException("version pack has no column " + name + "." + column);
            }
            return c;
        }

        private int intAt(Column c, int i) {
            return switch (c.type & ~LIST) {
                case 1 -> data.get(c.values + i) & 0xFF;
                case 2 -> data.getShort(c.values + 2 * i) & 0xFFFF;
                case 3, 4, 8 -> data.getInt(c.values + 4 * i);
                default -> throw new IllegalArgumentException("table " + name + " column type " + c.type + " is no integer");
            };
        }
    }
}
