package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.holds;
import static gopher.value.Check.same;

import gopher.gen.WorldLayout;
import gopher.link.SharedMemory;
import gopher.link.TestRegion;
import gopher.live.core.MemoryCore;
import gopher.live.world.Edits;
import gopher.live.world.HostWorld;
import gopher.live.world.Sections;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.Queue;
import java.util.Random;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.concurrent.SynchronousQueue;
import java.util.function.Supplier;
import java.util.stream.IntStream;
import java.util.stream.Stream;
import org.bukkit.Bukkit;
import org.bukkit.ChunkSnapshot;
import org.bukkit.Material;
import org.bukkit.block.Block;

/** Changes of blocks that the core does not know yet, and who comes across them. */
final class WaitingChecks {
    private static final int SET = 200;
    private static final int EDIT = 490;
    private static final int HIGH = 96;

    private WaitingChecks() {}

    private static HostWorld here() {
        return (HostWorld) world();
    }

    /** So many blocks of a section that change without physics. The first one goes alone, the others wait. */
    private static Block[] row(int x, int count, Material kind) {
        Block[] row = IntStream.range(0, count).mapToObj(i -> here().getBlockAt(x + i, HIGH, 0)).toArray(Block[]::new);
        for (Block block : row) {
            block.setType(kind, false);
        }
        return row;
    }

    private static void arrived(Material kind, Block... blocks) {
        for (Block block : blocks) {
            same(MemoryCore.state(kind), core.blockAt(here().id(), block.getX(), block.getY(), block.getZ()));
            same(kind, block.getType());
        }
    }

    /** One that goes alone may set something off. Who hears of it looks around and builds there himself. */
    public static void changesSurviveWhoLooksAroundAmidThem() {
        ticks(1);
        Block[] row = row(7600, 6, Material.STONE);
        Block above = row[0].getRelative(0, 1, 0);
        core.amidTheNextChange(() -> {
            for (int i = 0; i < 3; i++) {
                row[5].getType();
            }
            above.setType(Material.GLASS, false);
            same(Material.GLASS, above.getType());
            Edits.flush(); // as after every event
        });
        Edits.flush();
        arrived(Material.STONE, row);
        arrived(Material.GLASS, above);
    }

    /** What the core does not take is lost. Everything else gets there, and so does what comes later. */
    public static void aChangeThatFailsTakesNothingWithIt() {
        for (int refused : new int[] {SET, EDIT}) {
            ticks(1);
            Block[] few = row(7696, 4, Material.STONE);
            Block[] many = row(7712, 14, Material.STONE);
            Block[] more = row(7728, 4, Material.STONE);
            core.refuse(refused, true);
            Edits.flush();
            core.refuse(refused, false);
            arrived(Material.STONE, refused == SET ? many : few);
            arrived(Material.STONE, refused == SET ? many : more);
            row(7696, 4, Material.DIRT);
            row(7712, 14, Material.DIRT);
            row(7728, 4, Material.DIRT);
            Edits.flush();
            arrived(Material.DIRT, few);
            arrived(Material.DIRT, many);
            arrived(Material.DIRT, more);
            same(Material.DIRT, CompletableFuture.supplyAsync(few[2]::getType).join());
        }
    }

    /** In the middle of a chain of updates these reach what a plugin puts beside its blocks, so that even plain ones may not wait. */
    public static void nothingWaitsAmidAChainOfUpdates() {
        ticks(1);
        here().getChunkAt(7808 >> 4, 2).load();
        for (boolean unsettled : new boolean[] {true, false}) {
            List<Integer> ops = core.record();
            TestRegion.unsettled(Live.region(), unsettled);
            try {
                for (int i = 0; i < 40; i++) {
                    here().getBlockAt(7809 + i % 14, 97 + i / 14, 40).setType(unsettled ? Material.STONE : Material.DIRT);
                }
            } finally {
                TestRegion.unsettled(Live.region(), false);
            }
            long alone = ops.stream().filter(op -> op == SET).count();
            holds(unsettled ? alone == 40 : alone < 20, alone + " of 40 changes went alone");
        }
    }

