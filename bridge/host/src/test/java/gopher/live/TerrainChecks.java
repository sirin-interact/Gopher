package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.same;

import gopher.gen.Err;
import gopher.gen.Events;
import gopher.gen.NewChunk;
import gopher.gen.OpException;
import gopher.live.core.MemoryCore;
import gopher.live.terrain.Terrains;
import gopher.live.world.HostWorld;
import gopher.live.world.Sections;
import gopher.live.world.Worlds;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtWriter;
import io.papermc.paper.block.fluid.FluidData;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.Random;
import java.util.function.BiFunction;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.HeightMap;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.WorldCreator;
import org.bukkit.block.Biome;
import org.bukkit.block.BlockState;
import org.bukkit.block.Chest;
import org.bukkit.block.data.BlockData;
import org.bukkit.entity.Cow;
import org.bukkit.entity.EntityType;
import org.bukkit.generator.BiomeProvider;
import org.bukkit.generator.BlockPopulator;
import org.bukkit.generator.ChunkGenerator;
import org.bukkit.generator.LimitedRegion;
import org.bukkit.generator.WorldInfo;
import org.bukkit.util.BoundingBox;

/** Worlds whose chunks come from plugins. */
@SuppressWarnings("deprecation")
final class TerrainChecks {
    private static final int BOTTOM = -64;
    /** The op that asks for the border of a world. */
    private static final int BORDER = 220;

    private TerrainChecks() {}

    private static int id(World world) {
        return Worlds.idOf(world);
    }

    private static int at(Events.ChunkGenerate made, int x, int y, int z) {
        char[] section = Sections.chars(made.sections().get(y - BOTTOM >> 4));
        return section[section.length == 1 ? 0 : Sections.index(x, y, z)];
    }

    private static Events.ChunkGenerate make(World world, int x, int z) {
        return core.generate(id(world), x, z, List.of());
    }

    private static World create(String name, ChunkGenerator generator) {
        return new WorldCreator(name).generator(generator).createWorld();
    }

    /** Stone up to y 9 with one block of gold on top. */
    private static class Floor extends ChunkGenerator {
        private final List<BlockPopulator> populators;

        Floor(BlockPopulator... populators) {
            this.populators = List.of(populators);
        }

        @Override
        public void generateNoise(WorldInfo info, Random random, int x, int z, ChunkData chunk) {
            chunk.setRegion(0, chunk.getMinHeight(), 0, 16, 10, 16, Material.STONE);
        }

        @Override
        public void generateSurface(WorldInfo info, Random random, int x, int z, ChunkData chunk) {
            chunk.setBlock(3, 10, 4, Material.GOLD_BLOCK.createBlockData());
            chunk.setBlock(16, 10, 4, Material.GOLD_BLOCK);
            chunk.setBlock(0, 400, 0, Material.GOLD_BLOCK);
            same(Material.STONE, chunk.getType(3, 9, 4));
            same(Material.AIR, chunk.getType(3, 400, 4));
        }

        @Override
        public BiomeProvider getDefaultBiomeProvider(WorldInfo info) {
            return new BiomeProvider() {
                @Override
                public Biome getBiome(WorldInfo world, int x, int y, int z) {
                    return x < 40 ? Biome.DESERT : Biome.PLAINS;
                }

                @Override
                public List<Biome> getBiomes(WorldInfo world) {
                    return List.of(Biome.DESERT, Biome.PLAINS);
                }
            };
        }

        @Override
        public List<BlockPopulator> getDefaultPopulators(World world) {
            return populators;
        }

        @Override
        public Location getFixedSpawnLocation(World world, Random random) {
            return new Location(world, 7, 11, 9);
        }
    }

