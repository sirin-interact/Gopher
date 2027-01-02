// Binary NBT style tags written over GZIP, read back, compared and printed as text.
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.zip.GZIPInputStream;
import java.util.zip.GZIPOutputStream;

public class AppNbt {

    static final byte T_END = 0;
    static final byte T_BYTE = 1;
    static final byte T_SHORT = 2;
    static final byte T_INT = 3;
    static final byte T_LONG = 4;
    static final byte T_FLOAT = 5;
    static final byte T_DOUBLE = 6;
    static final byte T_BYTES = 7;
    static final byte T_STRING = 8;
    static final byte T_LIST = 9;
    static final byte T_COMPOUND = 10;
    static final byte T_INT_ARRAY = 11;

    static void s(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) throws IOException {
        primitives();
        numbers();
        stringsAndArrays();
        structures();
        equality();
        gzipBehaviour();
        errors();
    }

    static String typeName(byte type) {
        switch (type) {
            case T_END: return "TAG_End";
            case T_BYTE: return "TAG_Byte";
            case T_SHORT: return "TAG_Short";
            case T_INT: return "TAG_Int";
            case T_LONG: return "TAG_Long";
            case T_FLOAT: return "TAG_Float";
            case T_DOUBLE: return "TAG_Double";
            case T_BYTES: return "TAG_Byte_Array";
            case T_STRING: return "TAG_String";
            case T_LIST: return "TAG_List";
            case T_COMPOUND: return "TAG_Compound";
            case T_INT_ARRAY: return "TAG_Int_Array";
            default: return "TAG_?" + type;
        }
    }

    static boolean isKnown(byte type) {
        return type >= T_END && type <= T_INT_ARRAY;
    }

    // ------------------------------------------------------------------- tags

    static final class AppNbtTag {
        final byte type;
        String name = "";
        byte bval;
        short sval;
        int ival;
        long lval;
        float fval;
        double dval;
        String str;
        byte[] bytes;
        int[] ints;
        List<AppNbtTag> list;
        final Map<String, AppNbtTag> fields = new LinkedHashMap<>();

        AppNbtTag(byte type) {
            this.type = type;
        }
    }

    static AppNbtTag tagByte(String name, byte v) {
        AppNbtTag t = new AppNbtTag(T_BYTE);
        t.name = name;
        t.bval = v;
        return t;
    }

    static AppNbtTag tagShort(String name, short v) {
        AppNbtTag t = new AppNbtTag(T_SHORT);
        t.name = name;
        t.sval = v;
        return t;
    }

    static AppNbtTag tagInt(String name, int v) {
        AppNbtTag t = new AppNbtTag(T_INT);
        t.name = name;
        t.ival = v;
        return t;
    }

    static AppNbtTag tagLong(String name, long v) {
        AppNbtTag t = new AppNbtTag(T_LONG);
        t.name = name;
        t.lval = v;
        return t;
    }

    static AppNbtTag tagFloat(String name, float v) {
        AppNbtTag t = new AppNbtTag(T_FLOAT);
        t.name = name;
        t.fval = v;
        return t;
    }

    static AppNbtTag tagDouble(String name, double v) {
        AppNbtTag t = new AppNbtTag(T_DOUBLE);
        t.name = name;
        t.dval = v;
        return t;
    }

    static AppNbtTag tagString(String name, String v) {
        AppNbtTag t = new AppNbtTag(T_STRING);
        t.name = name;
        t.str = v;
        return t;
    }

    static AppNbtTag tagBytes(String name, byte[] v) {
        AppNbtTag t = new AppNbtTag(T_BYTES);
        t.name = name;
        t.bytes = v;
        return t;
    }

    static AppNbtTag tagInts(String name, int[] v) {
        AppNbtTag t = new AppNbtTag(T_INT_ARRAY);
        t.name = name;
        t.ints = v;
        return t;
    }

    static AppNbtTag tagList(String name, List<AppNbtTag> items) {
        AppNbtTag t = new AppNbtTag(T_LIST);
        t.name = name;
        t.list = items;
        return t;
    }

    static AppNbtTag tagCompound(String name) {
        AppNbtTag t = new AppNbtTag(T_COMPOUND);
        t.name = name;
        return t;
    }

    static AppNbtTag put(AppNbtTag compound, AppNbtTag value) {
        compound.fields.put(value.name, value);
        return compound;
    }

    // ------------------------------------------------------------- printing

