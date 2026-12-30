package gopher.value;

import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.same;

import gopher.value.block.BlockForms;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import org.bukkit.Axis;
import org.bukkit.Bukkit;
import org.bukkit.Instrument;
import org.bukkit.Material;
import org.bukkit.Note;
import org.bukkit.block.BlockFace;
import org.bukkit.block.BlockSupport;
import org.bukkit.block.PistonMoveReaction;
import org.bukkit.block.data.Bisected;
import org.bukkit.block.data.BlockData;
import org.bukkit.block.data.MultipleFacing;
import org.bukkit.block.data.Orientable;
import org.bukkit.block.data.Rotatable;
import org.bukkit.block.data.type.BrewingStand;
import org.bukkit.block.data.type.ChiseledBookshelf;
import org.bukkit.block.data.type.Door;
import org.bukkit.block.data.type.NoteBlock;
import org.bukkit.block.data.type.PointedDripstone;
import org.bukkit.block.data.type.RedstoneWire;
import org.bukkit.block.data.type.Slab;
import org.bukkit.block.data.type.Stairs;
import org.bukkit.block.data.type.Wall;
import org.bukkit.block.structure.Mirror;
import org.bukkit.block.structure.StructureRotation;
import org.bukkit.inventory.ItemStack;

/** Block states, their text and their accessors. */
final class BlockChecks {
    private BlockChecks() {}

    public static void everyStateIsReadAndPrinted() {
        needsPack();
        int count = Values.current().blocks().stateCount();
        List<String> failed = new ArrayList<>();
        for (int state = 0; state < count; state++) {
            BlockData data = BlockForms.of(state);
            BlockData parsed = Bukkit.createBlockData(data.getAsString());
            if (BlockForms.stateOf(parsed) != state || !data.matches(parsed) || !parsed.equals(data.clone())) {
                failed.add(data.getAsString());
            }
        }
        same(List.of(), failed);
        holds(count > 25_000, "only " + count + " states");
    }

    /** Every accessor that an interface declares works on every block that has the interface. */
    public static void everyAccessorHasItsProperty() throws IllegalAccessException {
        needsPack();
        Set<String> failed = new TreeSet<>();
        int called = 0;
        for (Material material : Material.values()) {
            if (material.isLegacy() || !material.isBlock()) {
                continue;
            }
            BlockData data = material.createBlockData();
            for (Method method : material.asBlockType().getBlockDataClass().getMethods()) {
                boolean own = method.getDeclaringClass() != BlockData.class && method.getParameterCount() == 0;
                if (!own || method.isDefault()) {
                    continue;
                }
                called++;
                try {
                    Object value = method.invoke(data);
                    String setter = method.getName().replaceFirst("^(get|is|has)", "set");
                    for (Method other : data.getClass().getMethods()) {
                        if (other.getName().equals(setter) && other.getParameterCount() == 1
                                && other.getReturnType() == void.class) {
                            other.invoke(data, value);
                        }
                    }
                } catch (InvocationTargetException e) {
                    failed.add(method.getDeclaringClass().getSimpleName() + '.' + method.getName() + " of " + material
                            + ": " + e.getCause());
                }
            }
            if (!data.equals(material.createBlockData())) {
                failed.add(material + " changed when its values were set again");
            }
        }
        same(Set.of(), failed);
        holds(called > 1000, "only " + called + " calls");
    }

    public static void accessorsReadAndWrite() {
        needsPack();
        Stairs stairs = (Stairs) Bukkit.createBlockData("oak_stairs[facing=east]");
        same(BlockFace.EAST, stairs.getFacing());
        same(Bisected.Half.BOTTOM, stairs.getHalf());
        stairs.setHalf(Bisected.Half.TOP);
        stairs.setWaterlogged(true);
        same("minecraft:oak_stairs[facing=east,half=top,shape=straight,waterlogged=true]", stairs.getAsString());
        same(Set.of(BlockFace.NORTH, BlockFace.SOUTH, BlockFace.EAST, BlockFace.WEST), stairs.getFaces());
        fails(IllegalArgumentException.class, () -> stairs.setFacing(BlockFace.UP));
        Door door = (Door) Material.OAK_DOOR.createBlockData();
        door.setHalf(Bisected.Half.TOP);
        holds(door.getAsString().contains("half=upper"), door.getAsString());
        Slab slab = (Slab) Material.STONE_SLAB.createBlockData(data -> ((Slab) data).setType(Slab.Type.DOUBLE));
        same(Slab.Type.DOUBLE, slab.getType());
        Orientable log = (Orientable) Material.OAK_LOG.createBlockData("[axis=x]");
        same(Axis.X, log.getAxis());
        same(Set.of(Axis.values()), log.getAxes());
    }

