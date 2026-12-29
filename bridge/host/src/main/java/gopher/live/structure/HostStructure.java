package gopher.live.structure;

import gopher.live.Live;
import gopher.live.entity.Snapshots;
import gopher.live.world.HostWorld;
import gopher.live.world.state.BlockStates;
import gopher.live.world.state.HostBlockState;
import gopher.value.block.BlockForms;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtWriter;
import gopher.value.persistent.DataContainer;
import java.util.ArrayList;
import java.util.Collection;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Random;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.RegionAccessor;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.block.data.BlockData;
import org.bukkit.block.structure.Mirror;
import org.bukkit.block.structure.StructureRotation;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.generator.LimitedRegion;
import org.bukkit.persistence.PersistentDataContainer;
import org.bukkit.structure.Palette;
import org.bukkit.structure.Structure;
import org.bukkit.util.BlockTransformer;
import org.bukkit.util.BlockVector;
import org.bukkit.util.BoundingBox;
import org.bukkit.util.EntityTransformer;
import org.bukkit.util.Vector;

/** Blocks and entities that can be put down somewhere, as files of structures hold them. */
public final class HostStructure implements Structure {
    private static final String LOOT = "LootTable";
    private static final float FULL_TURN = 360;

    /** A block at its place in the structure. The data may be null. */
    record Cell(int x, int y, int z, BlockData block, Compound tile) {}

    /** An entity at its place. */
    record Body(Vector at, Compound saved) {}

    private BlockVector size = new BlockVector(0, 0, 0);
    private List<List<Cell>> palettes = new ArrayList<>();
    private List<Body> bodies = new ArrayList<>();
    private DataContainer data = DataContainer.of(Compound.EMPTY);

    HostStructure() {}

    HostStructure(BlockVector size, List<List<Cell>> palettes, List<Body> bodies, Compound data) {
        this.size = size;
        this.palettes = palettes;
        this.bodies = bodies;
        this.data = DataContainer.of(data);
    }

    HostStructure copy() {
        return new HostStructure(size.clone(), new ArrayList<>(palettes), new ArrayList<>(bodies), data.toNbt());
    }

    List<List<Cell>> palettes() {
        return palettes;
    }

    List<Body> bodies() {
        return bodies;
    }

    @Override
    public BlockVector getSize() {
        return size.clone();
    }

    @Override
    public List<Palette> getPalettes() {
        return palettes.stream().map(HostStructure::palette).toList();
    }

    private static Palette palette(List<Cell> cells) {
        return new Palette() {
            @Override
            public List<BlockState> getBlocks() {
                List<BlockState> blocks = new ArrayList<>(cells.size());
                for (Cell cell : cells) {
                    HostBlockState state = (HostBlockState) BlockStates.loose(cell.block, cell.tile);
                    state.at(cell.x, cell.y, cell.z);
                    blocks.add(state);
                }
                return blocks;
            }

            @Override
            public int getBlockCount() {
                return cells.size();
            }
        };
    }

    @Override
    public int getPaletteCount() {
        return palettes.size();
    }

    /** They are in no world yet. */
    @Override
    public List<Entity> getEntities() {
        return bodies.stream().map(body -> new Snapshots().toJava(body.saved)
                .createEntity(body.at.toLocation(Bukkit.getWorlds().getFirst()))).toList();
    }

    @Override
    public int getEntityCount() {
        return bodies.size();
    }

    @Override
    public PersistentDataContainer getPersistentDataContainer() {
        return data;
    }

    // ---- into the world ----

    @Override
    public void place(Location at, boolean entities, StructureRotation rotation, Mirror mirror, int palette, float integrity,
            Random random) {
        place(at, entities, rotation, mirror, palette, integrity, random, List.of(), List.of());
    }

    @Override
    public void place(Location at, boolean entities, StructureRotation rotation, Mirror mirror, int palette, float integrity,
            Random random, Collection<BlockTransformer> blocks, Collection<EntityTransformer> bodies) {
        place(at.getWorld(), at.toVector().toBlockVector(), entities, rotation, mirror, palette, integrity, random, blocks, bodies);
    }

