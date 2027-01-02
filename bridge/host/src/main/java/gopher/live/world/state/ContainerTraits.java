package gopher.live.world.state;

import gopher.gen.OpException;
import gopher.live.FieldTable;
import gopher.live.Live;
import gopher.live.inventory.HostInventory;
import gopher.live.inventory.LocalInventory;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.text.Texts;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Consumer;
import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.entity.Cat;
import org.bukkit.entity.Projectile;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.inventory.DoubleChestInventory;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;
import org.bukkit.projectiles.BlockProjectileSource;
import org.bukkit.util.BoundingBox;
import org.bukkit.util.Vector;

/** Blocks with items in them. In the world plugins see the real content, elsewhere what the copy has saved. */
public final class ContainerTraits {
    private static final String ITEMS = "Items";
    private static final String SLOT = "Slot";
    /** Blocks with a single slot save what is in it under a name of its own. */
    private static final Map<InventoryType, String> SINGLE = Map.of(InventoryType.JUKEBOX, OfJukebox.RECORD,
            InventoryType.LECTERN, "Book", InventoryType.DECORATED_POT, "item");

    private ContainerTraits() {}

    public static Inventory getInventory(HostBlockState self) {
        return inventory(self, true);
    }

    private static Inventory inventory(HostBlockState self, boolean whole) {
        HostInventory real = self.hasPlace() ? Live.inventories().of(self.getBlock(), whole) : null;
        HostInventory held = gone(self, real, whole);
        if (held != null || real != null) {
            return held != null ? held : real;
        }
        return self.home() == null ? getSnapshotInventory(self) : inLand(self.home(), typeOf(self.getType()));
    }

    /** The items of a block in land that is still being made, which need no update. */
    private static Inventory inLand(HostBlockState.Home home, InventoryType type) {
        return LocalInventory.of(type, type.getDefaultSize(), null, itemsIn(known(home.tile()), type),
                items -> home.tile(withItems(known(home.tile()), type, items)));
    }

    private static Compound known(Compound inside) {
        return inside == null ? Compound.EMPTY : inside;
    }

    /** The inventory that the block had when the state was made, if that has gone since, or null. There may be another block with one. */
    private static HostInventory gone(HostBlockState self, HostInventory real, boolean whole) {
        if (self.held() == 0 || real != null && (real.id() == self.held()
                || whole && real instanceof DoubleChestInventory && Live.inventories().of(self.getBlock(), false).id() == self.held())) {
            return null;
        }
        try {
            return Live.inventories().byId(self.held());
        } catch (OpException e) {
            Live.requireGone(e); // nobody has asked for it in a long time
            return null;
        }
    }

    /** What a state without a copy has inside when its block has gone. Some of the items may have dropped, or all when nobody knows. */
    static Compound left(HostBlockState self, Compound inside) {
        if (self.held() == 0) {
            return inside;
        }
        HostInventory held = gone(self, null, false);
        if (held == null && Live.onServerThread()) { // others only copy the state, which goes on showing the old items
            self.forget();
        }
        ItemStack[] there = held == null ? new ItemStack[0] : held.getContents();
        List<Object> items = new ArrayList<>();
        for (int i = 0; i < there.length; i++) {
            if (there[i] != null && !there[i].isEmpty()) {
                items.add(((Compound) FieldTable.stored(there[i])).with(SLOT, (byte) i));
            }
        }
        String kind = self.kindOfTile(); // the state may be one of another block by now
        InventoryType type = typeOf(kind.substring(kind.indexOf(':') + 1).toUpperCase(Locale.ROOT));
        return withItems(inside == null ? Compound.EMPTY : inside, type, items);
    }

    public static Inventory getSnapshotInventory(HostBlockState self) {
        if (self.shown() != null) {
            return self.shown();
        }
        InventoryType type = typeOf(self.getType());
        LocalInventory inventory = LocalInventory.of(type, type.getDefaultSize(),
                self instanceof InventoryHolder holder ? holder : null, itemsIn(known(self.tile()), type), items -> {
                    self.change(inside -> withItems(inside, type, items));
                    if (type == InventoryType.JUKEBOX) {
                        OfJukebox.show(self);
                    }
                });
        // From then on players change what is in it, and whoever asks the state has to get that.
        inventory.whenShown(() -> {
            self.shown(inventory);
            self.twin(inside -> withItems(inside == null ? Compound.EMPTY : inside, type, inventory.saved()));
        });
        return inventory;
    }

