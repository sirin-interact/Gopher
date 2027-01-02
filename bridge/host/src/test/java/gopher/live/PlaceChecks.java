package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.same;

import gopher.live.structure.HostStructures;
import gopher.value.Values;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtWriter;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.lang.reflect.Method;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.Random;
import org.bukkit.Bukkit;
import org.bukkit.ChunkSnapshot;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Sound;
import org.bukkit.SoundGroup;
import org.bukkit.TreeType;
import org.bukkit.UnsafeValues;
import org.bukkit.block.Beacon;
import org.bukkit.block.Biome;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.block.BlockState;
import org.bukkit.block.Chest;
import org.bukkit.block.CreatureSpawner;
import org.bukkit.block.DecoratedPot;
import org.bukkit.block.Sign;
import org.bukkit.block.data.Rotatable;
import org.bukkit.block.sign.Side;
import org.bukkit.block.spawner.SpawnRule;
import org.bukkit.block.spawner.SpawnerEntry;
import org.bukkit.block.structure.Mirror;
import org.bukkit.block.structure.StructureRotation;
import org.bukkit.entity.Arrow;
import org.bukkit.entity.Cow;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.SpawnCategory;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.structure.Structure;
import org.bukkit.structure.StructureManager;
import org.bukkit.util.BlockVector;
import org.bukkit.util.BoundingBox;
import org.bukkit.util.Vector;

/** Power, plants, structures and blocks that remember something. */
@SuppressWarnings("deprecation")
final class PlaceChecks {
    private static final Random DICE = new Random(1);

    private PlaceChecks() {}

    public static void blocksKnowTheirPower() {
        Block block = world().getBlockAt(0, 70, 0);
        core.extras().power(9);
        holds(!block.isBlockPowered() && block.isBlockIndirectlyPowered(), "from beside");
        same(9, block.getBlockPower());
        same(9, block.getBlockPower(BlockFace.NORTH));
        holds(block.isBlockFacePowered(BlockFace.UP) && block.isBlockFaceIndirectlyPowered(BlockFace.UP), "from above");
        same(Values.current().protocol() >= 775, block.isBlockFaceIndirectlyPowered(BlockFace.NORTH));
        fails(IllegalArgumentException.class, () -> block.getBlockPower(BlockFace.NORTH_EAST));
        core.extras().power(0);
        holds(!block.isBlockIndirectlyPowered(), "nothing");
        holds(block.applyBoneMeal(BlockFace.UP), "it grows");
    }

    public static void treesGrow() {
        Location at = new Location(world(), 60, 70, 60);
        holds(world().generateTree(at, TreeType.TREE), "a tree");
        same(Material.OAK_LOG, at.getBlock().getType());
        holds(!world().generateTree(new Location(world(), 60, 250, 60), TreeType.TREE), "no room");
        holds(!world().generateTree(at, TreeType.CHORUS_PLANT), "the core cannot");
        List<Material> planned = new ArrayList<>();
        Location other = at.clone().add(5, 0, 0);
        holds(world().generateTree(other, DICE, TreeType.BIRCH, (BlockState state) -> {
            planned.add(state.getType());
            return state.getY() != 71;
        }), "with a hole");
        same(List.of(Material.BIRCH_LOG, Material.BIRCH_LOG, Material.BIRCH_LOG, Material.BIRCH_LOG), planned);
        same(Material.AIR, other.getBlock().getRelative(0, 1, 0).getType());
        same(Material.BIRCH_LOG, other.getBlock().getRelative(0, 2, 0).getType());
    }

    /** Up to 26.3 a block had its sounds in another type, too. */
    public static void oldPluginsGetTheSoundsOfBlocks() throws ReflectiveOperationException {
        Block block = world().getBlockAt(75, 70, 75);
        block.setType(Material.STONE);
        Method old;
        try {
            old = Block.class.getMethod("getSoundGroup");
        } catch (NoSuchMethodException e) {
            return;
        }
        Object sounds = old.invoke(block);
        for (String name : List.of("getBreakSound", "getStepSound", "getPlaceSound", "getHitSound", "getFallSound")) {
            same(SoundGroup.class.getMethod(name).invoke(block.getBlockSoundGroup()), old.getReturnType().getMethod(name).invoke(sounds));
        }
        block.setType(Material.AIR);
    }