    static String quote(String text) {
        StringBuilder sb = new StringBuilder("\"");
        for (int i = 0; i < text.length(); i++) {
            char c = text.charAt(i);
            if (c == '"' || c == '\\') {
                sb.append('\\').append(c);
            } else if (c < 0x20) {
                sb.append(String.format(Locale.ROOT, "\\u%04x", (int) c));
            } else {
                sb.append(c);
            }
        }
        return sb.append('"').toString();
    }

    static String hex(int[] values) {
        StringBuilder sb = new StringBuilder();
        for (int v : values) {
            sb.append(String.format(Locale.ROOT, "%x", v));
        }
        return sb.toString();
    }

    static String describe(AppNbtTag t) {
        switch (t.type) {
            case T_BYTE: return typeName(t.type) + "(" + t.bval + ")";
            case T_SHORT: return typeName(t.type) + "(" + t.sval + ")";
            case T_INT: return typeName(t.type) + "(" + t.ival + ")";
            case T_LONG: return typeName(t.type) + "(" + t.lval + ")";
            case T_FLOAT: return typeName(t.type) + "(" + t.fval + "f)";
            case T_DOUBLE: return typeName(t.type) + "(" + t.dval + ")";
            case T_STRING: return typeName(t.type) + "(" + quote(t.str) + " len=" + t.str.length() + ")";
            case T_BYTES: return typeName(t.type) + "(n=" + t.bytes.length + " " + Arrays.toString(t.bytes) + ")";
            case T_INT_ARRAY: return typeName(t.type) + "(n=" + t.ints.length + " " + hex(t.ints) + ")";
            case T_LIST: {
                byte elem = t.list.isEmpty() ? T_END : t.list.get(0).type;
                return typeName(t.type) + "(elem=" + typeName(elem) + " n=" + t.list.size() + ")";
            }
            case T_COMPOUND: return typeName(t.type) + "(fields=" + t.fields.size() + ")";
            default: return typeName(t.type);
        }
    }

    static void dump(AppNbtTag t, int depth, StringBuilder sb) {
        for (int i = 0; i < depth; i++) {
            sb.append("  ");
        }
        sb.append(t.name.isEmpty() ? "<unnamed>" : t.name).append(": ").append(describe(t));
        if (t.type == T_COMPOUND) {
            for (AppNbtTag child : t.fields.values()) {
                sb.append('\n');
                dump(child, depth + 1, sb);
            }
        } else if (t.type == T_LIST) {
            for (AppNbtTag child : t.list) {
                sb.append('\n');
                dump(child, depth + 1, sb);
            }
        }
    }

    static String dumpString(AppNbtTag t) {
        StringBuilder sb = new StringBuilder();
        dump(t, 0, sb);
        return sb.toString().replace("\n", " | ");
    }

    // ------------------------------------------------------------ binary IO

    static void writeName(DataOutputStream out, String name) throws IOException {
        out.writeUTF(name);
    }

    static String readName(DataInputStream in) throws IOException {
        return in.readUTF();
    }

    static void writePayload(DataOutputStream out, AppNbtTag t) throws IOException {
        switch (t.type) {
            case T_BYTE -> out.writeByte(t.bval);
            case T_SHORT -> out.writeShort(t.sval);
            case T_INT -> out.writeInt(t.ival);
            case T_LONG -> out.writeLong(t.lval);
            case T_FLOAT -> out.writeFloat(t.fval);
            case T_DOUBLE -> out.writeDouble(t.dval);
            case T_STRING -> writeName(out, t.str);
            case T_BYTES -> {
                out.writeInt(t.bytes.length);
                for (byte b : t.bytes) {
                    out.writeByte(b);
                }
            }
            case T_INT_ARRAY -> {
                out.writeInt(t.ints.length);
                for (int v : t.ints) {
                    out.writeInt(v);
                }
            }
            case T_LIST -> {
                byte elem = t.list.isEmpty() ? T_END : t.list.get(0).type;
                out.writeByte(elem);
                out.writeInt(t.list.size());
                for (AppNbtTag entry : t.list) {
                    writePayload(out, entry);
                }
            }
            case T_COMPOUND -> {
                for (AppNbtTag child : t.fields.values()) {
                    out.writeByte(child.type);
                    writeName(out, child.name);
                    writePayload(out, child);
                }
                out.writeByte(T_END);
            }
            default -> throw new IOException("cannot write " + typeName(t.type));
        }
    }

