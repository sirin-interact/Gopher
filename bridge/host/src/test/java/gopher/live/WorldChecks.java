package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.elsewhere;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.same;

import gopher.gen.Events;
import gopher.gen.PackInfo;
import gopher.link.TestRegion;
import gopher.live.boss.HostRaid;
import gopher.live.core.MemoryCore;
import gopher.live.entity.HostEntity;
import gopher.live.world.Edits;
import gopher.live.world.HostWorld;
import gopher.live.world.Reactions;
import gopher.testing.PackWriter;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtWriter;
import gopher.value.text.Texts;
import io.papermc.paper.entity.poi.PoiType;
import io.papermc.paper.entity.poi.PoiTypes;
import io.papermc.paper.math.Position;
import io.papermc.paper.world.MoonPhase;
import io.papermc.paper.world.WorldClock;
import io.papermc.paper.world.WorldClocks;
import java.lang.ref.WeakReference;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.Random;
import java.util.Set;
import java.util.concurrent.CompletableFuture;
import java.util.logging.Handler;
import java.util.logging.LogRecord;
import java.util.stream.Stream;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.ChunkSnapshot;
import org.bukkit.Difficulty;
import org.bukkit.FeatureFlag;
import org.bukkit.FluidCollisionMode;
import org.bukkit.GameEvent;
import org.bukkit.GameRule;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Particle;
import org.bukkit.Raid;
import org.bukkit.Sound;
import org.bukkit.World;
import org.bukkit.WorldCreator;
import org.bukkit.block.Biome;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.generator.ChunkGenerator;
import org.bukkit.inventory.ItemStack;
import org.bukkit.metadata.FixedMetadataValue;
import org.bukkit.persistence.PersistentDataContainer;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.util.BoundingBox;
import org.bukkit.util.RayTraceResult;
import org.bukkit.util.Vector;

/** Worlds, chunks and blocks. */
@SuppressWarnings("deprecation")
final class WorldChecks {
    private static final int BLOCK_GET = 110;
    private static final int BLOCK_SECTION = 112;
    private static final int GROUND = 63;

    private WorldChecks() {}

    public static void theWorldListIsAnEditableCopy() {
        List<World> kept = Bukkit.getWorlds();
        List<World> worlds = Bukkit.getWorlds();
        World first = kept.getFirst();
        same(first, worlds.removeFirst());
        worlds.add(first);
        worlds.set(0, first);
        worlds.clear();
        holds(worlds.isEmpty(), "edited copy");
        same(first, kept.getFirst());
        same(kept, Bukkit.getWorlds());
        same(first, Bukkit.getWorld(first.getUID()));
    }

    public static void worldCountsFollowChangesWithoutListingEverything() throws Exception {
        World world = world();
        int chunks = world.getLoadedChunks().length;
        int entities = world.getEntities().size();
        ticks(1);
        List<Integer> calls = core.record();
        for (int i = 0; i < 50; i++) {
            same(entities, world.getEntityCount());
            same(chunks, world.getChunkCount());
        }
        same(List.of(227), calls);

        holds(world.loadChunk(85, 86, true), "chunk has arrived");
        same(chunks + 1, world.getChunkCount());
        Cow cow = world.spawn(new Location(world, 1, GROUND + 1, 1), Cow.class);
        same(entities + 1, world.getEntityCount());
        cow.remove();
        same(entities, world.getEntityCount());
        same(world.getLoadedChunks().length, world.getChunkCount());

        World nether = Bukkit.getWorld("world_nether");
        same(nether.getEntities().size(), nether.getEntityCount());
        holds(world.unloadChunk(85, 86), "chunk will leave");
        ticks(1);
        same(world.getLoadedChunks().length, world.getChunkCount());
        same(entities, world.getEntityCount());

        calls = core.record();
        elsewhere(() -> {
            same(entities, world.getEntityCount());
            same(entities, world.getEntityCount());
        });
        same(List.of(227, 227), calls);
    }

    public static void worldCountsFollowTheCurrentRow() throws Exception {
        ticks(1); // Send the initial command tree before recording calls from the other thread.
        HostWorld home = (HostWorld) world();
        int entities = home.getEntities().size();
        try {
            TestRegion.worldCounts(Live.region(), home.id(), 0, 0);
            List<Integer> calls = core.record();
            same(0, home.getEntityCount());
            same(0, home.getChunkCount());
            TestRegion.worldCounts(Live.region(), home.id(), 9, 27);
            same(27, home.getChunkCount());
            same(9, home.getEntityCount());
            TestRegion.worldCounts(Live.region(), home.id(), 11, 12);
            same(11, home.getEntityCount());
            same(12, home.getChunkCount());
            same(List.of(), calls);
            elsewhere(() -> same(entities, home.getEntityCount()));
            same(List.of(227), calls);
        } finally {
            TestRegion.worldCounts(Live.region(), home.id(), -1, -1);
        }
        same(entities, home.getEntityCount());
        same(home.getLoadedChunks().length, home.getChunkCount());
    }

