// Optional, Objects, UUID, Base64, BitSet, StringJoiner, Scanner, HexFormat, CRC32 and seeded random numbers.
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.Base64;
import java.util.BitSet;
import java.util.HexFormat;
import java.util.Locale;
import java.util.NoSuchElementException;
import java.util.Objects;
import java.util.Optional;
import java.util.OptionalInt;
import java.util.Random;
import java.util.Scanner;
import java.util.StringJoiner;
import java.util.SplittableRandom;
import java.util.UUID;
import java.util.zip.CRC32;

public class Optionals {
    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void b(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) {
        optionals();
        objects();
        uuids();
        base64();
        bitSets();
        joiners();
        scanners();
        hexes();
        checksums();
        seeded();
    }

    static void optionals() {
        Optional<Integer> one = Optional.of(1);
        Optional<Integer> empty = Optional.empty();
        Optional<Integer> nullable = Optional.ofNullable(null);
        b("op.isPresent", one.isPresent());
        b("op.isEmpty", empty.isEmpty());
        b("op.ofNullable", nullable.isPresent());
        s("op.orElse", empty.orElse(-1));
        s("op.orElseGet", empty.orElseGet(() -> -2));
        s("op.or", empty.or(() -> one));
        s("op.map", one.map(x -> x * 2).orElse(0));
        b("op.mapNull", one.map(x -> (String) null).isPresent());
        s("op.flatMap", one.flatMap(x -> Optional.of(x + 1)).orElse(0));
        b("op.filter", one.filter(x -> x > 5).isPresent());
        b("op.filterKeep", one.filter(x -> x > 0).isPresent());
        s("op.ifValue", one.orElseThrow());
        try {
            s("op.orElseThrowSupplier", empty.orElseThrow(() -> new IllegalStateException("leer")));
        } catch (Throwable t) {
            err("operr.supplied", t);
        }
        one.ifPresent(x -> s("op.present", x));
        one.ifPresentOrElse(x -> s("opOrElse.yes", x), () -> s("opOrElse.no", true));
        s("op.streamCount", one.stream().count());
        s("op.streamMax", Optional.of(3).stream().max(Integer::compareTo).orElse(0));
        b("op.equals", Optional.of(1).equals(Optional.of(1)));
        b("op.equalsEmpty", empty.equals(Optional.of(1)));
        s("op.hash", Optional.of(5).hashCode());
        s("op.emptyHash", Optional.empty().hashCode());
        s("op.toString", one.toString());
        try {
            one.get();
            empty.get();
        } catch (Throwable t) {
            err("operr.get", t);
        }
        try {
            empty.orElseThrow();
        } catch (Throwable t) {
            err("operr.throw", t);
        }
        try {
            Optional.of(null);
        } catch (Throwable t) {
            err("operr.ofNull", t);
        }
        OptionalInt count = OptionalInt.of(7);
        s("opint.value", count.getAsInt());
        b("opint.empty", OptionalInt.empty().isPresent());
        s("opint.orElse", OptionalInt.empty().orElse(0));
    }

    static void objects() {
        s("ob.requireNonNull", Objects.requireNonNull("x"));
        s("ob.requireElse", Objects.requireNonNullElse(null, "d"));
        s("ob.requireElseGet", Objects.requireNonNullElseGet(null, () -> "g"));
        b("ob.equalsNull", Objects.equals(null, null));
        b("ob.equalsVal", Objects.equals("a", "a"));
        s("ob.hashNull", Objects.hashCode(null));
        s("ob.hashVals", Objects.hash(1, 2));
        s("ob.hashStrings", Objects.hash("ab", 3));
        b("ob.isNull", Objects.isNull(null));
        // Without -ea the assertion method always returns true; the result is part of the output.
        b("ob.nonNull", Objects.nonNull(null));
        // Integer::compare unboxes, so a nulls-first comparator is needed for null arguments.
        java.util.Comparator<Integer> ints = java.util.Comparator.nullsFirst(Integer::compare);
        s("ob.compareNull", Objects.compare(null, 1, ints));
        s("ob.compareVal", Objects.compare(1, null, ints));
        s("ob.compareEq", Objects.compare(2, 2, ints));
        s("ob.toStringNull", Objects.toString(null, "def"));
        s("ob.toStringVal", Objects.toString("x"));
        try {
            Objects.requireNonNull(null, "warum");
        } catch (Throwable t) {
            err("oberr.message", t);
        }
        try {
            Objects.requireNonNull(null);
        } catch (Throwable t) {
            err("oberr.noMessage", t);
        }
    }

