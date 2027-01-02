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
import java.util.Arrays;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.stream.IntStream;
import org.bukkit.Bukkit;
import org.bukkit.ChunkSnapshot;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.block.Biome;
import org.bukkit.block.Block;
import org.bukkit.event.EventHandler;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.event.block.BlockPhysicsEvent;

/** What the host knows when it sees the memory in which the core has its worlds. The core in these tests writes nothing into it. */
final class SharedChecks {
    private static final int AT = 320;
    private static final int OTHER = 20;
    private static final int SET = 200;
    private static final int EDIT = 490;
    private static final List<Integer> QUESTIONS = List.of(110, 111, 112, 113, 114, 212);

    private SharedChecks() {}

    private static HostWorld here() {
        return (HostWorld) world();
    }

    private static int asked() {
        Map<Integer, Integer> uses = core.uses();
        return QUESTIONS.stream().mapToInt(op -> uses.getOrDefault(op, 0)).sum();
    }

    private static char number(Material kind) {
        Block block = here().getBlockAt(-900, 70, -900);
        block.setType(kind);
        return (char) here().stateAt(-900, 70, -900);
    }

    /** One chunk that is not as the core says, so that everybody can see from where an answer is. */
    private static SharedMemory.Chunk shown(SharedMemory memory, int x) {
        SharedMemory.Chunk chunk = memory.chunk(here().id(), x >> 4, AT >> 4, -5, 26);
        SharedMemory.show(Live.region(), memory);
        return chunk;
    }

    private static void hide() {
        SharedMemory.show(Live.region(), null);
    }

    public static void blocksBiomesAndLightAreSeenWithoutAsking() {
        char[] states = new char[Sections.VOLUME];
        Arrays.fill(states, number(Material.DIRT));
        states[Sections.index(3, 5, 7)] = number(Material.STONE);
        char[] biomes = new char[64];
        int desert = Registries.BIOMES.of(Biome.DESERT);
        biomes[0] = (char) desert;
        byte[] light = new byte[Sections.VOLUME];
        light[Sections.index(3, 5, 7)] = (byte) 0xC5;
        try {
            SharedMemory.Chunk chunk = shown(new SharedMemory(8), AT);
            chunk.states(1, WorldLayout.FOUR_BIT, states);
            chunk.biomes(1, WorldLayout.BIOME_NOISE, biomes);
            chunk.light(1, light);
            int before = asked();
            Block block = here().getBlockAt(AT + 3, 16 + 5, AT + 7);
            same(Material.STONE, block.getType());
            same(Material.DIRT, here().getType(AT + 3, 16 + 6, AT + 7));
            same(Biome.DESERT, here().getBiome(AT, 16, AT));
            holds(here().getBiome(AT + 4, 16, AT) != Biome.DESERT, "only one corner is a desert");
            same((byte) 12, block.getLightFromSky());
            same((byte) 5, block.getLightFromBlocks());
            same((byte) 12, block.getLightLevel());
            same((byte) 0, here().getBlockAt(AT, 16, AT).getLightLevel());
            here().field("darkness", 4);
            same((byte) 12, block.getLightLevel()); // until the next tick
            ticks(1);
            same((byte) 8, block.getLightLevel());
            same((byte) 12, block.getLightFromSky());
            here().field("darkness", 11);
            ticks(1);
            same((byte) 5, block.getLightLevel());
            same((byte) 12, block.getLightFromSky());
            same((byte) 5, block.getLightFromBlocks());
            here().field("darkness", 0);
            ticks(1);
            holds(here().isChunkLoaded(AT >> 4, AT >> 4), "the chunk is loaded");
            ChunkSnapshot snapshot = here().getChunkAt(AT >> 4, AT >> 4, false).getChunkSnapshot(true, true, false);
            same(Material.STONE, snapshot.getBlockType(3, 16 + 5, 7));
            same(Material.DIRT, snapshot.getBlockType(4, 16 + 5, 7));
            same(Biome.DESERT, snapshot.getBiome(3, 16 + 3, 3));
            same(12, snapshot.getBlockSkyLight(3, 16 + 5, 7));
            same(5, snapshot.getBlockEmittedLight(3, 16 + 5, 7));
            same(before, asked());
        } finally {
            hide();
        }
    }