    public static void playerListsFollowWorldTransfers() {
        HostWorld home = (HostWorld) world();
        Player alice = LiveChecks.player("Alice");
        HostWorld nether = (HostWorld) Bukkit.getWorld("world_nether");
        int id = alice.getEntityId();
        Location start = alice.getLocation();
        try {
            TestRegion.roster(Live.region(), 7);
            List<Integer> calls = core.record();
            List<Player> first = home.getPlayers();
            holds(first.contains(alice), "the player is in the list");
            List<Player> order = List.copyOf(first);
            first.clear();
            same(order.size(), home.getPlayerCount());
            same(order, home.getPlayers());
            same(List.of(213), calls);

            holds(alice.teleport(nether.getSpawnLocation()), "went to the other world");
            TestRegion.roster(Live.region(), 8);
            calls = core.record();
            int count = nether.getPlayerCount();
            holds(nether.getPlayers().contains(alice), "in the other world");
            same(count, nether.getPlayers().size());
            holds(!home.getPlayers().contains(alice), "left home");
            same(List.of(213, 213), calls);
        } finally {
            TestRegion.roster(Live.region(), 0);
            alice.teleport(start);
        }
        List<Integer> calls = core.record();
        same(home.getPlayerCount(), home.getPlayers().size());
        same(List.of(213, 213), calls);
    }

    /** Plugins look at the flags before they let anything appear. */
    public static void theUsualGameIsSwitchedOn() {
        same(Set.of(FeatureFlag.VANILLA), world().getFeatureFlags());
        holds(world().isEnabled(Material.STONE.asItemType()), "stone is part of the game");
    }

    /** The land of a datapack can be like none of the three that the game has. */
    public static void worldsTellWhatTheirLandIsLike() {
        HostWorld land = (HostWorld) Bukkit.getWorld(core.addWorld("my:land", "land", 3).uuid());
        land.field("dimension", Compound.builder().put("scale", 4.0).put("logical", 200).put("sky", true).put("ceiling", true)
                .put("still", false).put("anchors", true).put("raids", false).put("zombifies", false).put("hot", false)
                .put("structures", false).put("bonusChest", true).put("infiniburn", "my:eternal")
                .put("features", List.of("minecraft:vanilla", "minecraft:minecart_improvements", "my:own")).build());
        same(World.Environment.CUSTOM, land.getEnvironment());
        same(4.0, land.getCoordinateScale());
        same(200, land.getLogicalHeight());
        holds(land.hasSkyLight() && land.hasCeiling() && land.isRespawnAnchorWorks() && land.isPiglinSafe(), "what it has");
        holds(!land.isFixedTime() && !land.hasRaids() && !land.isUltraWarm(), "what it has not");
        holds(!land.canGenerateStructures() && land.hasBonusChest(), "its settings");
        same(Set.of(FeatureFlag.VANILLA, FeatureFlag.MINECART_IMPROVEMENTS), land.getFeatureFlags());
        land.setTime(1000);
        holds(land.isDayTime(), "its days pass");
        same(Set.of(), land.getInfiniburn());
        renew(Map.of("data/my/tags/block/eternal.json", "{\"values\":[\"minecraft:dirt\"]}"));
        same(Set.of(Material.DIRT), land.getInfiniburn());
        renew(Map.of());
        holds(Bukkit.unloadWorld(land, false), "unloaded");
        same(200, land.getLogicalHeight());
    }

    private static void renew(Map<String, String> files) {
        core.fire(Events.DataRenewed.NUMBER, out -> {
            out.bytes(PackWriter.datapack(files));
            out.bool(false);
        });
    }

    public static void gameEventsArePosted() {
        Cow cow = world().spawn(new Location(world(), 1, GROUND + 1, 1), Cow.class);
        for (Entity source : new Entity[] {cow, null}) {
            world().sendGameEvent(source, GameEvent.STEP, new Vector(1.5, 64, -2));
            Compound posted = (Compound) ((HostWorld) world()).field("noise");
            same(source == null ? -1 : cow.getEntityId(), posted.integer("by", -9));
            same(List.of(1.5, 64.0, -2.0), List.of(posted.get("x"), posted.get("y"), posted.get("z")));
            same(GameEvent.STEP, Registries.GAME_EVENTS.get(posted.integer("event", -1)));
        }
        cow.remove();
    }

    public static void workplacesAreFreeOrTaken() {
        if (Arrays.stream(World.class.getMethods()).anyMatch(method -> method.getName().equals("locateNearestPoi"))) {
            Workplaces.check(world());
        }
    }