    public static void generatorsMakeChunks() {
        Floor floor = new Floor();
        World made = create("floor", floor);
        same("world floor is plugin", core.sent().getLast());
        same(floor, made.getGenerator());
        holds(made.getBiomeProvider() != null, "the provider of the generator counts");
        same(7, made.getSpawnLocation().getBlockX());
        Events.ChunkGenerate chunk = make(made, 2, -1);
        same(MemoryCore.state(Material.STONE), at(chunk, 0, BOTTOM, 0));
        same(MemoryCore.state(Material.STONE), at(chunk, 15, 9, 15));
        same(MemoryCore.state(Material.GOLD_BLOCK), at(chunk, 3, 10, 4));
        same(MemoryCore.state(Material.AIR), at(chunk, 0, 10, 4));
        same(1, Sections.chars(chunk.sections().getFirst()).length);
        char[] biomes = Sections.chars(chunk.biomes().getFirst());
        holds(biomes.length == 64 && biomes[0] == biomes[1] && biomes[1] != biomes[2], "two biomes side by side");
        Bukkit.unloadWorld(made, false);
        same(List.of(), make(made, 0, 0).sections()); // comes too late
    }

    /** Somebody may have chosen another spawn since. */
    public static void generatorsChooseTheSpawnOfNewWorldsAlone() {
        core.begun.add("begun");
        World made = create("begun", new Floor());
        same(0, made.getSpawnLocation().getBlockX());
        Bukkit.unloadWorld(made, false);
    }

    /** Generators from before 1.17. */
    public static void oldGeneratorsMakeChunks() {
        World made = create("old", new ChunkGenerator() {
            @Override
            public ChunkData generateChunkData(World world, Random random, int x, int z, BiomeGrid biomes) {
                ChunkData chunk = createChunkData(world);
                chunk.setBlock(1, 5, 2, Material.OAK_LOG);
                biomes.setBiome(8, 8, Biome.DESERT);
                return chunk;
            }
        });
        Events.ChunkGenerate chunk = make(made, 0, 0);
        same(MemoryCore.state(Material.OAK_LOG), at(chunk, 1, 5, 2));
        char[] biomes = Sections.chars(chunk.biomes().getLast());
        holds(biomes.length == 64 && biomes[0] != biomes[42], "a biome in the middle");
        Bukkit.unloadWorld(made, false);
    }

    /** Each populator puts a block into the chunk to the east of its own, and says who was there first. */
    private static final class Eastwards extends BlockPopulator {
        @Override
        public void populate(WorldInfo info, Random random, int x, int z, LimitedRegion region) {
            int blockX = x + 1 << 4;
            int blockZ = z << 4;
            same(x, region.getCenterChunkX());
            holds(region.isInRegion(blockX, 0, blockZ) && !region.isInRegion(blockX + 16, 0, blockZ), "one chunk around");
            fails(IllegalArgumentException.class, () -> region.setType(blockX + 16, 0, blockZ, Material.STONE));
            same(Material.STONE, region.getType(blockX, 9, blockZ));
            same(Material.AIR, region.getType(blockX, 10, blockZ));
            region.setType(blockX, 10 + (x & 1), blockZ, Material.DIRT);
            region.setType(x << 4, 20, blockZ, random.nextBoolean() ? Material.SAND : Material.GRAVEL);
            same(Material.DIRT, region.getType(blockX, 10 + (x & 1), blockZ));
        }
    }

    public static void populatorsReachTheChunksAround() {
        World first = create("first", new Floor(new Eastwards()));
        World second = create("second", new Floor(new Eastwards()));
        List<String> one = new ArrayList<>();
        List<String> other = new ArrayList<>();
        for (int x = 0; x < 6; x++) {
            one.add(summary(make(first, x, 3)));
        }
        for (int x = 5; x >= 0; x--) {
            other.addFirst(summary(make(second, x, 3)));
        }
        same(one, other);
        Events.ChunkGenerate chunk = make(first, 1, 3);
        same(MemoryCore.state(Material.DIRT), at(chunk, 0, 10, 0));
        same(MemoryCore.state(Material.AIR), at(chunk, 0, 11, 0));
        Bukkit.unloadWorld(first, false);
        Bukkit.unloadWorld(second, false);
    }