    public static void unusualPropertiesWork() {
        holds(Material.POINTED_DRIPSTONE.createBlockData() instanceof PointedDripstone, "dripstone is only some spike");
        needsPack();
        MultipleFacing fence = (MultipleFacing) Material.OAK_FENCE.createBlockData();
        fence.setFace(BlockFace.NORTH, true);
        same(Set.of(BlockFace.NORTH), fence.getFaces());
        same(4, fence.getAllowedFaces().size());
        fails(IllegalArgumentException.class, () -> fence.hasFace(BlockFace.UP));
        Wall wall = (Wall) Material.COBBLESTONE_WALL.createBlockData();
        wall.setHeight(BlockFace.EAST, Wall.Height.TALL);
        same(Wall.Height.TALL, wall.getHeight(BlockFace.EAST));
        RedstoneWire wire = (RedstoneWire) Material.REDSTONE_WIRE.createBlockData();
        wire.setFace(BlockFace.WEST, RedstoneWire.Connection.UP);
        wire.setPower(15);
        same(15, wire.getMaximumPower());
        same("minecraft:redstone_wire[east=none,north=none,power=15,south=none,west=up]", wire.getAsString());
        BrewingStand stand = (BrewingStand) Material.BREWING_STAND.createBlockData();
        stand.setBottle(1, true);
        same(Set.of(1), stand.getBottles());
        same(3, stand.getMaximumBottles());
        ChiseledBookshelf shelf = (ChiseledBookshelf) Material.CHISELED_BOOKSHELF.createBlockData();
        shelf.setSlotOccupied(5, true);
        same(Set.of(5), shelf.getOccupiedSlots());
        fails(IllegalArgumentException.class, () -> shelf.isSlotOccupied(6));
        NoteBlock note = (NoteBlock) Material.NOTE_BLOCK.createBlockData();
        note.setInstrument(Instrument.STICKS);
        note.setNote(new Note(7));
        holds(note.getAsString().contains("instrument=hat,note=7"), note.getAsString());
        same(Instrument.STICKS, note.getInstrument());
        Rotatable sign = (Rotatable) Material.OAK_SIGN.createBlockData();
        sign.setRotation(BlockFace.WEST_NORTH_WEST);
        same(BlockFace.WEST_NORTH_WEST, sign.getRotation());
    }

    public static void matchingAndMergingLookOnlyAtWhatWasNamed() {
        needsPack();
        BlockData stairs = Bukkit.createBlockData("oak_stairs[facing=east,half=top]");
        BlockData east = Bukkit.createBlockData("oak_stairs[facing=east]");
        holds(stairs.matches(east) && !east.matches(stairs), "matches");
        same("minecraft:oak_stairs[facing=east]", east.getAsString(true));
        BlockData west = Bukkit.createBlockData("oak_stairs[facing=west]");
        same("minecraft:oak_stairs[facing=west,half=top,shape=straight,waterlogged=false]",
                stairs.merge(west).getAsString());
        fails(IllegalArgumentException.class, () -> stairs.merge(Material.OAK_STAIRS.createBlockData()));
        BlockData spruce = Material.SPRUCE_STAIRS.createBlockData();
        stairs.copyTo(spruce);
        same("minecraft:spruce_stairs[facing=east,half=top,shape=straight,waterlogged=false]", spruce.getAsString());
    }

    public static void brokenTextIsRefused() {
        for (String text : List.of("", "nothing", "stone[", "stone[a=b]", "oak_stairs[facing]",
                "oak_stairs[facing=up]", "oak_stairs[facing=east,facing=west]", "oak_stairs]")) {
            fails(IllegalArgumentException.class, () -> Bukkit.createBlockData(text));
        }
        fails(IllegalArgumentException.class, () -> Bukkit.createBlockData(Material.STICK));
    }

    public static void statesKnowTheirProperties() {
        needsPack();
        BlockData stone = Material.STONE.createBlockData();
        holds(stone.isOccluding() && stone.requiresCorrectToolForDrops() && !stone.isReplaceable(), "stone");
        holds(stone.isFaceSturdy(BlockFace.UP, BlockSupport.FULL), "stone carries");
        holds(!Material.OAK_FENCE.createBlockData().isFaceSturdy(BlockFace.UP, BlockSupport.FULL), "a fence does not");
        holds(stone.isPreferredTool(new ItemStack(Material.WOODEN_PICKAXE)), "a pickaxe breaks stone");
        holds(!stone.isPreferredTool(new ItemStack(Material.STICK)), "a stick does not");
        same(8f, stone.getDestroySpeed(new ItemStack(Material.DIAMOND_PICKAXE)));
        same(15, Material.GLOWSTONE.createBlockData().getLightEmission());
        same(PistonMoveReaction.BLOCK, Material.OBSIDIAN.createBlockData().getPistonMoveReaction());
        same(1, stone.getCollisionShape(null).getBoundingBoxes().size());
        same("block.stone.break", stone.getSoundGroup().getBreakSound().getKey().getKey());
        same(Material.STONE, stone.getPlacementMaterial());
        same(Material.REDSTONE, Material.REDSTONE_WIRE.createBlockData().getPlacementMaterial());
        holds(Material.WHEAT.createBlockData().isRandomlyTicked(), "wheat grows");
        BlockData stairs = Bukkit.createBlockData("oak_stairs[facing=east]");
        stairs.rotate(StructureRotation.CLOCKWISE_90);
        same(BlockFace.SOUTH, ((Stairs) stairs).getFacing());
        stairs.mirror(Mirror.LEFT_RIGHT);
        same(BlockFace.NORTH, ((Stairs) stairs).getFacing());
    }

    public static void materialsKnowTheirProperties() {
        needsPack();
        holds(Material.STONE.isSolid() && !Material.TORCH.isSolid() && !Material.COBWEB.isSolid(), "solid");
        holds(Material.OAK_PLANKS.isBurnable() && Material.OAK_PLANKS.isFlammable() && !Material.STONE.isBurnable(), "fire");
        holds(Material.SAND.hasGravity() && !Material.STONE.hasGravity(), "gravity");
        holds(Material.CHEST.isInteractable() && !Material.STONE.isInteractable(), "interactable");
        holds(Material.AIR.isAir() && Material.CAVE_AIR.isAir() && !Material.STONE.isAir(), "air");
        holds(!Material.TORCH.isCollidable() && Material.STONE.isCollidable(), "collision");
        same(1.5f, Material.STONE.getHardness());
        same(6f, Material.STONE.getBlastResistance());
        same(0.98f, Material.ICE.getSlipperiness());
        same(Material.STONE, Material.STONE.asBlockType().getItemType().asMaterial());
        same(80, Material.OAK_STAIRS.asBlockType().createBlockDataStates().size());
    }
}
