package gopher.link;

import gopher.gen.WorldLayout;
import java.io.IOException;
import java.lang.foreign.Arena;
import java.lang.foreign.FunctionDescriptor;
import java.lang.foreign.Linker;
import java.lang.foreign.MemorySegment;
import java.lang.foreign.ValueLayout;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.VarHandle;
import java.nio.ByteOrder;
import java.nio.channels.FileChannel;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardOpenOption;

/**
 * The memory in which the core itself has the blocks, biomes and light of all worlds. Here it can only be read, and the core
 * goes on writing meanwhile. {@link SharedSection} finds out when that got in the way.
 */
public final class SharedWorlds {
    static final ValueLayout.OfInt INT = ValueLayout.JAVA_INT.withOrder(ByteOrder.LITTLE_ENDIAN);
    static final ValueLayout.OfChar CHAR = ValueLayout.JAVA_CHAR.withOrder(ByteOrder.LITTLE_ENDIAN);
    static final VarHandle INTS = INT.varHandle();
    private static final VarHandle LONGS = ValueLayout.JAVA_LONG.withOrder(ByteOrder.LITTLE_ENDIAN).varHandle();

    private static final int PROT_READ = 1;
    private static final int MAP_SHARED = 1;
    private static final int MADV_DONTDUMP = 16;
    private static final long REF = 0xFFFFFFFFL;
    private static final int IN_GROUP = (1 << WorldLayout.GROUP_SHIFT) - 1;

    final MemorySegment memory;
    private final int groups;
    private final long slots;
    /** No slot begins behind this. */
    private final long last;

    private SharedWorlds(MemorySegment memory) {
        this.memory = memory;
        groups = memory.get(INT, WorldLayout.OFF_GROUPS);
        slots = (long) LONGS.get(memory, (long) WorldLayout.OFF_SLOTS);
        last = memory.byteSize() - WorldLayout.LARGEST_SLOT;
        if (Integer.bitCount(groups) != 1 || slots > last
                || WorldLayout.HEAD + ((long) groups * WorldLayout.PLACE << 2 * WorldLayout.GROUP_SHIFT) > slots) {
            throw new IllegalStateException("the memory of the worlds makes no sense");
        }
    }

    static SharedWorlds of(MemorySegment memory) {
        if ((long) LONGS.getVolatile(memory, (long) 0) != WorldLayout.MAGIC
                || memory.get(INT, WorldLayout.OFF_VERSION) != WorldLayout.VERSION) {
            throw new IllegalStateException("the memory of the worlds is not of version " + WorldLayout.VERSION);
        }
        return new SharedWorlds(memory);
    }

    /**
     * Maps what the core has left open for this process, and closes it, so that nobody here gets at it in another way.
     *
     * @param file the number of the open file and its size, with a colon in between
     */
    @SuppressWarnings("restricted")
    public static SharedWorlds map(String file) throws IOException {
        int colon = file.indexOf(':');
        int descriptor = Integer.parseInt(file, 0, colon, 10);
        long size = Long.parseLong(file, colon + 1, file.length(), 10);
        Linker linker;
        try {
            linker = Linker.nativeLinker();
        } catch (UnsupportedOperationException e) { // a VM without calls into C
            Path open = Path.of("/proc/self/fd/" + descriptor);
            if (!Files.exists(open)) {
                throw new IOException("nothing here can map the memory of the worlds", e);
            }
            try (FileChannel channel = FileChannel.open(open, StandardOpenOption.READ)) {
                return of(channel.map(FileChannel.MapMode.READ_ONLY, 0, size, Arena.global()));
            }
        }
        // A FileChannel would have to open the file again, which macOS does not allow.
        MethodHandle mmap = linker.downcallHandle(linker.defaultLookup().findOrThrow("mmap"),
                FunctionDescriptor.of(ValueLayout.ADDRESS, ValueLayout.ADDRESS, ValueLayout.JAVA_LONG, ValueLayout.JAVA_INT,
                        ValueLayout.JAVA_INT, ValueLayout.JAVA_INT, ValueLayout.JAVA_LONG));
        MethodHandle close = linker.downcallHandle(linker.defaultLookup().findOrThrow("close"),
                FunctionDescriptor.of(ValueLayout.JAVA_INT, ValueLayout.JAVA_INT));
        MemorySegment start;
        try {
            start = (MemorySegment) mmap.invokeExact(MemorySegment.NULL, size, PROT_READ, MAP_SHARED, descriptor, 0L);
            int ignored = (int) close.invokeExact(descriptor);
            if (start.address() != -1 && System.getProperty("os.name").equals("Linux")) {
                keepOutOfDumps(linker, start, size);
            }
        } catch (RuntimeException | Error e) {
            throw e;
        } catch (Throwable e) {
            throw new IOException(e);
        }
        if (start.address() == -1) {
            throw new IOException("the system does not map " + size + " bytes");
        }
        return of(start.reinterpret(size, Arena.global(), null).asReadOnly());
    }