    /** Populators look for room before they put something there. */
    public static void populatorsSeeWhatIsInTheWay() {
        List<Boolean> seen = new ArrayList<>();
        World made = create("crowded", new Floor(new BlockPopulator() {
            @Override
            public void populate(WorldInfo info, Random random, int x, int z, LimitedRegion region) {
                if (x != 3 || z != 0) {
                    return;
                }
                BoundingBox room = new BoundingBox(45, 30, 5, 47, 32, 7);
                seen.add(region.hasCollisionsIn(room));
                seen.add(region.hasCollisionsIn(room.clone().shift(4, 0, 0)));
                seen.add(region.hasCollisionsIn(room.clone().shift(9, 0, 0)));
                seen.add(region.hasCollisionsIn(room.clone().shift(400, 0, 0)));
                seen.add(region.hasCollisionsIn(room.clone().shift(0, -21, 0)));
                region.spawnEntity(new Location(null, 46, 31, 6), EntityType.SHULKER, false);
                seen.add(region.hasCollisionsIn(room));
            }
        }));
        made.getWorldBorder().setSize(100);
        List<Integer> ops = core.record();
        make(made, 3, 0);
        same(1L, ops.stream().filter(op -> op == BORDER).count());
        Bukkit.unloadWorld(made, false);
        same(6, seen.size());
        same(false, seen.get(0));
        holds(seen.get(1), "the border is at 50");
        same(List.of(false, false), seen.subList(2, 4));
        holds(seen.get(5), "a shulker");
        needsPack();
        holds(seen.get(4), "the floor");
    }

    private static String summary(Events.ChunkGenerate chunk) {
        StringBuilder all = new StringBuilder();
        for (int y = 0; y < 32; y++) {
            all.append(at(chunk, 0, y, 0)).append(' ');
        }
        return all.toString();
    }

    private static final List<byte[]> WILD = new ArrayList<>();

    /** A world of stone that the game makes. */
    private static World wild(String name) {
        core.natural.add(name);
        core.addWorld("minecraft:" + name, name, 0);
        if (WILD.isEmpty()) {
            for (int i = 0; i < 24; i++) {
                WILD.add(Sections.bytes(new char[] {(char) MemoryCore.state(i < 4 ? Material.STONE : Material.AIR)}));
            }
        }
        core.extras().wilds.clear();
        core.extras().wild = (x, z) -> new NewChunk(x, z, WILD, List.of(), NbtWriter.file(Compound.of("tiles", List.of())));
        return Bukkit.getWorld(name);
    }

    private static Events.ChunkGenerate wild(World world, int x, int z) {
        return core.generate(id(world), x, z, WILD, List.of(NbtWriter.network(Compound.of("id", "minecraft:cow"))));
    }

