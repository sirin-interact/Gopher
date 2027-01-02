package gopher.link;

import gopher.gen.In;
import gopher.gen.Layout;
import gopher.gen.Out;
import java.io.IOException;
import java.lang.foreign.Arena;
import java.lang.foreign.MemorySegment;
import java.util.BitSet;
import java.util.List;
import java.util.Map;

/** Shared memory without another process. */
public final class TestRegion {
    private TestRegion() {}

    public static Region create() {
        return FakeCore.format(Arena.global().allocate(FakeCore.SIZE, Long.BYTES), 0);
    }

    /** Answer server.settings for a host in this process or a separate one. */
    public static void settings(Out out, Map<String, Object> values) {
        for (String key : List.of("level", "ip", "motd")) {
            out.str((String) values.getOrDefault(key, ""));
        }
        for (String key : List.of("port", "maxPlayers", "idleTimeout", "pauseWhenEmpty", "spawnProtection",
                "viewDistance", "simulationDistance")) {
            out.i32(((Number) values.getOrDefault(key, 0)).intValue());
        }
        out.u8(((Number) values.getOrDefault("gameMode", 0)).intValue());
        for (String key : List.of("whitelist", "enforceWhitelist", "onlineMode", "secureChat", "proxyOnlineMode",
                "velocity", "bungee", "paused", "hardcore", "allowFlight", "allowNether", "allowEnd")) {
            out.bool(((Number) values.getOrDefault(key, 0)).intValue() != 0);
        }
    }

    public static void latency(Region region, int id, int millis) {
        playerValue(region, Layout.OFF_LATENCIES, id, millis);
    }

    /** As if the core were in the middle of a chain of updates. */
    public static void unsettled(Region region, boolean unsettled) {
        region.unsettled(unsettled);
    }

    public static void roster(Region region, long revision) {
        Region.LONGS.setVolatile(region.memory, (long) Layout.OFF_ROSTER, revision);
    }

    public static void worldCounts(Region region, int world, int entities, int chunks) {
        long offset = Layout.OFF_WORLD_COUNTS + (long) world * Long.BYTES;
        long sizes = entities < 0 ? 0 : ((long) entities << 32 | chunks) + 1;
        Region.LONGS.setVolatile(region.memory, offset, sizes);
    }

    public static void playerWorld(Region region, int id, int world) {
        playerValue(region, Layout.OFF_PLAYER_WORLDS, id, world);
    }

    public static void inventoryRevision(Region region, int id, int revision) {
        playerValue(region, Layout.OFF_INVENTORIES, id, revision);
    }

    public static void attributeRevision(Region region, int id, int revision) {
        playerValue(region, Layout.OFF_ATTRIBUTES, id, revision);
    }

    public static void playerInput(Region region, int id, int keys) {
        playerInput(region, id, keys, -1);
    }

    public static void playerInput(Region region, int id, int keys, int held) {
        playerValue(region, Layout.OFF_INPUTS, id, keys | (held + 1) << 8);
    }

    private static void playerValue(Region region, int base, int id, int value) {
        long offset = base + (id % Layout.PLAYER_SLOTS) * Long.BYTES;
        Region.LONGS.setVolatile(region.memory, offset, value < 0 ? 0L : (long) id << 32 | value);
    }

    /** The packets of players when there are none. */
    public static PacketPort packets() throws IOException {
        return new PacketPort(create(), FakeCore.pair()[0]);
    }

    /** The packets of players, with the end from which the core sends them. */
    public static final class Wire implements AutoCloseable {
        public final PacketPort port;
        private final Region region;
        private final Doorbell[] bells;
        private final FakeCore.Side core;

        public Wire(Region region, int lane) throws IOException {
            this.region = region;
            bells = FakeCore.pair();
            port = new PacketPort(region, bells[0], Layout.PACKET_CHANNEL + lane);
            core = new FakeCore.Side(region, Layout.PACKET_CHANNEL + lane, bells[1]);
        }

        @Override
        public void close() throws IOException {
            for (Doorbell bell : bells) {
                bell.close();
            }
        }

        /** Sends a record of one byte for a connection, as the core does. */
        public void send(int method, int connection, int content) throws IOException {
            announce();
            publish(method, connection, content);
        }

        public void announce() {
            core.announce();
        }

        public void publish(int method, int connection, int content) throws IOException {
            Out out = new Out();
            out.u8(content);
            core.publish(Layout.ONEWAY, method, connection, out);
        }

        public int tasks(int thread) {
            long entry = Layout.OFF_THREADS + (long) thread * Layout.THREAD_STRIDE;
            return (int) Region.INTS.getVolatile(region.memory, entry + Layout.THREAD_TASKS);
        }

        /** How many records a thread for the packets of players has got and not finished, as the core sees it. */
        public int waiting(int thread) {
            long entry = Layout.OFF_THREADS + (long) thread * Layout.THREAD_STRIDE;
            return (int) Region.INTS.getVolatile(region.memory, entry + Layout.THREAD_GIVEN)
                    - (int) Region.INTS.getVolatile(region.memory, entry + Layout.THREAD_DONE);
        }
    }

    public static Wire wire() throws IOException {
        return new Wire(create(), 0);
    }

    /** Counts a change of a section, as the core does with every block. */
    public static int touch(Region region, int world, int x, int y, int z) {
        return (int) Region.INTS.getAndAdd(region.memory, Layout.section(world, x, y, z), 1) + 1;
    }

    /** The events that somebody listens to. */
    public static BitSet wanted(Region region) {
        BitSet wanted = new BitSet();
        for (int event = 0; event < Layout.WANTED_BITS; event++) {
            int word = region.memory.get(Region.INT, Layout.OFF_WANTED + (event >> 5) * 4L);
            wanted.set(event, (word & 1 << (event & 31)) != 0);
        }
        return wanted;
    }

    /** What the other side reads of a message. */
    public static In carry(Out out) {
        MemorySegment memory = MemorySegment.ofArray(new byte[Math.max(1, out.size())]);
        out.copyTo(0, memory, 0, out.size());
        In in = new In();
        in.add(memory, 0, out.size());
        return in;
    }
}