    /** Linux would fill all holes with memory to write them into a core dump of this process, and the core would keep that. */
    @SuppressWarnings("restricted")
    private static void keepOutOfDumps(Linker linker, MemorySegment start, long size) throws Throwable {
        MethodHandle madvise = linker.downcallHandle(linker.defaultLookup().findOrThrow("madvise"),
                FunctionDescriptor.of(ValueLayout.JAVA_INT, ValueLayout.ADDRESS, ValueLayout.JAVA_LONG, ValueLayout.JAVA_INT));
        int ignored = (int) madvise.invokeExact(start, size, MADV_DONTDUMP);
    }

    /** A section to look at, whether it exists or not. Only one thread may use it. */
    public SharedSection section(int world, int x, int y, int z) {
        return new SharedSection(this, world, x, y, z);
    }

    /** Whether a chunk is loaded for sure. False means that only the core knows. */
    public boolean has(int world, int x, int z) {
        return find(world, x, z) != 0;
    }

    /** The number of the place of a chunk in the upper half and its turn in the lower, or 0. */
    long find(int world, int x, int z) {
        int hash = (x >> WorldLayout.GROUP_SHIFT) * WorldLayout.MIX_X ^ (z >> WorldLayout.GROUP_SHIFT) * WorldLayout.MIX_Z
                ^ world * WorldLayout.MIX_WORLD;
        hash = (hash ^ hash >>> 16) * WorldLayout.MIX_Z;
        hash = (hash ^ hash >>> 13) * WorldLayout.MIX_WORLD;
        hash ^= hash >>> 16;
        int step = hash >>> 20 | 1;
        int inGroup = (z & IN_GROUP) << WorldLayout.GROUP_SHIFT | x & IN_GROUP;
        for (int tries = 0; tries < WorldLayout.TRIES; tries++) {
            int place = (hash + tries * step & groups - 1) << 2 * WorldLayout.GROUP_SHIFT | inGroup;
            long at = place(place);
            while (true) {
                int turn = (int) INTS.getAcquire(memory, at + WorldLayout.PLACE_TURN);
                if (turn == 0) {
                    return 0; // nobody ever had to look further
                }
                boolean ours = memory.get(INT, at + WorldLayout.PLACE_X) == x && memory.get(INT, at + WorldLayout.PLACE_Z) == z
                        && memory.get(INT, at + WorldLayout.PLACE_WORLD) == world;
                VarHandle.loadLoadFence();
                if (memory.get(INT, at + WorldLayout.PLACE_TURN) == turn) {
                    if (ours && (turn & 1) == 0) {
                        return (long) place << 32 | turn & REF;
                    }
                    break;
                }
            }
        }
        return 0;
    }

    static long place(int number) {
        return WorldLayout.HEAD + (long) number * WorldLayout.PLACE;
    }

    /** Where a slot begins, or 0 when that is no slot. Who reads while the core writes may find anything. */
    long slot(int ref) {
        long at = slots + ((ref & REF) << WorldLayout.REF_SHIFT);
        return at <= last ? at : 0;
    }
}