    /** Where nobody sees the memory of the core, a section is fetched as soon as that pays. */
    public static void tenChangesPayForASection() {
        int x = 7856;
        here().getChunkAt(x >> 4, 0).load();
        ticks(1);
        Edits.flush();
        List<Integer> ops = core.record();
        for (int i = 0; i < 196; i++) {
            here().getBlockAt(x + 1 + i % 14, 97 + i / 14, 7).setType(Material.STONE);
        }
        same(10L, ops.stream().filter(op -> op == SET).count());
    }

    /** A task of another thread that begins now may ask the core for anything. */
    public static void tasksOfOthersFindTheChangesInTheCore() {
        ticks(1);
        row(7872, 5, Material.STONE);
        CompletableFuture<Integer> height = new CompletableFuture<>();
        Bukkit.getAsyncScheduler().runNow(Anybody.PLUGIN, task -> height.complete(here().getHighestBlockYAt(7872 + 4, 0)));
        same(HIGH, height.join());
        row(7872, 5, Material.AIR);
        same(Material.AIR, here().getType(7872 + 4, HIGH, 0));
        Bukkit.getScheduler().runTask(Anybody.PLUGIN, () -> row(7888, 5, Material.STONE));
        CompletableFuture<Integer> later = new CompletableFuture<>();
        Bukkit.getScheduler().runTaskAsynchronously(Anybody.PLUGIN, () -> later.complete(here().getHighestBlockYAt(7888 + 4, 0)));
        Bukkit.getScheduler().runTask(Anybody.PLUGIN, () -> same(HIGH, later.join()));
        ticks(1);
        same(HIGH, later.join());
    }

    /** Copies of whole chunks that other threads make are right, too. */
    public static void othersFindInSnapshotsWhatWaits() {
        ticks(1);
        int x = 7808;
        Block[] row = row(x, 5, Material.STONE);
        ChunkSnapshot seen = CompletableFuture.supplyAsync(() -> here().getChunkAt(x >> 4, 0).getChunkSnapshot()).join();
        for (int i = 0; i < 16; i++) {
            same(i < row.length ? Material.STONE : Material.AIR, seen.getBlockType(i, HIGH, 0));
        }
    }

    private record Look(Block at, int way, int want) {}

    /** Copies as somebody keeps them who asks for the revision of a section before he takes another one. */
    private static final class Keeper {
        private final Map<String, Map.Entry<Long, char[]>> kept = new HashMap<>();

        int look(Look look) {
            Block at = look.at;
            int x = at.getX() >> 4;
            int y = at.getY() >> 4;
            int z = at.getZ() >> 4;
            return switch (look.way) {
                case 0 -> here().stateAt(at.getX(), at.getY(), at.getZ());
                case 1 -> MemoryCore.state(here().getChunkAt(x, z).getChunkSnapshot().getBlockType(at.getX() & 15, at.getY(), at.getZ() & 15));
                default -> {
                    String place = x + " " + y + " " + z;
                    var known = kept.get(place);
                    if (known == null || known.getKey() != Sections.revision(here().id(), x, y, z)) {
                        long revision = Sections.revisionForCopy(here().id(), x, y, z);
                        known = Map.entry(revision, Sections.states(here().id(), x, y, z));
                        kept.put(place, known);
                    }
                    char[] states = known.getValue();
                    yield states[states.length == 1 ? 0 : Sections.index(at.getX(), at.getY(), at.getZ())];
                }
            };
        }
    }