    private static List<Object> itemsIn(Compound inside, InventoryType type) {
        String single = SINGLE.get(type);
        if (single == null) {
            return Nbt.list(inside.get(ITEMS));
        }
        return inside.get(single) instanceof Compound item && !item.isEmpty() ? List.of(item.with(SLOT, (byte) 0)) : List.of();
    }

    private static Compound withItems(Compound inside, InventoryType type, List<Object> items) {
        String single = SINGLE.get(type);
        if (type == InventoryType.JUKEBOX) {
            return OfJukebox.with(inside, items.isEmpty() ? Compound.EMPTY : ((Compound) items.getFirst()).without(SLOT));
        }
        if (items.isEmpty()) {
            return inside.without(single == null ? ITEMS : single);
        }
        return single == null ? inside.with(ITEMS, items) : inside.with(single, ((Compound) items.getFirst()).without(SLOT));
    }

    private static InventoryType typeOf(Material material) {
        return typeOf(material.name());
    }

    private static InventoryType typeOf(String name) {
        if (name.endsWith("SHULKER_BOX")) {
            return InventoryType.SHULKER_BOX;
        }
        if (name.endsWith("CHEST")) {
            return InventoryType.CHEST;
        }
        if (name.endsWith("_SHELF")) {
            return InventoryType.valueOf("SHELF");
        }
        return name.equals("BREWING_STAND") ? InventoryType.BREWING : InventoryType.valueOf(name);
    }

    public static final class OfChest {
        private OfChest() {}

        public static Inventory getBlockInventory(HostBlockState self) {
            return inventory(self, false);
        }

        /** Something solid keeps the lid down, or a cat that sits on it. */
        public static boolean isBlocked(HostBlockState self) {
            return OfEnderChest.isBlocked(self) || self.hasPlace() && !self.getWorld().getNearbyEntities(
                    BoundingBox.of(self.getBlock().getRelative(0, 1, 0)), being -> being instanceof Cat cat && cat.isSitting()).isEmpty();
        }
    }

    public static final class OfEnderChest {
        private OfEnderChest() {}

        public static boolean isBlocked(HostBlockState self) {
            return self.hasPlace() && self.getBlock().getRelative(0, 1, 0).getBlockData().isOccluding();
        }
    }

    public static final class OfJukebox {
        private static final String RECORD = "RecordItem";
        private static final String TICKS = "ticks_since_song_started";

        private OfJukebox() {}

        /** A new record begins to play as soon as the world has it. */
        static Compound with(Compound inside, Compound record) {
            return record.isEmpty() ? inside.without(RECORD).without(TICKS)
                    : record.equals(inside.get(RECORD)) ? inside : inside.with(RECORD, record).with(TICKS, 0L);
        }

        /** The block shows whether there is a record. */
        static void show(HostBlockState self) {
            if (self.getBlockData() instanceof org.bukkit.block.data.type.Jukebox box && box.hasRecord() != hasRecord(self)) {
                self.setBlockData(box.merge(self.getType().createBlockData("[has_record=" + hasRecord(self) + "]")));
            }
        }

        public static void setRecord(HostBlockState self, ItemStack record) {
            self.change(inside -> with(inside, (Compound) FieldTable.stored(record)));
            show(self);
        }

        public static boolean hasRecord(HostBlockState self) {
            return !((Compound) self.field(RECORD)).isEmpty();
        }

        public static boolean isPlaying(HostBlockState self) {
            return hasRecord(self) && self.field(TICKS) instanceof Number;
        }

        public static Material getPlaying(HostBlockState self) {
            Compound record = (Compound) self.field(RECORD);
            return record.isEmpty() ? Material.AIR : Stacks.fromForeign(record).getType();
        }

        public static void setPlaying(HostBlockState self, Material record) {
            setRecord(self, record == null || record.isAir() ? null : new ItemStack(record));
        }
    }

    public static final class OfCampfire {
        private static final int SPOTS = 4;

        private OfCampfire() {}

        public static int getSize(HostBlockState self) {
            return SPOTS;
        }

        private static Inventory spots(HostBlockState self) {
            return LocalInventory.of(InventoryType.HOPPER, SPOTS, null, Nbt.list(self.field(ITEMS)),
                    items -> self.field(ITEMS, items));
        }

