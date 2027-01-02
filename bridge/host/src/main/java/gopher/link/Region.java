package gopher.link;

import gopher.gen.Layout;
import java.io.IOException;
import java.lang.foreign.Arena;
import java.lang.foreign.MemorySegment;
import java.lang.foreign.ValueLayout;
import java.lang.invoke.VarHandle;
import java.nio.ByteOrder;
import java.nio.channels.FileChannel;
import java.nio.file.Path;
import java.nio.file.StandardOpenOption;

/** The memory shared with the core. It stays mapped for the life of the process. */
public final class Region {
    static final ValueLayout.OfInt INT = ValueLayout.JAVA_INT.withOrder(ByteOrder.LITTLE_ENDIAN);
    static final ValueLayout.OfLong LONG = ValueLayout.JAVA_LONG.withOrder(ByteOrder.LITTLE_ENDIAN);
    static final VarHandle INTS = INT.varHandle();
    static final VarHandle LONGS = LONG.varHandle();

    /** Opens the door of a channel. */
    interface Doors {
        Doorbell open(int channel) throws IOException;
    }

    final MemorySegment memory;
    private Doors doors;
    private SharedWorlds worlds;
    /** Whether the core has got ops of the server thread since the last one that it has answered. Only for that thread. */
    private boolean unanswered;
    private boolean unsettled;

    private Region(MemorySegment memory) {
        this.memory = memory;
    }

    static Region map(Path file) throws IOException {
        try (FileChannel channel = FileChannel.open(file, StandardOpenOption.READ, StandardOpenOption.WRITE)) {
            return of(channel.map(FileChannel.MapMode.READ_WRITE, 0, channel.size(), Arena.global()));
        }
    }

    static Region of(MemorySegment memory) {
        if ((long) LONGS.getVolatile(memory, (long) Layout.OFF_MAGIC) != Layout.MAGIC
                || memory.get(INT, Layout.OFF_VERSION) != Layout.VERSION) {
            throw new IllegalStateException("the shared memory is not a bridge region of version " + Layout.VERSION);
        }
        if (memory.get(LONG, Layout.OFF_SCHEMA) != Layout.SCHEMA) {
            throw new IllegalStateException("core and plugin host were built for different versions of the bridge");
        }
        return new Region(memory);
    }

    void doors(Doors doors) {
        this.doors = doors;
    }

    /** Asks the core for the packets of players. Only once per process. */
    public PacketPort[] openPackets(int count) throws IOException {
        if (count < 1 || count > Layout.THREADS) {
            throw new IllegalArgumentException("invalid packet lane count " + count);
        }
        PacketPort[] ports = new PacketPort[count];
        INTS.setVolatile(memory, (long) Layout.OFF_PACKET_LANES, count);
        try {
            for (int i = 0; i < count; i++) {
                int channel = Layout.PACKET_CHANNEL + i;
                ports[i] = new PacketPort(this, doors.open(channel), channel);
            }
            return ports;
        } catch (IOException failure) {
            for (PacketPort port : ports) {
                if (port != null) {
                    try {
                        port.close();
                    } catch (IOException e) {
                        failure.addSuppressed(e);
                    }
                }
            }
            throw failure;
        }
    }

    void worlds(SharedWorlds worlds) {
        this.worlds = worlds;
    }

    /** The blocks of all worlds as the core has them, or null where this process cannot see them and has to ask for copies. */
    public SharedWorlds worlds() {
        return worlds;
    }

    void unanswered(boolean unanswered) {
        this.unanswered = unanswered;
    }

    /** Whether the core may still be busy with something that the server thread told it to do. Only for that thread. */
    public boolean isUnanswered() {
        return unanswered;
    }

    void unsettled(boolean unsettled) {
        this.unsettled = unsettled;
    }

    /** Whether the core is in the middle of a chain of updates, which will reach what the server thread changes now. Only for that thread. */
    public boolean isUnsettled() {
        return unsettled;
    }