    /** What the newer populators add does not depend on the chunk that somebody asks for first. */
    public static void populatorsAddToLandOfTheGame() {
        World world = wild("meadow");
        same(null, world.getGenerator());
        holds(!Terrains.makeLand() && !Terrains.populate(), "nobody adds anything");
        same(WILD.size(), wild(world, 0, 0).sections().size());
        world.getPopulators().add(new BlockPopulator() {
            @Override
            public void populate(World there, Random random, Chunk chunk) {}
        });
        holds(!Terrains.makeLand() && Terrains.populate(), "an old one waits for the chunk");
        wild(world, 0, 0);
        same(List.of(), core.extras().wilds);
        world.getPopulators().add(new BlockPopulator() {
            @Override
            public void populate(WorldInfo info, Random random, int x, int z, LimitedRegion region) {
                int cornerX = x << 4;
                int cornerZ = z << 4;
                same(Material.STONE, region.getType(cornerX, -1, cornerZ));
                same(Material.AIR, region.getType(cornerX, 0, cornerZ));
                region.setType(cornerX + random.nextInt(16), 1, cornerZ, Material.SAND);
                region.setType(cornerX + 16, x & 1, cornerZ, Material.DIRT);
            }
        });
        holds(Terrains.makeLand(), "a new one wants to see the land");
        List<String> one = new ArrayList<>();
        for (int x = 0; x < 4; x++) {
            Events.ChunkGenerate chunk = wild(world, x, 3);
            one.add(summary(chunk));
            same(MemoryCore.state(Material.DIRT), at(chunk, 0, x + 1 & 1, 0));
            same(1, chunk.entities().size());
        }
        same(List.of(8, 3, 3, 3), core.extras().wilds);
        core.extras().wilds.clear();
        world.getPopulators().add(new BlockPopulator() {
            @Override
            public void populate(WorldInfo info, Random random, int x, int z, LimitedRegion region) {
                same(Material.STONE, region.getType((x << 4) + 16, -1, (z << 4) + 16));
            }
        });
        wild(world, 40, 40);
        same(List.of(8, 1, 1, 1, 1, 1), core.extras().wilds); // further out only what somebody looks at
        Bukkit.unloadWorld(world, false);
        world = wild("meadow");
        world.getPopulators().addAll(List.of(new BlockPopulator() {
            @Override
            public void populate(WorldInfo info, Random random, int x, int z, LimitedRegion region) {
                region.setType((x << 4) + random.nextInt(16), 1, z << 4, Material.SAND);
                region.setType((x << 4) + 16, x & 1, z << 4, Material.DIRT);
            }
        }));
        List<String> other = new ArrayList<>();
        for (int x = 3; x >= 0; x--) {
            other.addFirst(summary(wild(world, x, 3)));
        }
        same(one, other);
        Bukkit.unloadWorld(world, false);
    }

    /** A provider of a plugin may ask what the game would have taken. Only other chunks have to be made for that. */
    public static void pluginsSeeTheBiomesOfTheGame() {
        World made = create("swapped", new ChunkGenerator() {
            @Override
            public boolean shouldGenerateNoise() {
                return true;
            }

            @Override
            public BiomeProvider getDefaultBiomeProvider(WorldInfo info) {
                return new BiomeProvider() {
                    @Override
                    public Biome getBiome(WorldInfo info, int x, int y, int z) {
                        return info.vanillaBiomeProvider().getBiome(info, x + (x & 16), y, z) == Biome.DESERT ? Biome.JUNGLE : Biome.SWAMP;
                    }

                    @Override
                    public List<Biome> getBiomes(WorldInfo info) {
                        return List.of(Biome.JUNGLE, Biome.SWAMP);
                    }
                };
            }
        });
        byte[] desert = Sections.bytes(new char[] {(char) Registries.BIOMES.of(Biome.DESERT)});
        core.extras().wilds.clear();
        core.extras().wild = (x, z) -> new NewChunk(x, z, List.of(), List.of(desert), NbtWriter.file(Compound.of("tiles", List.of())));
        same(Biome.DESERT, made.vanillaBiomeProvider().getBiome(made, 70, BOTTOM - 9, 70));
        same(List.of(1), core.extras().wilds);
        for (int x = 0; x < 2; x++) {
            Events.ChunkGenerate chunk = core.generate(id(made), x, 0, List.of(Sections.bytes(new char[] {0})), List.of(), List.of(desert));
            char[] biomes = Sections.chars(chunk.biomes().getFirst());
            same(Registries.BIOMES.of(Biome.JUNGLE), (int) biomes[0]);
            same(List.of(1, 1).subList(0, 1 + x), core.extras().wilds);
        }
        core.extras().wild = (x, z) -> {
            throw new OpException(Err.UNSUPPORTED, "a plugin makes all of it");
        };
        fails(UnsupportedOperationException.class, () -> made.vanillaBiomeProvider().getBiome(made, 900, 0, 0));
        Bukkit.unloadWorld(made, false);
    }

