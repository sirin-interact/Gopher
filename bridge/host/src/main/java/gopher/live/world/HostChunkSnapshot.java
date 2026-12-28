package gopher.live.world;

import gopher.boot.HostContext;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.value.Values;
import gopher.value.block.BlockForms;
import java.util.Arrays;
import net.kyori.adventure.key.Key;
import org.bukkit.ChunkSnapshot;
import org.bukkit.Material;
import org.bukkit.block.Biome;
import org.bukkit.block.data.BlockData;

/** The blocks of a chunk as they were at one moment. Any thread may read it. */
public abstract class HostChunkSnapshot implements ChunkSnapshot {
    static final String CLASS = "org.bukkit.craftbukkit.CraftChunkSnapshot";
    private static final int WIDTH = 16;
    private static final int BIOME_CELLS = 64;

    private int x;
    private int z;
    private int minY;
    private int maxY;
    private String worldName;
    private Key worldKey;
    private long fullTime;
    private char[][] sections;
    private char[][] biomes;
    private byte[][] light;

    static HostChunkSnapshot of(HostWorld world, int x, int z, boolean withBiomes, boolean withLight) {
        HostChunkSnapshot snapshot = HostContext.current().synthesizer().create(CLASS);
        snapshot.fill(world, x, z, withBiomes, withLight);
        return snapshot;
    }

    /** Air, with the biomes that would be there. */
    static HostChunkSnapshot empty(HostWorld world, int x, int z, boolean withBiomes) {
        HostChunkSnapshot snapshot = HostContext.current().synthesizer().create(CLASS);
        snapshot.describe(world, x, z);
        Arrays.fill(snapshot.sections, new char[] {(char) BlockForms.stateOf(BlockForms.of(Material.AIR))});
        if (withBiomes) {
            snapshot.biomes = new char[snapshot.sections.length][];
            for (int i = 0; i < snapshot.biomes.length; i++) {
                snapshot.biomes[i] = Sections.chars(Live.core().blockBiomes(world.id(), x, (snapshot.minY >> 4) + i, z));
            }
        }
        return snapshot;
    }

    private void describe(HostWorld world, int chunkX, int chunkZ) {
        x = chunkX;
        z = chunkZ;
        minY = world.getMinHeight();
        maxY = world.getMaxHeight();
        worldName = world.getName();
        worldKey = world.key();
        fullTime = world.getFullTime();
        sections = new char[maxY - minY >> 4][];
    }

    private void fill(HostWorld world, int chunkX, int chunkZ, boolean withBiomes, boolean withLight) {
        describe(world, chunkX, chunkZ);
        if (withBiomes) {
            biomes = new char[sections.length][];
        }
        if (withLight) {
            light = new byte[sections.length][];
        }
        for (int i = 0; i < sections.length; i++) {
            int y = (minY >> 4) + i;
            sections[i] = SectionCache.copy(world.id(), x, y, z);
            if (withBiomes) {
                biomes[i] = Sections.chars(Live.core().blockBiomes(world.id(), x, y, z));
            }
            if (withLight) {
                light[i] = Live.core().blockLight(world.id(), x, y, z);
            }
        }
    }

    private int state(int blockX, int y, int blockZ) {
        if (blockX < 0 || blockX >= WIDTH || blockZ < 0 || blockZ >= WIDTH || y < minY || y >= maxY) {
            throw new IllegalArgumentException("no block of a chunk is at " + blockX + ", " + y + ", " + blockZ);
        }
        char[] section = sections[y - minY >> 4];
        return section[section.length == 1 ? 0 : Sections.index(blockX, y, blockZ)];
    }

    @Override
    public int getX() {
        return x;
    }

    @Override
    public int getZ() {
        return z;
    }

    @Override
    public String getWorldName() {
        return worldName;
    }

    @Override
    public Key getWorldKey() {
        return worldKey;
    }

    @Override
    public long getCaptureFullTime() {
        return fullTime;
    }

    @Override
    public Material getBlockType(int blockX, int y, int blockZ) {
        return Values.current().blocks().ofState(state(blockX, y, blockZ)).material();
    }

    @Override
    public BlockData getBlockData(int blockX, int y, int blockZ) {
        return BlockForms.of(state(blockX, y, blockZ));
    }

    @Override
    public int getData(int blockX, int y, int blockZ) {
        return OldData.of(getBlockData(blockX, y, blockZ));
    }

    private int light(int blockX, int y, int blockZ) {
        if (light == null) {
            throw new IllegalStateException("this snapshot was made without light");
        }
        byte[] section = light[y - minY >> 4];
        return section[section.length == 1 ? 0 : Sections.index(blockX, y, blockZ)] & 0xFF;
    }

    @Override
    public int getBlockSkyLight(int blockX, int y, int blockZ) {
        return light(blockX, y, blockZ) >> 4;
    }

    @Override
    public int getBlockEmittedLight(int blockX, int y, int blockZ) {
        return light(blockX, y, blockZ) & 15;
    }

    @Override
    public int getHighestBlockYAt(int blockX, int blockZ) {
        for (int y = maxY - 1; y >= minY; y--) {
            if (!getBlockType(blockX, y, blockZ).isAir()) {
                return y;
            }
        }
        return minY - 1;
    }

    @Override
    public Biome getBiome(int blockX, int blockZ) {
        return getBiome(blockX, minY, blockZ);
    }

    @Override
    public Biome getBiome(int blockX, int y, int blockZ) {
        if (biomes == null) {
            throw new IllegalStateException("this snapshot was made without biomes");
        }
        char[] section = biomes[y - minY >> 4];
        int cell = switch (section.length) {
            case 1 -> 0;
            case BIOME_CELLS -> (y & 15) >> 2 << 4 | blockZ >> 2 << 2 | blockX >> 2;
            default -> Sections.index(blockX, y, blockZ);
        };
        return Registries.BIOMES.get(section[cell]);
    }

    @Override
    public double getRawBiomeTemperature(int blockX, int blockZ) {
        return getRawBiomeTemperature(blockX, minY, blockZ);
    }

    @Override
    public double getRawBiomeTemperature(int blockX, int y, int blockZ) {
        return Weathers.temperature(getBiome(blockX, y, blockZ));
    }

    @Override
    public boolean isSectionEmpty(int section) {
        for (char state : sections[section]) {
            if (!Values.current().blocks().ofState(state).material().isAir()) {
                return false;
            }
        }
        return true;
    }

    @Override
    public boolean contains(BlockData block) {
        int wanted = BlockForms.stateOf(block);
        for (char[] section : sections) {
            for (char state : section) {
                if (state == wanted) {
                    return true;
                }
            }
        }
        return false;
    }

    @Override
    public boolean contains(Biome biome) {
        if (biomes == null) {
            throw new IllegalStateException("this snapshot was made without biomes");
        }
        int wanted = Registries.BIOMES.of(biome);
        for (char[] section : biomes) {
            for (char cell : section) {
                if (cell == wanted) {
                    return true;
                }
            }
        }
        return false;
    }
}
