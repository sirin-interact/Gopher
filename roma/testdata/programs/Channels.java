// FileChannel read, write and map, and ByteBuffer types, orders, views and slices.
import java.io.IOException;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.MappedByteBuffer;
import java.nio.ReadOnlyBufferException;
import java.nio.channels.FileChannel;
import java.nio.channels.FileLock;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardOpenOption;
import java.util.Arrays;
import java.util.Locale;

public class Channels {
    static Path dir;

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void l(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void s(String label, Object value) {
        System.out.println(label + ": " + (value == null ? "null" : value));
    }

    static void b(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void d(String label, double value) {
        System.out.println(label + ": " + String.format(Locale.ROOT, "%s", value));
    }

    static void err(String label, Throwable t) {
        String message = String.valueOf(t.getMessage());
        message = message.replace(dir.toString(), "<t>").replace(java.io.File.separatorChar, '/');
        System.out.println(label + ": " + t.getClass().getSimpleName() + " " + message);
    }

    interface ChannelsJob {
        void run() throws Exception;
    }

    static void run(String label, ChannelsJob body) {
        try {
            body.run();
        } catch (Throwable t) {
            err(label, t);
        }
    }

    static byte[] payload() {
        byte[] data = new byte[64];
        for (int k = 0; k < data.length; k++) {
            data[k] = (byte) ('A' + (k % 26));
        }
        return data;
    }

    public static void main(String[] args) throws Exception {
        dir = Files.createTempDirectory("chan");
        bufferStates();
        typesAndOrders();
        viewsAndSlices();
        fileChannel();
        mappedBuffers();
        cleanup();
        System.out.println("channels.done: 1");
    }

    static void bufferStates() {
        ByteBuffer heap = ByteBuffer.allocate(16);
        ByteBuffer direct = ByteBuffer.allocateDirect(16);
        byte[] backing = new byte[10];
        ByteBuffer wrapped = ByteBuffer.wrap(backing, 2, 6);
        b("buf.heapDirect", heap.isDirect());
        b("buf.directDirect", direct.isDirect());
        i("buf.heapCap", heap.capacity());
        b("buf.heapArray", heap.hasArray());
        b("buf.directArray", direct.hasArray());
        i("buf.wrappedLimit", wrapped.limit());
        i("buf.wrappedPos", wrapped.position());
        b("buf.wrappedArray", wrapped.hasArray());
        i("buf.wrappedRemaining", wrapped.remaining());
        for (int k = 0; k < 8; k++) {
            heap.put((byte) (k * 10));
        }
        heap.position(0);
        heap.mark();
        i("buf.get0", heap.get());
        i("buf.get1", heap.get());
        heap.reset();
        i("buf.afterReset", heap.get());
        heap.position(7);
        i("buf.beforeFlip", heap.position());
        heap.flip();
        i("buf.afterFlip", heap.limit());
        i("buf.readAll", heap.remaining());
        heap.compact();
        i("buf.compactPos", heap.position());
        i("buf.compactKeep", heap.get());
        heap.clear();
        i("buf.clearPos", heap.position());
        i("buf.clearRemaining", heap.remaining());
        ByteBuffer moved = heap.slice();
        i("buf.sliceAfterClear", moved.remaining());
        direct.position(10);
        direct.limit(12);
        b("buf.duplicateShares", direct.position() == 10);
        direct.put(3, (byte) 7);
        b("buf.duplicateAbsPut", direct.get(10) == 7);
        i("buf.putAbsBeyond", 0);
        run("buf.absPutOut", () -> {
            direct.put(99, (byte) 1);
            i("buf.absPutOut", 1);
        });
        run("buf.readPast", () -> {
            direct.position(15);
            i("buf.readPast", direct.get());
        });
        run("buf.writePast", () -> {
            direct.position(15);
            direct.put((byte) 9);
            direct.put((byte) 9);
            i("buf.writePast", 1);
        });
        run("buf.misaligned", () -> {
            direct.position(3);
            direct.putInt(5);
            i("buf.misaligned", 1);
        });
        run("buf.readOnlyPut", () -> {
            direct.asReadOnlyBuffer().put((byte) 1);
            i("buf.readOnlyPut", 1);
        });
        run("buf.absOverwrite", () -> {
            direct.position(0);
            direct.putInt(123456);
            direct.putLong(987654321L);
            l("buf.absOverwriteInt", direct.getInt(0));
            l("buf.absOverwriteLong", direct.getLong(4));
        });
        ByteBuffer sliced = ByteBuffer.wrap("abcdef".getBytes(StandardCharsets.US_ASCII));
        sliced.position(2);
        sliced.limit(5);
        ByteBuffer slice = sliced.slice();
        i("buf.sliceLen", slice.remaining());
        s("buf.sliceText", StandardCharsets.US_ASCII.decode(slice).toString());
        slice.put(0, (byte) 'X');
        i("buf.sliceShares", sliced.array()[2]);
        i("buf.slicePosIndependent", slice.position());
        direct.position(4);
        direct.limit(8);
        ByteBuffer dup = direct.duplicate();
        dup.position(6);
        i("buf.dupPosition", direct.position());
        dup.flip();
        i("buf.dupLimit", direct.limit());
        i("buf.readOnlyGet", direct.asReadOnlyBuffer().position());
    }

    static void typesAndOrders() {
        ByteBuffer buf = ByteBuffer.allocate(64);
        buf.put((byte) -5);
        buf.putShort((short) -300);
        buf.putChar('Z');
        buf.putInt(0x01020304);
        buf.putLong(0x1122334455667788L);
        buf.putFloat(-0.5f);
        buf.putDouble(1.0 / 3.0);
        buf.put((byte) Byte.MIN_VALUE);
        buf.putFloat(Float.NaN);
        buf.putDouble(-0.0);
        buf.putShort(Short.MAX_VALUE);
        buf.putInt(Integer.MIN_VALUE);
        buf.position(0);
        i("buf.typeByte", buf.get());
        i("buf.typeShort", buf.getShort());
        i("buf.typeChar", buf.getChar());
        i("buf.typeInt", buf.getInt());
        l("buf.typeLong", buf.getLong());
        d("buf.typeFloat", buf.getFloat());
        d("buf.typeDouble", buf.getDouble());
        i("buf.typeByteMin", buf.get());
        d("buf.typeNaN", buf.getFloat());
        d("buf.typeNegZero", buf.getDouble());
        i("buf.typeShortMax", buf.getShort());
        i("buf.typeIntMin", buf.getInt());
        i("buf.typesEmpty", buf.remaining());
        buf.clear();
        buf.order(ByteOrder.LITTLE_ENDIAN);
        buf.putInt(1);
        byte[] little = new byte[4];
        buf.position(0);
        buf.get(little);
        i("buf.littleBytes", ((little[0] & 0xff) << 24) | ((little[1] & 0xff) << 16) | ((little[2] & 0xff) << 8) | (little[3] & 0xff));
        buf.order(ByteOrder.BIG_ENDIAN);
        buf.position(0);
        buf.get(little);
        i("buf.bigBytes", ((little[0] & 0xff) << 24) | ((little[1] & 0xff) << 16) | ((little[2] & 0xff) << 8) | (little[3] & 0xff));
        buf.order(ByteOrder.BIG_ENDIAN);
        buf.rewind();
        i("buf.bigInt", buf.getInt());
        buf.order(ByteOrder.LITTLE_ENDIAN);
        buf.rewind();
        i("buf.littleInt", buf.getInt());
        ByteBuffer mixed = ByteBuffer.allocateDirect(16).order(ByteOrder.BIG_ENDIAN);
        mixed.putShort(1, (short) -2);
        mixed.putInt(4, 7);
        mixed.putLong(8, -1L);
        i("buf.absShort", mixed.getShort(1));
        i("buf.absInt", mixed.getInt(4));
        l("buf.absLong", mixed.getLong(8));
        ByteBuffer bits = ByteBuffer.allocate(16);
        bits.putFloat(0, Float.intBitsToFloat(0x7f800001));
        d("buf.quietNaN", bits.getFloat(0));
        bits.putDouble(4, Double.longBitsToDouble(0x8000000000000000L));
        d("buf.negativeZero", bits.getDouble(4));
        i("buf.negZeroBits", bits.getInt(4));
        l("buf.negZeroHi", ((long) bits.getInt(4) << 32) | (bits.getInt(8) & 0xffffffffL));
    }

    static void viewsAndSlices() {
        ByteBuffer ints = ByteBuffer.allocate(24).order(ByteOrder.BIG_ENDIAN);
        for (int k = 1; k <= 6; k++) {
            ints.putInt(k * 100);
        }
        ints.flip();
        int[] plain = new int[6];
        ints.asIntBuffer().get(plain);
        s("view.ints", Arrays.toString(plain));
        ints.rewind();
        ints.asFloatBuffer().put(0, 1.0f / 8.0f);
        i("view.floatOverInt", ints.getInt(0));
        d("view.floatValue", ints.asFloatBuffer().get(0));
        ints.asIntBuffer().position(0);
        ints.asIntBuffer().put(0, 999);
        i("view.writeInt", ints.getInt(0));
        ints.rewind();
        ints.asLongBuffer().put(0, 0x0a0b0c0d0e0f1011L);
        l("view.longLow", ints.getInt(0));
        l("view.longHigh", ints.getInt(1));
        ints.asShortBuffer().position(0);
        i("view.shortCount", ints.asShortBuffer().remaining());
        ByteBuffer doubles = ByteBuffer.allocate(16).order(ByteOrder.BIG_ENDIAN);
        doubles.putDouble(1.5);
        doubles.position(0);
        d("view.double", doubles.asDoubleBuffer().get());
        doubles.asDoubleBuffer().put(0, -2.25);
        l("view.doubleBits", doubles.getLong(0));
        ByteBuffer text = ByteBuffer.wrap("hello world".getBytes(StandardCharsets.US_ASCII));
        ByteBuffer ro = text.asReadOnlyBuffer();
        b("view.roIsReadOnly", ro.isReadOnly());
        b("view.roHasArray", ro.hasArray());
        text.position(6);
        i("view.roPosition", ro.position());
        s("view.slice", StandardCharsets.US_ASCII.decode(text.slice()).toString());
        ByteBuffer head = text.slice(0, 5);
        head.put((byte) 'H');
        s("view.head", new String(text.array(), StandardCharsets.US_ASCII));
        run("view.roPut", () -> {
            ro.put((byte) 'Z');
            i("view.roPut", 1);
        });
        run("view.roSliceMutate", () -> {
            ro.slice().put(0, (byte) 1);
            i("view.roSliceMutate", 1);
        });
        ByteBuffer overflow = ByteBuffer.allocateDirect(8);
        run("view.directArray", () -> {
            s("view.directArray", overflow.hasArray());
            overflow.asShortBuffer();
        });
    }

    static void fileChannel() throws IOException {
        Path data = dir.resolve("data.bin");
        byte[] bytes = payload();
        try (FileChannel ch = FileChannel.open(data, StandardOpenOption.CREATE_NEW, StandardOpenOption.WRITE, StandardOpenOption.READ)) {
            i("fc.write", ch.write(ByteBuffer.wrap(bytes)));
            l("fc.size", ch.size());
            l("fc.position", ch.position());
            ch.force(true);
            i("fc.tailWrite", ch.write(ByteBuffer.wrap("tail".getBytes(StandardCharsets.US_ASCII)), ch.size()));
            l("fc.size2", ch.size());
        }
        try (FileChannel ch = FileChannel.open(data, StandardOpenOption.READ, StandardOpenOption.WRITE)) {
            ByteBuffer reader = ByteBuffer.allocate(bytes.length + 4);
            i("fc.read", ch.read(reader));
            reader.flip();
            long sum = 0;
            while (reader.hasRemaining()) {
                sum += reader.get();
            }
            l("fc.sum", sum);
            ByteBuffer tail = ByteBuffer.allocate(4);
            i("fc.readAt", ch.read(tail, ch.size() - 4));
            s("fc.tail", new String(tail.array(), StandardCharsets.US_ASCII));
            ByteBuffer past = ByteBuffer.allocate(1);
            i("fc.readPast", ch.read(past, ch.size()));
            ch.position(0);
            ByteBuffer[] parts = {ByteBuffer.allocate(4), ByteBuffer.allocate(4)};
            l("fc.scatter", ch.read(parts));
            parts[0].flip();
            i("fc.scatterPart0", parts[0].get());
            ByteBuffer one = ByteBuffer.allocate(2);
            ch.position(16);
            i("fc.readFully", ch.read(one));
            i("fc.readFully", one.array()[0] == 'Q' ? 1 : 0);
            s("fc.readSlice", new String(one.array(), StandardCharsets.US_ASCII));
            l("fc.posAfterReads", ch.position());
            ch.truncate(8);
            l("fc.sizeAfterTruncate", ch.size());
            l("fc.positionNow", ch.position());
        }
        run("fc.openMissing", () -> FileChannel.open(dir.resolve("nope.bin"), StandardOpenOption.READ));
        run("fc.createTwice", () -> FileChannel.open(data, StandardOpenOption.CREATE_NEW, StandardOpenOption.WRITE));
        run("fc.readMissing", () -> FileChannel.open(dir.resolve("nope.bin"), StandardOpenOption.WRITE, StandardOpenOption.READ));
        run("fc.closedRead", () -> {
            try (FileChannel ch = FileChannel.open(data, StandardOpenOption.READ)) {
                ch.close();
                i("fc.closedRead", ch.read(ByteBuffer.allocate(1)));
            }
        });
        try (FileChannel c1 = FileChannel.open(data, StandardOpenOption.READ, StandardOpenOption.WRITE);
             FileChannel c2 = FileChannel.open(data, StandardOpenOption.READ, StandardOpenOption.WRITE)) {
            FileLock held = c1.tryLock();
            b("fc.lockHeld", held != null);
            b("fc.lockValid", held.isValid());
            run("fc.overlappingLock", () -> {
                FileLock other = c2.tryLock();
                b("fc.overlappingLock", other == null);
            });
            held.release();
            b("fc.afterRelease", held.isValid());
            FileLock again = c2.tryLock();
            b("fc.lockAfterRelease", again != null);
            if (again != null) {
                again.close();
            }
        }
    }

    static void mappedBuffers() throws IOException {
        Path map = dir.resolve("map.bin");
        try (FileChannel ch = FileChannel.open(map, StandardOpenOption.CREATE_NEW, StandardOpenOption.READ, StandardOpenOption.WRITE)) {
            MappedByteBuffer mm = ch.map(FileChannel.MapMode.READ_WRITE, 0, 64);
            i("fc.mapRemaining", mm.remaining());
            mm.putInt(0, 0x01020304);
            mm.putLong(4, 0x1122334455667788L);
            mm.put(12, (byte) 'm');
            mm.force();
            i("fc.mapInt", mm.getInt(0));
            l("fc.mapLong", mm.getLong(4));
            i("fc.mapByte", mm.get(12));
            l("fc.mapFileSize", ch.size());
            MappedByteBuffer ro = ch.map(FileChannel.MapMode.READ_ONLY, 0, 16);
            i("fc.mapRoInt", ro.getInt(0));
            run("fc.mapRoPut", () -> {
                ro.put(0, (byte) 1);
                i("fc.mapRoPut", 1);
            });
            run("fc.mapNegative", () -> {
                ch.map(FileChannel.MapMode.READ_ONLY, 0, -1);
                i("fc.mapNegative", 1);
            });
            run("fc.mapZero", () -> {
                MappedByteBuffer zero = ch.map(FileChannel.MapMode.READ_ONLY, 0, 0);
                i("fc.mapZero", zero.remaining());
            });
            run("fc.mapBeyondEof", () -> {
                MappedByteBuffer beyond = ch.map(FileChannel.MapMode.READ_ONLY, 60, 64);
                i("fc.mapBeyondEof", beyond.remaining());
            });
        }
        try (FileChannel ch = FileChannel.open(map, StandardOpenOption.READ)) {
            MappedByteBuffer mm = ch.map(FileChannel.MapMode.READ_ONLY, 0, ch.size());
            i("fc.mapReadInt", mm.getInt(0));
            ByteBuffer copy = ByteBuffer.allocate(8);
            copy.put(mm.slice(0, 8));
            i("fc.mapCopyByte", copy.array()[4]);
        }
    }

    static void cleanup() throws IOException {
        try (var walk = Files.walk(dir)) {
            var doomed = walk.sorted(java.util.Comparator.reverseOrder()).toList();
            for (int k = 0; k < doomed.size() - 1; k++) {
                Files.deleteIfExists(doomed.get(k));
            }
        }
        Files.deleteIfExists(dir);
    }
}