    Ring ring(int channel, boolean up) {
        long entry = Layout.OFF_TABLE + (long) channel * Layout.TABLE_STRIDE;
        long control = memory.get(INT, entry + Layout.TABLE_CONTROL) + (up ? Layout.CONTROL_STRIDE : 0);
        long data = memory.get(LONG, entry + (up ? Layout.TABLE_UP : Layout.TABLE_DOWN));
        int log2 = memory.get(ValueLayout.JAVA_BYTE, entry + (up ? Layout.TABLE_UP_LOG2 : Layout.TABLE_DOWN_LOG2));
        return new Ring(memory, control, data, 1L << log2);
    }

    int fragmentSize(int channel) {
        return memory.get(INT, Layout.OFF_TABLE + (long) channel * Layout.TABLE_STRIDE + Layout.TABLE_FRAGMENT);
    }

    long spinNanos() {
        return memory.get(INT, Layout.OFF_SPIN);
    }

    /** The connection can report a new ping even during a callback. */
    public int latency(int id) {
        return playerValue(Layout.OFF_LATENCIES, id);
    }

    /** Both sizes in one word, or -1 before the first report and for larger world ids. */
    public long worldCounts(int world) {
        if (world < 0 || world >= Layout.WORLD_SLOTS) {
            return -1;
        }
        long offset = Layout.OFF_WORLD_COUNTS + (long) world * Long.BYTES;
        return (long) LONGS.getVolatile(memory, offset) - 1;
    }

    /** Changes on a join, departure or transfer. Zero until a player has been reported. */
    public long rosterRevision() {
        return (long) LONGS.getVolatile(memory, (long) Layout.OFF_ROSTER);
    }

    /** A world transfer may be in progress, or the slot may belong to another session. */
    public int playerWorld(int id) {
        return playerValue(Layout.OFF_PLAYER_WORLDS, id);
    }

    /** A positive revision identifies this session's inventory contents. */
    public int inventoryRevision(int id) {
        return playerValue(Layout.OFF_INVENTORIES, id);
    }

    /** A positive revision identifies this session's attribute bases and modifiers. */
    public int attributeRevision(int id) {
        return playerValue(Layout.OFF_ATTRIBUTES, id);
    }

    /** The keys held by this player, or -1 if the row is missing or was reused. */
    public int playerInput(int id) {
        int value = playerValue(Layout.OFF_INPUTS, id);
        return value < 0 ? -1 : value & 0xff;
    }

    /** Selected hotbar slot, or -1 before the inventory arrives or when the row is unavailable. */
    public int heldSlot(int id) {
        int value = playerValue(Layout.OFF_INPUTS, id);
        return value < 0 ? -1 : (value >>> 8) - 1;
    }

    private int playerValue(long base, int id) {
        if (id <= 0) {
            return -1;
        }
        long offset = base + (id % Layout.PLAYER_SLOTS) * Long.BYTES;
        long row = (long) LONGS.getVolatile(memory, offset);
        return (int) (row >>> 32) == id ? (int) row : -1;
    }

    /** Tells the core whether anybody listens to an event. Any thread. */
    public void wanted(int event, boolean wanted) {
        if (event < 0 || event >= Layout.WANTED_BITS) {
            return;
        }
        long word = Layout.OFF_WANTED + (event >> 5) * 4L;
        int bit = 1 << (event & 31);
        if (wanted) {
            INTS.getAndBitwiseOr(memory, word, bit);
        } else {
            INTS.getAndBitwiseAnd(memory, word, ~bit);
        }
    }

    /** Counter of changes to a section. It goes up with every block that changes there. */
    public int sectionRevision(int world, int x, int y, int z) {
        return (int) INTS.getVolatile(memory, Layout.section(world, x, y, z));
    }

    /** What the server thread is doing, for the watchdog of the core. The plugin is an index or -1. */
    void busyWith(int plugin, int what, long since, int depth) {
        INTS.setOpaque(memory, (long) Layout.OFF_PLUGIN, plugin + 1);
        INTS.setOpaque(memory, (long) Layout.OFF_EVENT, what);
        INTS.setOpaque(memory, (long) Layout.OFF_DEPTH, depth);
        LONGS.setOpaque(memory, (long) Layout.OFF_SINCE, since);
    }

    void heartbeat(long tick) {
        LONGS.setOpaque(memory, (long) Layout.OFF_HEARTBEAT, tick);
    }
}