    /** Land that is missing costs the whole chunk until it is there. */
    public static void populatorsWaitForTheLandAround() {
        World world = wild("steppe");
        world.getPopulators().add(new BlockPopulator() {
            @Override
            public void populate(WorldInfo info, Random random, int x, int z, LimitedRegion region) {
                region.setType(x << 4, 0, z << 4, Material.SAND);
            }
        });
        BiFunction<Integer, Integer, NewChunk> known = core.extras().wild;
        core.extras().wild = (x, z) -> {
            throw new OpException(Err.INTERNAL, "there is no land");
        };
        fails(IllegalStateException.class, () -> wild(world, 20, 20));
        core.extras().wild = known;
        same(MemoryCore.state(Material.SAND), at(wild(world, 20, 20), 0, 0, 0));
        Bukkit.unloadWorld(world, false);
    }

    /** A populator that fails costs only its own part. */
    public static void populatorsThatFailLeaveTheChunk() {
        World world = create("steppe", new Floor(new BlockPopulator() {
            @Override
            public void populate(WorldInfo info, Random random, int x, int z, LimitedRegion region) {
                region.setType(x << 4, 10, z << 4, Material.SAND);
            }
        }, new BlockPopulator() {
            @Override
            public void populate(WorldInfo info, Random random, int x, int z, LimitedRegion region) {
                region.setType(x << 4, 10, z << 4, Material.DIRT);
                region.setType(x << 4, 11, z << 4, Material.DIRT);
                region.spawnEntity(new Location(null, (x << 4) + 1, 12, (z << 4) + 1), EntityType.SHEEP, false);
                throw new IllegalStateException("as the test wants it");
            }
        }, new BlockPopulator() {
            @Override
            public void populate(WorldInfo info, Random random, int x, int z, LimitedRegion region) {
                same(List.of(), region.getEntities());
                region.setType(x << 4, 12, z << 4, region.getType(x << 4, 11, z << 4) == Material.AIR ? Material.GRAVEL : Material.DIRT);
                region.spawnEntity(new Location(null, (x << 4) + 1, 12, (z << 4) + 1), EntityType.PIG, false);
            }
        }));
        Events.ChunkGenerate chunk = make(world, 7, 7);
        same(MemoryCore.state(Material.SAND), at(chunk, 0, 10, 0));
        same(MemoryCore.state(Material.AIR), at(chunk, 0, 11, 0));
        same(MemoryCore.state(Material.GRAVEL), at(chunk, 0, 12, 0));
        same(1, chunk.entities().size());
        Bukkit.unloadWorld(world, false);
    }

    /** Some only want to measure a being. */
    public static void populatorsMayTakeBackBeings() {
        World world = create("heath", new Floor(new BlockPopulator() {
            @Override
            public void populate(WorldInfo info, Random random, int x, int z, LimitedRegion region) {
                region.setType(x << 4, 10, z << 4, Material.SAND);
                Location at = new Location(null, x << 4, 12, z << 4);
                region.spawnEntity(at, EntityType.SHEEP, false).remove();
                region.spawnEntity(at, EntityType.PIG, false);
            }
        }, new BlockPopulator() {
            @Override
            public void populate(WorldInfo info, Random random, int x, int z, LimitedRegion region) {
                Location at = new Location(null, x << 4, 12, z << 4);
                region.spawnEntity(at, EntityType.SHEEP, false).remove();
                region.spawn(at, Cow.class, cow -> {
                    throw new IllegalStateException("as the test wants it");
                });
            }
        }));
        int before = core.entityCount();
        Events.ChunkGenerate chunk = make(world, 7, 7);
        same(MemoryCore.state(Material.SAND), at(chunk, 0, 10, 0));
        same(1, chunk.entities().size());
        same(before, core.entityCount());
        Bukkit.unloadWorld(world, false);
    }

