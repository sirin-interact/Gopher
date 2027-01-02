package gopher.live.world;

import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.entity.Entities;
import gopher.live.world.state.BlockStates;
import gopher.live.world.state.RareStates;
import gopher.value.Values;
import gopher.value.block.BlockForms;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import java.util.Collection;
import java.util.List;
import java.util.stream.Collectors;
import org.bukkit.FluidCollisionMode;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.SoundGroup;
import org.bukkit.World;
import org.bukkit.block.Biome;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.block.BlockState;
import org.bukkit.block.PistonMoveReaction;
import org.bukkit.block.data.BlockData;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemStack;
import org.bukkit.metadata.MetadataValue;
import org.bukkit.plugin.Plugin;
import org.bukkit.util.BoundingBox;
import org.bukkit.util.RayTraceResult;
import org.bukkit.util.Vector;
import org.bukkit.util.VoxelShape;

/** A place in a world. It holds no state: every question goes to the section cache or the core. */
public abstract class HostBlock implements Block {
    static final String CLASS = "org.bukkit.craftbukkit.block.CraftBlock";
    private static final int EVERY_SIDE = 255;
    /** First protocol in which Paper counts a wire beside a block as power for that face. */
    private static final int FEELS_WIRES = 775;
    private static final int BREAKS = 2001;
    private static final int LIGHT_LEVELS = 16;

    /** What plugins attach data to. Blocks themselves come and go. */
    private record Place(int x, int y, int z) {}

    private HostWorld world;
    private int x;
    private int y;
    private int z;

    HostBlock at(HostWorld world, int x, int y, int z) {
        this.world = world;
        this.x = x;
        this.y = y;
        this.z = z;
        return this;
    }

    private int state() {
        return world.stateAt(x, y, z);
    }

    @Override
    public HostWorld getWorld() {
        return world;
    }

    @Override
    public int getX() {
        return x;
    }

    @Override
    public int getY() {
        return y;
    }

    @Override
    public int getZ() {
        return z;
    }

    @Override
    public Location getLocation() {
        return new Location(world, x, y, z);
    }

    @Override
    public Location getLocation(Location target) {
        if (target != null) {
            target.setWorld(world);
            target.set(x, y, z);
            target.setYaw(0);
            target.setPitch(0);
        }
        return target;
    }

    @Override
    public HostChunk getChunk() {
        return world.getChunkAt(x >> 4, z >> 4);
    }

    @Override
    public Material getType() {
        return Values.current().blocks().ofState(state()).material();
    }

    @Override
    public BlockData getBlockData() {
        return BlockForms.of(state());
    }

    @Override
    public byte getData() {
        return OldData.of(getBlockData());
    }

    @Override
    public void setBlockData(BlockData data) {
        setBlockData(data, true);
    }

    @Override
    public void setBlockData(BlockData data, boolean physics) {
        world.setState(x, y, z, BlockForms.stateOf(data), physics);
    }

    @Override
    public void setType(Material type) {
        setType(type, true);
    }

    @Override
    public void setType(Material type, boolean physics) {
        setBlockData(type.createBlockData(), physics);
    }

    @Override
    public BlockState getState() {
        return getState(true);
    }

    @Override
    public BlockState getState(boolean snapshot) {
        return BlockStates.of(this, snapshot);
    }

    @Override
    public Block getRelative(int offsetX, int offsetY, int offsetZ) {
        return world.getBlockAt(x + offsetX, y + offsetY, z + offsetZ);
    }

    @Override
    public Block getRelative(BlockFace face) {
        return getRelative(face, 1);
    }

    @Override
    public Block getRelative(BlockFace face, int distance) {
        return getRelative(face.getModX() * distance, face.getModY() * distance, face.getModZ() * distance);
    }

    @Override
    public BlockFace getFace(Block other) {
        for (BlockFace face : BlockFace.values()) {
            if (x + face.getModX() == other.getX() && y + face.getModY() == other.getY()
                    && z + face.getModZ() == other.getZ()) {
                return face;
            }
        }
        return null;
    }