    /** Only for versions that have names for them. */
    private static final class Workplaces {
        private static String askedFor(World world, PoiType.Occupancy occupancy) {
            same(new Location(world, 3, 64, 3), world.locateNearestPoi(new Location(world, 1, 64, 1), PoiTypes.FARMER, 8, occupancy));
            return ((Compound) core.extras().orders.get("interests")).string("occupancy");
        }

        static void check(World world) {
            core.extras().answers.put("interests",
                    List.of(Compound.builder().put("name", "minecraft:farmer").put("pos", new int[] {3, 64, 3}).build()));
            try {
                same("", askedFor(world, PoiType.Occupancy.ANY));
                same("free", askedFor(world, PoiType.Occupancy.HAS_SPACE));
                same("taken", askedFor(world, PoiType.Occupancy.IS_OCCUPIED));
            } finally {
                core.extras().answers.remove("interests");
            }
        }
    }

    public static void datapacksNameTheirExperiments() {
        byte[] about = Texts.toBytes(Component.text("fast"));
        core.extras().packs = List.of(new PackInfo("vanilla", about, true, true, "", 0, List.of()),
                new PackInfo("file/carts", about, false, false, "", 2, List.of("minecraft:minecart_improvements", "my:own")));
        same(Set.of(), Bukkit.getDatapackManager().getPack("vanilla").getRequiredFeatures());
        same(Set.of(FeatureFlag.MINECART_IMPROVEMENTS), Bukkit.getDatapackManager().getPack("file/carts").getRequiredFeatures());
        core.extras().packs = List.of();
    }

    public static void clocksAreReadAndSet() {
        if (Arrays.stream(World.class.getMethods()).anyMatch(method -> method.getName().equals("getDefaultClock"))) {
            Clocks.check((HostWorld) world());
        }
    }

    /** Only for versions whose worlds have several clocks. */
    private static final class Clocks {
        private static final String FIELD = "clock:minecraft:overworld";
        private static final long NEW_MOON = 4 * 24000;

        static void check(HostWorld world) {
            WorldClock clock = WorldClocks.OVERWORLD;
            same(null, Bukkit.getWorld("world_nether").getDefaultClock());
            world.field("defaultClock", "minecraft:overworld");
            same(clock, world.getDefaultClock());
            world.field(FIELD, Compound.builder().put("ticks", 30000L).put("rate", 2.5F).put("paused", true).build());
            same(30000L, world.getFullTime(clock));
            same(2.5F, world.getClockRate(clock));
            holds(world.isClockPaused(clock), "it is paused");
            world.setFullTime(clock, 5);
            same(Compound.of("ticks", 5L), world.field(FIELD));
            world.setClockPaused(clock, false);
            same(Compound.of("paused", (byte) 0), world.field(FIELD));
            world.setClockRate(clock, 0.5F);
            same(Compound.of("rate", 0.5F), world.field(FIELD));
            fails(IllegalArgumentException.class, () -> world.setFullTime(clock, -1));
            fails(IllegalArgumentException.class, () -> world.setClockRate(clock, 0));
            fails(IllegalArgumentException.class, () -> world.setClockRate(clock, Float.NaN));
            HostWorld end = (HostWorld) Bukkit.getWorld(core.addWorld("minecraft:the_end", "world_the_end", 2).uuid());
            end.field("defaultClock", "minecraft:the_end");
            end.setFullTime(NEW_MOON);
            world.setFullTime(NEW_MOON);
            same(MoonPhase.NEW_MOON, world.getMoonPhase());
            same(MoonPhase.FULL_MOON, end.getMoonPhase());
            holds(Bukkit.unloadWorld(end, false), "unloaded");
        }
    }

    public static void ticketsMayBeGivenBackWithoutHavingAny() {
        holds(!world().removePluginChunkTicket(1, 2, Anybody.PLUGIN), "there was none");
        world().removePluginChunkTickets(Anybody.PLUGIN);
    }

    public static void blocksAreReadAndWritten() {
        Block block = world().getBlockAt(3, GROUND, 3);
        same(Material.GRASS_BLOCK, block.getType());
        same(Material.AIR, block.getRelative(BlockFace.UP).getType());
        block.setType(Material.OAK_LOG);
        same(Material.OAK_LOG, block.getType());
        same(MemoryCore.state(Material.OAK_LOG), core.blockAt(0, 3, GROUND, 3));
        block.setBlockData(Material.STONE.createBlockData());
        same(Material.STONE, world().getBlockData(3, GROUND, 3).getMaterial());
        same(block, block.getLocation().getBlock());
        same(BlockFace.NORTH, block.getFace(block.getRelative(BlockFace.NORTH)));
        same(GROUND, world().getHighestBlockYAt(3, 3));
        holds(block.getState().getType() == Material.STONE && !block.isEmpty() && !block.isLiquid(), "a stone");
        holds(block.breakNaturally() && block.isEmpty(), "broken");
    }