    static void uuids() {
        UUID u = new UUID(0x0123456789ABCDEFL, 0xFEDCBA9876543210L);
        s("uu.toString", u);
        s("uu.roundtrip", UUID.fromString(u.toString()).equals(u));
        s("uu.msb", u.getMostSignificantBits());
        s("uu.lsb", u.getLeastSignificantBits());
        UUID named = UUID.nameUUIDFromBytes("roma".getBytes(StandardCharsets.UTF_8));
        s("uu.named", named);
        s("uu.namedAgain", UUID.nameUUIDFromBytes("roma".getBytes(StandardCharsets.UTF_8)).equals(named));
        UUID other = UUID.nameUUIDFromBytes("romb".getBytes(StandardCharsets.UTF_8));
        s("uu.compare", u.compareTo(other));
        s("uu.compareEq", named.compareTo(UUID.nameUUIDFromBytes("roma".getBytes(StandardCharsets.UTF_8))));
        s("uu.equalsNull", named.equals(null));
        s("uu.version", (named.version() & 0xf));
        try {
            UUID.fromString("nope");
        } catch (Throwable t) {
            err("uerr.fromString", t);
        }
        try {
            UUID.fromString("01234567-0123-0123-0123-01234567890abc");
        } catch (Throwable t) {
            err("uerr.shortForm", t);
        }
    }

    static void base64() {
        byte[] data = {0, 1, 2, (byte) 255, 65, 66, 67};
        Base64.Encoder enc = Base64.getEncoder();
        String text = enc.encodeToString(data);
        s("b64.encode", text);
        s("b64.decode", Arrays.toString(Base64.getDecoder().decode(text)));
        s("b64.url", Base64.getUrlEncoder().encodeToString(new byte[] {(byte) 251, (byte) 255}));
        s("b64.urlDecode", Arrays.toString(Base64.getUrlDecoder().decode("-_8")));
        s("b64.decodeString", new String(Base64.getDecoder().decode("aGk="), StandardCharsets.UTF_8));
        s("b64.noPadding", enc.withoutPadding().encodeToString(data));
        s("b64.unpaddedLen", enc.withoutPadding().encodeToString(data).length());
        s("b64.decodeUnpadded", Base64.getDecoder().decode(enc.withoutPadding().encodeToString(data)).length);
        s("b64.mime", Base64.getMimeEncoder(4, new byte[] {'|'}).encodeToString(data));
        s("b64.mimeDecode", Base64.getMimeDecoder().decode("aGk=\n= ").length);
        s("b64.empty", enc.encodeToString(new byte[0]));
        s("b64.emptyDecode", Base64.getDecoder().decode("").length);
        try {
            Base64.getDecoder().decode("!!!!");
        } catch (Throwable t) {
            err("b6err.badChar", t);
        }
        try {
            Base64.getDecoder().decode("a");
        } catch (Throwable t) {
            err("b6err.short", t);
        }
    }

    static void bitSets() {
        BitSet bs = new BitSet();
        bs.set(1);
        bs.set(3, 10);
        s("bs.cardinality", bs.cardinality());
        s("bs.nextSet", bs.nextSetBit(2));
        s("bs.nextClear", bs.nextClearBit(1));
        s("bs.nextSetNone", bs.nextSetBit(50));
        BitSet copy = (BitSet) bs.clone();
        b("bs.cloneEquals", bs.equals(copy));
        BitSet union = (BitSet) bs.clone();
        union.set(200);
        s("bs.unionLength", union.length());
        s("bs.unionCard", union.cardinality());
        BitSet and = (BitSet) bs.clone();
        and.and(union);
        s("bs.andCard", and.cardinality());
        BitSet xor = (BitSet) bs.clone();
        xor.xor(union);
        s("bs.xorCard", xor.cardinality());
        BitSet andNot = (BitSet) union.clone();
        andNot.andNot(bs);
        s("bs.andNotCard", andNot.cardinality());
        b("bs.intersects", bs.intersects(union));
        b("bs.intersectsNo", bs.intersects(new BitSet()));
        bs.set(100);
        s("bs.length", bs.length());
        s("bs.longArray", Arrays.toString(bs.toLongArray()));
        b("bs.isEmpty", new BitSet().isEmpty());
        bs.clear(3, 10);
        bs.flip(1);
        s("bs.afterFlip", bs.cardinality());
        BitSet small = new BitSet();
        small.set(0);
        small.set(5);
        s("bs.toStringSmall", small.toString());
        b("bs.equalsClone", bs.equals((BitSet) bs.clone()));
    }