    /** 26.4.1 has no sound for silence any more. */
    public static void everyBlockHasSounds() {
        for (Material material : Material.values()) {
            if (!material.isLegacy() && material.isBlock()) {
                SoundGroup group = material.createBlockData().getSoundGroup();
                for (Sound sound : new Sound[] {group.getBreakSound(), group.getStepSound(), group.getPlaceSound(), group.getHitSound(), group.getFallSound()}) {
                    holds(sound != null && group.getPitch() > 0, material + " has no sound");
                }
            }
        }
    }

    public static void boxesCollide() {
        needsPack();
        Block fence = world().getBlockAt(70, 70, 70);
        fence.setType(Material.STONE);
        holds(world().hasCollisionsIn(new BoundingBox(69.5, 70.5, 69.5, 70.5, 72, 70.5)), "a stone");
        holds(!world().hasCollisionsIn(new BoundingBox(69, 72, 69, 71, 73, 71)), "air");
        fence.setType(Material.AIR);
        Arrow arrow = world().spawnArrow(new Location(world(), 0, 80, 0), new Vector(1, 0, 0), 2, 0);
        same(2.0, arrow.getVelocity().length());
        arrow.remove();
    }

    public static void worldsHaveAClimate() {
        needsPack();
        Block block = world().getBlockAt(80, 70, 80);
        block.setBiome(Biome.DESERT);
        same(0.0, block.getHumidity());
        same(2.0 - 70, block.getTemperature()); // in this core it gets a whole degree colder with every block
        same(2.0 - 50, world().getTemperature(80, 50, 80));
        same(2.0, world().getTemperature(80, 80)); // at height 0
        same(70, world().getSpawnLimit(SpawnCategory.MONSTER));
        same(70, Bukkit.getMonsterSpawnLimit());
        ChunkSnapshot empty = world().getEmptyChunkSnapshot(5, 5, true, true);
        holds(empty.isSectionEmpty(0) && empty.getBlockType(3, 70, 3).isAir(), "air");
    }

    /** EssentialsX asks for the key of a biome before each random teleport. Newer versions do not have the method any more. */
    public static void biomesHaveKeys() throws ReflectiveOperationException {
        Block block = world().getBlockAt(84, 70, 80);
        for (Method method : UnsafeValues.class.getMethods()) {
            if (method.getName().equals("getBiomeKey")) {
                same(block.getBiome().getKey(), method.invoke(Bukkit.getUnsafe(), world(), 84, 70, 80));
            } else if (method.getName().equals("setBiomeKey")) {
                method.invoke(Bukkit.getUnsafe(), world(), 84, 70, 80, Biome.DESERT.getKey());
                same(Biome.DESERT, block.getBiome());
            }
        }
    }

    // ---- structures ----

    private static Structure hut() {
        Block corner = world().getBlockAt(100, 70, 100);
        corner.setType(Material.STONE);
        corner.getRelative(2, 0, 0).setBlockData(Bukkit.createBlockData("minecraft:oak_stairs[facing=east]"));
        corner.getRelative(0, 1, 0).setBlockData(Bukkit.createBlockData("minecraft:oak_sign[rotation=0]"));
        Sign sign = (Sign) corner.getRelative(0, 1, 0).getState();
        sign.getSide(Side.FRONT).setLine(0, "hut");
        sign.update();
        Cow cow = world().spawn(corner.getLocation().add(1.5, 0, 0.5), Cow.class);
        Structure hut = Bukkit.getStructureManager().createStructure();
        hut.fill(corner.getLocation(), new BlockVector(3, 2, 2), true);
        cow.remove();
        return hut;
    }

