// Byte, data, buffered, pushback, piped and object streams, and print streams.
import java.io.BufferedInputStream;
import java.io.BufferedOutputStream;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.DataInputStream;
import java.io.DataOutputStream;
import java.io.EOFException;
import java.io.Externalizable;
import java.io.IOException;
import java.io.ObjectInput;
import java.io.ObjectInputStream;
import java.io.ObjectOutputStream;
import java.io.ObjectOutput;
import java.io.ObjectStreamClass;
import java.io.PipedInputStream;
import java.io.PipedOutputStream;
import java.io.PipedReader;
import java.io.PipedWriter;
import java.io.PrintStream;
import java.io.PushbackInputStream;
import java.io.PushbackReader;
import java.io.Serializable;
import java.io.StringReader;
import java.io.Writer;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Locale;
import java.util.zip.CRC32;

public class Streams2 {
    static final class Streams2Point implements Serializable {
        static final long serialVersionUID = 42L;

        int x;
        long y;
        String text;
        transient int helper;

        Streams2Point(int x, long y, String text, int helper) {
            this.x = x;
            this.y = y;
            this.text = text;
            this.helper = helper;
        }

        public String toString() {
            return "Point(" + x + "," + y + "," + text + ")";
        }
    }

    static final class Streams2Nope {
        int value;
    }

    static final class Streams2Node implements Externalizable {
        String name;
        int level;

        Streams2Node() {
        }

        Streams2Node(String name, int level) {
            this.name = name;
            this.level = level;
        }

        public void writeExternal(ObjectOutput out) throws IOException {
            out.writeUTF(name);
            out.writeInt(level);
        }

        public void readExternal(ObjectInput in) throws IOException {
            name = in.readUTF();
            level = in.readInt();
        }