    public static void aSectionThatIsReadALotIsCopiedUntilItChanges() {
        char dirt = number(Material.DIRT);
        char stone = number(Material.STONE);
        int x = AT + 16;
        try {
            SharedMemory.Chunk chunk = shown(new SharedMemory(8), x);
            chunk.states(1, WorldLayout.UNIFORM, dirt);
            int before = asked();
            same(Material.DIRT, here().getType(x, 16, AT));
            chunk.states(1, WorldLayout.UNIFORM, stone);
            same(Material.STONE, here().getType(x, 16, AT));
            for (int i = 0; i < Sections.VOLUME; i++) {
                same(Material.STONE, here().getType(x + (i & 15), 16 + (i >> 8), AT + (i >> 4 & 15)));
            }
            chunk.states(1, WorldLayout.UNIFORM, dirt); // which the core would have counted
            same(Material.STONE, here().getType(x, 16, AT));
            TestRegion.touch(Live.region(), here().id(), x >> 4, 1, AT >> 4);
            same(Material.DIRT, here().getType(x, 16, AT));
            same(before, asked());
        } finally {
            hide();
        }
    }

    public static void whatIsNotInTheMemoryIsAskedFor() {
        int x = AT + 32;
        try {
            SharedMemory.Chunk chunk = shown(new SharedMemory(8), x);
            chunk.states(3, WorldLayout.UNIFORM, number(Material.STONE));
            ticks(1);
            int before = asked();
            same(Material.GRASS_BLOCK, here().getType(x + OTHER, 63, AT));
            holds(asked() > before, "another chunk is not in the memory");
            same(Material.STONE, here().getType(x, 63, AT));
            chunk.leave();
            before = asked();
            same(Material.GRASS_BLOCK, here().getType(x, 63, AT));
            same(Material.GRASS_BLOCK, here().getChunkAt(x >> 4, AT >> 4).getChunkSnapshot().getBlockType(0, 63, 0));
            holds(asked() > before, "the chunk is no longer in the memory");
            before = asked();
            here().getBiome(x, 63, AT);
            here().getBlockAt(x, 63, AT).getLightLevel();
            same(before + 2, asked());
        } finally {
            hide();
        }
    }

    /** The ops from now on, without what still waits from before. */
    private static List<Integer> record() {
        Edits.flush();
        return core.record();
    }

    private static List<Integer> changes(List<Integer> ops) {
        return ops.stream().filter(op -> op == SET || op == EDIT).toList();
    }

    /** For an edit the core takes up a whole section, which does not pay for single blocks. */
    public static void fewChangesGoOneByOne() {
        World world = world();
        int x = 7200;
        ticks(1);
        List<Integer> ops = record();
        for (int round = 1; round <= 3; round++) {
            for (int i = 3 * round - 3; i < 3 * round; i++) {
                world.getBlockAt(x + i, 96, 0).setType(Material.STONE, false);
            }
            same(96, world.getHighestBlockYAt(x + 3 * round - 1, 0)); // the next op sees all of them
            for (int i = 0; i < 16; i++) {
                same(i < 3 * round ? Material.STONE : Material.AIR, world.getType(x + i, 96, 0));
            }
        }
        same(Collections.nCopies(9, SET), changes(ops));
    }

    /** Blocks with physics that nobody notices go together. What they are is right at once, here and in every other thread. */
    public static void physicsThatNobodyNoticesWaits() {
        int x = AT + 64;
        int z = AT + 8;
        try {
            SharedMemory.Chunk chunk = shown(new SharedMemory(8), x);
            chunk.states(1, WorldLayout.UNIFORM, number(Material.DIRT));
            ticks(1);
            here().getBlockAt(x + 1, 30, z).setType(Material.STONE); // the first one of a tick goes alone, because it fails where it has to
            List<Integer> ops = record();
            for (int i = 2; i < 12; i++) {
                Block block = here().getBlockAt(x + i, 20, z);
                block.setType(Material.STONE);
                same(Material.STONE, block.getType());
                same(Material.STONE, CompletableFuture.supplyAsync(block::getType).join());
                same(Material.DIRT, CompletableFuture.supplyAsync(() -> here().getType(block.getX(), 21, z)).join());
            }
            same(List.of(), changes(ops));
            here().getBlockAt(x + 5, 20, z).setType(Material.SAND); // which does something itself
            same(List.of(EDIT, SET), changes(ops));
        } finally {
            hide();
        }
    }