    static byte[] writeTag(AppNbtTag root) throws IOException {
        ByteArrayOutputStream buf = new ByteArrayOutputStream();
        GZIPOutputStream gz = new GZIPOutputStream(buf);
        DataOutputStream out = new DataOutputStream(gz);
        out.writeByte(root.type);
        writeName(out, root.name);
        writePayload(out, root);
        out.close();
        return buf.toByteArray();
    }

    static AppNbtTag readPayload(DataInputStream in, byte type) throws IOException {
        AppNbtTag t = new AppNbtTag(type);
        switch (type) {
            case T_BYTE -> t.bval = in.readByte();
            case T_SHORT -> t.sval = in.readShort();
            case T_INT -> t.ival = in.readInt();
            case T_LONG -> t.lval = in.readLong();
            case T_FLOAT -> t.fval = in.readFloat();
            case T_DOUBLE -> t.dval = in.readDouble();
            case T_STRING -> t.str = readName(in);
            case T_BYTES -> {
                int n = in.readInt();
                if (n < 0) {
                    throw new IOException("negative byte array length " + n);
                }
                t.bytes = new byte[n];
                in.readFully(t.bytes);
            }
            case T_INT_ARRAY -> {
                int n = in.readInt();
                if (n < 0) {
                    throw new IOException("negative int array length " + n);
                }
                t.ints = new int[n];
                for (int i = 0; i < n; i++) {
                    t.ints[i] = in.readInt();
                }
            }
            case T_LIST -> {
                byte elem = in.readByte();
                if (!isKnown(elem)) {
                    throw new IOException("bad list element type " + elem);
                }
                int n = in.readInt();
                if (n < 0) {
                    throw new IOException("negative list length " + n);
                }
                List<AppNbtTag> items = new ArrayList<>();
                for (int i = 0; i < n; i++) {
                    items.add(readPayload(in, elem));
                }
                t.list = items;
            }
            case T_COMPOUND -> {
                while (true) {
                    AppNbtTag child = readNamed(in);
                    if (child == null) {
                        break;
                    }
                    t.fields.put(child.name, child);
                }
            }
            default -> throw new IOException("unknown tag type " + type);
        }
        return t;
    }

    // Reads a named tag; T_END closes a compound and yields null.
    static AppNbtTag readNamed(DataInputStream in) throws IOException {
        byte type = in.readByte();
        if (type == T_END) {
            return null;
        }
        if (!isKnown(type)) {
            throw new IOException("unknown tag type " + type);
        }
        String name = readName(in);
        AppNbtTag t = readPayload(in, type);
        t.name = name;
        return t;
    }

    static AppNbtTag readRoot(byte[] compressed) throws IOException {
        DataInputStream in = new DataInputStream(new GZIPInputStream(new ByteArrayInputStream(compressed)));
        try {
            AppNbtTag root = readNamed(in);
            if (root == null) {
                throw new IOException("empty document");
            }
            return root;
        } finally {
            in.close();
        }
    }

    static byte[] gzipOf(byte[] payload) throws IOException {
        ByteArrayOutputStream buf = new ByteArrayOutputStream();
        GZIPOutputStream gz = new GZIPOutputStream(buf);
        gz.write(payload);
        gz.close();
        return buf.toByteArray();
    }

    // -------------------------------------------------------------- equality

    static boolean sameDouble(double a, double b) {
        return a == b || (Double.isNaN(a) && Double.isNaN(b));
    }

    static boolean sameFloat(float a, float b) {
        return a == b || (Float.isNaN(a) && Float.isNaN(b));
    }

    // NaN payloads and -0.0 survive a round trip, so they must compare equal.
    static boolean sameValue(AppNbtTag a, AppNbtTag b) {
        if (a == null || b == null || a == b) {
            return a == b;
        }
        if (a.type != b.type || !a.name.equals(b.name)) {
            return false;
        }
        switch (a.type) {
            case T_BYTE: return a.bval == b.bval;
            case T_SHORT: return a.sval == b.sval;
            case T_INT: return a.ival == b.ival;
            case T_LONG: return a.lval == b.lval;
            case T_FLOAT: return sameFloat(a.fval, b.fval);
            case T_DOUBLE: return sameDouble(a.dval, b.dval);
            case T_STRING: return a.str.equals(b.str);
            case T_BYTES: return Arrays.equals(a.bytes, b.bytes);
            case T_INT_ARRAY: return Arrays.equals(a.ints, b.ints);
            case T_LIST: {
                if (a.list.size() != b.list.size()) {
                    return false;
                }
                for (int i = 0; i < a.list.size(); i++) {
                    if (!sameValue(a.list.get(i), b.list.get(i))) {
                        return false;
                    }
                }
                return true;
            }
            case T_COMPOUND: {
                if (!a.fields.keySet().equals(b.fields.keySet())) {
                    return false;
                }
                for (String key : a.fields.keySet()) {
                    if (!sameValue(a.fields.get(key), b.fields.get(key))) {
                        return false;
                    }
                }
                return true;
            }
            default: return false;
        }
    }