    static void joiners() {
        StringJoiner sj = new StringJoiner(", ", "[", "]");
        sj.add("a").add("b");
        s("sj.toString", sj.toString());
        s("sj.length", sj.length());
        s("sj.merged", new StringJoiner(", ", "{", "}").add("x").merge(sj).toString());
        s("sj.nullArg", new StringJoiner(",").add(null).toString());
        s("sj.empty", new StringJoiner(",", "<", ">").toString());
        s("sj.noPrefix", new StringJoiner(",").add("solo").toString());
        s("sj.repeat", new StringJoiner("+").add("a").add("b").add("c").toString());
        StringJoiner nested = new StringJoiner(";");
        nested.add(new StringJoiner(":").add("1").add("2").toString());
        s("sj.nested", nested.toString());
    }

    static void scanners() {
        Scanner nums = new Scanner("12 34 56").useLocale(Locale.ROOT);
        int sum = 0;
        while (nums.hasNextInt()) {
            sum += nums.nextInt();
        }
        s("sc.sum", sum);
        Scanner csv = new Scanner("a,b,c").useDelimiter(",");
        StringBuilder joined = new StringBuilder();
        while (csv.hasNext()) {
            joined.append(csv.next()).append('|');
        }
        s("sc.csv", joined.toString());
        s("sc.radix", new Scanner("ff").useRadix(16).nextInt());
        s("sc.useRadix", new Scanner("1010").useRadix(2).nextInt());
        Scanner mixed = new Scanner("5 x").useLocale(Locale.ROOT);
        s("sc.first", mixed.nextInt());
        try {
            s("sc.second", mixed.nextInt());
        } catch (Throwable t) {
            err("scerr.mismatch", t);
        }
        Scanner tokens = new Scanner("key=value;more").useDelimiter("[=;]");
        s("sc.tokens", tokens.hasNext() + " " + tokens.next() + " " + tokens.next() + " " + tokens.next());
        Scanner lines = new Scanner("one\ntwo\n");
        s("sc.line", lines.nextLine());
        s("sc.delimiter", new Scanner("x").useDelimiter(":").hasNext());
        s("sc.hasNext", new Scanner("  ").hasNext());
        Scanner words = new Scanner("two words here");
        words.skip("\\w+\\s+");
        s("sc.words", words.next());
    }

    static void hexes() {
        byte[] data = {0, 1, -1, 42};
        HexFormat plain = HexFormat.of();
        s("hx.lower", plain.formatHex(data));
        s("hx.upper", plain.withUpperCase().formatHex(data));
        s("hx.prefix", plain.withPrefix("0x").withSuffix("_").formatHex(data));
        s("hx.delim", HexFormat.ofDelimiter(":").formatHex(data));
        s("hx.parse", Arrays.toString(plain.parseHex("0001ff2a")));
        s("hx.parseNegative", Arrays.toString(plain.parseHex("ff")));
        s("hx.empty", plain.formatHex(new byte[0]));
        s("hx.parseEmpty", plain.parseHex("").length);
        s("hx.roundtrip", Arrays.equals(plain.parseHex(plain.formatHex(data)), data));
        try {
            plain.parseHex("zz");
        } catch (Throwable t) {
            err("hxerr.badDigit", t);
        }
        try {
            plain.parseHex("f");
        } catch (Throwable t) {
            err("hxerr.odd", t);
        }
    }

    static void checksums() {
        byte[] data = "hello rome".getBytes(StandardCharsets.UTF_8);
        CRC32 crc = new CRC32();
        s("crc.empty", crc.getValue());
        crc.update(data);
        s("crc.value", crc.getValue());
        s("crc.repeat", crc.getValue());
        crc.reset();
        s("crc.afterReset", crc.getValue());
        crc.update("abc".getBytes(StandardCharsets.UTF_8));
        crc.update(data);
        s("crc.partwise", crc.getValue());
        CRC32 fresh = new CRC32();
        fresh.update(data);
        b("crc.equals", fresh.getValue() == crc.getValue());
    }

    static void seeded() {
        Random r = new Random(42L);
        for (int i = 0; i < 6; i++) {
            s("rnd.next" + i, r.nextInt());
        }
        s("rnd.bounded", r.nextInt(100));
        s("rnd.long", r.nextLong());
        s("rnd.double", r.nextDouble());
        s("rnd.bool", r.nextBoolean());
        s("rnd.gauss", r.nextGaussian());
        s("rnd.stable", new Random(42L).nextInt());
        SplittableRandom sr = new SplittableRandom(7L);
        s("sr.ints", sr.ints(3, 10, 20).sum());
        s("sr.next", sr.nextInt());
        s("sr.stable", new SplittableRandom(7L).nextLong());
    }
}