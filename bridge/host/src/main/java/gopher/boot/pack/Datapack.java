package gopher.boot.pack;

import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;
import java.util.NavigableMap;
import java.util.TreeMap;

/** One bundle of datapack files, indexed by path and left undecoded. */
final class Datapack {
    private static final int MAGIC = 0x44505647;
    private static final int VERSION = 1;
    private static final int HEADER = 12;

    private final ByteBuffer data;
    private final int bodies;
    private final NavigableMap<String, int[]> files = new TreeMap<>();

    static boolean startsAt(ByteBuffer archive, int position) {
        return archive.remaining() - position >= HEADER && archive.getInt(position) == MAGIC;
    }

    static int length(ByteBuffer archive, int position) {
        int end = position + HEADER + 8 * archive.getInt(position + 8);
        int names = end - position + 8;
        return names + archive.getInt(end) + archive.getInt(end + 4);
    }

    Datapack(ByteBuffer slice) {
        data = slice.order(ByteOrder.LITTLE_ENDIAN);
        if (data.getInt(4) != VERSION) {
            throw new IllegalArgumentException("datapack bundle format " + data.getInt(4) + " is not supported");
        }
        int count = data.getInt(8);
        int names = HEADER + 8 * (count + 1);
        bodies = names + data.getInt(HEADER + 8 * count);
        for (int i = 0; i < count; i++) {
            int record = HEADER + 8 * i;
            int name = data.getInt(record);
            int body = data.getInt(record + 4);
            byte[] path = new byte[data.getInt(record + 8) - name];
            data.get(names + name, path);
            files.put(new String(path, StandardCharsets.UTF_8), new int[] {body, data.getInt(record + 12) - body});
        }
    }

    byte[] read(String path) {
        int[] range = files.get(path);
        if (range == null) {
            return null;
        }
        byte[] content = new byte[range[1]];
        data.get(bodies + range[0], content);
        return content;
    }

    /** Paths that start with the prefix, in alphabetical order. */
    Iterable<String> list(String prefix) {
        return files.subMap(prefix, true, prefix + Character.MAX_VALUE, false).keySet();
    }

    Iterable<String> paths() {
        return files.keySet();
    }
}