    /** The copy of a block comes back with an update, as in a world. */
    public static void populatorsUpdateStatesOfBlocks() {
        needsPack();
        List<Object> seen = new ArrayList<>();
        World world = create("moor", new Floor(new BlockPopulator() {
            @Override
            public void populate(WorldInfo info, Random random, int x, int z, LimitedRegion region) {
                if (x != 0 || z != 0) {
                    return;
                }
                region.setType(17, 12, 3, Material.CHEST);
                Chest chest = (Chest) region.getBlockState(17, 12, 3);
                chest.customName(Component.text("loot"));
                seen.add(((Chest) region.getBlockState(17, 12, 3)).customName());
                seen.add(chest.update());
                seen.add(((Chest) region.getBlockState(17, 12, 3)).customName());
                seen.add(List.of(chest.getX(), chest.getY(), chest.getZ()));
                BlockState other = region.getBlockState(17, 12, 3);
                other.setType(Material.BARREL);
                seen.add(other.update());
                seen.add(region.getType(17, 12, 3));
                seen.add(other.update(true));
                seen.add(region.getType(17, 12, 3));
            }
        }));
        make(world, 0, 0);
        same(Arrays.asList(null, true, Component.text("loot"), List.of(17, 12, 3), false, Material.CHEST, true, Material.BARREL), seen);
        Bukkit.unloadWorld(world, false);
    }

    /** What many blocks of many chunks were changed to would fill the memory. */
    public static void fewOfManyChangesAreKept() {
        needsPack();
        BlockData sand = Material.SAND.createBlockData();
        List<Integer> runs = new ArrayList<>();
        World world = create("desert", new Floor(new BlockPopulator() {
            @Override
            public void populate(WorldInfo info, Random random, int x, int z, LimitedRegion region) {
                runs.add(x);
                for (int i = 0; i < 1 << 16; i++) {
                    region.setBlockData((x << 4) + (i & 15), i >> 8, (z << 4) + (i >> 4 & 15), sand);
                }
            }
        }));
        String first = summary(make(world, 0, 0));
        same(9, runs.size());
        make(world, 1, 0);
        same(12, runs.size());
        make(world, 90, 0);
        same(21, runs.size());
        same(first, summary(make(world, 0, 0)));
        holds(runs.size() > 21, "the first ones are made again");
        Bukkit.unloadWorld(world, false);
    }

    /** Nobody may ask the world while its land is made. */
    public static void populatorsSeeFluidsAndAhead() {
        needsPack();
        List<Object> seen = new ArrayList<>();
        World made = create("springs", new Floor(new BlockPopulator() {
            @Override
            public void populate(WorldInfo info, Random random, int x, int z, LimitedRegion region) {
                if (x != 0 || z != 0) {
                    return;
                }
                region.setBlockData(18, 12, 3, Material.WATER.createBlockData("[level=3]"));
                region.setBlockData(18, 13, 3, Material.OAK_FENCE.createBlockData("[waterlogged=true]"));
                region.setType(18, 14, 3, Material.LAVA);
                for (int y = 11; y <= 14; y++) {
                    FluidData fluid = region.getFluidData(18, y, 3);
                    String kind = fluid.getFluidType().getKey().getKey();
                    seen.add(kind.replace("flowing_", "") + " " + fluid.getLevel() + " " + fluid.isSource()); // 26.4 has no other name for what flows
                }
                Location from = new Location(null, 2.5, 13.5, 3.5);
                seen.add(region.lineOfSightExists(from, new Location(null, 18.1, 13.5, 3.5)));
                seen.add(region.lineOfSightExists(from, new Location(null, 20.5, 13.5, 3.5)));
                seen.add(region.lineOfSightExists(from, new Location(null, 20.5, 14.5, 3.5)));
                seen.add(region.lineOfSightExists(from, from));
                seen.add(region.lineOfSightExists(from, new Location(null, -3, 8.5, -3)));
                fails(IllegalArgumentException.class, () -> region.lineOfSightExists(from, new Location(null, 40, 13, 3)));
                fails(IllegalArgumentException.class, () -> region.getFluidData(40, 13, 3));
            }
        }));
        List<Integer> ops = core.record();
        make(made, 0, 0);
        same(List.of("empty 0 false", "water 5 false", "water 8 true", "lava 8 true", true, false, true, true, false), seen);
        same(List.of(), ops);
        Bukkit.unloadWorld(made, false);
    }

