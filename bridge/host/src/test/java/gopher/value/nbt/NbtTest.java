package gopher.value.nbt;

import static org.junit.jupiter.api.Assertions.assertAll;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

import com.google.gson.JsonParser;
import java.util.AbstractList;
import java.util.Arrays;
import java.util.HexFormat;
import java.util.List;
import java.util.Random;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

class NbtTest {
    private static final Compound EVERYTHING = Compound.builder()
            .put("byte", (byte) -1).put("short", (short) 300).put("int", 70000).put("long", 1L << 40)
            .put("float", 1.5f).put("double", 0.1).put("text", "a\0\u00e9\uac00\ud83d\ude00")
            .put("bytes", new byte[] {1, -1}).put("ints", new int[] {1, 2}).put("longs", new long[] {3})
            .put("empty", List.of()).put("list", List.of("a", "b"))
            .put("nested", Compound.of("list", List.of(Compound.EMPTY, Compound.of("x", 1))))
            .build();

    @Test
    void everyKindSurvivesBothBinaryForms() {
        assertAll(
                () -> assertEquals(EVERYTHING, NbtReader.network(NbtWriter.network(EVERYTHING))),
                () -> assertEquals(EVERYTHING, NbtReader.file(NbtWriter.file(EVERYTHING))),
                () -> assertEquals(EVERYTHING.hashCode(), NbtReader.file(NbtWriter.file(EVERYTHING)).hashCode()),
                () -> assertEquals("text", NbtReader.network(NbtWriter.network("text"))),
                () -> assertEquals(EVERYTHING, Snbt.parse(Snbt.print(EVERYTHING))));
    }

    @Test
    void networkWritesAreIndependent() {
        byte[] before = NbtWriter.network(EVERYTHING);
        List<?> list = new AbstractList<String>() {
            @Override
            public int size() {
                return 1;
            }

            @Override
            public String get(int index) {
                return (String) NbtReader.network(NbtWriter.network("nested"));
            }
        };
        byte[] nested = NbtWriter.network(Compound.of("extra", list));
        assertThrows(NbtException.class, () -> NbtWriter.network("a".repeat(65536)));
        String large = "b".repeat(32000);
        assertEquals(large, NbtReader.network(NbtWriter.network(large)));
        assertEquals(List.of("nested"), ((Compound) NbtReader.network(nested)).get("extra"));
        assertEquals(EVERYTHING, NbtReader.network(before));
    }

    @Test
    void bytesAreThoseOfTheGame() {
        assertEquals("0a08000173000268690300016e0000000700",
                HexFormat.of().formatHex(NbtWriter.network(Compound.builder().put("s", "hi").put("n", 7).build())));
    }

    /** The game wraps the elements of a mixed list, and those that look wrapped themselves. */
    @Test
    void mixedListsAreWrapped() {
        List<Object> mixed = List.of("plain", Compound.of("text", "x"), 5, Compound.of("", 1));
        byte[] written = NbtWriter.network(Compound.of("extra", mixed));
        assertEquals(Compound.of("extra", mixed), NbtReader.network(written));
        List<Object> lookingWrapped = List.of(Compound.of("", "x"));
        assertEquals(lookingWrapped, NbtReader.network(NbtWriter.network(lookingWrapped)));
    }

    @Test
    void arraysEqualListsOfTheSameNumbers() {
        Compound array = Compound.of("x", new int[] {1, 2});
        assertEquals(array, Compound.of("x", List.of(1, 2)));
        assertEquals(array.hashCode(), Compound.of("x", List.of(1, 2)).hashCode());
        assertNotEquals(array, Compound.of("x", List.of((byte) 1, (byte) 2)));
        assertNotEquals(array, Compound.of("x", List.of(1)));
        assertNotEquals(Compound.of("x", 1), Compound.of("x", (byte) 1));
    }