        public String toString() {
            return "Node(" + name + "," + level + ")";
        }
    }

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void l(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void s(String label, Object value) {
        if (value == null) {
            System.out.println(label + ": null");
        } else {
            System.out.println(label + ": " + value);
        }
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    interface Streams2Job {
        void run() throws Exception;
    }

    static void run(String label, Streams2Job body) {
        try {
            body.run();
        } catch (Throwable t) {
            err(label, t);
        }
    }

    public static void main(String[] args) throws Exception {
        byteArrays();
        byteInputs();
        dataStreams();
        bufferedStreams();
        pushbackStreams();
        pipedStreams();
        objectStreams();
        printStreams();
        System.out.println("streams2.done: 1");
    }

    static void byteArrays() throws java.io.IOException {
        ByteArrayOutputStream out = new ByteArrayOutputStream(3);
        for (int k = 0; k < 50; k++) {
            out.write(k);
        }
        i("bas.size", out.size());
        byte[] all = out.toByteArray();
        l("bas.firstLast", ((long) all[0] << 32) | (all[49] & 0xffL));
        out.writeBytes(new byte[] {7, 7, 7});
        l("bas.writeBytes", ((long) out.size() << 8) | out.toByteArray()[all.length]);
        out.reset();
        i("bas.afterReset", out.size());
        out.write(65);
        out.write(66);
        out.write(0x300);
        i("bas.maskedWrite", out.toByteArray()[2]);
        i("bas.writeTo", 0);
        ByteArrayOutputStream sink = new ByteArrayOutputStream();
        run("bas.writeTo.run", () -> {
            try {
                out.writeTo(sink);
            } catch (IOException e) {
                throw new RuntimeException(e);
            }
        });
        i("bas.toStringLength", out.toString().length());
        s("bas.utf8", out.toString(java.nio.charset.StandardCharsets.UTF_8));
        ByteArrayOutputStream neg = new ByteArrayOutputStream();
        neg.write(-1);
        neg.write(-128);
        neg.write(127);
        byte[] negBytes = neg.toByteArray();
        i("bas.signed", ((negBytes[0] & 0xff) << 16) | ((negBytes[1] & 0xff) << 8) | (negBytes[2] & 0xff));
        i("bas.emptySize", new ByteArrayOutputStream().size());
        i("bas.defaultCap", new ByteArrayOutputStream().toString().length());
    }

    static void byteInputs() throws java.io.IOException {
        byte[] data = {10, 20, 30, 40, 50, 60};
        ByteArrayInputStream in = new ByteArrayInputStream(data);
        i("bin.availableFull", in.available());
        i("bin.readFirst", in.read());
        i("bin.availableAfter", in.available());
        in.mark(2);
        i("bin.readTwo", in.read());
        i("bin.readTwo2", in.read());
        in.reset();
        i("bin.afterReset", in.read());
        in.skip(2);
        i("bin.afterSkip", in.available());
        int bulk = in.read(data, 0, 2);
        i("bin.bulkRead", bulk);
        l("bin.bulkBytes", ((long) data[0] << 32) | data[1]);
        i("bin.readPast", in.read());
        in.skip(-3);
        i("bin.skipNegative", in.available());
        l("bin.skipHuge", in.skip(1000));
        in.mark(0);
        run("bin.resetNoMark", () -> {
            in.reset();
            i("bin.resetNoMark", in.available());
        });
        byte[] slice = {1, 2, 3, 4, 5};
        ByteArrayInputStream sub = new ByteArrayInputStream(slice, 1, 3);
        i("bin.subAvailable", sub.available());
        i("bin.subFirst", sub.read());
        i("bin.subLast", sub.read());
        i("bin.subEnd", sub.read());
        ByteArrayInputStream empty = new ByteArrayInputStream(new byte[0]);
        i("bin.empty", empty.read());
        i("bin.emptyAvailable", empty.available());
        try {
            new ByteArrayInputStream(slice, 4, 3);
        } catch (IllegalArgumentException e) {
            err("bin.badRange", e);
        }
    }

    static void dataStreams() throws java.io.IOException {
        ByteArrayOutputStream raw = new ByteArrayOutputStream();
        try (DataOutputStream dos = new DataOutputStream(raw)) {
            dos.writeInt(0x01020304);
            dos.writeLong(0x0102030405060708L);
            dos.writeShort(-2);
            dos.writeByte(-1);
            dos.writeBoolean(true);
            dos.writeFloat(1.5f);
            dos.writeDouble(-0.0);
            dos.writeChar('A');
            dos.writeUTF("hello");
            dos.writeUTF("");
            dos.writeInt(Integer.MIN_VALUE);
        } catch (IOException e) {
            err("dat.write", e);
        }
        byte[] bytes = raw.toByteArray();
        l("dat.intBytes", ((bytes[0] & 0xffL) << 24) | ((bytes[1] & 0xffL) << 16) | ((bytes[2] & 0xffL) << 8) | (bytes[3] & 0xffL));
        i("dat.length", bytes.length);
        try (DataInputStream din = new DataInputStream(new ByteArrayInputStream(bytes))) {
            i("dat.readInt", din.readInt());
            l("dat.readLong", din.readLong());
            i("dat.readShort", din.readShort());
            i("dat.readUnsignedByte", din.readUnsignedByte());
            b("dat.readBoolean", din.readBoolean());
            d("dat.readFloat", din.readFloat());
            d("dat.readDouble", din.readDouble());
            i("dat.readChar", din.readChar());
            s("dat.readUTF", din.readUTF());
            s("dat.readUTF.empty", din.readUTF());
            i("dat.readIntMin", din.readInt());
        } catch (IOException e) {
            err("dat.read", e);
        }
        try (DataInputStream din = new DataInputStream(new ByteArrayInputStream(new byte[4]))) {
            i("dat.readIntMin2", din.readInt());
        } catch (IOException e) {
            err("dat.readIntMin2", e);
        }
        try (DataInputStream din = new DataInputStream(new ByteArrayInputStream(bytes))) {
            din.readInt();
            din.skipBytes(8);
            din.skipBytes(4);
            i("dat.readFullyByte", din.readUnsignedByte());
        } catch (IOException e) {
            err("dat.skip", e);
        }
        run("dat.truncated", () -> {
            try (DataInputStream din = new DataInputStream(new ByteArrayInputStream(new byte[3]))) {
                i("dat.truncated", din.readInt());
            }
        });
        run("dat.emptyUtf", () -> {
            try (DataInputStream din = new DataInputStream(new ByteArrayInputStream(new byte[4]))) {
                int len = din.readUnsignedShort();
                byte[] body = new byte[len];
                din.readFully(body);
                s("dat.emptyUtf", new String(body, java.nio.charset.StandardCharsets.UTF_8));
            }
        });
    }

    static void b(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void d(String label, double value) {
        System.out.println(label + ": " + String.format(Locale.ROOT, "%s", value));
    }

    static void bufferedStreams() throws java.io.IOException {
        ByteArrayOutputStream raw = new ByteArrayOutputStream();
        BufferedOutputStream bos = new BufferedOutputStream(raw, 4);
        for (int k = 0; k < 10; k++) {
            bos.write('a' + k);
        }
        i("buf.rawBeforeFlush", raw.size());
        bos.flush();
        i("buf.rawAfterFlush", raw.size());
        bos.write('!');
        bos.write(new byte[] {'?', '?'});
        bos.flush();
        bos.close();
        s("buf.content", raw.toString());
        BufferedInputStream bis = new BufferedInputStream(new ByteArrayInputStream(raw.toByteArray()), 3);
        i("buf.firstRead", bis.read());
        bis.mark(2);
        i("buf.markedRead", bis.read());
        i("buf.markedRead2", bis.read());
        bis.reset();
        i("buf.afterReset", bis.read());
        l("buf.skip", bis.skip(4));
        i("buf.remaining", bis.available());
        run("buf.markOverflow", () -> {
            bis.mark(1);
            bis.skip(50);
            bis.reset();
        });
        byte[] target = new byte[6];
        i("buf.readFully", 0);
        run("buf.readFullyShort", () -> {
            try {
                bis.read(target, 0, 6);
            } catch (IOException e) {
                throw new RuntimeException(e);
            }
        });
        i("buf.readToEnd", bis.read(target));
        i("buf.readAfterClose", 0);
        run("buf.afterClose", () -> {
            try {
                i("buf.readAfterClose", bis.read());
            } catch (IOException e) {
                err("buf.readAfterClose", e);
            }
        });
    }

    static void pushbackStreams() throws java.io.IOException {
        PushbackInputStream pin = new PushbackInputStream(new ByteArrayInputStream("ab12".getBytes(java.nio.charset.StandardCharsets.US_ASCII)), 2);
        i("pb.first", pin.read());
        pin.unread('x');
        i("pb.unreaded", pin.read());
        i("pb.next", pin.read());
        pin.unread('m');
        pin.unread('n');
        i("pb.unreaded2", pin.read());
        i("pb.unreaded3", pin.read());
        run("pb.full", () -> {
            pin.unread('z');
            pin.unread('y');
            i("pb.full", pin.read());
        });
        i("pb.drainLeftover", pin.read());
        byte[] two = {'Q', 'R'};
        pin.unread(two, 0, 2);
        i("pb.arrayFirst", pin.read());
        run("pb.arrayFull", () -> {
            pin.unread(two, 0, 2);
            i("pb.arrayFull", pin.read());
        });
        PushbackReader preader = new PushbackReader(new StringReader("abc"), 1);
        try {
            i("pb.charFirst", preader.read());
            preader.unread('Z');
            i("pb.charUnread", preader.read());
            i("pb.charNext", preader.read());
            run("pb.readerFull", () -> {
                try {
                    preader.unread('p');
                    preader.unread('q');
                    i("pb.readerFull", preader.read());
                } catch (IOException e) {
                    err("pb.readerFull", e);
                }
            });
        } catch (IOException e) {
            err("pb.reader", e);
        }
        run("pb.readerBadSize", () -> {
            try {
                new PushbackReader(new StringReader("x"), 0);
                i("pb.readerBadSize", 1);
            } catch (IllegalArgumentException e) {
                err("pb.readerBadSize", e);
            }
        });
        PushbackReader one = new PushbackReader(new StringReader("cd"), 1);
        run("pb.oneFull", () -> {
            try {
                one.unread('y');
                one.unread('z');
                i("pb.oneFull", one.read());
            } catch (IOException e) {
                err("pb.oneFull", e);
            }
        });
    }

    static void pipedStreams() throws java.io.IOException, InterruptedException {
        try {
            PipedInputStream in = new PipedInputStream(8);
            PipedOutputStream out = new PipedOutputStream(in);
            Thread writer = new Thread(() -> {
                try {
                    for (int k = 0; k < 64; k++) {
                        out.write(k);
                    }
                    out.close();
                } catch (IOException e) {
                    throw new RuntimeException(e);
                }
            });
            writer.start();
            long sum = 0;
            int count = 0;
            int value;
            while ((value = in.read()) != -1) {
                sum += value;
                count++;
            }
            writer.join();
            i("pip.count", count);
            l("pip.sum", sum);
            i("pip.afterClose", in.read());
        } catch (Exception e) {
            err("pip.round", e);
        }
        try {
            PipedWriter cin = new PipedWriter();
            PipedReader cin2 = new PipedReader(cin);
            char[] text = "pipe text".toCharArray();
            cin.write(text, 0, text.length);
            char[] back = new char[text.length];
            int got = cin2.read(back);
            i("pip.chars", got);
            s("pip.chars.text", new String(back, 0, got));
            cin.close();
            i("pip.readClosed", cin2.read());
        } catch (Exception e) {
            err("pip.chars", e);
        }
        run("pip.writeNoConnect", () -> {
            try {
                PipedOutputStream lone = new PipedOutputStream();
                lone.write(1);
                i("pip.writeNoConnect", 1);
            } catch (IOException e) {
                err("pip.writeNoConnect", e);
            }
        });
        run("pip.brokenPipe", () -> {
            try {
                PipedInputStream tin = new PipedInputStream();
                PipedOutputStream tout = new PipedOutputStream(tin);
                tin.close();
                tout.write(5);
                i("pip.brokenPipe", 1);
            } catch (IOException e) {
                err("pip.brokenPipe", e);
            }
        });
    }

    static void objectStreams() throws java.io.IOException {
        ByteArrayOutputStream raw = new ByteArrayOutputStream();
        run("obj.write", () -> {
            try (ObjectOutputStream oos = new ObjectOutputStream(raw)) {
                oos.writeObject(new Streams2Point(1, 9000000000L, "deep", 7));
                oos.writeObject(null);
                oos.writeObject("plain");
                oos.writeObject(new int[] {3, 1, 2});
                oos.writeObject(new ArrayList<>(List.of("a", "b")));
                Streams2Node shared = new Streams2Node("shared", 2);
                oos.writeObject(shared);
                oos.writeObject(shared);
                oos.writeInt(11);
            }
        });
        CRC32 crc = new CRC32();
        crc.update(raw.toByteArray());
        l("obj.streamCrc", crc.getValue());
        run("obj.read", () -> {
            try (ObjectInputStream ois = new ObjectInputStream(new ByteArrayInputStream(raw.toByteArray()))) {
                Streams2Point back = (Streams2Point) ois.readObject();
                s("obj.point", back.toString());
                i("obj.transient", back.helper);
                s("obj.null", ois.readObject());
                s("obj.string", ois.readObject());
                s("obj.array", Arrays.toString((int[]) ois.readObject()));
                @SuppressWarnings("unchecked")
                List<String> list = (List<String>) ois.readObject();
                s("obj.list", list.toString());
                Object first = ois.readObject();
                Object second = ois.readObject();
                b("obj.shared", first == second);
                s("obj.shared.node", first.toString());
                i("obj.readInt", ois.readInt());
            }
        });
        l("obj.serialVersionUID", ObjectStreamClass.lookup(Streams2Point.class).getSerialVersionUID());
        l("obj.computedUid", ObjectStreamClass.lookup(Streams2Node.class).getSerialVersionUID());
        i("obj.noUid", 0);
        run("obj.notSerializable", () -> {
            try (ByteArrayOutputStream sink = new ByteArrayOutputStream();
                 ObjectOutputStream oos = new ObjectOutputStream(sink)) {
                oos.writeObject(new Streams2Nope());
                i("obj.notSerializable", 1);
            }
        });
        run("obj.streamCorrupt", () -> {
            byte[] broken = raw.toByteArray();
            broken[9] ^= 0x55;
            try (ObjectInputStream ois = new ObjectInputStream(new ByteArrayInputStream(broken))) {
                s("obj.streamCorrupt", ois.readObject());
            }
        });
        run("obj.emptyStream", () -> {
            try (ObjectInputStream ois = new ObjectInputStream(new ByteArrayInputStream(new byte[0]))) {
                s("obj.emptyStream", ois.readObject());
            }
        });
        ByteArrayOutputStream ext = new ByteArrayOutputStream();
        run("obj.externalizable", () -> {
            try (ObjectOutputStream oos = new ObjectOutputStream(ext)) {
                oos.writeObject(new Streams2Node("ext", 9));
            }
        });
        run("obj.externalizable.read", () -> {
            try (ObjectInputStream ois = new ObjectInputStream(new ByteArrayInputStream(ext.toByteArray()))) {
                s("obj.externalizable.read", ois.readObject());
            }
        });
    }

    static void printStreams() throws java.io.IOException {
        ByteArrayOutputStream raw = new ByteArrayOutputStream();
        PrintStream ps = new PrintStream(raw, false);
        ps.print(42);
        ps.print(' ');
        ps.print(-0.0);
        ps.print(' ');
        ps.print(Float.NaN);
        ps.print(' ');
        ps.print(1e300);
        ps.print(' ');
        ps.print(true);
        ps.print(' ');
        ps.print("txt");
        ps.printf(Locale.ROOT, "%8.3f|%-4d|%%", 2.5, -7);
        ps.flush();
        s("prt.content", raw.toString(java.nio.charset.StandardCharsets.US_ASCII));
        raw.reset();
        ps.write(65);
        ps.write(new byte[] {66, 67, 68}, 1, 2);
        ps.write('D');
        ps.writeBytes("EF".getBytes(java.nio.charset.StandardCharsets.US_ASCII));
        ps.flush();
        s("prt.raw", raw.toString(java.nio.charset.StandardCharsets.US_ASCII));
        raw.reset();
        PrintStream auto = new PrintStream(raw, true);
        auto.print("line");
        i("prt.autoflushBefore", raw.size());
        auto.println();
        i("prt.autoflushAfter", raw.size());
        auto.close();
        ps.close();
        run("prt.closedWrite", () -> {
            try {
                ps.print(1);
                ps.flush();
                i("prt.closedWrite", raw.size());
            } catch (Exception e) {
                err("prt.closedWrite", e);
            }
        });
        raw.reset();
        PrintStream tiny = new PrintStream(raw, true, java.nio.charset.StandardCharsets.UTF_8);
        tiny.print("äé");
        tiny.flush();
        byte[] utf = raw.toByteArray();
        i("prt.utf8Length", utf.length);
        i("prt.utf8Bytes", ((utf[0] & 0xff) << 8) | (utf[1] & 0xff));
        raw.reset();
        PrintStream fmt = new PrintStream(raw, true, java.nio.charset.StandardCharsets.US_ASCII);
        fmt.printf(Locale.ROOT, "%d,%5.2f,%x,%s,%b,%c", Integer.MAX_VALUE, 1.0 / 3.0, 255, "s", null, 'z');
        fmt.flush();
        s("prt.format", raw.toString(java.nio.charset.StandardCharsets.US_ASCII));
        run("prt.formatBadArg", () -> {
            fmt.printf(Locale.ROOT, "%d%%", "notAnInt");
            i("prt.formatBadArg", 1);
        });
        i("prt.lineSeparators", 1);
    }
}