    public static void oldPopulatorsWorkInTheWorld() {
        List<String> seen = new ArrayList<>();
        World made = create("populated", new Floor(new BlockPopulator() {
            @Override
            public void populate(World world, Random random, Chunk chunk) {
                seen.add(world.getName() + ' ' + chunk.getX() + ' ' + chunk.getZ());
                chunk.getBlock(1, 30, 1).setType(Material.SAND);
            }
        }));
        core.begin(id(made), 4, 5);
        same(List.of("populated 4 5"), seen);
        same(Material.SAND, made.getType(65, 30, 81));
        holds(Terrains.populate(), "the core has to tell about new chunks");
        Bukkit.unloadWorld(made, false);
    }

    /** What the game makes stays where the plugin does not touch it. */
    public static void generatorsChangeWhatIsUnderneath() {
        World made = create("layered", new ChunkGenerator() {
            @Override
            public void generateSurface(WorldInfo info, Random random, int x, int z, ChunkData chunk) {
                same(BOTTOM + 16, chunk.getHeight(HeightMap.WORLD_SURFACE, 0, 0));
                chunk.setBlock(0, 0, 0, chunk.getType(0, BOTTOM, 0));
            }

            @Override
            public boolean shouldGenerateNoise() {
                return true;
            }
        });
        same("world layered is plugin;normal", core.sent().getLast());
        needsPack();
        Events.ChunkGenerate chunk = core.generate(id(made), 0, 0,
                List.of(Sections.bytes(new char[] {(char) MemoryCore.state(Material.STONE)})));
        same(MemoryCore.state(Material.STONE), at(chunk, 5, BOTTOM + 3, 5));
        same(MemoryCore.state(Material.STONE), at(chunk, 0, 0, 0));
        same(MemoryCore.state(Material.AIR), at(chunk, 1, 0, 0));
        Bukkit.unloadWorld(made, false);
    }

    /** What a generator says for each chunk counts more than what it says at all. */
    public static void generatorsChooseThePartsOfTheGame() {
        ChunkGenerator all = new ChunkGenerator() {
            @Override
            public boolean shouldGenerateNoise() {
                return true;
            }

            @Override
            public boolean shouldGenerateCaves() {
                return true;
            }

            @Override
            public boolean shouldGenerateStructures() {
                return true;
            }
        };
        ChunkGenerator each = new ChunkGenerator() {
            @Override
            public boolean shouldGenerateNoise(WorldInfo info, Random random, int x, int z) {
                return info.getName().equals("each");
            }

            @Override
            public boolean shouldGenerateMobs() {
                return true;
            }

            @Override
            public boolean shouldGenerateMobs(WorldInfo info, Random random, int x, int z) {
                return false;
            }

            @Override
            public boolean shouldGenerateDecorations(WorldInfo info, Random random, int x, int z) {
                return true;
            }
        };
        Map.of("all", all, "each", each, "none", new Floor()).forEach((name, generator) -> {
            World made = create(name, generator);
            same("world " + name + (name.equals("none") ? " is plugin" : " is plugin;normal"), core.sent().getLast());
            same(Map.of("all", 1 | 4 | 32, "each", 1 | 8, "none", 0).get(name), ((HostWorld) made).field("parts"));
            Bukkit.unloadWorld(made, false);
        });
    }

    /** The core keeps its worlds when the plugins start anew. */
    public static void worldsGetTheirGeneratorBack() {
        core.addWorld("minecraft:kept", "kept", 0);
        World kept = Bukkit.getWorld("kept");
        same(null, kept.getGenerator());
        fails(OpException.class, () -> make(kept, 0, 0));
        Floor floor = new Floor();
        same(kept, create("kept", floor));
        same(floor, kept.getGenerator());
        same(MemoryCore.state(Material.STONE), at(make(kept, 0, 0), 0, 0, 0));
        Bukkit.unloadWorld(kept, false);
    }

    public static void namesAndKeysBelongTogether() {
        fails(IllegalArgumentException.class, () -> new WorldCreator("another", world().getKey()).createWorld());
        fails(IllegalArgumentException.class,
                () -> new WorldCreator(world().getName(), new org.bukkit.NamespacedKey("a", "b")).createWorld());
    }
}