    /** The first read asks for the block, the second for its section, and all others for nothing. */
    public static void blocksAreReadFromACopy() {
        ticks(1);
        List<Integer> ops = core.record();
        for (int i = 0; i < 4096; i++) {
            same(i >> 8 == 15 ? Material.GRASS_BLOCK : Material.DIRT,
                    world().getType(320 + (i & 15), 48 + (i >> 8), 320 + (i >> 4 & 15)));
        }
        same(List.of(BLOCK_GET, BLOCK_SECTION), ops);
    }

    /** From the second one of a tick on, changes without physics wait for each other. Nobody may notice. */
    public static void manyChangesGoTogether() {
        ticks(1);
        World world = world();
        List<Integer> ops = core.record();
        for (int x = 0; x < 48; x++) {
            for (int z = 0; z < 48; z++) {
                for (int y = 96; y < 128; y++) {
                    world.getBlockAt(5000 + x, y, 5000 + z).setType((x + y + z) % 3 == 0 ? Material.SAND : Material.STONE, false);
                }
            }
        }
        for (int x = 0; x < 48; x++) {
            same((x + 96) % 3 == 0 ? Material.SAND : Material.STONE, world.getType(5000 + x, 96, 5000));
        }
        holds(ops.size() < 150, ops.size() + " ops for 73728 blocks");
        same(127, world.getHighestBlockYAt(5000, 5000)); // the next op sees all of them
        for (int x = 0; x < 48; x++) {
            for (int z = 0; z < 48; z++) {
                for (int y = 96; y < 128; y++) {
                    same(MemoryCore.state((x + y + z) % 3 == 0 ? Material.SAND : Material.STONE), core.blockAt(0, 5000 + x, y, 5000 + z));
                }
            }
        }
        List<Integer> later = core.record();
        for (int i = 0; i < 4096; i++) {
            world.getType(5008 + (i & 15) % 8, 96 + (i >> 8), 5008 + (i >> 4 & 15) % 8);
        }
        holds(later.size() <= 2, "a copy that was changed here is still good: " + later);
    }

    /** What an editor changed without physics can react later, together and behind the changes. */
    public static void reactionsFollowTheChanges() {
        HostWorld world = (HostWorld) world();
        int stone = MemoryCore.state(Material.STONE);
        core.reactions().clear();
        for (int i = 0; i < 100; i++) {
            int old = world.stateAt(6000 + i, 100, 6000);
            world.setState(6000 + i, 100, 6000, stone, false);
            Reactions.answer(world, 6000 + i, 100, 6000, old);
            if (i < 10) {
                Reactions.settle(world, 6000 + i, 100, 6000, old);
            }
        }
        same(0, core.reactions().size());
        world.getHighestBlockYAt(0, 0);
        same(100L, core.reactions().stream().filter(MemoryCore.Reaction::neighbours).count());
        same(10L, core.reactions().stream().filter(MemoryCore.Reaction::placed).count());
        holds(core.reactions().stream().allMatch(reaction -> reaction.old() == MemoryCore.state(Material.AIR)), "all were air");
    }

    /** A change makes a plugin look around, and only then something else happens as well. */
    public static void copiesMadeAmidAChangeAreOld() {
        ticks(1);
        Block first = world().getBlockAt(340, 50, 340);
        Block second = first.getRelative(1, 0, 0);
        same(Material.DIRT, first.getType());
        same(Material.DIRT, second.getType());
        core.amidTheNextChange(() -> {
            same(Material.STONE, first.getType());
            same(Material.DIRT, second.getType());
            core.setSilently(0, second.getX(), second.getY(), second.getZ(), MemoryCore.state(Material.SAND));
        });
        first.setType(Material.STONE);
        same(Material.STONE, first.getType());
        same(Material.SAND, second.getType());
    }

    /** What the server thread does before the core works again. */
    private static void handOver() {
        if (Bukkit.isPrimaryThread()) {
            Edits.flush();
        }
    }

    /** Changes come from plugins and from the core. Sections 16 chunks apart share a counter. */
    public static void copiesAreNeverOld() throws InterruptedException {
        Random random = new Random(20);
        Material[] materials = {Material.STONE, Material.DIRT, Material.SAND, Material.OAK_LOG, Material.AIR};
        Runnable mixed = () -> {
            for (int i = 0; i < 20_000; i++) {
                int x = random.nextInt(4) * 256 + random.nextInt(2);
                int y = 40 + random.nextInt(2);
                int state = MemoryCore.state(materials[random.nextInt(materials.length)]);
                switch (random.nextInt(4)) {
                    case 0 -> {
                        handOver();
                        core.setSilently(0, x, y, 1, state);
                    }
                    case 1 -> {
                        if (Bukkit.isPrimaryThread()) {
                            world().getBlockAt(x, y, 1).setType(materials[random.nextInt(materials.length)]);
                        }
                    }
                    default -> { }
                }
                int seen = MemoryCore.state(world().getType(x, y, 1));
                handOver();
                same(core.blockAt(0, x, y, 1), seen);
            }
        };
        mixed.run();
        elsewhere(mixed);
        mixed.run();
    }

