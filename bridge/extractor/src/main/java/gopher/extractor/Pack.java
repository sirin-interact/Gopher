package gopher.extractor;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** Columnar tables collected in memory before they are written. */
final class Pack {
    enum Kind { UINT, INT32, INT64, FLOAT32, FLOAT64, STRING }

    final List<String> strings = new ArrayList<>();
    final Map<String, Table> tables = new LinkedHashMap<>();
    final List<String> warnings = new ArrayList<>();
    private final Map<String, Integer> stringIndex = new HashMap<>();

    Pack() {
        intern("");
    }

    Table table(String name) {
        return tables.computeIfAbsent(name, n -> new Table(this, n));
    }

    void warn(String text) {
        warnings.add(text);
    }

    int intern(String text) {
        return stringIndex.computeIfAbsent(text == null ? "" : text, s -> {
            strings.add(s);
            return strings.size() - 1;
        });
    }

    static final class Column {
        final String name;
        final Kind kind;
        final boolean list;
        long[] values = new long[64];
        int count;
        int[] offsets = new int[64];
        int rows;

        Column(String name, Kind kind, boolean list) {
            this.name = name;
            this.kind = kind;
            this.list = list;
        }

        void push(long value) {
            if (count == values.length) {
                values = Arrays.copyOf(values, count * 2);
            }
            values[count++] = value;
        }

        void endRow() {
            rows++;
            if (!list) {
                return;
            }
            if (rows + 1 > offsets.length) {
                offsets = Arrays.copyOf(offsets, offsets.length * 2);
            }
            offsets[rows] = count;
        }

        void skipRow() {
            if (!list) {
                push(0);
            }
            endRow();
        }
    }

    /** Rows are built by naming columns in any order and closing the row with {@link #end}. */
    static final class Table {
        final String name;
        final Map<String, Column> columns = new LinkedHashMap<>();
        int rows;
        private final Pack pack;

        private Table(Pack pack, String name) {
            this.pack = pack;
            this.name = name;
        }

        private Column column(String column, Kind kind, boolean list) {
            Column c = columns.get(column);
            if (c == null) {
                c = new Column(column, kind, list);
                for (int i = 0; i < rows; i++) {
                    c.skipRow();
                }
                columns.put(column, c);
            }
            if (c.kind != kind || c.list != list) {
                throw new IllegalStateException("column " + name + "." + column + " redefined");
            }
            if (c.rows != rows) {
                throw new IllegalStateException("column " + name + "." + column + " written twice in row " + rows);
            }
            return c;
        }

        private Table scalar(String column, Kind kind, long bits) {
            Column c = column(column, kind, false);
            c.push(bits);
            c.endRow();
            return this;
        }

        Table uint(String column, long value) {
            if (value < 0 || value > 0xffffffffL) {
                throw new IllegalArgumentException(name + "." + column + " = " + value);
            }
            return scalar(column, Kind.UINT, value);
        }

        Table bool(String column, boolean value) {
            return uint(column, value ? 1 : 0);
        }

        Table int32(String column, int value) {
            return scalar(column, Kind.INT32, value);
        }

        Table int64(String column, long value) {
            return scalar(column, Kind.INT64, value);
        }

        Table float32(String column, float value) {
            return scalar(column, Kind.FLOAT32, Float.floatToRawIntBits(value));
        }

        Table float64(String column, double value) {
            return scalar(column, Kind.FLOAT64, Double.doubleToRawLongBits(value));
        }

        Table string(String column, String value) {
            return scalar(column, Kind.STRING, pack.intern(value));
        }

        Table uints(String column, Collection<Integer> values) {
            Column c = column(column, Kind.UINT, true);
            for (int value : values) {
                c.push(value);
            }
            c.endRow();
            return this;
        }

        Table bytes(String column, byte[] values) {
            Column c = column(column, Kind.UINT, true);
            for (byte value : values) {
                c.push(value & 0xff);
            }
            c.endRow();
            return this;
        }

        Table float64s(String column, double[] values) {
            Column c = column(column, Kind.FLOAT64, true);
            for (double value : values) {
                c.push(Double.doubleToRawLongBits(value));
            }
            c.endRow();
            return this;
        }

        Table strings(String column, Collection<String> values) {
            Column c = column(column, Kind.STRING, true);
            for (String value : values) {
                c.push(pack.intern(value));
            }
            c.endRow();
            return this;
        }

        /** Closes the row; columns that were not named get zero, "" or an empty list. */
        void end() {
            rows++;
            for (Column c : columns.values()) {
                if (c.rows == rows - 1) {
                    c.skipRow();
                }
            }
        }
    }
}