    @Test
    void byteAndLongArraysMatchByValueEvenInNestedLists() {
        byte[] bytes = {Byte.MIN_VALUE, 0, Byte.MAX_VALUE};
        long[] longs = {Long.MIN_VALUE, 1, Long.MAX_VALUE};
        Compound arrays = Compound.of("x", List.of(bytes, longs));
        Compound lists = Compound.of("x", List.of(
                List.of(Byte.MIN_VALUE, (byte) 0, Byte.MAX_VALUE),
                List.of(Long.MIN_VALUE, 1L, Long.MAX_VALUE)));
        assertEquals(arrays, Compound.of("x", List.of(bytes.clone(), longs.clone())));
        assertEquals(lists, arrays);
        assertEquals(arrays, lists);
        assertEquals(lists.hashCode(), arrays.hashCode());

        // These unequal pairs have the same hash.
        assertNotEquals(Compound.of("x", new byte[] {0, 31}), Compound.of("x", new byte[] {1, 0}));
        assertNotEquals(Compound.of("x", new long[] {0, 31}), Compound.of("x", new long[] {1, 0}));
    }

    @Test
    void damagedDataIsRefusedWithoutExhaustingMemory() {
        byte[] whole = NbtWriter.file(EVERYTHING);
        for (int length = 0; length < whole.length; length++) {
            byte[] cut = Arrays.copyOf(whole, length);
            assertThrows(NbtException.class, () -> NbtReader.file(cut));
        }
        Random random = new Random(1);
        for (int round = 0; round < 20_000; round++) {
            byte[] damaged = whole.clone();
            for (int i = random.nextInt(4); i >= 0; i--) {
                damaged[random.nextInt(damaged.length)] = (byte) random.nextInt();
            }
            try {
                NbtReader.file(damaged);
            } catch (NbtException expected) {
                continue;
            }
        }
        assertThrows(NbtException.class, () -> NbtReader.network(HexFormat.of().parseHex("0b7fffffff")));
        assertThrows(NbtException.class, () -> NbtReader.network(HexFormat.of().parseHex("097fffffff00000000")));
    }

    @Test
    void endlessNestingIsRefused() {
        assertThrows(NbtException.class, () -> Snbt.parse("[".repeat(600)));
        byte[] deep = new byte[5 * 600];
        for (int i = 0; i < deep.length; i += 5) {
            deep[i] = 9;
            deep[i + 4] = 1;
        }
        assertThrows(NbtException.class, () -> NbtReader.network(deep));
    }

    @ParameterizedTest
    @CsvSource(delimiter = '|', quoteCharacter = '`', value = {
            "{b:1b,a:'x'} | {a:\"x\",b:1b}",
            "{ \"a b\" : 1.5 , } | {\"a b\":1.5d}",
            "[1,2] | [1,2]",
            "[I;1,2] | [I;1,2]",
            "[B;1b,2] | [B;1B,2B]",
            "[L; 5L] | [L;5L]",
            "true | 1b",
            "0x1F | 31",
            "0b101 | 5",
            "0b | 0b",
            "1_000 | 1000",
            "3.0f | 3.0f",
            "1e3 | 1000.0d",
            "300b | \"300b\"",
            "10b1 | \"10b1\"",
            "minecraft.stone | \"minecraft.stone\"",
            "'it\\'s' | \"it's\"",
            "'say \"hi\"' | 'say \"hi\"'",
            "\"\\u0041\\n\" | \"A\\n\"",
            "{true:1} | {\"true\":1}",
            "{1a:1} | {\"1a\":1}",
    })
    void textFormFollowsTheGame(String written, String printed) {
        assertEquals(printed, Snbt.print(Snbt.parse(written)));
    }

    @ParameterizedTest
    @ValueSource(strings = {"", "{", "{a}", "{a:}", "[1", "[I;1.5]", "'x", "\"\\q\"", "{a:1}x", "\"\\u00\"", "{a:1 b:2}"})
    void brokenTextIsRefused(String text) {
        assertThrows(NbtException.class, () -> Snbt.parse(text));
    }

    @Test
    void jsonBecomesTheNearestKinds() {
        String json = "{\"flag\":true,\"int\":5,\"long\":5000000000,\"part\":0.5,\"list\":[1,\"a\"],\"none\":null}";
        assertEquals(Snbt.parse("{flag:1b,int:5,long:5000000000L,part:0.5d,list:[1,a]}"),
                NbtJson.fromJson(JsonParser.parseString(json)));
        assertEquals(JsonParser.parseString("{\"a\":[1,2],\"b\":1}"),
                NbtJson.toJson(Snbt.parse("{a:[I;1,2],b:1b}")));
    }
}