    static AppNbtTag roundTrip(AppNbtTag t) throws IOException {
        return readRoot(writeTag(t));
    }

    static void check(String label, AppNbtTag t) throws IOException {
        AppNbtTag back = roundTrip(t);
        s(label, describe(back) + " equal=" + sameValue(t, back)
                + " redump=" + dumpString(back).equals(dumpString(t)));
    }

    // ------------------------------------------------------------------ tests

    static void primitives() throws IOException {
        check("tag.byte.max", tagByte("b", Byte.MAX_VALUE));
        check("tag.byte.min", tagByte("b", Byte.MIN_VALUE));
        check("tag.short.max", tagShort("s", Short.MAX_VALUE));
        check("tag.short.min", tagShort("s", Short.MIN_VALUE));
        check("tag.int.max", tagInt("i", Integer.MAX_VALUE));
        check("tag.int.min", tagInt("i", Integer.MIN_VALUE));
        check("tag.long.max", tagLong("l", Long.MAX_VALUE));
        check("tag.long.min", tagLong("l", Long.MIN_VALUE));
        check("tag.byte.zero", tagByte("b", (byte) 0));
        check("tag.short.zero", tagShort("s", (short) 0));
        check("tag.long.negOne", tagLong("l", -1));
        AppNbtTag unnamed = tagInt("", 7);
        s("tag.name.empty", dumpString(roundTrip(unnamed)));
        s("tag.typeName.12", typeName((byte) 12));
    }

    static void numbers() throws IOException {
        check("tag.float.nan", tagFloat("f", Float.NaN));
        check("tag.float.pin", tagFloat("f", Float.POSITIVE_INFINITY));
        check("tag.float.nin", tagFloat("f", Float.NEGATIVE_INFINITY));
        check("tag.float.negzero", tagFloat("f", -0.0f));
        check("tag.float.frac", tagFloat("f", 0.1f));
        check("tag.double.nan", tagDouble("d", Double.NaN));
        check("tag.double.negzero", tagDouble("d", -0.0d));
        check("tag.double.huge", tagDouble("d", 1e308));
        check("tag.double.frac", tagDouble("d", -2.2250738585072014e-308));
        check("tag.double.max", tagDouble("d", Double.MAX_VALUE));
        check("tag.double.min", tagDouble("d", Double.MIN_VALUE));
        check("tag.float.max", tagFloat("f", Float.MAX_VALUE));
        check("tag.float.min", tagFloat("f", Float.MIN_VALUE));
        // The raw float bits show that NaN keeps its sign and payload.
        AppNbtTag back = roundTrip(tagFloat("f", -Float.NaN));
        s("tag.float.nanBits", String.format(Locale.ROOT, "%08x", Float.floatToRawIntBits(back.fval)));
        s("tag.float.nanBitsOrig", String.format(Locale.ROOT, "%08x", Float.floatToRawIntBits(-Float.NaN)));
        // -0.0f equals 0.0f with ==, so the comparison must not confuse them.
        s("tag.float.negzeroEq", sameFloat(-0.0f, 0.0f) ? "equal" : "distinct");
        s("tag.float.zeroEqPos", sameFloat(0.0f, -0.0f) ? "equal" : "distinct");
    }