    private static void standsAt(Block corner, Structure hut) {
        hut.place(corner.getLocation(), true, StructureRotation.CLOCKWISE_90, Mirror.NONE, 0, 1, DICE);
        same(Material.STONE, corner.getType());
        same("minecraft:oak_stairs[facing=south,half=bottom,shape=straight,waterlogged=false]",
                corner.getRelative(0, 0, 2).getBlockData().getAsString());
        same("hut", ((Sign) corner.getRelative(0, 1, 0).getState()).getSide(Side.FRONT).getLine(0));
        same(BlockFace.WEST, ((Rotatable) corner.getRelative(0, 1, 0).getBlockData()).getRotation());
        List<Cow> cows = new ArrayList<>(world().getNearbyEntitiesByType(Cow.class, corner.getLocation(), 4));
        same(1, cows.size());
        same(corner.getLocation().add(0.5, 0, 1.5).toVector(), cows.getFirst().getLocation().toVector());
        cows.getFirst().remove();
    }

    public static void structuresAreCopied() {
        needsPack();
        Structure hut = hut();
        same(new BlockVector(3, 2, 2), hut.getSize());
        same(1, hut.getEntityCount());
        same(12, hut.getPalettes().getFirst().getBlockCount());
        same(2, hut.getPalettes().getFirst().getBlocks().stream().filter(block -> block.getType() == Material.OAK_STAIRS)
                .mapToInt(BlockState::getX).sum());
        standsAt(world().getBlockAt(120, 70, 100), hut);
    }

    @SuppressWarnings("deprecation")
    public static void structuresOfOtherVersions() throws IOException {
        needsPack();
        StructureManager structures = Bukkit.getStructureManager();
        boolean former = Bukkit.getUnsafe().getDataVersion() == 4671;
        same(former ? "structures" : "structure", structures.getStructureFile(new NamespacedKey("rules", "hut")).getParentFile().getName());
        same(Path.of("world", "generated", "rules"), // plugins and we know the folder of a world as ./world
                new HostStructures(Path.of(".", "world")).getStructureFile(new NamespacedKey("rules", "hut")).toPath().getParent().getParent());
        Compound old = Compound.builder().put("DataVersion", 3700).put("size", List.<Object>of(2, 1, 1))
                .put("palette", List.<Object>of(Compound.of("Name", "minecraft:no_such_block"), Compound.of("Name", "minecraft:stone")))
                .put("blocks", List.<Object>of(Compound.of("pos", List.<Object>of(0, 0, 0)).with("state", 0),
                        Compound.of("pos", List.<Object>of(1, 0, 0)).with("state", 1))).build();
        List<BlockState> blocks = structures.loadStructure(new ByteArrayInputStream(NbtWriter.file(old))).getPalettes().getFirst().getBlocks();
        same(List.of(Material.AIR, Material.STONE), blocks.stream().map(BlockState::getType).toList());
    }

    public static void structuresAreTransformed() {
        needsPack();
        Block corner = world().getBlockAt(160, 70, 100);
        corner.getRelative(0, 0, 2).setType(Material.DIRT);
        List<Object> seen = new ArrayList<>();
        hut().place(corner.getLocation(), true, StructureRotation.CLOCKWISE_90, Mirror.NONE, 0, 1, DICE,
                List.of((region, x, y, z, state, about) -> {
                    if (state.getType() != Material.OAK_STAIRS) {
                        return state;
                    }
                    seen.add(about.getWorld().getType());
                    seen.add(about.getOriginal().getType());
                    seen.add(region.isInRegion(x, y, z) && region.getWorld() == world());
                    seen.add(region.getType(x, y, z));
                    state.setType(Material.GOLD_BLOCK);
                    return state;
                }), List.of((region, x, y, z, entity, comes) -> !(entity instanceof Cow)));
        same(List.of(Material.DIRT, Material.OAK_STAIRS, true, Material.DIRT), seen);
        same(Material.GOLD_BLOCK, corner.getRelative(0, 0, 2).getType());
        same(0, world().getNearbyEntitiesByType(Cow.class, corner.getLocation(), 4).size());
    }

