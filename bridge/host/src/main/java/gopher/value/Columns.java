package gopher.value;

import gopher.boot.pack.PackTables;
import java.util.Arrays;

/** Columns of one table of the version pack. A pack without the table gives neutral values. */
public final class Columns {
    private final PackTables.Table table;
    private final int rows;

    /** The table has a row for every entry of a registry with this many entries. */
    public Columns(PackTables.Table table, int rows) {
        this.table = table;
        this.rows = rows;
        if (table.rows() > rows) {
            throw new IllegalArgumentException("a table of the version pack has more rows than its registry");
        }
    }

    /** The table has as many rows as the pack says. */
    public Columns(PackTables.Table table) {
        this(table, table.rows());
    }

    public int rows() {
        return rows;
    }

    public int[] ints(String column) {
        return table.rows() == 0 ? new int[rows] : table.ints(column);
    }

    public double[] doubles(String column) {
        return table.rows() == 0 ? new double[rows] : table.doubles(column);
    }

    public String[] strings(String column, String absent) {
        if (table.rows() > 0) {
            return table.strings(column);
        }
        String[] result = new String[rows];
        Arrays.fill(result, absent);
        return result;
    }

    public String[][] stringLists(String column) {
        return table.rows() == 0 ? new String[rows][0] : table.stringLists(column);
    }

    public int[][] intLists(String column) {
        int[][] result = new int[rows][0];
        if (table.rows() > 0) {
            int[] elements = table.ints(column);
            int[] offsets = table.offsets(column);
            for (int i = 0; i < table.rows(); i++) {
                result[i] = Arrays.copyOfRange(elements, offsets[i], offsets[i + 1]);
            }
        }
        return result;
    }
}