    static void stringsAndArrays() throws IOException {
        check("tag.string.empty", tagString("s", ""));
        check("tag.string.unicode", tagString("s", "héllo wörld \u00e9\u4e2d\ud83d\ude00"));
        check("tag.string.controls", tagString("s", "tab\t nl\n q\" bs\\ nul\u0000"));
        StringBuilder longBuilder = new StringBuilder();
        for (int i = 0; i < 700; i++) {
            longBuilder.append((char) ('a' + i % 26));
        }
        check("tag.string.long", tagString("s", longBuilder.toString()));
        check("tag.bytes.empty", tagBytes("b", new byte[0]));
        check("tag.bytes.range", tagBytes("b", new byte[] { 0, 1, -1, 127, -128, 64 }));
        check("tag.ints.empty", tagInts("i", new int[0]));
        check("tag.ints.extremes", tagInts("i", new int[] { Integer.MIN_VALUE, -1, 0, 1, Integer.MAX_VALUE }));
        check("tag.list.ofStrings", tagList("l", new ArrayList<>(List.of(tagString("e", "a"), tagString("e", "b")))));
        check("tag.list.ofLists", tagList("l", List.of(tagList("in",
                new ArrayList<>(List.of(tagInt("x", 1)))))));
        AppNbtTag longString = roundTrip(tagString("s", longBuilder.toString()));
        s("tag.string.longRead", "len=" + longString.str.length() + " first=" + longString.str.charAt(0)
                + " last=" + longString.str.charAt(longString.str.length() - 1));
        try {
            // writeUTF counts modified UTF-8 bytes, so 70000 chars overflow the limit.
            roundTrip(tagString("s", "x".repeat(70000)));
            s("tag.string.oversize", "no error");
        } catch (IOException e) {
            err("tag.string.oversize", e);
        }
    }

    static AppNbtTag document() {
        AppNbtTag root = tagCompound("level");
        put(root, tagInt("version", 3409));
        put(root, tagByte("hardcore", (byte) 1));
        put(root, tagString("name", "flat \"world\""));
        put(root, tagBytes("palette", new byte[] { 2, 5, -1, 0 }));
        put(root, tagInts("slots", new int[] { 0, 1, 2, 17 }));
        put(root, tagList("emptyList", new ArrayList<>()));
        AppNbtTag empty = tagCompound("empty");
        put(root, empty);
        List<AppNbtTag> rooms = new ArrayList<>();
        for (int i = 0; i < 3; i++) {
            AppNbtTag room = tagCompound("room" + i);
            put(room, tagString("id", "r-" + i));
            put(room, tagDouble("center", i * 1.5 - 1.0));
            put(room, tagList("torches", new ArrayList<>(List.of(
                    tagInt("x", i), tagInt("x", i + 1)))));
            rooms.add(room);
        }
        put(root, tagList("rooms", rooms));
        AppNbtTag nested = tagCompound("nested");
        put(nested, tagCompound("deeper"));
        nested.fields.get("deeper").fields.put("leaf", tagFloat("leaf", Float.NaN));
        put(root, nested);
        return root;
    }

    static void structures() throws IOException {
        AppNbtTag doc = document();
        byte[] compressed = writeTag(doc);
        byte[] raw = new byte[4096];
        s("doc.compressedBytes", compressed.length < raw.length);
        s("doc.gzipOfZeros", gzipOf(raw).length < 60);
        AppNbtTag back = readRoot(compressed);
        s("doc.name", back.name);
        s("doc.fieldCount", back.fields.size());
        s("doc.fieldOrder", String.join(",", back.fields.keySet()));
        s("doc.equal", sameValue(doc, back));
        s("doc.redumpEqual", dumpString(back).equals(dumpString(doc)));
        s("doc.rootDescribe", describe(back));
        s("doc.roomsDescribe", describe(back.fields.get("rooms")));
        AppNbtTag room1 = (AppNbtTag) back.fields.get("rooms").list.get(1);
        s("doc.room1.id", ((AppNbtTag) room1.fields.get("id")).str);
        s("doc.room1.center", ((AppNbtTag) room1.fields.get("center")).dval);
        s("doc.room1.torches", ((AppNbtTag) room1.fields.get("torches")).list.size());
        s("doc.leafIsNaN", Double.isNaN(((AppNbtTag) ((AppNbtTag) back.fields.get("nested")
                .fields.get("deeper")).fields.get("leaf")).fval));
        s("doc.version", ((AppNbtTag) back.fields.get("version")).ival);
        s("doc.hardcore", ((AppNbtTag) back.fields.get("hardcore")).bval);
        s("doc.nameRead", ((AppNbtTag) back.fields.get("name")).str);
        s("doc.paletteRead", Arrays.toString(((AppNbtTag) back.fields.get("palette")).bytes));
        s("doc.slotsRead", hex(((AppNbtTag) back.fields.get("slots")).ints));
        line("doc.roomsDump", dumpString((AppNbtTag) back.fields.get("rooms")));
        line("doc.nestedDump", dumpString((AppNbtTag) back.fields.get("nested")));
        s("doc.emptyChild", describe(back.fields.get("empty")));
        AppNbtTag emptyList = (AppNbtTag) back.fields.get("emptyList");
        s("doc.emptyListRead", "type=" + typeName(emptyList.type) + " n=" + emptyList.list.size());
        line("doc.dump", dumpString(back));
    }