    @Override
    public void place(RegionAccessor region, BlockVector at, boolean entities, StructureRotation rotation, Mirror mirror,
            int palette, float integrity, Random random) {
        place(region, at, entities, rotation, mirror, palette, integrity, random, List.of(), List.of());
    }

    @Override
    public void place(RegionAccessor region, BlockVector at, boolean entities, StructureRotation rotation, Mirror mirror,
            int palette, float integrity, Random random, Collection<BlockTransformer> blocks,
            Collection<EntityTransformer> changes) {
        if (!(integrity >= 0 && integrity <= 1)) {
            throw new IllegalArgumentException("an integrity of " + integrity + " is not between 0 and 1");
        }
        if (palettes.isEmpty()) {
            return;
        }
        if (palette < -1 || palette >= palettes.size()) {
            throw new IllegalArgumentException("the structure has " + palettes.size() + " palettes, not " + palette);
        }
        LimitedRegion around = blocks.isEmpty() && changes.isEmpty() ? null : Surroundings.of(region, at);
        for (Cell cell : palettes.get(palette < 0 ? random.nextInt(palettes.size()) : palette)) {
            if (cell.block.getMaterial() == Material.STRUCTURE_VOID || integrity < 1 && random.nextFloat() > integrity) {
                continue;
            }
            Vector to = turned(new Vector(cell.x, cell.y, cell.z), rotation, mirror, 0).add(at);
            BlockData block = cell.block.clone();
            block.mirror(mirror);
            block.rotate(rotation);
            Compound tile = cell.tile;
            if (!blocks.isEmpty()) {
                HostBlockState state = (HostBlockState) BlockStates.loose(block, tile);
                state.at(to.getBlockX(), to.getBlockY(), to.getBlockZ());
                BlockState changed = changed(around, state, blocks);
                block = changed.getBlockData();
                tile = BlockStates.tileOf(changed);
            }
            put(region, to.getBlockX(), to.getBlockY(), to.getBlockZ(), block, tile, random);
        }
        for (Body body : entities ? bodies : List.<Body>of()) {
            Vector to = turned(body.at, rotation, mirror, 1).add(at);
            Location place = to.toLocation(null, yaw(body.saved, rotation, mirror), pitch(body.saved));
            place.setWorld(region instanceof HostWorld world ? world : Bukkit.getWorlds().getFirst());
            Entity entity = new Snapshots().toJava(body.saved.without("UUID")).createEntity(place);
            boolean comes = true;
            for (EntityTransformer change : changes) {
                comes = change.transform(around, place.getBlockX(), place.getBlockY(), place.getBlockZ(), entity, comes);
            }
            if (comes) {
                region.addEntity(entity);
            }
        }
    }

    private static BlockState changed(LimitedRegion region, BlockState from, Collection<BlockTransformer> changes) {
        BlockState there = region.getBlockState(from.getX(), from.getY(), from.getZ());
        BlockTransformer.TransformationState about = new BlockTransformer.TransformationState() {
            @Override
            public BlockState getOriginal() {
                return from.copy();
            }

            @Override
            public BlockState getWorld() {
                return there.copy();
            }
        };
        BlockState state = from.copy();
        for (BlockTransformer change : changes) {
            state = change.transform(region, from.getX(), from.getY(), from.getZ(), state, about);
        }
        return state;
    }

    private static void put(RegionAccessor region, int x, int y, int z, BlockData block, Compound tile, Random random) {
        Compound inside = tile != null && tile.has(LOOT) ? tile.with("LootTableSeed", random.nextLong()) : tile;
        if (!(region instanceof HostWorld world)) {
            if (region instanceof LimitedRegion limited) {
                limited.setBlockState(x, y, z, BlockStates.loose(block, inside));
            } else {
                region.setBlockData(x, y, z, block);
            }
            return;
        }
        world.setState(x, y, z, BlockForms.stateOf(block), false);
        if (inside != null && BlockStates.entityOf(block) != null) {
            Live.core().blockSetEntity(world.id(), x, y, z, NbtWriter.network(inside));
        }
    }

