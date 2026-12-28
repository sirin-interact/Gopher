package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.game;

import java.io.BufferedInputStream;
import java.io.ByteArrayInputStream;
import java.io.DataInput;
import java.io.DataInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.nio.ByteBuffer;
import java.nio.channels.FileChannel;
import java.nio.file.DirectoryStream;
import java.nio.file.Files;
import java.nio.file.NoSuchFileException;
import java.nio.file.Path;
import java.nio.file.StandardOpenOption;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.TimeUnit;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Reads a folder of region files that another process may be writing. */
final class Regions {
    private static final int SECTOR = 4096;
    private static final int ENTRIES = 1024;
    private static final int HEAD = 5;
    private static final int EXTERNAL = 0x80;
    private static final int ATTEMPTS = 5;
    private static final long FRESH = TimeUnit.SECONDS.toNanos(1);
    private static final Pattern NAME = Pattern.compile("r\\.(-?\\d{1,8})\\.(-?\\d{1,8})\\.mca");
    private static final Table NONE = new Table(new int[ENTRIES], new int[ENTRIES], 0);

    /** Where the chunks of a file are and when they were saved, as of a moment ago. */
    private record Table(int[] places, int[] times, long read) {
    }

    private record Region(int x, int z) {
    }

    private final Path folder;
    private final Map<Region, Table> tables = new ConcurrentHashMap<>();

    Regions(Path folder) {
        this.folder = folder;
    }

    /** Returns when a chunk was saved in seconds since 1970, or 0 when there is none. */
    int saved(int x, int z) throws IOException {
        Region region = new Region(x >> 5, z >> 5);
        Table table = tables.get(region);
        if (table == null || System.nanoTime() - table.read > FRESH) {
            table = open(region);
            tables.put(region, table);
        }
        int entry = entry(x, z);
        return table.places[entry] == 0 ? 0 : Math.max(table.times[entry], 1);
    }

    record Place(int x, int z, int saved) {
    }

    /** Lists the chunks of every file in the folder. */
    Map<Path, List<Place>> all() throws IOException {
        Map<Path, List<Place>> found = new HashMap<>();
        if (!Files.isDirectory(folder)) {
            return found;
        }
        try (DirectoryStream<Path> files = Files.newDirectoryStream(folder, "r.*.mca")) {
            for (Path file : files) {
                Matcher name = NAME.matcher(file.getFileName().toString());
                if (name.matches()) {
                    found.put(file, places(new Region(Integer.parseInt(name.group(1)), Integer.parseInt(name.group(2)))));
                }
            }
        }
        return found;
    }

    private List<Place> places(Region region) throws IOException {
        List<Place> places = new ArrayList<>();
        Table table = open(region);
        for (int i = 0; i < ENTRIES; i++) {
            if (table.places[i] != 0) {
                places.add(new Place(region.x << 5 | i & 31, region.z << 5 | i >> 5, Math.max(table.times[i], 1)));
            }
        }
        return places;
    }

    private static int entry(int x, int z) {
        return (x & 31) + (z & 31) * 32;
    }

    private Path file(Region region) {
        return folder.resolve("r." + region.x + "." + region.z + ".mca");
    }

    private Table open(Region region) throws IOException {
        long now = System.nanoTime();
        try (FileChannel file = FileChannel.open(file(region), StandardOpenOption.READ)) {
            ByteBuffer head = read(file, 0, 2 * SECTOR);
            int[] places = new int[ENTRIES];
            int[] times = new int[ENTRIES];
            if (head.remaining() == 2 * SECTOR) {
                head.asIntBuffer().get(places).get(times);
            }
            return new Table(places, times, now);
        } catch (NoSuchFileException e) {
            return new Table(NONE.places, NONE.times, now);
        }
    }

    /** Returns the compound of a chunk, or null when there is none. */
    Object read(int x, int z) throws IOException {
        IOException last = null;
        for (int i = 0; i < ATTEMPTS; i++) {
            try (FileChannel file = FileChannel.open(file(new Region(x >> 5, z >> 5)), StandardOpenOption.READ)) {
                long table = 4L * entry(x, z);
                int place = number(file, table);
                if (place == 0) {
                    return null;
                }
                ByteBuffer sectors = read(file, (long) (place >>> 8) * SECTOR, (place & 0xff) * SECTOR);
                if (number(file, table) != place) {
                    continue; // these sectors may hold another chunk by now
                }
                return decode(sectors, x, z);
            } catch (NoSuchFileException e) {
                return null;
            } catch (IOException e) {
                last = e;
            }
        }
        throw new IOException("chunk " + x + "," + z + " in " + folder + " cannot be read", last);
    }

    private static int number(FileChannel file, long at) throws IOException {
        ByteBuffer number = read(file, at, 4);
        return number.remaining() == 4 ? number.getInt() : 0;
    }

    private static ByteBuffer read(FileChannel file, long at, int size) throws IOException {
        ByteBuffer buffer = ByteBuffer.allocate(size);
        while (buffer.hasRemaining()) {
            int n = file.read(buffer, at + buffer.position());
            if (n < 0) {
                break;
            }
        }
        return buffer.flip();
    }

    private Object decode(ByteBuffer sectors, int x, int z) throws IOException {
        if (sectors.remaining() < HEAD) {
            throw new IOException("the file ends before the chunk");
        }
        int size = sectors.getInt() - 1;
        int kind = sectors.get() & 0xff;
        InputStream content;
        if ((kind & EXTERNAL) != 0) {
            content = new ByteArrayInputStream(Files.readAllBytes(folder.resolve("c." + x + "." + z + ".mcc")));
        } else if (size >= 0 && size <= sectors.remaining()) {
            content = new ByteArrayInputStream(sectors.array(), HEAD, size);
        } else {
            throw new IOException(size + " bytes do not fit into the sectors");
        }
        Object compression = callStatic(game("world.level.chunk.storage.RegionFileVersion"), "fromId", kind & ~EXTERNAL);
        if (compression == null) {
            throw new IOException("unknown compression " + kind);
        }
        try (DataInputStream in = new DataInputStream(new BufferedInputStream((InputStream) call(compression, "wrap", content)))) {
            return callStatic(game("nbt.NbtIo"), "read", (DataInput) in);
        }
    }
}