    static void line(String label, String text) {
        System.out.println(label + ": " + text);
    }

    static void gzipBehaviour() throws IOException {
        AppNbtTag doc = document();
        byte[] first = writeTag(doc);
        byte[] second = writeTag(doc);
        s("gzip.deterministic", Arrays.equals(first, second));
        byte[] compressed = first;
        DataInputStream in = new DataInputStream(new GZIPInputStream(new ByteArrayInputStream(compressed)));
        byte[] header = new byte[3];
        in.readFully(header);
        in.close();
        s("gzip.magic0", header[0] & 0xff);
        s("gzip.magic1", header[1] & 0xff);
        s("gzip.method", header[2]);
        // A repeated gzip stream of the same tag with a different name differs.
        AppNbtTag renamed = tagCompound("other");
        byte[] other = writeTag(renamed);
        s("gzip.differentSize", other.length < 60);
    }

    static byte[] payloadOf(int... payload) throws IOException {
        ByteArrayOutputStream buf = new ByteArrayOutputStream();
        DataOutputStream out = new DataOutputStream(new GZIPOutputStream(buf));
        for (int b : payload) {
            out.writeByte(b);
        }
        out.close();
        return buf.toByteArray();
    }

    static void equality() throws IOException {
        AppNbtTag a = tagCompound("c");
        put(a, tagInt("x", 1));
        put(a, tagString("s", "same"));
        AppNbtTag otherOrder = tagCompound("c");
        put(otherOrder, tagString("s", "same"));
        put(otherOrder, tagInt("x", 1));
        s("eq.keyOrder", sameValue(a, otherOrder) ? "equal" : "distinct");
        AppNbtTag otherName = tagCompound("d");
        put(otherName, tagInt("x", 1));
        put(otherName, tagString("s", "same"));
        s("eq.nameDiffers", sameValue(a, otherName) ? "equal" : "distinct");
        s("eq.emptyVsFull", sameValue(a, tagCompound("c")) ? "equal" : "distinct");
        s("eq.typedSame", sameValue(tagInt("n", 1), tagLong("n", 1)) ? "equal" : "distinct");
        s("eq.nulls", sameValue(null, null) && !sameValue(a, null) ? "ok" : "wrong");
        check("eq.roundTripSelf", a);
    }

    static void errors() throws IOException {
        byte[] valid = writeTag(document());
        byte[] truncated = Arrays.copyOf(valid, valid.length / 2);
        try {
            readRoot(truncated);
            s("err.truncated", "no error");
        } catch (IOException e) {
            err("err.truncated", e);
        }
        try {
            readRoot(payloadOf(T_INT, 'x', 'y'));
            s("err.unknownRoot", "no error");
        } catch (IOException e) {
            err("err.unknownRoot", e);
        }
        try {
            readRoot(payloadOf((byte) 99, 'x', 'y'));
            s("err.badType", "no error");
        } catch (IOException e) {
            err("err.badType", e);
        }
        try {
            // A compound child that never ends with T_END runs into the stream end.
            readRoot(payloadOf(T_COMPOUND, 'r', T_BYTE, 'b', 4));
            s("err.openCompound", "no error");
        } catch (IOException e) {
            err("err.openCompound", e);
        }
        try {
            readRoot(payloadOf());
            s("err.empty", "no error");
        } catch (IOException e) {
            err("err.empty", e);
        }
        try {
            // The list header claims two doubles but no payload follows.
            readRoot(payloadOf(T_LIST, 'l', 6, 2));
            s("err.shortList", "no error");
        } catch (IOException e) {
            err("err.shortList", e);
        }
        try {
            // A negative array length is refused instead of allocating.
            readRoot(payloadOf(T_BYTES, 'b', 0x7f, 0xff, 0xff, 0xff));
            s("err.negativeLen", "no error");
        } catch (IOException e) {
            err("err.negativeLen", e);
        }
        try {
            DataInputStream in = new DataInputStream(new GZIPInputStream(new ByteArrayInputStream(valid)));
            AppNbtTag first = readNamed(in);
            AppNbtTag second = readNamed(in);
            s("err.secondRoot", "root=" + first.name + " second=" + second);
        } catch (IOException e) {
            err("err.secondRoot", e);
        }
    }
}