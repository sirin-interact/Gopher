package gopher.live.inventory;

import gopher.live.LiveServer;
import gopher.synth.MethodRef;
import gopher.value.component.ComponentShapes;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.util.Arrays;
import java.util.Map;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.block.DoubleChest;
import org.bukkit.block.data.type.Chest;
import org.bukkit.inventory.DoubleChestInventory;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.Recipe;

/** Slots with a name, such as the fuel of a furnace. */
public final class SlotNames {
    private static final Map<String, Integer> SLOTS = Map.ofEntries(
            Map.entry("FurnaceInventory Smelting", 0), Map.entry("FurnaceInventory Fuel", 1),
            Map.entry("FurnaceInventory Result", 2), Map.entry("BrewerInventory Ingredient", 3),
            Map.entry("BrewerInventory Fuel", 4), Map.entry("AnvilInventory FirstItem", 0),
            Map.entry("AnvilInventory SecondItem", 1), Map.entry("AnvilInventory Result", 2),
            Map.entry("GrindstoneInventory UpperItem", 0), Map.entry("GrindstoneInventory LowerItem", 1),
            Map.entry("GrindstoneInventory Result", 2), Map.entry("SmithingInventory InputTemplate", 0),
            Map.entry("SmithingInventory InputEquipment", 1), Map.entry("SmithingInventory InputMineral", 2),
            Map.entry("SmithingInventory Result", 3), Map.entry("CartographyInventory Result", 2),
            Map.entry("StonecutterInventory InputItem", 0), Map.entry("StonecutterInventory Result", 1),
            Map.entry("EnchantingInventory Item", 0), Map.entry("EnchantingInventory Secondary", 1),
            Map.entry("BeaconInventory Item", 0), Map.entry("CraftingInventory Result", 0),
            Map.entry("JukeboxInventory Record", 0), Map.entry("DecoratedPotInventory Item", 0),
            Map.entry("LecternInventory Book", 0), Map.entry("SaddledMountInventory Saddle", 0),
            Map.entry("AbstractHorseInventory Saddle", 0), Map.entry("ArmoredMountInventory Armor", 1),
            Map.entry("ArmoredHorseInventory Armor", 1), Map.entry("LlamaInventory Decor", 1));
    private static final MethodHandle GET;
    private static final MethodHandle SET;

    static {
        MethodHandles.Lookup lookup = MethodHandles.lookup();
        try {
            GET = lookup.findStatic(SlotNames.class, "get", MethodType.methodType(Object.class, int.class, Object.class));
            SET = lookup.findStatic(SlotNames.class, "set",
                    MethodType.methodType(Object.class, int.class, Object.class, Object.class));
        } catch (ReflectiveOperationException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    private SlotNames() {}

    private static Object get(int slot, Object self) {
        return ((Inventory) self).getItem(slot);
    }

    private static Object set(int slot, Object self, Object item) {
        ((Inventory) self).setItem(slot, (ItemStack) item);
        return null;
    }

    private static Integer find(MethodRef method) {
        boolean reads = method.name().startsWith("get") && method.arity() == 0;
        boolean writes = method.name().startsWith("set") && method.arity() == 1;
        String owner = method.owner().substring(method.owner().lastIndexOf('.') + 1);
        return reads || writes ? SLOTS.get(owner + ' ' + method.name().substring(3)) : null;
    }

    public static boolean covers(MethodRef method) {
        return find(method) != null;
    }

    /** Used by the class generator for every method that no other class implements. */
    public static MethodHandle bind(MethodRef method) {
        Integer slot = find(method);
        if (slot == null) {
            return null;
        }
        MethodHandle bound = MethodHandles.insertArguments(method.arity() == 0 ? GET : SET, 0, slot);
        return method.arity() == 0
                ? MethodHandles.dropArguments(bound, 1, Object[].class) : bound.asSpreader(Object[].class, 1);
    }

    /** The result is the first slot, the grid follows. */
    public static final class Crafting {
        private Crafting() {}

        public static ItemStack[] getMatrix(HostInventory self) {
            return Arrays.copyOfRange(self.getContents(), 1, self.getSize());
        }

        /** Null when nothing comes of what lies in the grid. */
        public static Recipe getRecipe(HostInventory self) {
            return Bukkit.getCraftingRecipe(getMatrix(self), Bukkit.getWorlds().getFirst());
        }

        public static void setMatrix(HostInventory self, ItemStack[] matrix) {
            if (matrix.length > self.getSize() - 1) {
                throw new IllegalArgumentException(matrix.length + " items do not fit into the grid");
            }
            for (int i = 0; i < self.getSize() - 1; i++) {
                self.setItem(i + 1, i < matrix.length ? matrix[i] : null);
            }
        }
    }

    /** What goes into a furnace, a blast furnace or a smoker. */
    public static final class Furnaces {
        private static final String FUEL = "minecraft:cooking_fuel";

        private Furnaces() {}

        /** Since 26.4 a single stack may be fuel, or may not be any more. */
        public static boolean isFuel(Inventory self, ItemStack item) {
            if (item == null || item.isEmpty()) {
                return false;
            }
            Compound own = Stacks.unwrap(item).patch();
            return own.has(FUEL) || !own.has(ComponentShapes.REMOVED + FUEL) && item.getType().isFuel();
        }

        public static boolean canSmelt(Inventory self, ItemStack item) {
            return item != null && !item.isEmpty() && ((LiveServer) Bukkit.getServer()).cooks(self.getType(), item);
        }
    }

    public static final class Smithing {
        private Smithing() {}

        /** Null when nothing comes of what lies there. */
        public static Recipe getRecipe(Inventory self) {
            return ((LiveServer) Bukkit.getServer()).forged(self.getItem(0), self.getItem(1), self.getItem(2));
        }
    }

    /** The location of the inventory is that of the half with the first slots, which the API calls the left one. */
    public static final class DoubleChests {
        private DoubleChests() {}

        public static Inventory getLeftSide(HostInventory self) {
            return HalfInventory.of(self, 0, self.getLocation());
        }

        public static Inventory getRightSide(HostInventory self) {
            Location left = self.getLocation();
            Block block = left.getBlock();
            if (block.getBlockData() instanceof Chest chest && chest.getType() != Chest.Type.SINGLE) {
                BlockFace facing = chest.getFacing();
                BlockFace clockwise = switch (facing) {
                    case NORTH -> BlockFace.EAST;
                    case EAST -> BlockFace.SOUTH;
                    case SOUTH -> BlockFace.WEST;
                    default -> BlockFace.NORTH;
                };
                BlockFace other = chest.getType() == Chest.Type.LEFT ? clockwise : clockwise.getOppositeFace();
                return HalfInventory.of(self, self.getSize() / 2, block.getRelative(other).getLocation());
            }
            return HalfInventory.of(self, self.getSize() / 2, left);
        }

        public static DoubleChest getHolder(HostInventory self) {
            return new DoubleChest((DoubleChestInventory) self);
        }
    }
}