    /** On Windows nobody sees the memory of the core. Then whole sections are fetched as soon as many blocks change there, and no chunk is loaded for a look at it. */
    public static void physicsWaitsWithoutTheMemoryToo() {
        int x = 7040;
        World world = here();
        world.getChunkAt(x >> 4, 0).load();
        ticks(1);
        List<Integer> ops = record();
        for (int i = 0; i < 16 * 16 * 16; i++) {
            Block block = world.getBlockAt(x + (i & 15), 96 + (i >> 8), i >> 4 & 15);
            block.setType(Material.STONE);
            same(Material.STONE, block.getType());
        }
        long alone = ops.stream().filter(op -> op == SET).count();
        holds(alone < 16 * 16 * 4 + 100, alone + " changes went to the core one by one");
        holds(!world.isChunkLoaded((x >> 4) - 1, 0), "a look at a neighbour loads no chunk");
        for (int i = 0; i < 16 * 16 * 16; i++) {
            same(MemoryCore.state(Material.STONE), core.blockAt(here().id(), x + (i & 15), 96 + (i >> 8), i >> 4 & 15));
        }
    }

    /** Looks at the neighbours of a large field do not push out what waits there, which would send all of it at the end of each row. */
    public static void neighboursDoNotPushOutWhatWaits() {
        World world = world();
        ticks(1);
        List<Integer> ops = record();
        for (int x = -64; x < 64; x++) {
            for (int y = 96; y < 100; y++) {
                for (int z = -64; z < 64; z++) {
                    world.getBlockAt(x, y, z).setType(Material.GLASS);
                }
            }
        }
        Edits.flush();
        long edits = ops.stream().filter(op -> op == EDIT).count();
        holds(edits < 128, edits + " edits for a field of 128 rows in each of 4 layers");
        same(MemoryCore.state(Material.GLASS), core.blockAt(here().id(), 63, 99, 63));
        for (int x = -64; x < 64; x++) { // others look down from the sky
            for (int z = -64; z < 64; z++) {
                for (int y = 96; y < 100; y++) {
                    world.getBlockAt(x, y, z).setType(Material.AIR, false);
                }
            }
        }
    }

    /** What is next to a change may answer, and so may plugins. Then the core has to do all of it at once. */
    public static void physicsThatSomebodyNoticesGoesToTheCore() {
        int x = AT + 160;
        int z = AT + 8;
        Listener listener = new Listener() {
            @EventHandler
            public void on(BlockPhysicsEvent event) {}
        };
        try {
            SharedMemory.Chunk chunk = shown(new SharedMemory(8), x);
            char[] states = new char[Sections.VOLUME];
            Arrays.fill(states, number(Material.DIRT));
            states[Sections.index(5, 4, 8)] = number(Material.OAK_FENCE);
            chunk.states(1, WorldLayout.FOUR_BIT, states);
            ticks(1);
            Block[] near = {here().getBlockAt(x + 4, 20, z), here().getBlockAt(x + 6, 20, z), here().getBlockAt(x + 5, 19, z), here().getBlockAt(x + 5, 21, z),
                here().getBlockAt(x + 5, 20, z - 1), here().getBlockAt(x + 5, 20, z + 1), here().getBlockAt(x + 15, 20, z)};
            List<Integer> ops = record();
            for (Block block : near) { // the last one is beside a chunk that is not in the memory
                block.setType(Material.STONE);
            }
            same(Collections.nCopies(near.length, SET), changes(ops));
            Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
            List<Integer> heard = record();
            for (int i = 0; i < 4; i++) {
                here().getBlockAt(x + 9, 24 + i, z).setType(Material.STONE);
            }
            same(Collections.nCopies(4, SET), changes(heard));
            HandlerList.unregisterAll(listener);
            List<Integer> unheard = record();
            for (int i = 0; i < 4; i++) {
                here().getBlockAt(x + 11, 24 + i, z).setType(Material.STONE);
            }
            same(List.of(SET), changes(unheard)); // the first one
        } finally {
            HandlerList.unregisterAll(listener);
            hide();
        }
    }

    /** Copies of whole sections are made of what the core has, so it first has to get what waits here. */
    public static void changesThatWaitAreSentBeforeTheMemoryIsCopied() {
        int x = AT + 48;
        try {
            shown(new SharedMemory(8), x).states(1, WorldLayout.UNIFORM, number(Material.DIRT));
            ticks(1);
            int sent = core.uses().getOrDefault(EDIT, 0);
            IntStream.range(0, 12).forEach(i -> here().getBlockAt(x + i, 16, AT).setType(Material.STONE, false));
            same(Material.STONE, here().getType(x + 11, 16, AT));
            same(Material.DIRT, here().getType(x + 12, 16, AT));
            same(sent, core.uses().getOrDefault(EDIT, 0));
            int before = asked();
            Sections.states(here().id(), x >> 4, 1, AT >> 4);
            same(sent + 1, core.uses().getOrDefault(EDIT, 0));
            same(before, asked());
        } finally {
            hide();
        }
    }
}
