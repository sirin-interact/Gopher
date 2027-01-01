package gopher.value.block;

import gopher.value.Values;
import gopher.value.block.StateTable.Flag;
import gopher.value.item.HostStack;
import gopher.value.item.ItemKind;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import java.util.Collection;
import java.util.List;
import java.util.Set;
import org.bukkit.Color;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.SoundGroup;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.block.BlockState;
import org.bukkit.block.BlockSupport;
import org.bukkit.block.PistonMoveReaction;
import org.bukkit.block.data.BlockData;
import org.bukkit.block.structure.Mirror;
import org.bukkit.block.structure.StructureRotation;
import org.bukkit.inventory.ItemStack;
import org.bukkit.util.BoundingBox;
import org.bukkit.util.VoxelShape;

/** A block state. The accessors of its properties are generated. */
public abstract class HostBlockData implements BlockData {
    private static final int QUARTERS = 4;

    private BlockKind kind;
    private int state;
    /** The properties that were named in the text this was made from, or null. */
    private Set<String> named;

    void fill(BlockKind kind, int state, Set<String> named) {
        this.kind = kind;
        this.state = state;
        this.named = named;
    }

    /** The Bukkit material can represent several registered blocks. */
    public boolean sameKind(BlockData other) {
        return other instanceof HostBlockData b && kind == b.kind;
    }

    BlockKind kind() {
        return kind;
    }

    /** The number of this state in the version pack. */
    public int state() {
        return state;
    }

    private static StateTable states() {
        return Values.current().blocks().states();
    }

    String get(String property) {
        return kind.value(state, kind.require(property));
    }

    void set(String property, String value) {
        state = kind.with(state, kind.require(property), value);
        named = null;
    }

    @Override
    public Material getMaterial() {
        return kind.material();
    }

    @Override
    public String getAsString() {
        return getAsString(false);
    }

    @Override
    public String getAsString(boolean hideUnspecified) {
        StringBuilder out = new StringBuilder(kind.name());
        char separator = '[';
        for (BlockKind.Property property : kind.properties()) {
            if (!hideUnspecified || named == null || named.contains(property.name())) {
                out.append(separator).append(property.name()).append('=').append(kind.value(state, property));
                separator = ',';
            }
        }
        return separator == '[' ? out.toString() : out.append(']').toString();
    }

    @Override
    public BlockData merge(BlockData data) {
        HostBlockData other = (HostBlockData) data;
        if (other.named == null) {
            throw new IllegalArgumentException("only data made from text knows which of its properties were given");
        }
        if (other.kind != kind) {
            throw new IllegalArgumentException("cannot merge " + other.kind + " into " + kind);
        }
        HostBlockData result = clone();
        for (String property : other.named) {
            result.set(property, other.get(property));
        }
        return result;
    }

    @Override
    public boolean matches(BlockData data) {
        if (!(data instanceof HostBlockData other) || other.kind != kind) {
            return false;
        }
        return other.state == state || other.named != null
                && other.named.stream().allMatch(property -> other.get(property).equals(get(property)));
    }

    @Override
    public HostBlockData clone() {
        return BlockForms.create(kind, state, named);
    }

    @Override
    public SoundGroup getSoundGroup() {
        return states().sounds(state);
    }

    @Override
    public int getLightEmission() {
        return states().light(state);
    }

    @Override
    public boolean isOccluding() {
        return states().has(state, Flag.REDSTONE_CONDUCTOR);
    }

    @Override
    public boolean requiresCorrectToolForDrops() {
        return states().has(state, Flag.REQUIRES_TOOL);
    }

    @Override
    public boolean isPreferredTool(ItemStack tool) {
        return !requiresCorrectToolForDrops() || ToolRules.of(tool).isCorrectFor(kind.name());
    }