    /** Turns a place around the corner of the structure. Places of entities lie inside of a block, which width counts. */
    private static Vector turned(Vector at, StructureRotation rotation, Mirror mirror, int width) {
        double x = mirror == Mirror.FRONT_BACK ? width - at.getX() : at.getX();
        double z = mirror == Mirror.LEFT_RIGHT ? width - at.getZ() : at.getZ();
        return switch (rotation) {
            case CLOCKWISE_90 -> new Vector(width - z, at.getY(), x);
            case CLOCKWISE_180 -> new Vector(width - x, at.getY(), width - z);
            case COUNTERCLOCKWISE_90 -> new Vector(z, at.getY(), width - x);
            default -> new Vector(x, at.getY(), z);
        };
    }

    private static float look(Compound saved, int index) {
        List<Object> looks = saved.list("Rotation");
        return looks == null || looks.size() < 2 ? 0 : ((Number) looks.get(index)).floatValue();
    }

    private static float yaw(Compound saved, StructureRotation rotation, Mirror mirror) {
        float yaw = switch (mirror) {
            case FRONT_BACK -> -look(saved, 0);
            case LEFT_RIGHT -> FULL_TURN / 2 - look(saved, 0);
            default -> look(saved, 0);
        };
        return (yaw + rotation.ordinal() * FULL_TURN / 4) % FULL_TURN;
    }

    private static float pitch(Compound saved) {
        return look(saved, 1);
    }

    // ---- out of the world ----

    @Override
    public void fill(Location one, Location other, boolean entities) {
        Vector least = Vector.getMinimum(one.toVector(), other.toVector());
        Vector most = Vector.getMaximum(one.toVector(), other.toVector());
        fill(least.toLocation(one.getWorld()), new BlockVector(most.subtract(least).add(new Vector(1, 1, 1))), entities);
    }

    @Override
    public void fill(Location corner, BlockVector wanted, boolean entities) {
        if (wanted.getBlockX() < 1 || wanted.getBlockY() < 1 || wanted.getBlockZ() < 1) {
            throw new IllegalArgumentException("a structure has a size of at least one block");
        }
        List<Cell> cells = new ArrayList<>();
        Block start = corner.getBlock();
        for (int y = 0; y < wanted.getBlockY(); y++) {
            for (int z = 0; z < wanted.getBlockZ(); z++) {
                for (int x = 0; x < wanted.getBlockX(); x++) {
                    BlockState state = start.getRelative(x, y, z).getState();
                    if (state.getType() != Material.STRUCTURE_VOID) {
                        cells.add(new Cell(x, y, z, state.getBlockData(), BlockStates.tileOf(state)));
                    }
                }
            }
        }
        List<Body> inside = new ArrayList<>();
        Vector from = start.getLocation().toVector();
        if (entities) {
            for (Entity entity : corner.getWorld().getNearbyEntities(BoundingBox.of(from, from.clone().add(wanted)),
                    entity -> !(entity instanceof Player))) {
                Vector at = entity.getLocation().toVector().subtract(from);
                if (at.isInAABB(new Vector(), wanted)) {
                    inside.add(new Body(at, new Snapshots().stored(entity.createSnapshot()).without("UUID")));
                }
            }
        }
        size = wanted.clone();
        palettes = new ArrayList<>(List.of(cells));
        bodies = inside;
    }

    /** The numbers that the blocks of a structure have in its file, for all palettes together. */
    static Map<BlockData, Integer> numbers(List<Cell> cells) {
        Map<BlockData, Integer> numbers = new LinkedHashMap<>();
        cells.forEach(cell -> numbers.putIfAbsent(cell.block, numbers.size()));
        return numbers;
    }

    static List<Object> list(Compound form, String name) {
        List<Object> list = Nbt.elements(form.get(name));
        return list == null ? List.of() : list;
    }
}