    @Override
    public byte getLightLevel() {
        int light = world.lightAt(x, y, z);
        int ofBlocks = light % LIGHT_LEVELS;
        int ofSky = light / LIGHT_LEVELS;
        return (byte) (ofSky > ofBlocks ? Math.max(ofSky - world.darkness(), ofBlocks) : ofBlocks);
    }

    @Override
    public byte getLightFromSky() {
        return (byte) (world.lightAt(x, y, z) / LIGHT_LEVELS);
    }

    @Override
    public byte getLightFromBlocks() {
        return (byte) (world.lightAt(x, y, z) % LIGHT_LEVELS);
    }

    @Override
    public Biome getBiome() {
        return world.getBiome(x, y, z);
    }

    @Override
    public Biome getComputedBiome() {
        return getBiome();
    }

    @Override
    public void setBiome(Biome biome) {
        if (!Live.onServerThread()) { // plugins do this to whole islands on other threads
            Live.nextTick(() -> setBiome(biome));
            return;
        }
        Live.core().blockSetBiome(world.id(), x, y, z, Registries.BIOMES.of(biome));
    }

    @Override
    public boolean isEmpty() {
        return getType().isAir();
    }

    @Override
    public boolean isLiquid() {
        Material type = getType();
        return type == Material.WATER || type == Material.LAVA;
    }

    @Override
    public boolean isBuildable() {
        return isSolid();
    }

    @Override
    public boolean isSolid() {
        return getType().isSolid();
    }

    @Override
    public boolean isBurnable() {
        return getType().isBurnable();
    }

    @Override
    public boolean isCollidable() {
        return getType().isCollidable();
    }

    @Override
    public boolean isReplaceable() {
        return getBlockData().isReplaceable();
    }

    @Override
    public boolean isSuffocating() {
        return getType().isOccluding();
    }

    @Override
    public boolean isPassable() {
        return getCollisionShape().getBoundingBoxes().isEmpty();
    }

    @Override
    public VoxelShape getCollisionShape() {
        return getBlockData().getCollisionShape(getLocation());
    }

    @Override
    public BoundingBox getBoundingBox() {
        BoundingBox all = null;
        for (BoundingBox box : getCollisionShape().getBoundingBoxes()) {
            all = all == null ? box.clone() : all.union(box);
        }
        return all == null ? new BoundingBox() : all.shift(x, y, z);
    }

    @Override
    public RayTraceResult rayTrace(Location start, Vector direction, double distance, FluidCollisionMode fluids) {
        RayTraceResult nearest = null;
        double best = Double.POSITIVE_INFINITY;
        for (BoundingBox box : getCollisionShape().getBoundingBoxes()) {
            RayTraceResult hit = box.clone().shift(x, y, z).rayTrace(start.toVector(), direction, distance);
            double away = hit == null ? best : hit.getHitPosition().distanceSquared(start.toVector());
            if (away < best) {
                best = away;
                nearest = new RayTraceResult(hit.getHitPosition(), this, hit.getHitBlockFace());
            }
        }
        return nearest;
    }

    @Override
    public PistonMoveReaction getPistonMoveReaction() {
        return getBlockData().getPistonMoveReaction();
    }

    private void order(String what) {
        RareStates.order(this, what, Compound.EMPTY);
    }

    @Override
    public void tick() {
        order("tick");
    }

    @Override
    public void randomTick() {
        order("randomTick");
    }

    @Override
    public void fluidTick() {
        order("fluidTick");
    }

    @Override
    public SoundGroup getBlockSoundGroup() {
        return getBlockData().getSoundGroup();
    }

    @Override
    public boolean canPlace(BlockData data) {
        return data.isSupported(getLocation());
    }

    @Override
    public boolean isPreferredTool(ItemStack tool) {
        return getBlockData().isPreferredTool(tool);
    }

    @Override
    public boolean isValidTool(ItemStack tool) {
        return !getDrops(tool).isEmpty();
    }

    @Override
    public boolean breakNaturally() {
        return breakNaturally(null);
    }

    @Override
    public boolean breakNaturally(ItemStack tool) {
        return Live.core().blockBreakNaturally(world.id(), x, y, z, Stacks.toWire(tool), tool == null);
    }

    @Override
    public boolean breakNaturally(boolean effect, boolean experience) {
        return breakNaturally(null, effect, experience);
    }

