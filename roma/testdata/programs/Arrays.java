// Array creation, element types, bounds, clone and System.arraycopy.
public class Arrays {
    static int imin = Integer.MIN_VALUE;
    static int imax = Integer.MAX_VALUE;

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void l(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void o(String label, Object value) {
        if (value == null) {
            System.out.println(label + ": null");
        } else {
            System.out.println(label + ": " + value.getClass().getName() + " " + value);
        }
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        primitiveTypes();
        defaultValues();
        referenceTypes();
        multiDimensional();
        jagged();
        boundsAndSizes();
        covariant();
        cloneArrays();
        arrayCopyPlain();
        arrayCopyOverlapping();
        arrayCopyTypes();
        elementTypes();
        helpers();
        System.out.println("arrays.done: 1");
    }

    static void primitiveTypes() {
        boolean[] flags = new boolean[3];
        flags[0] = true;
        o("boolean.array", flags);
        i("boolean.default", flags[1] ? 1 : 0);
        byte[] bytes = new byte[4];
        bytes[3] = -128;
        o("byte.array", bytes);
        byte[] bigBytes = new byte[3];
        for (int k = 0; k < 3; k++) {
            bigBytes[k] = (byte) (k * 100 - 100);
        }
        o("byte.wrapped", bigBytes);
        short[] shorts = {1, 2, -3};
        o("short.array", shorts);
        char[] chars = {'a', 'b', 'é'};
        o("char.array", chars);
        i("char.value", chars[2]);
        int[] ints = {1, imax, imin};
        o("int.array", ints);
        long[] longs = {1L, Long.MIN_VALUE, Long.MAX_VALUE};
        o("long.array", longs);
        float[] floats = {1.5f, -0.0f, Float.NaN};
        o("float.array", floats);
        o("float.signed.zero", Float.toString(floats[1]));
        double[] doubles = {1.5d, Double.NaN, Double.POSITIVE_INFINITY};
        o("double.array", doubles);
        double[] nanBox = {Double.NaN};
        o("double.nan", nanBox);
        l("long.extreme", longs[1]);
        l("long.extreme.max", longs[2]);
    }

    static void defaultValues() {
        int[] ints = new int[2];
        i("int.default", ints[0]);
        long[] longs = new long[2];
        l("long.default", longs[0]);
        float[] floats = new float[2];
        o("float.default", Float.toString(floats[0]));
        double[] doubles = new double[2];
        o("double.default", Double.toString(doubles[0]));
        boolean[] flags = new boolean[1];
        i("boolean.default", flags[0] ? 1 : 0);
        char[] chars = new char[1];
        i("char.default", chars[0]);
        String[] strings = new String[1];
        o("string.default", strings[0]);
        int[][] nested = new int[2][];
        o("array.default", nested[1]);
        int[][][] deep = new int[1][1][2];
        i("deep.default", deep[0][0][1]);
        int[] zeros = new int[0];
        i("zero.length", zeros.length);
        int[][] empty = new int[0][3];
        i("empty.outer", empty.length);
        Object[] objects = new Object[2];
        o("object.default", objects[0]);
    }

    static void referenceTypes() {
        String[] names = {"a", "bb", "ccc"};
        i("string.length", names[1].length());
        names[0] = null;
        o("string.nulled", names[0]);
        try {
            i("string.null.length", names[0].length());
        } catch (Throwable t) {
            err("string.null.length", t);
        }
        Number[] numbers = {1, 2L, 3.0d};
        o("numbers.element", numbers[2]);
        Object[] mixed = {1, "two", null, 4L};
        i("mixed.length", mixed.length);
        o("mixed.three", mixed[2]);
        String[] empty = new String[0];
        i("empty.array", empty.length);
        try {
            String missing = empty[0];
            o("empty.index", missing);
        } catch (Throwable t) {
            err("empty.index", t);
        }
        Object[] same = new Object[1];
        String text = "x";
        same[0] = text;
        o("object.stored", same[0]);
        Object[] widened = new Object[1];
        int value = 5;
        widened[0] = value;
        o("object.boxed", widened[0]);
    }

    static void multiDimensional() {
        int[][] grid = {{1, 2}, {3, 4, 5}};
        i("grid.rows", grid.length);
        i("grid.row0", grid[0].length);
        i("grid.row1", grid[1].length);
        i("grid.value", grid[1][2]);
        grid[0] = null;
        o("grid.nulled", grid[0]);
        try {
            i("grid.nulled.value", grid[0][0]);
        } catch (Throwable t) {
            err("grid.nulled.value", t);
        }
        int[][] emptyRows = new int[2][0];
        i("empty.rows.length", emptyRows.length);
        i("empty.rows.cells", emptyRows[0].length);
        int[][][] cube = new int[2][3][4];
        i("cube.rows", cube.length);
        i("cube.mid", cube[1].length);
        i("cube.cells", cube[1][2].length);
        cube[0][0][0] = 7;
        i("cube.value", cube[0][0][0]);
        int[][][] ragged = new int[2][][];
        ragged[1] = new int[3][];
        ragged[1][0] = new int[2];
        i("ragged.inner", ragged[1][0].length);
        o("ragged.empty", ragged[0]);
        try {
            ragged[0][0][0] = 1;
        } catch (Throwable t) {
            err("ragged.empty.store", t);
        }
        long[][] big = new long[2][];
        big[0] = new long[1000];
        l("big.array.length", big[0].length);
        int[][] literals = {{}, {1}, {2, 3}};
        i("literals.rows", literals.length);
        i("literals.cells", literals[2][1]);
    }

    static void jagged() {
        Object[] jagged = new Object[3];
        jagged[0] = new int[2];
        jagged[1] = new String[2];
        jagged[2] = new Object[2];
        o("jagged.zero", jagged[0]);
        o("jagged.one", jagged[1]);
        int[] firstRow = (int[]) jagged[0];
        firstRow[0] = 4;
        o("jagged.stored", firstRow[0]);
        try {
            Object[] asObjectRow = (Object[]) jagged[1];
            asObjectRow[0] = 4;
        } catch (Throwable t) {
            err("jagged.store.int", t);
        }
        try {
            Object[] objectRow = (Object[]) jagged[2];
            objectRow[0] = new int[1];
        } catch (Throwable t) {
            err("jagged.store.array", t);
        }
        try {
            Object[] wrongRow = (Object[]) jagged[0];
            o("jagged.wrong.cast", wrongRow[0]);
        } catch (Throwable t) {
            err("jagged.wrong.cast", t);
        }
        int[][] mixed = new int[3][];
        mixed[0] = new int[1];
        mixed[2] = new int[2];
        for (int k = 0; k < mixed.length; k++) {
            i("mixed.length." + k, mixed[k] == null ? -1 : mixed[k].length);
        }
        int[][] copy = new int[3][];
        System.arraycopy(mixed, 0, copy, 0, mixed.length);
        o("mixed.copied", copy[1]);
        i("mixed.copied.zero", copy[0].length);
        int[][] deep = {{1, 2}, {3, 4}};
        int[][] shallow = deep;
        shallow[0][0] = 99;
        i("shallow.same", deep[0][0]);
        int[][] independent = new int[2][];
        for (int k = 0; k < 2; k++) {
            independent[k] = new int[2];
        }
        independent[0][0] = 5;
        i("independent.other", independent[1][0]);
        int[][] shared = {independent[0], independent[0]};
        shared[1][1] = 6;
        i("shared.first", shared[0][1]);
    }

    static void boundsAndSizes() {
        int[] values = {1, 2, 3};
        i("bounds.length", values.length);
        try {
            int missing = values[3];
            i("bounds.high", missing);
        } catch (Throwable t) {
            err("bounds.high", t);
        }
        try {
            int negative = values[-1];
            i("bounds.negative", negative);
        } catch (Throwable t) {
            err("bounds.negative", t);
        }
        try {
            int far = values[imax];
            i("bounds.max", far);
        } catch (Throwable t) {
            err("bounds.max", t);
        }
        try {
            int below = values[imin];
            i("bounds.min", below);
        } catch (Throwable t) {
            err("bounds.min", t);
        }
        try {
            int[] grown = new int[-1];
            i("size.negative", grown.length);
        } catch (Throwable t) {
            err("size.negative", t);
        }
        try {
            int[] huge = new int[-5];
            i("size.very.negative", huge.length);
        } catch (Throwable t) {
            err("size.very.negative", t);
        }
        try {
            int[] over = new int[imax];
            i("size.max", over.length);
        } catch (Throwable t) {
            err("size.max", t);
        }
        try {
            Object[] deep = new int[imax][2];
            i("size.nested", deep.length);
        } catch (Throwable t) {
            err("size.nested", t);
        }
        try {
            long tooBig = imax + 1L;
            int[] sum = new int[(int) tooBig];
            i("size.overflow", sum.length);
        } catch (Throwable t) {
            err("size.overflow", t);
        }
        int[] zero = new int[0];
        try {
            zero[0] = 1;
            i("size.zero.store", zero.length);
        } catch (Throwable t) {
            err("size.zero.store", t);
        }
        int[] computed = new int[values.length * 2];
        i("size.computed", computed.length);
        try {
            int[] negativeExpr = new int[-values.length];
            i("size.negative.expr", negativeExpr.length);
        } catch (Throwable t) {
            err("size.negative.expr", t);
        }
    }

    static void covariant() {
        Object[] objects = new String[2];
        objects[0] = "text";
        o("covariant.store", objects[0]);
        try {
            objects[1] = 5;
        } catch (Throwable t) {
            err("covariant.store.int", t);
        }
        try {
            objects[0] = null;
        } catch (Throwable t) {
            err("covariant.store.null", t);
        }
        Number[] numbers = new Integer[2];
        numbers[0] = Integer.valueOf(1);
        o("covariant.number", numbers[0]);
        try {
            numbers[1] = Long.valueOf(1L);
        } catch (Throwable t) {
            err("covariant.number.long", t);
        }
        int[] ints = new int[2];
        Object boxedInts = ints;
        o("covariant.primitive", boxedInts);
        o("covariant.primitive.class", boxedInts.getClass().getName());
        int[] back = (int[]) boxedInts;
        back[1] = 3;
        i("covariant.cast", back[1]);
        try {
            Object[] wrong = (Object[]) new Object[2];
            String[] asStrings = (String[]) wrong;
            i("covariant.bad.cast", asStrings.length);
        } catch (Throwable t) {
            err("covariant.bad.cast", t);
        }
        Object[] mixedRows = new Object[2];
        mixedRows[0] = new int[2];
        mixedRows[1] = new String[2];
        o("covariant.rows", mixedRows[1]);
        try {
            Object[] wide = new Object[2];
            String[] narrow = (String[]) wide;
            narrow[0] = "ok";
            o("covariant.widened", narrow[0]);
        } catch (Throwable t) {
            err("covariant.widened", t);
        }
        Object[] empty = new Object[0];
        try {
            empty[0] = "x";
        } catch (Throwable t) {
            err("covariant.empty", t);
        }
        CharSequence[] texts = new String[1];
        texts[0] = "text";
        o("covariant.interface", texts[0]);
        try {
            CharSequence[] bad = new String[1];
            StringBuilder[] other = (StringBuilder[]) bad;
            i("covariant.interface.bad", other.length);
        } catch (Throwable t) {
            err("covariant.interface.bad", t);
        }
    }

    static void cloneArrays() {
        int[] original = {1, 2, 3};
        int[] copy = original.clone();
        i("clone.length", copy.length);
        copy[0] = 9;
        i("clone.original", original[0]);
        i("clone.copy", copy[0]);
        i("clone.identity", original == copy ? 1 : 0);
        String[] strings = {"a", "b"};
        String[] textCopy = strings.clone();
        o("clone.strings", textCopy[1]);
        Object[] rows = {new int[2]};
        Object[] rowCopy = rows.clone();
        int[] inner = (int[]) rowCopy[0];
        inner[0] = 5;
        int[] sameInner = (int[]) rows[0];
        i("clone.shallow", sameInner[0]);
        int[] empty = new int[0].clone();
        i("clone.empty", empty.length);
        int[][] nested = {{1}, {2}};
        int[][] nestedCopy = nested.clone();
        nestedCopy[0][0] = 8;
        i("clone.nested", nestedCopy[0][0]);
        boolean[] flags = new boolean[] {true, false};
        boolean[] flagsCopy = flags.clone();
        i("clone.flags", flagsCopy[1] ? 1 : 0);
        double[] doubles = new double[] {Double.NaN};
        double[] doublesCopy = doubles.clone();
        o("clone.nan", Double.toString(doublesCopy[0]));
        long[] longs = new long[] {Long.MIN_VALUE};
        long[] longsCopy = longs.clone();
        l("clone.long", longsCopy[0]);
        int[] big = new int[4].clone();
        i("clone.big", big.length);
        Object[] objects = new Object[2];
        Object[] objectCopy = objects.clone();
        o("clone.objects", objectCopy[0]);
        try {
            int[] bad = ((int[]) original).clone();
            i("clone.again", bad.length);
        } catch (Throwable t) {
            err("clone.again", t);
        }
        int[] viaCopyOf = java.util.Arrays.copyOf(original, 2);
        i("copyof.length", viaCopyOf.length);
        int[] padded = java.util.Arrays.copyOf(original, 5);
        i("copyof.padded", padded[3]);
        try {
            int[] negative = java.util.Arrays.copyOf(original, -1);
            i("copyof.negative", negative.length);
        } catch (Throwable t) {
            err("copyof.negative", t);
        }
    }

    static void arrayCopyPlain() {
        int[] from = {1, 2, 3, 4, 5};
        int[] to = new int[5];
        System.arraycopy(from, 0, to, 0, 5);
        o("copy.full", to);
        System.arraycopy(from, 2, to, 1, 2);
        o("copy.part", to);
        System.arraycopy(from, 0, to, 3, 2);
        o("copy.over", to);
        int[] shorter = new int[2];
        System.arraycopy(from, 0, shorter, 0, 2);
        o("copy.shorter", shorter);
        int[] longer = new int[4];
        System.arraycopy(from, 1, longer, 2, 2);
        o("copy.longer", longer);
        System.arraycopy(from, 0, to, 0, 0);
        o("copy.zero", to);
        try {
            System.arraycopy(from, 0, to, 4, 2);
        } catch (Throwable t) {
            err("copy.too.far", t);
        }
        try {
            System.arraycopy(from, 4, to, 0, 2);
        } catch (Throwable t) {
            err("copy.source.far", t);
        }
        try {
            System.arraycopy(from, -1, to, 0, 1);
        } catch (Throwable t) {
            err("copy.negative", t);
        }
        try {
            System.arraycopy(from, 0, to, -1, 1);
        } catch (Throwable t) {
            err("copy.negative.target", t);
        }
        try {
            System.arraycopy(from, 0, to, 0, -1);
        } catch (Throwable t) {
            err("copy.negative.length", t);
        }
        try {
            System.arraycopy(from, 0, to, 0, imax);
        } catch (Throwable t) {
            err("copy.huge.length", t);
        }
        try {
            System.arraycopy(null, 0, to, 0, 1);
        } catch (Throwable t) {
            err("copy.null.source", t);
        }
        try {
            System.arraycopy(from, 0, null, 0, 1);
        } catch (Throwable t) {
            err("copy.null.target", t);
        }
        int[] overlapping = {1, 2, 3, 4, 5};
        i("copy.before", overlapping[0]);
    }

    static void arrayCopyOverlapping() {
        int[] values = {1, 2, 3, 4, 5};
        System.arraycopy(values, 0, values, 2, 3);
        o("copy.overlap.forward", values);
        int[] other = {1, 2, 3, 4, 5};
        System.arraycopy(other, 2, other, 0, 3);
        o("copy.overlap.backward", other);
        int[] shift = {0, 0, 0, 0, 1};
        System.arraycopy(shift, 0, shift, 1, 4);
        o("copy.overlap.zero", shift);
        int[] full = {1, 2, 3};
        System.arraycopy(full, 0, full, 0, 3);
        o("copy.overlap.same", full);
        String[] words = {"a", "b", "c"};
        System.arraycopy(words, 0, words, 1, 2);
        o("copy.overlap.strings", words);
        Object[] refs = new Object[3];
        refs[0] = "x";
        System.arraycopy(refs, 0, refs, 1, 2);
        o("copy.overlap.refs", refs[1]);
        int[] copy = new int[5];
        System.arraycopy(values, 0, copy, 0, 5);
        System.arraycopy(copy, 1, copy, 0, 4);
        o("copy.overlap.copy", copy);
        int[] self = {7, 8};
        System.arraycopy(self, 0, self, 1, 1);
        o("copy.overlap.single", self);
    }

    static void arrayCopyTypes() {
        Object[] from = {"a", "b"};
        String[] to = new String[2];
        System.arraycopy(from, 0, to, 0, 2);
        o("copy.types.reference", to[0]);
        try {
            Object[] wide = new Object[2];
            System.arraycopy(from, 0, wide, 0, 2);
            String[] narrow = (String[]) wide;
            o("copy.types.widened", narrow[1]);
        } catch (Throwable t) {
            err("copy.types.widened", t);
        }
        try {
            System.arraycopy(to, 0, from, 0, 2);
        } catch (Throwable t) {
            err("copy.types.down", t);
        }
        try {
            Object[] withNull = {"a", null};
            String[] strings = new String[2];
            System.arraycopy(withNull, 0, strings, 0, 2);
            o("copy.types.null", strings[1]);
        } catch (Throwable t) {
            err("copy.types.null", t);
        }
        int[] ints = {1, 2};
        try {
            Object[] objects = new Object[2];
            System.arraycopy(ints, 0, objects, 0, 2);
        } catch (Throwable t) {
            err("copy.types.primitive", t);
        }
        long[] longs = {1L, 2L};
        try {
            double[] doubles = new double[2];
            System.arraycopy(longs, 0, doubles, 0, 2);
        } catch (Throwable t) {
            err("copy.types.long.to.double", t);
        }
        int[] source = {1, 2};
        Object[] target = new Object[2];
        try {
            System.arraycopy(source, 0, target, 0, 2);
        } catch (Throwable t) {
            err("copy.types.int.to.object", t);
        }
        Number[] numbers = {Integer.valueOf(1)};
        try {
            Integer[] only = new Integer[1];
            System.arraycopy(numbers, 0, only, 0, 1);
        } catch (Throwable t) {
            err("copy.types.number", t);
        }
        i("copy.types.done", 1);
    }

    static void elementTypes() {
        Object[] kinds = {
            new boolean[1], new byte[1], new char[1], new short[1],
            new int[1], new long[1], new float[1], new double[1],
            new String[1], new Object[1], new int[2][1]
        };
        for (int k = 0; k < kinds.length; k++) {
            o("kind." + k, kinds[k].getClass().getName());
        }
        Object[] store = new Object[2];
        store[0] = new int[2];
        store[1] = new Object[1];
        o("store.arrays", store[0].getClass().getName());
        try {
            Object[][] rows = new Object[2][];
            rows[0] = new Object[2];
            i("store.nested.rows", rows[0].length);
        } catch (Throwable t) {
            err("store.nested.rows", t);
        }
        Integer[] only = new Integer[1];
        try {
            Object[] asOnly = only;
            asOnly[0] = Long.valueOf(2L);
        } catch (Throwable t) {
            err("store.boxed.wrong", t);
        }
        String[] words = new String[1];
        try {
            Object[] asWords = words;
            asWords[0] = "text";
        } catch (Throwable t) {
            err("store.string.ok", t);
        }
        Object[] any = new Object[1];
        any[0] = "text";
        String recovered = (String) any[0];
        i("store.recovered", recovered.length());
        try {
            int recoveredInt = (Integer) any[0];
            i("store.recovered.int", recoveredInt);
        } catch (Throwable t) {
            err("store.recovered.int", t);
        }
        Object[] withArray = new Object[1];
        withArray[0] = new double[2];
        o("store.doubles", withArray[0].getClass().getName());
    }

    static void helpers() {
        int[] values = {5, 3, 1};
        java.util.Arrays.sort(values);
        o("sorted", values);
        java.util.Arrays.fill(values, 2);
        o("filled", values);
        i("binary.search", java.util.Arrays.binarySearch(values, 2));
        i("binary.search.missing", java.util.Arrays.binarySearch(values, 9));
        int[] equal = {1, 1, 2};
        i("equals.same", java.util.Arrays.equals(equal, equal.clone()) ? 1 : 0);
        i("equals.different", java.util.Arrays.equals(equal, new int[] {1, 1, 3}) ? 1 : 0);
        o("toString", java.util.Arrays.toString(values));
        String[] texts = {"b", "a"};
        java.util.Arrays.sort(texts);
        o("sorted.texts", texts);
        int[] one = {1};
        int[] two = {1};
        i("hash.same", java.util.Arrays.hashCode(one) == java.util.Arrays.hashCode(two) ? 1 : 0);
        i("equals.array", one.equals(two) ? 1 : 0);
        Object[] list = {1, "two"};
        o("toString.object", java.util.Arrays.toString(list));
        int[][] rows = {{1}, {2}};
        i("equals.rows", java.util.Arrays.deepEquals(rows, rows.clone()) ? 1 : 0);
        int[][] other = {{1}, {3}};
        i("equals.rows.diff", java.util.Arrays.deepEquals(rows, other) ? 1 : 0);
        o("toString.rows", java.util.Arrays.deepToString(rows));
    }
}