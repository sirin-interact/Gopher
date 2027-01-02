import java.nio.*;
import java.nio.charset.*;
import java.util.*;

/** Encoding and decoding of several charsets, also with broken input. */
public class Charsets {
    static final String[] NAMES = {"UTF-8", "UTF-16", "UTF-16BE", "UTF-16LE", "ISO-8859-1", "US-ASCII", "windows-1252", "EUC-KR"};
    static final String[] TEXTS = {"", "A", "aA€", "Grüße", "한글", "\uD83D\uDE00", "é ü 漢"};

    public static void main(String[] args) {
        lookups();
        roundTrips();
        malformed();
        actions();
        caseFolding();
    }

    static void lookups() {
        for (String name : NAMES) {
            try {
                Charset cs = Charset.forName(name);
                CharsetDecoder decoder = cs.newDecoder();
                System.out.println("lookup " + name + ": " + cs.name()
                        + " aliases " + cs.aliases().size()
                        + " supported " + Charset.isSupported(name)
                        + " max " + cs.newEncoder().maxBytesPerChar()
                        + " avg " + cs.newEncoder().averageBytesPerChar()
                        + " reports " + decoder.malformedInputAction());
            } catch (UnsupportedCharsetException e) {
                System.out.println("lookup " + name + ": " + e.getClass().getSimpleName());
            }
        }
        try {
            Charset.forName("no-such-charset");
            System.out.println("unknown: found");
        } catch (UnsupportedCharsetException e) {
            System.out.println("unknown: " + e.getClass().getSimpleName() + " " + e.getCharsetName());
        }
        System.out.println("equals: " + (Charset.forName("utf8").equals(StandardCharsets.UTF_8)) + " " + Charset.forName("UTF-8").name());
        System.out.println("ascii superset: " + StandardCharsets.ISO_8859_1.newEncoder().canEncode("A") + " " + StandardCharsets.US_ASCII.newEncoder().canEncode("é"));
        System.out.println("same object: " + (StandardCharsets.UTF_8 == Charset.forName("UTF-8")));
        System.out.println("default encoder: " + (Charset.defaultCharset().newEncoder() != null));
        for (String name : new String[] {"UTF-16", "utf-16le", "UnicodeBig", "latin1"}) {
            System.out.println("alias " + name + ": " + Charset.forName(name).name());
        }
    }

    static void roundTrips() {
        for (String name : NAMES) {
            Charset cs = Charset.forName(name);
            for (String text : TEXTS) {
                byte[] encoded = encode(cs, text);
                String back = new String(encoded, 0, encoded.length, cs);
                System.out.println("encode " + cs.name() + " " + hex(text) + ": " + hex(encoded)
                        + " round trip " + back.equals(text) + " chars " + back.length() + " bytes " + encoded.length);
            }
        }
        Charset utf8 = StandardCharsets.UTF_8;
        String mixed = "Grüße \uD83D\uDE00 한";
        System.out.println("mixed chars: " + mixed.length() + " code points " + mixed.codePointCount(0, mixed.length()));
        System.out.println("offset by code points: " + mixed.offsetByCodePoints(0, 3) + " " + mixed.charAt(mixed.offsetByCodePoints(0, 3)));
        System.out.println("surrogate pairs: " + Character.charCount(0x1F600) + " " + Character.isSupplementaryCodePoint(0x1F600));
        byte[] viaGetBytes = mixed.getBytes(utf8);
        System.out.println("getBytes equals: " + Arrays.equals(viaGetBytes, encode(utf8, mixed)) + " " + hex(viaGetBytes).length());
        ByteBuffer wrapped = utf8.encode(mixed);
        System.out.println("encoded buffer: " + wrapped.remaining() + " " + wrapped.hasArray() + " " + wrapped.isDirect());
    }

    static byte[] encode(Charset cs, String text) {
        ByteBuffer buffer = cs.encode(text);
        byte[] out = new byte[buffer.remaining()];
        buffer.get(out);
        return out;
    }