    public static void structuresAreSaved() throws IOException {
        needsPack();
        StructureManager structures = Bukkit.getStructureManager();
        ByteArrayOutputStream file = new ByteArrayOutputStream();
        structures.saveStructure(file, hut());
        standsAt(world().getBlockAt(140, 70, 100), structures.loadStructure(new ByteArrayInputStream(file.toByteArray())));
        NamespacedKey key = new NamespacedKey("rules", "huts/first");
        same(null, structures.loadStructure(key));
        structures.saveStructure(key, hut());
        same(new BlockVector(3, 2, 2), structures.loadStructure(key).getSize());
        same(structures.getStructure(key), structures.getStructures().get(key));
        structures.deleteStructure(key);
        same(null, structures.getStructure(key));
        same(null, structures.loadStructure(key));
        structures.registerStructure(key, hut());
        same(structures.getStructure(key), structures.loadStructure(key));
        structures.unregisterStructure(key);
        same(null, structures.loadStructure(key));
        fails(IllegalArgumentException.class, () -> structures.getStructureFile(new NamespacedKey("rules", "../../../../x")));
        try {
            structures.loadStructure(new ByteArrayInputStream(new byte[] {1, 2, 3}));
            throw new AssertionError("this is no structure");
        } catch (IOException expected) {
            same("this is not a structure", expected.getMessage());
        }
    }

    // ---- blocks that remember ----

    private static <T extends BlockState> T changed(Material type, Class<T> state, java.util.function.Consumer<T> change) {
        Block block = world().getBlockAt(90, 70, 90);
        block.setType(type);
        T copy = state.cast(block.getState());
        change.accept(copy);
        copy.update();
        return state.cast(block.getState());
    }

    public static void specialBlocksRemember() {
        needsPack();
        Beacon beacon = changed(Material.BEACON, Beacon.class, copy -> copy.setPrimaryEffect(PotionEffectType.SPEED));
        same(null, beacon.getPrimaryEffect()); // without a pyramid
        same(10.0, beacon.getEffectRange());
        DecoratedPot pot = changed(Material.DECORATED_POT, DecoratedPot.class,
                copy -> copy.setSherd(DecoratedPot.Side.LEFT, Material.SKULL_POTTERY_SHERD));
        same(Material.SKULL_POTTERY_SHERD, pot.getSherd(DecoratedPot.Side.LEFT));
        same(List.of(Material.BRICK, Material.SKULL_POTTERY_SHERD, Material.BRICK, Material.BRICK), pot.getShards());
        same(Values.current().protocol() < 777 ? "[brick, skull, brick, brick]" : "{back: brick, front: brick, left: skull, right: brick}",
                sherdsOf(core.tile(0, 90, 70, 90).get("sherds")));
        fails(IllegalArgumentException.class, () -> pot.setSherd(DecoratedPot.Side.LEFT, Material.STONE));
        CreatureSpawner spawner = changed(Material.SPAWNER, CreatureSpawner.class, copy -> {
            copy.setSpawnedType(EntityType.PIG);
            copy.addPotentialSpawn(copy.getSpawnedEntity(), 3, new SpawnRule(0, 7, 2, 9));
        });
        SpawnerEntry entry = spawner.getPotentialSpawns().getFirst();
        same(EntityType.PIG, entry.getSnapshot().getEntityType());
        same(new SpawnRule(0, 7, 2, 9), entry.getSpawnRule());
        same(3, entry.getSpawnWeight());
    }

    /** The saved form in short words. */
    private static String sherdsOf(Object saved) {
        if (saved instanceof Compound sides) {
            return sides.entries().entrySet().stream().sorted(java.util.Map.Entry.comparingByKey())
                    .map(side -> side.getKey() + ": " + shortened(((Compound) side.getValue()).string("id")))
                    .collect(java.util.stream.Collectors.joining(", ", "{", "}"));
        }
        return ((List<?>) saved).stream().map(name -> shortened((String) name)).toList().toString();
    }

    private static String shortened(String name) {
        return name.replace("minecraft:", "").replace("_pottery_sherd", "");
    }

    public static void lidsStayOpen() {
        needsPack();
        Chest chest = changed(Material.CHEST, Chest.class, copy -> { });
        holds(!chest.isOpen(), "shut");
        chest.open();
        holds(chest.isOpen(), "open");
        chest.close();
        holds(!chest.isOpen(), "shut again");
    }
}