    /** Builds at random, and after each change asks for a block, here or in a thread that is told of it only then. */
    public static void everybodyFindsEachChangeAtOnce() throws InterruptedException {
        Random random = new Random(1165);
        int[] states = Stream.of(Material.STONE, Material.DIRT, Material.GLASS, Material.AIR, Material.SAND, Material.OAK_FENCE, Material.CHEST).mapToInt(MemoryCore::state).toArray();
        Map<Block, Integer> now = new HashMap<>();
        Supplier<Block> any = () -> here().getBlockAt(8192 + random.nextInt(3) * 128 + random.nextInt(3), HIGH + random.nextInt(2) * 16 + random.nextInt(2), 512 + random.nextInt(2));
        SynchronousQueue<Look> asked = new SynchronousQueue<>();
        SynchronousQueue<Integer> answers = new SynchronousQueue<>();
        Thread other = new Thread(() -> {
            Keeper keeper = new Keeper();
            try {
                for (Look look = asked.take(); look.at != null; look = asked.take()) {
                    answers.put(keeper.look(look));
                }
            } catch (InterruptedException e) {
                throw new IllegalStateException(e);
            }
        }, "Somebody else");
        other.start();
        Keeper own = new Keeper();
        try {
            for (int i = 0; i < 20_000; i++) {
                Block at = any.get();
                int state = states[random.nextInt(random.nextBoolean() ? 3 : states.length)];
                switch (random.nextInt(40)) {
                    case 0 -> ticks(1);
                    case 1 -> Edits.flush();
                    case 2 -> { // what happens in the core between two handlers
                        Edits.flush();
                        core.setSilently(here().id(), at.getX(), at.getY(), at.getZ(), state);
                        now.put(at, state);
                    }
                    case 3 -> { // somebody builds as soon as he hears of the next change
                        Block there = any.get();
                        core.amidTheNextChange(() -> {
                            own.look(new Look(there, 2, 0));
                            here().setState(there.getX(), there.getY(), there.getZ(), state, random.nextBoolean());
                            Edits.flush();
                        });
                        Edits.flush();
                        here().getBlockAt(8192, 200, 512).setType(Material.TORCH); // goes alone
                        core.amidTheNextChange(() -> { });
                        now.put(there, core.blockAt(here().id(), there.getX(), there.getY(), there.getZ()));
                    }
                    default -> {
                        here().setState(at.getX(), at.getY(), at.getZ(), state, random.nextInt(3) != 0);
                        now.put(at, state);
                    }
                }
                Block seen = random.nextBoolean() ? at : any.get();
                Look look = new Look(seen, random.nextInt(3), now.getOrDefault(seen, MemoryCore.state(Material.AIR)));
                boolean here = random.nextInt(4) == 0;
                if (!here) {
                    asked.put(look);
                }
                same(look + " in step " + i + (here ? " here" : " elsewhere") + " is " + look.want, look + " in step " + i + (here ? " here" : " elsewhere") + " is " + (here ? own.look(look) : answers.take()));
            }
            Edits.flush();
            now.forEach((at, state) -> same(state, core.blockAt(here().id(), at.getX(), at.getY(), at.getZ())));
        } finally {
            asked.put(new Look(null, 0, 0));
            other.join();
        }
    }

    /** While the server thread makes a copy of a section to change it, others find the old block there or the new one, but nothing else. */
    public static void othersNeverSeeAHalfMadeCopy() throws InterruptedException {
        int x = 7904;
        int z = 320;
        char dirt = (char) MemoryCore.state(Material.DIRT);
        Block[] now = {here().getBlockAt(x, 16, z)};
        boolean[] over = {false};
        Queue<String> wrong = new ConcurrentLinkedQueue<>();
        Object lock = new Object();
        Thread other = new Thread(() -> {
            while (true) {
                Block block;
                synchronized (lock) {
                    if (over[0]) {
                        return;
                    }
                    block = now[0];
                }
                for (int i = 0; i < 50; i++) {
                    try {
                        Material seen = block.getType();
                        if (seen != Material.DIRT && seen != Material.STONE) {
                            wrong.add(seen.toString());
                        }
                    } catch (RuntimeException e) {
                        wrong.add(e.toString());
                    }
                }
            }
        }, "Somebody else");
        try {
            SharedMemory memory = new SharedMemory(8);
            SharedMemory.Chunk chunk = memory.chunk(here().id(), x >> 4, z >> 4, -5, 26);
            SharedMemory.show(Live.region(), memory);
            for (int y = -4; y < 20; y++) {
                chunk.states(y, WorldLayout.UNIFORM, dirt);
            }
            other.start();
            for (int round = 0; round < 400 && wrong.isEmpty(); round++) {
                ticks(1);
                for (int y = -4; y < 20; y++) {
                    here().getBlockAt(x, y << 4, z).setType(Material.STONE, false); // goes alone
                    TestRegion.touch(Live.region(), here().id(), x >> 4, y, z >> 4);
                    Block next = here().getBlockAt(x + 11, (y << 4) + 13, z + 9);
                    synchronized (lock) {
                        now[0] = next;
                    }
                    Thread.onSpinWait();
                    next.setType(Material.STONE, false);
                }
                Edits.flush();
            }
        } finally {
            synchronized (lock) {
                over[0] = true;
            }
            other.join();
            SharedMemory.show(Live.region(), null);
        }
        holds(wrong.isEmpty(), "others saw " + wrong.stream().distinct().toList());
    }
}