    @Override
    public float getDestroySpeed(ItemStack tool, boolean considerEnchants) {
        float speed = ToolRules.of(tool).speedOn(kind.name());
        int efficiency = considerEnchants && speed > 1 && tool instanceof ItemStack stack
                ? efficiency(Stacks.unwrap(stack)) : 0;
        return efficiency == 0 ? speed : speed + efficiency * efficiency + 1;
    }

    private static int efficiency(HostStack stack) {
        return stack.component("minecraft:enchantments") instanceof Compound levels
                ? levels.integer("minecraft:efficiency", 0) : 0;
    }

    @Override
    public PistonMoveReaction getPistonMoveReaction() {
        List<String> names = Values.current().constants("PushReaction");
        return switch (names.isEmpty() ? "" : names.get(states().push(state))) {
            case "popped" -> PistonMoveReaction.BREAK;
            case "immoveable" -> PistonMoveReaction.BLOCK;
            case "ignore_entity" -> PistonMoveReaction.IGNORE;
            case "push" -> PistonMoveReaction.PUSH_ONLY;
            default -> PistonMoveReaction.MOVE;
        };
    }

    @Override
    public boolean isFaceSturdy(BlockFace face, BlockSupport support) {
        int side = switch (face) {
            case DOWN -> 0;
            case UP -> 1;
            case NORTH -> 2;
            case SOUTH -> 3;
            case WEST -> 4;
            case EAST -> 5;
            default -> throw new IllegalArgumentException("a block has no side " + face);
        };
        return states().isSturdy(state, side, support.ordinal());
    }

    @Override
    public VoxelShape getCollisionShape(Location location) {
        return new Shape(states().collision(state));
    }

    public record Shape(Collection<BoundingBox> boxes) implements VoxelShape {
        @Override
        public Collection<BoundingBox> getBoundingBoxes() {
            return boxes;
        }

        @Override
        public boolean overlaps(BoundingBox other) {
            return boxes.stream().anyMatch(other::overlaps);
        }
    }

    @Override
    public Color getMapColor() {
        return states().mapColor(state);
    }

    @Override
    public Material getPlacementMaterial() {
        String item = kind.traits().item();
        ItemKind placed = item == null ? null : Values.current().items().byName(item);
        return placed == null ? Material.AIR : placed.material();
    }

    @Override
    public void rotate(StructureRotation rotation) {
        for (int turns = rotation.ordinal() % QUARTERS; turns > 0; turns--) {
            state = states().rotatedClockwise(state);
        }
        named = null;
    }

    @Override
    public void mirror(Mirror mirror) {
        switch (mirror) {
            case NONE -> { }
            case LEFT_RIGHT -> state = states().mirroredLeftRight(state);
            case FRONT_BACK -> state = states().mirroredFrontBack(state);
        }
        named = null;
    }

    @Override
    public void copyTo(BlockData target) {
        HostBlockData other = (HostBlockData) target;
        for (BlockKind.Property property : kind.properties()) {
            BlockKind.Property same = other.kind.property(property.name());
            String value = kind.value(state, property);
            if (same != null && same.values().contains(value)) {
                other.set(property.name(), value);
            }
        }
    }

    /** Whether a block can stay at a place depends on its neighbours, which only the core knows. */
    @Override
    public boolean isSupported(Block block) {
        return BlockWorld.current().isSupported(this, block.getLocation());
    }

    @Override
    public boolean isSupported(Location location) {
        return BlockWorld.current().isSupported(this, location);
    }

    @Override
    public BlockState createBlockState() {
        return BlockWorld.current().stateOf(this);
    }

    @Override
    public boolean isRandomlyTicked() {
        return states().has(state, Flag.RANDOM_TICKS);
    }

    @Override
    public boolean isReplaceable() {
        return states().has(state, Flag.REPLACEABLE);
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostBlockData data && data.state == state;
    }

    @Override
    public int hashCode() {
        return state;
    }

    @Override
    public String toString() {
        return "CraftBlockData{" + getAsString() + "}";
    }
}