    /** A copy that another thread has made must follow what this one does. */
    public static void writesReachTheCopiesOfOtherThreads() throws Exception {
        Block block = world().getBlockAt(600, 30, 600);
        CompletableFuture<Void> warm = new CompletableFuture<>();
        CompletableFuture<Void> written = new CompletableFuture<>();
        CompletableFuture<Material> seen = new CompletableFuture<>();
        Thread reader = new Thread(() -> {
            for (int i = 0; i < 3; i++) {
                block.getType();
            }
            warm.complete(null);
            written.join();
            seen.complete(block.getType());
        });
        reader.start();
        warm.get();
        block.setType(Material.SAND);
        written.complete(null);
        same(Material.SAND, seen.get());
    }

    public static void chunksComeAndGo() {
        World world = world();
        holds(!world.isChunkLoaded(70, 70), "nobody has been there");
        CompletableFuture<Chunk> arrives = world.getChunkAtAsync(70, 70);
        holds(!arrives.isDone(), "it takes a tick");
        ticks(1);
        Chunk chunk = arrives.join();
        holds(chunk.isLoaded() && List.of(world.getLoadedChunks()).contains(chunk), "loaded");
        same(1120, chunk.getBlock(0, 5, 0).getX());
        ChunkSnapshot before = chunk.getChunkSnapshot();
        chunk.getBlock(1, GROUND, 1).setType(Material.SAND);
        same(Material.GRASS_BLOCK, before.getBlockType(1, GROUND, 1));
        same(Material.SAND, chunk.getChunkSnapshot().getBlockType(1, GROUND, 1));
        same(GROUND, before.getHighestBlockYAt(1, 1));
        holds(chunk.unload(), "unloaded");
        ticks(1);
        holds(!chunk.isLoaded(), "gone");
        same(Material.SAND, chunk.getBlock(1, GROUND, 1).getType());
        holds(chunk.isLoaded(), "back");
        holds(chunk.unload(), "unloaded once more");
        ticks(1);
        same(chunk, world.getBlockAt(1120, 5, 1120).getChunk());
        holds(chunk.isLoaded(), "whoever asks for a chunk loads it, as on Paper");
    }

    /** In land that is loaded a plugin gets its own mistake back at once. */
    public static void whatFailsWhenChunksComeIsLogged() {
        List<Throwable> heard = new ArrayList<>();
        Handler ear = new Handler() {
            @Override
            public void publish(LogRecord line) {
                if (line.getThrown() != null) {
                    heard.add(line.getThrown());
                }
            }

            @Override
            public void flush() {}

            @Override
            public void close() {}
        };
        IllegalStateException one = new IllegalStateException("with one chunk");
        IllegalStateException many = new IllegalStateException("with many chunks");
        World world = world();
        Live.logger().addHandler(ear);
        try {
            world.getChunkAtAsync(80, 80, true, false, chunk -> {
                throw one;
            });
            world.getChunksAtAsync(81, 80, 81, 81, false, () -> {
                throw many;
            });
            ticks(1);
        } finally {
            Live.logger().removeHandler(ear);
        }
        same(List.of(one, many), heard);
        world.unloadChunk(80, 80);
        world.unloadChunk(81, 80);
        world.unloadChunk(81, 81);
        ticks(1);
    }

    /** Plugins that look at the packets of chunks ask about the neighbours of every one, while the packets of all players wait. */
    public static void whetherAChunkIsLoadedIsAskedOnce() throws Exception {
        World world = world();
        int before = core.askedForChunks();
        for (int i = 0; i < 100; i++) {
            holds(!world.isChunkLoaded(90, 91), "nobody has been there");
        }
        same(before + 1, core.askedForChunks());
        holds(world.loadChunk(90, 91, true) && world.isChunkLoaded(90, 91) && world.isChunkLoaded(90, 91), "it has come");
        same(before + 2, core.askedForChunks());
        holds(!world.isChunkLoaded(91, 90), "the one beside it has not");
        boolean[] seen = new boolean[1];
        elsewhere(() -> seen[0] = world.isChunkLoaded(90, 91) && world.isChunkLoaded(90, 91));
        holds(seen[0], "another thread sees it");
        same(before + 3, core.askedForChunks());
        holds(world.unloadChunk(90, 91), "unloaded");
        ticks(1);
        holds(!world.isChunkLoaded(90, 91) && !world.isChunkLoaded(90, 91), "gone");
        same(before + 4, core.askedForChunks());
    }