        public static ItemStack getItem(HostBlockState self, int spot) {
            return spots(self).getItem(spot);
        }

        public static void setItem(HostBlockState self, int spot, ItemStack item) {
            spots(self).setItem(spot, item);
        }

        private static int time(HostBlockState self, String field, int spot) {
            List<Object> times = Nbt.list(self.field(field));
            return spot >= times.size() ? 0 : ((Number) times.get(spot)).intValue();
        }

        private static void time(HostBlockState self, String field, int spot, int ticks) {
            int[] times = new int[SPOTS];
            for (int i = 0; i < SPOTS; i++) {
                times[i] = i == spot ? ticks : time(self, field, i);
            }
            self.field(field, times);
        }

        public static int getCookTime(HostBlockState self, int spot) {
            return time(self, "CookingTimes", spot);
        }

        public static void setCookTime(HostBlockState self, int spot, int ticks) {
            time(self, "CookingTimes", spot, ticks);
        }

        public static int getCookTimeTotal(HostBlockState self, int spot) {
            return time(self, "CookingTotalTimes", spot);
        }

        public static void setCookTimeTotal(HostBlockState self, int spot, int ticks) {
            time(self, "CookingTotalTimes", spot, ticks);
        }
    }

    public static final class OfDispenser {
        private OfDispenser() {}

        /** Who shoots when a dispenser does. It can launch nothing by itself. */
        public static BlockProjectileSource getBlockProjectileSource(HostBlockState self) {
            Block block = self.getBlock();
            return new BlockProjectileSource() {
                @Override
                public Block getBlock() {
                    return block;
                }

                @Override
                public <T extends Projectile> T launchProjectile(Class<? extends T> type,
                        Vector velocity, Consumer<? super T> change) {
                    return block.getWorld().spawn(block.getLocation().add(0.5, 0.5, 0.5), type, projectile -> {
                        if (velocity != null) {
                            projectile.setVelocity(velocity);
                        }
                        if (change != null) {
                            change.accept(projectile);
                        }
                    });
                }
            };
        }
    }

    public static final class Lid {
        /** Lids that a plugin holds open. The core forgets that together with the chunk. */
        private static final Set<Block> HELD = ConcurrentHashMap.newKeySet();

        private Lid() {}

        /** Whether a plugin holds it open. Those who look into it do not count, as on Paper. */
        public static boolean isOpen(HostBlockState self) {
            if (!self.hasPlace() || !Live.onServerThread()) {
                return self.hasPlace() && HELD.contains(self.getBlock());
            }
            return self.getWorld().isChunkLoaded(self.getX() >> 4, self.getZ() >> 4)
                    && RareStates.order(self.getBlock(), "open", Compound.EMPTY) instanceof Number open && open.intValue() != 0;
        }

        public static void open(HostBlockState self) {
            if (Live.core().blockLid(self.getWorld().id(), self.getX(), self.getY(), self.getZ(), true)) {
                HELD.add(self.getBlock());
            }
        }

        public static void close(HostBlockState self) {
            Live.core().blockLid(self.getWorld().id(), self.getX(), self.getY(), self.getZ(), false);
            HELD.remove(self.getBlock());
        }
    }

    /** A lock is a condition on the item in the hand. The old form knew only its name. */
    public static final class Lock {
        private static final String LOCK = "lock";
        private static final String NAME = "minecraft:custom_name";

        private Lock() {}

        public static boolean isLocked(HostBlockState self) {
            return !((Compound) self.field(LOCK)).isEmpty();
        }

        public static String getLock(HostBlockState self) {
            Compound components = ((Compound) self.field(LOCK)).compound("components");
            Object name = components == null ? null : components.get(NAME);
            return name == null ? "" : Texts.toLegacy(Texts.fromNbt(name));
        }

        public static void setLock(HostBlockState self, String name) {
            self.field(LOCK, name == null || name.isEmpty() ? Compound.EMPTY : Compound.of("components",
                    Compound.of(NAME, Texts.toNbt(Texts.fromLegacy(name)))));
        }

        public static void setLockItem(HostBlockState self, ItemStack key) {
            Compound item = key == null || key.isEmpty() ? null : Stacks.toTemplate(key);
            self.field(LOCK, item == null ? Compound.EMPTY : Compound.builder()
                    .put("items", item.string("id")).put("components", item.compound("components")).build());
        }
    }
}