    @Override
    public boolean breakNaturally(ItemStack tool, boolean effect, boolean experience) {
        return breakNaturally(tool, effect, experience, false);
    }

    @Override
    public boolean breakNaturally(ItemStack tool, boolean effect, boolean experience, boolean forceEffect) {
        int state = state();
        boolean broken = experience ? Live.core().blockBreakWhole(world.id(), x, y, z, Stacks.toWire(tool), tool == null) : breakNaturally(tool);
        if (broken && effect || forceEffect) {
            Live.core().worldEffect(world.id(), x, y, z, BREAKS, state, new int[0]);
        }
        return broken;
    }

    // ---- power and growth ----

    private int power(int face, boolean strong) {
        return Live.core().blockPower(world.id(), x, y, z, face, strong);
    }

    private static int side(BlockFace face) {
        int number = Places.number(face);
        if (number == EVERY_SIDE && face != BlockFace.SELF) {
            throw new IllegalArgumentException("a block has no side " + face);
        }
        return number;
    }

    @Override
    public boolean isBlockPowered() {
        return power(EVERY_SIDE, true) > 0;
    }

    @Override
    public boolean isBlockIndirectlyPowered() {
        return power(EVERY_SIDE, false) > 0;
    }

    @Override
    public boolean isBlockFacePowered(BlockFace face) {
        return power(side(face), true) > 0;
    }

    @Override
    public boolean isBlockFaceIndirectlyPowered(BlockFace face) {
        return Values.current().protocol() < FEELS_WIRES ? isBlockFacePowered(face) : getBlockPower(face) > 0;
    }

    @Override
    public int getBlockPower(BlockFace face) {
        return power(side(face), false);
    }

    @Override
    public int getBlockPower() {
        return power(EVERY_SIDE, false);
    }

    @Override
    public boolean applyBoneMeal(BlockFace face) {
        return Live.core().blockFertilize(world.id(), x, y, z);
    }

    @Override
    public double getTemperature() {
        return Weathers.temperature(getBiome());
    }

    @Override
    public double getHumidity() {
        return Weathers.humidity(getBiome());
    }

    @Override
    public Collection<ItemStack> getDrops() {
        return getDrops(null);
    }

    @Override
    public Collection<ItemStack> getDrops(ItemStack tool) {
        return getDrops(tool, null);
    }

    @Override
    public Collection<ItemStack> getDrops(ItemStack tool, Entity entity) {
        return Live.core().blockDrops(world.id(), x, y, z, Stacks.toWire(tool), tool == null, Entities.idOf(entity)).stream()
                .map(Stacks::fromWire).collect(Collectors.toList());
    }

    @Override
    public float getBreakSpeed(Player player) {
        BlockData data = getBlockData();
        float hardness = data.getMaterial().getHardness();
        ItemStack tool = player.getInventory().getItemInMainHand();
        float divisor = data.isPreferredTool(tool) ? 30 : 100;
        return hardness < 0 ? 0 : hardness == 0 ? Float.POSITIVE_INFINITY
                : data.getDestroySpeed(tool, true) / hardness / divisor;
    }

    @Override
    public String translationKey() {
        return getType().translationKey();
    }

    @Override
    public String getTranslationKey() {
        return translationKey();
    }

    private Place place() {
        return new Place(x, y, z);
    }

    @Override
    public void setMetadata(String key, MetadataValue value) {
        world.blockMetadata().set(place(), key, value);
    }

    @Override
    public List<MetadataValue> getMetadata(String key) {
        return world.blockMetadata().get(place(), key);
    }

    @Override
    public boolean hasMetadata(String key) {
        return world.blockMetadata().has(place(), key);
    }

    @Override
    public void removeMetadata(String key, Plugin plugin) {
        world.blockMetadata().remove(place(), key, plugin);
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostBlock block && block.x == x && block.y == y && block.z == z && block.world == world;
    }

    @Override
    public int hashCode() {
        return ((y * 31 + z) * 31 + x) * 31 + world.id();
    }

    @Override
    public String toString() {
        return "CraftBlock{pos=" + x + ", " + y + ", " + z + ", type=" + getType() + ", data=" + getBlockData() + "}";
    }
}