    /** All objects of a chunk or world look at the same container. */
    public static void dataOfPluginsStaysWithItsPlace() {
        NamespacedKey key = new NamespacedKey("rules", "mark");
        world().getChunkAt(1, 1).getPersistentDataContainer().set(key, PersistentDataType.STRING, "here");
        same("here", world().getChunkAt(1, 1).getPersistentDataContainer().get(key, PersistentDataType.STRING));
        holds(!world().getChunkAt(1, 2).getPersistentDataContainer().has(key), "another chunk");
        PersistentDataContainer one = world().getChunkAt(1, 1).getPersistentDataContainer();
        PersistentDataContainer other = world().getChunkAt(1, 1).getPersistentDataContainer();
        NamespacedKey second = new NamespacedKey("rules", "second");
        one.set(key, PersistentDataType.STRING, "changed");
        other.set(second, PersistentDataType.STRING, "added");
        same(Set.of(key, second), world().getChunkAt(1, 1).getPersistentDataContainer().getKeys());
        same("changed", other.get(key, PersistentDataType.STRING));
        world().getPersistentDataContainer().set(key, PersistentDataType.INTEGER, 7);
        same(7, Bukkit.getWorld("world").getPersistentDataContainer().get(key, PersistentDataType.INTEGER));
    }

    public static void worldsHaveSettings() {
        World world = world();
        same("world", world.getName());
        same(World.Environment.NORMAL, world.getEnvironment());
        same(-64, world.getMinHeight());
        same(320, world.getMaxHeight());
        same(world, Bukkit.getWorld(world.getUID()));
        world.setTime(18000);
        same(18000L, world.getTime());
        ((HostWorld) world).field("darkness", 11);
        ticks(1);
        holds(!world.isDayTime(), "night");
        ((HostWorld) world).field("darkness", 3); // as in rain at noon
        ticks(1);
        holds(world.isDayTime(), "day");
        ((HostWorld) world).field("darkness", 0);
        ticks(1);
        world.setDifficulty(Difficulty.HARD);
        same(Difficulty.HARD, world.getDifficulty());
        world.setGameRule(GameRule.KEEP_INVENTORY, false);
        same(false, world.getGameRuleValue(GameRule.KEEP_INVENTORY));
        world.setStorm(true);
        holds(world.hasStorm(), "rain");
        world.setSpawnLocation(new Location(world, 5, 70, 6));
        same(new Location(world, 5.5, 70, 6.5).toBlockLocation(), world.getSpawnLocation().toBlockLocation());
        world.getWorldBorder().setSize(100);
        same(100.0, world.getWorldBorder().getSize());
        holds(!world.getWorldBorder().isInside(new Location(world, 80, 64, 0)), "outside");
        world.getWorldBorder().reset();
    }

    public static void rulesHaveNumbers() {
        needsPack();
        world().setGameRule(GameRule.SPAWN_RADIUS, 3);
        same(3, world().getGameRuleValue(GameRule.SPAWN_RADIUS));
        same(16, Bukkit.getSpawnRadius()); // is about building
    }

    public static void rulesOfExperimentsAreLeftOut() {
        for (GameRule<?> rule : GameRule.values()) {
            same(rule.getKey().toString(), rule.getName());
            same(rule, GameRule.getByName(rule.getName()));
            boolean listed = List.of(world().getGameRules()).contains(rule.getKey().getKey());
            boolean experiment = rule.getKey().toString().equals(MemoryCore.EXPERIMENT);
            same(!experiment, listed);
            if (experiment) {
                fails(IllegalArgumentException.class, () -> world().getGameRuleValue(rule));
                holds(!world().setGameRuleValue(rule.getName(), "3"), "there is nothing to set");
            }
        }
    }

    public static void raysHitBlocks() {
        RayTraceResult hit = world().rayTraceBlocks(new Location(world(), 40.5, 80, 40.5), new Vector(0, -1, 0), 60,
                FluidCollisionMode.NEVER);
        same(world().getBlockAt(40, GROUND, 40), hit.getHitBlock());
        same(BlockFace.UP, hit.getHitBlockFace());
        same(null, world().rayTraceBlocks(new Location(world(), 40.5, 80, 40.5), new Vector(0, 1, 0), 10));
    }