    static String hex(String text) {
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < text.length(); i++) {
            if (sb.length() > 0) sb.append(" ");
            sb.append(Integer.toHexString(text.charAt(i)).toUpperCase(Locale.ROOT));
        }
        return sb.length() == 0 ? "<empty>" : sb.toString();
    }

    static String hex(byte[] bytes) {
        StringBuilder sb = new StringBuilder();
        for (byte b : bytes) {
            if (sb.length() > 0) sb.append(" ");
            sb.append(String.format(Locale.ROOT, "%02X", Byte.toUnsignedInt(b)));
        }
        return sb.length() == 0 ? "<empty>" : sb.toString();
    }

    static void malformed() {
        byte[][] broken = {
            {}, {0}, {65}, {(byte) 0xC3}, {(byte) 0xC3, 40}, {(byte) 0xC0, (byte) 0x80}, {(byte) 0xE2, (byte) 0x82},
            {(byte) 0xED, (byte) 0xA0, (byte) 0x80}, {(byte) 0xF0, (byte) 0x9F, (byte) 0x98}, {(byte) 0xF0, (byte) 0x9F, (byte) 0x98, (byte) 0x80},
            {(byte) 0xFF}, {(byte) 0x80}, {(byte) 0x81}, {(byte) 0x8D}, {(byte) 0x90}, {(byte) 0x9D}, {(byte) 0xA9},
            {(byte) 0xFE, (byte) 0xFF}, {(byte) 0xFF, (byte) 0xFE, 0, 65}, {0, 65},
            {(byte) 0xB0}, {(byte) 0xB0, (byte) 0xA1}, {(byte) 0xC6, (byte) 0x84},
        };
        for (String name : NAMES) {
            Charset cs = Charset.forName(name);
            for (byte[] bytes : broken) {
                String text = new String(bytes, cs);
                System.out.println("decode " + cs.name() + " " + hex(bytes) + ": " + hex(text) + " chars " + text.length());
            }
        }
    }

    static void actions() {
        CharsetDecoder reporting = StandardCharsets.UTF_8.newDecoder().onMalformedInput(CodingErrorAction.REPORT);
        System.out.println("report malformed: " + report(reporting, new byte[] {(byte) 0xC3, 0x28}));
        System.out.println("report good: " + report(StandardCharsets.UTF_8.newDecoder().onMalformedInput(CodingErrorAction.REPORT), new byte[] {(byte) 0xC3, (byte) 0xA9}));
        System.out.println("report unmappable: " + report(StandardCharsets.US_ASCII.newDecoder().onUnmappableCharacter(CodingErrorAction.REPORT), new byte[] {(byte) 0xC3, (byte) 0xA9}));
        System.out.println("report ignore: " + report(StandardCharsets.ISO_8859_1.newDecoder().onMalformedInput(CodingErrorAction.IGNORE), new byte[] {(byte) 0xA9}));
        CharsetEncoder enc = StandardCharsets.US_ASCII.newEncoder();
        System.out.println("ascii encode report: " + encodeWith(enc.onUnmappableCharacter(CodingErrorAction.REPLACE), "é"));
        System.out.println("ascii encode ignore: " + encodeWith(enc.onUnmappableCharacter(CodingErrorAction.IGNORE), "é"));
        System.out.println("flush: " + flush());
        System.out.println("decoder reset: " + reset());
    }

    static String report(CharsetDecoder decoder, byte[] bytes) {
        try {
            CharBuffer out = decoder.decode(ByteBuffer.wrap(bytes));
            return "decoded " + hex(out.toString());
        } catch (CharacterCodingException e) {
            return e.getClass().getSimpleName() + " " + (e.getMessage() == null ? "no message" : e.getMessage().length());
        }
    }

    static String encodeWith(CharsetEncoder encoder, String text) {
        try {
            ByteBuffer out = encoder.encode(CharBuffer.wrap(text));
            byte[] bytes = new byte[out.remaining()];
            out.get(bytes);
            return hex(bytes);
        } catch (CharacterCodingException e) {
            return e.getClass().getSimpleName();
        }
    }

    static String flush() {
        try {
            CharsetEncoder encoder = StandardCharsets.UTF_8.newEncoder();
            CoderResult result = encoder.encode(CharBuffer.wrap("\uD83D"), ByteBuffer.allocate(8), true);
            CoderResult second = encoder.flush(ByteBuffer.allocate(8));
            CoderResult overflow = encoder.encode(CharBuffer.wrap("ab"), ByteBuffer.allocate(1), true);
            CoderResult underflow = encoder.encode(CharBuffer.wrap("a"), ByteBuffer.allocate(8), false);
            return result + " " + second + " " + overflow + " " + underflow;
        } catch (Exception e) {
            return e.getClass().getSimpleName();
        }
    }

    static String reset() {
        CharsetDecoder decoder = StandardCharsets.UTF_8.newDecoder();
        CharBuffer out = CharBuffer.allocate(8);
        CoderResult first = decoder.decode(ByteBuffer.wrap(new byte[] {(byte) 0xC3}), out, true);
        CoderResult second = decoder.flush(out);
        decoder.reset();
        CoderResult third = decoder.decode(ByteBuffer.wrap(new byte[] {(byte) 0xC3, (byte) 0xA9}), out, true);
        return first.toString() + " " + second.toString() + " " + third.toString() + " " + hex(out.toString());
    }

    static void caseFolding() {
        System.out.println("upper root: " + "straße".toUpperCase(Locale.ROOT));
        System.out.println("upper tagged: " + "i".toUpperCase(Locale.forLanguageTag("tr")) + " " + "i".toUpperCase(Locale.ROOT));
        System.out.println("upper dotted: " + "i".toUpperCase(Locale.ROOT) + " " + "İ".toLowerCase(Locale.ROOT));
        System.out.println("lower root: " + "Grüße".toLowerCase(Locale.ROOT));
        System.out.println("title: " + "grüße welt".replace("g", "G"));
        System.out.println("formatted: " + String.format(Locale.ROOT, "%05d %s %s", -42, "x", "한"));
        System.out.println("formatted float: " + String.format(Locale.ROOT, "%7.3f %7.3f %5.1f", 1.5, -0.0, Double.NaN));
        System.out.println("upper case only: " + "ÄÖÜ".toUpperCase(Locale.ROOT) + " " + "ﬁ".toUpperCase(Locale.ROOT).length());
        System.out.println("compare: " + "a".compareTo("B") + " " + ("aA€").compareTo("aA€"));
        String emoji = new String(Character.toChars(0x1F600));
        System.out.println("code points: " + Integer.toHexString("한".codePointAt(0)).toUpperCase(Locale.ROOT) + " " + encode(StandardCharsets.UTF_8, emoji).length + " " + emoji.length());
    }
}