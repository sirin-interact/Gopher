package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.holds;
import static gopher.value.Check.same;

import gopher.gen.WorldLayout;
import gopher.link.SharedMemory;
import gopher.link.TestRegion;
import gopher.live.world.HostWorld;
import gopher.live.world.Sections;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.stream.Stream;
import org.bukkit.ChunkSnapshot;
import org.bukkit.Material;
import org.bukkit.block.Biome;
import org.bukkit.block.Block;

/** What the host knows when it sees the memory in which the core has its worlds. The core in these tests writes nothing into it. */
final class SharedChecks {
    private static final int AT = 320;
    private static final int OTHER = 20;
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

    /** Copies of whole sections are made of what the core has, so it first has to get what waits here. */
    public static void changesThatWaitAreSentBeforeTheMemoryIsCopied() {
        int x = AT + 48;
        try {
            shown(new SharedMemory(8), x).states(1, WorldLayout.UNIFORM, number(Material.DIRT));
            ticks(1);
            int sent = core.uses().getOrDefault(EDIT, 0);
            Stream.of(0, 1, 2).forEach(i -> here().getBlockAt(x + i, 16, AT).setType(Material.STONE, false));
            same(Material.STONE, here().getType(x + 2, 16, AT));
            same(Material.DIRT, here().getType(x + 3, 16, AT));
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