    public static void soundsAndParticlesGoOut() {
        int before = core.sent().size();
        world().playSound(new Location(world(), 1, 2, 3), Sound.BLOCK_ANVIL_LAND, 1, 1);
        world().spawnParticle(Particle.FLAME, new Location(world(), 1, 2, 3), 5);
        world().spawnParticle(Particle.DUST, new Location(world(), 1, 2, 3), 1,
                new Particle.DustOptions(org.bukkit.Color.RED, 1));
        same(3, core.sent().size() - before);
        same("sound minecraft:block.anvil.land at 1.0 2.0 3.0", core.sent().get(before));
        fails(IllegalArgumentException.class, () -> world().spawnParticle(Particle.FLAME, 0, 0, 0, 1, "nonsense"));
    }

    public static void worldsAreMadeAndGiven() {
        World made = new WorldCreator("extra").type(org.bukkit.WorldType.FLAT).createWorld();
        same("world extra is flat", core.sent().getLast());
        same(made, Bukkit.getWorld("extra"));
        same(made, Bukkit.createWorld(new WorldCreator("extra")));
        Block held = made.getBlockAt(0, GROUND, 0);
        same(Material.GRASS_BLOCK, held.getType());
        Cow cow = made.spawn(new Location(made, 1, GROUND + 1, 1), Cow.class);
        core.unload(cow.getEntityId());
        holds(Bukkit.unloadWorld(made, false), "unloaded");
        same(null, Bukkit.getWorld("extra"));
        same(made, cow.getWorld());
        same(made, cow.getLocation().getWorld());
        same(made, cow.getLocation(new Location(null, 0, 0, 0)).getWorld());
        fails(IllegalStateException.class, held::getType);
    }

    public static void worldsGetWhatTheirCreatorWants() {
        World bare = new WorldCreator("bare").generateStructures(false).createWorld();
        same("world bare is normal without structures", core.sent().getLast());
        World rich = new WorldCreator("rich").bonusChest(true).createWorld();
        same("world rich is normal with a chest", core.sent().getLast());
        World deadly = new WorldCreator("deadly").hardcore(true).createWorld();
        same("world deadly is normal and hardcore", core.sent().getLast());
        for (World made : List.of(bare, rich, deadly)) {
            holds(Bukkit.unloadWorld(made, false), "unloaded");
        }
    }

    /** The first of the versions has no such wish. */
    public static void creatorsChooseTheSpawnBeforeGenerators() {
        if (Stream.of(WorldCreator.class.getMethods()).noneMatch(method -> method.getName().equals("forcedSpawnPosition"))) {
            return;
        }
        List<World> asked = new ArrayList<>();
        ChunkGenerator generator = new ChunkGenerator() {
            @Override
            public Location getFixedSpawnLocation(World world, Random random) {
                asked.add(world);
                return new Location(world, 1, 2, 3);
            }
        };
        World made = new WorldCreator("chosen").generator(generator).forcedSpawnPosition(Position.fine(-3.5, 70, 8.25), 90, 10)
                .createWorld();
        holds(core.sent().contains("world chosen is plugin at -4.0 70.0 8.0 90.0 10.0"), core.sent().getLast());
        same(List.of(), asked);
        World usual = new WorldCreator("usual").generator(generator).forcedSpawnPosition(Position.BLOCK_ZERO, 0, 0)
                .clearForcedSpawnPosition().createWorld();
        same(List.of(usual), asked);
        holds(Bukkit.unloadWorld(made, false) && Bukkit.unloadWorld(usual, false), "unloaded");
    }

    public static void theDeadComeBackWhereAPluginWants() {
        same(world(), Bukkit.getServer().getRespawnWorld());
        World nether = Bukkit.getWorld("world_nether");
        Bukkit.getServer().setRespawnWorld(nether);
        same(nether, Bukkit.getServer().getRespawnWorld());
        Bukkit.getServer().setRespawnWorld(world());
        same(world(), Bukkit.getServer().getRespawnWorld());
        fails(IllegalArgumentException.class, () -> Bukkit.getServer().setRespawnWorld(null));
    }

    public static void theServerSaysWhenWorldsAreAtWork() {
        holds(!Bukkit.isTickingWorlds(), "nothing happens in the worlds");
        Live.core().serverSet("ticking", gopher.value.nbt.NbtWriter.network((byte) 1));
        holds(Bukkit.isTickingWorlds(), "something does now");
        Live.core().serverSet("ticking", gopher.value.nbt.NbtWriter.network((byte) 0));
    }

    /** Plugins often keep a world or its blocks. On Paper, too, they go on answering. */
    public static void aClosedWorldAnswersLikeAnEmptyOne() {
        World closed = new WorldCreator("closed").type(org.bukkit.WorldType.FLAT).createWorld();
        Block held = closed.getBlockAt(3, GROUND, 3);
        Location place = held.getLocation();
        holds(Bukkit.unloadWorld(closed, false), "unloaded");
        held.setType(Material.STONE);
        held.setType(Material.STONE, false);
        closed.setBlockData(3, GROUND, 3, Material.STONE.createBlockData());
        same(Biome.PLAINS, held.getBiome());
        same(Biome.PLAINS, closed.getBiome(3, 1000, 3));
        same("15 15 0", held.getLightLevel() + " " + held.getLightFromSky() + " " + held.getLightFromBlocks());
        same(closed.getMinHeight() - 1, closed.getHighestBlockYAt(3, 3));
        same(List.of(), closed.getRaids());
        same(null, closed.getEnderDragonBattle());
        int others = world().getEntities().size();
        List<Cow> changed = new ArrayList<>();
        Cow cow = closed.spawn(place, Cow.class, made -> {
            changed.add(made);
            same(Compound.EMPTY, ((HostEntity) made).field("varied")); // for that the core would load land of an open world
        });
        same(List.of(cow), changed);
        holds(!cow.isValid() && !closed.spawn(place, Cow.class).isValid(), "a cow is nowhere");
        holds(!closed.dropItem(place, new ItemStack(Material.STONE)).isValid(), "a stone is nowhere");
        same(others, world().getEntities().size());
    }

    /** Arenas come and go, and plugins mark each block that somebody places there. */
    public static void metadataOfBlocksGoesWithTheirWorld() throws InterruptedException {
        WeakReference<World> arena = arenaWithMarks();
        for (int i = 0; i < 200 && arena.get() != null; i++) {
            System.gc();
            Thread.sleep(10);
            ticks(1);
        }
        holds(arena.get() == null, "a closed world stays for ever");
    }

    private static WeakReference<World> arenaWithMarks() {
        World arena = new WorldCreator("arena").type(org.bukkit.WorldType.FLAT).createWorld();
        Block placed = arena.getBlockAt(3, GROUND, 3);
        placed.setMetadata("placed", new FixedMetadataValue(Anybody.PLUGIN, arena));
        holds(arena.getBlockAt(3, GROUND, 3).hasMetadata("placed"), "another look at the same block");
        holds(!arena.getBlockAt(3, GROUND, 4).hasMetadata("placed"), "the block beside it");
        holds(!world().getBlockAt(3, GROUND, 3).hasMetadata("placed"), "the same place in another world");
        holds(Bukkit.unloadWorld(arena, false), "unloaded");
        same(arena, placed.getMetadata("placed").getFirst().value());
        return new WeakReference<>(arena);
    }

    /** No plugin listens to the end of this one. */
    public static void raidsAreForgottenWhenTheyEnd() {
        Compound about = Compound.of("id", 7).with("status", "ongoing").with("center", new int[] {4, 100, 4});
        HostWorld world = (HostWorld) world();
        world.field("raids", List.of(about));
        Raid raid = world.getRaids().getFirst();
        holds(world.getRaids().getFirst() == raid, "it is another one at each look");
        world.field("raids", List.of());
        core.fire(Events.RaidEnds.NUMBER, out -> {
            out.i32(world.id());
            out.bytes(NbtWriter.network(about));
            out.str("FINISHED");
        });
        HostRaid next = HostRaid.of(world, about);
        HostRaid.forget(next);
        holds(next != raid, "the host still has the raid that is over");
    }

    /** Plugins take things out of the lists they get. */
    public static void listsBelongToWhoAsks() {
        Location place = new Location(world(), 300, 64, 300);
        world().spawn(place, Cow.class);
        world().getLivingEntities().clear();
        world().getEntitiesByClass(Cow.class).clear();
        world().getEntitiesByClasses(Cow.class).clear();
        world().getEntities().clear();
        world().getPlayers().clear();
        world().getNearbyEntities(place, 1, 1, 1).clear();
        world().getBlockAt(300, GROUND, 300).getDrops().clear();
        same(1, world().getNearbyEntities(place, 1, 1, 1).size());
    }

    public static void boxesFindEntities() {
        Location place = new Location(world(), 200, 64, 200);
        core.spawn("pig", new gopher.gen.Loc(0, 200, 64, 200, 0, 0));
        same(1, world().getNearbyEntities(BoundingBox.of(place, 2, 2, 2)).size());
        same(0, world().getNearbyEntities(BoundingBox.of(place, 2, 2, 2), entity -> entity.isDead()).size());
        same(1, world().getNearbyEntities(place, 3, 3, 3).size());
        same(0, world().getNearbyEntities(place.clone().add(50, 0, 0), 3, 3, 3).size());
    }

    /** LiveTest has written the file. */
    public static void theServerRepeatsItsSettings() {
        LiveServer server = (LiveServer) Bukkit.getServer();
        same(5000, server.getMaxWorldSize());
        same(List.of("vanilla", "my pack"), server.getInitialEnabledPacks());
        same(List.of("other"), server.getInitialDisabledPacks());
        same("admin@example.org", server.getContact());
    }
}
