package gopher.live.inventory;

import gopher.boot.HostContext;
import gopher.gen.Item;
import gopher.gen.Num;
import gopher.live.Lent;
import gopher.live.Live;
import gopher.live.entity.EquipmentSlots;
import gopher.live.entity.HostEntity;
import gopher.live.player.HostPlayer;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import java.lang.ref.WeakReference;
import java.util.ArrayList;
import java.util.List;
import java.util.function.Consumer;
import org.bukkit.Location;
import org.bukkit.entity.HumanEntity;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.PlayerInventory;

/** What a player carries: the hotbar, the storage, armor from the feet up, the off hand, body and saddle. */
public abstract class HostPlayerInventory extends SlotInventory implements PlayerInventory, EquipmentSlots {
    static final String CLASS = "org.bukkit.craftbukkit.inventory.CraftInventoryPlayer";
    static final int STORAGE = 36;
    static final int SIZE = 43;
    private static final int HOTBAR = 9;
    private static final int FEET = 36;
    private static final int HEAD = 39;
    static final int OFF_HAND = 40;
    private static final int BODY = 41;
    private static final int SADDLE = 42;

    private HumanEntity owner;
    private HostEntity entity;
    /** The content at the end, once the player has left. */
    private List<HostStack> last;

    // Only the server thread uses these decoded values. Neither plugins nor
    // inventory operations that edit their arguments receive them directly.
    private static final int MAX_PATCH_BYTES = 32 * 1024;
    private Reading reading;

    private static final class Reading {
        final int player;
        final int revision;
        final HostStack[] slots = new HostStack[SIZE];
        int remaining = MAX_PATCH_BYTES;
        List<HostStack> all;
        /** How many slots plugins have asked for one by one, and the last of them. */
        int singles;
        int latest = -1;
        boolean isLarge;

        Reading(int player, int revision) {
            this.player = player;
            this.revision = revision;
        }
    }

    private boolean hasCurrentOwner() {
        return entity instanceof HostPlayer player && player.isInWorld() && Live.players().isCurrent(player);
    }

    private Reading current() {
        if (!Live.onServerThread()) {
            return null;
        }
        Lent.hurry(); // as before every op: plugins may have changed an item in its official form
        int id = owner.getEntityId();
        int revision = hasCurrentOwner() ? Live.region().inventoryRevision(id) : -1;
        if (revision <= 0) {
            reading = null;
        } else if (reading == null || reading.player != id || reading.revision != revision) {
            reading = new Reading(id, revision);
        }
        return reading;
    }

    public static HostPlayerInventory of(HumanEntity owner) {
        HostPlayerInventory inventory = HostContext.current().synthesizer().create(CLASS);
        inventory.owner = owner;
        inventory.entity = (HostEntity) owner;
        return inventory;
    }

    public void remember() {
        views = null;
        reading = null;
        last = readAll();
    }

    private List<HostStack> atTheEnd() {
        List<HostStack> known = last;
        List<HostStack> copy = new ArrayList<>(SIZE);
        for (int i = 0; i < SIZE; i++) {
            copy.add(known == null ? Stacks.empty() : known.get(i).clone());
        }
        return copy;
    }

    @Override
    public int getSize() {
        return SIZE;
    }

    @Override
    public ItemStack getItem(int slot) {
        // Only a read past the end yields an empty slot. Negative indices still fail.
        return slot >= SIZE ? null : super.getItem(slot);
    }

    @Override
    protected int storageSize() {
        return STORAGE;
    }

    @Override
    protected HostStack read(int slot) {
        Reading active = current();
        if (active != null && active.slots[slot] != null) {
            return active.slots[slot];
        }
        if (active != null && active.latest != slot) {
            active.latest = slot;
            if (++active.singles > SlotReads.SINGLY && !active.isLarge) {
                return load(active).get(slot);
            }
        }
        Item item = entity.ask(id -> Live.core().playerInvItem(id, (short) slot));
        if (item == null) {
            return atTheEnd().get(slot);
        }
        HostStack stack = Stacks.fromWire(item);
        if (active != null && item.patch().length <= active.remaining && active == current()) {
            active.remaining -= item.patch().length;
            active.slots[slot] = stack;
        }
        return stack;
    }

    @Override
    protected List<HostStack> inspect() {
        Reading active = current();
        return active != null && active.all != null ? active.all : load(active);
    }

    @Override
    protected List<HostStack> readAll() {
        return load(null);
    }

    private List<HostStack> load(Reading active) {
        List<Item> items = entity.ask(Live.core()::playerInvAll);
        if (items == null) {
            return atTheEnd();
        }
        List<HostStack> all = new ArrayList<>(SIZE);
        long bytes = 0;
        for (Item item : items) {
            bytes += item.patch().length;
            all.add(Stacks.fromWire(item));
        }
        if (active != null && active == current()) {
            active.isLarge = bytes > MAX_PATCH_BYTES;
            if (!active.isLarge && all.size() == SIZE) {
                all.toArray(active.slots);
                active.all = all;
            }
        }
        return all;
    }

    @Override
    protected void write(int slot, ItemStack item) {
        if (Live.onServerThread() && views != null) {
            views[slot] = null;
        }
        store(slot, item);
    }

    private void store(int slot, ItemStack item) {
        entity.change(core -> core.playerSetInvItem(owner.getEntityId(), (short) slot, Stacks.toWire(item)));
        Lent.changed();
    }

    @Override
    protected void writeAll(List<ItemStack> items) {
        if (Live.onServerThread()) {
            views = null;
        }
        List<Item> stored = items.stream().map(Stacks::toWire).toList();
        entity.change(core -> core.playerSetInvAll(owner.getEntityId(), stored));
        Lent.changed();
    }

    // Distinct wrappers for one slot share the same item. A retained wrapper
    // must not keep a player alive, or an inventory keep unused items alive.
    private static final class View extends WeakReference<HostPlayerInventory> implements Consumer<HostStack> {
        private final int slot;
        private WeakReference<HostStack> item;

        View(HostPlayerInventory inventory, int slot) {
            super(inventory);
            this.slot = slot;
        }

        HostStack open(HostStack content) {
            HostStack stack = Stacks.mirror(content, this);
            item = new WeakReference<>(stack);
            return stack;
        }

        @Override
        public void accept(HostStack changed) {
            if (!Live.onServerThread()) {
                // The slot gets it as soon as the server has time, unless something else is there by then.
                Live.nextTick(() -> write(changed));
                return;
            }
            write(changed);
        }

        private void write(HostStack changed) {
            HostPlayerInventory inventory = get();
            if (inventory != null && item.get() == changed) {
                inventory.writeBack(slot, this, changed);
            }
        }
    }

    private View[] views;
    private int viewsPlayer;
    private long viewsRevision;

    private boolean refreshViews() {
        int id = owner.getEntityId();
        if (views == null || viewsPlayer != id) {
            views = new View[SIZE];
            viewsPlayer = id;
            viewsRevision = 0;
        }
        int revision = Live.region().inventoryRevision(id);
        if (revision > 0 && (viewsRevision == 0 || revision == viewsRevision)) {
            viewsRevision = revision;
            return true;
        }
        View[] tracked = views;
        var changes = entity.ask(player -> Live.core().playerInvChanges(player, viewsRevision));
        if (tracked != views || owner.getEntityId() != id || changes == null || changes.revision() <= 0) {
            return false;
        }
        for (long dirty = changes.slots(); dirty != 0; dirty &= dirty - 1) {
            views[Long.numberOfTrailingZeros(dirty)] = null;
        }
        viewsRevision = changes.revision();
        return true;
    }

    @Override
    protected ItemStack live(int slot, HostStack content) {
        if (content.isEmpty()) {
            return null;
        }
        if (!Live.onServerThread() || entity.isGone()) {
            return content;
        }
        if (!refreshViews()) {
            return content.clone();
        }
        HostStack stack = views[slot] == null ? null : views[slot].item.get();
        if (stack == null) {
            View view = new View(this, slot);
            stack = view.open(content);
            views[slot] = view;
        }
        return stack.view();
    }

    private void writeBack(int slot, View view, HostStack stack) {
        if (entity.isGone() || views == null || views[slot] != view || !refreshViews() || views[slot] != view) {
            return;
        }
        // An edit replaces the wire value once but keeps the same live item.
        // This also covers reducing a stack to zero and raising the count again.
        long before = viewsRevision;
        store(slot, stack);
        if (views != null && views[slot] == view) {
            viewsRevision = before + 1;
        }
    }

    private static int slotOf(EquipmentSlot slot) {
        return switch (slot) {
            case FEET -> FEET;
            case LEGS -> FEET + 1;
            case CHEST -> FEET + 2;
            case HEAD -> HEAD;
            case OFF_HAND -> OFF_HAND;
            case BODY -> BODY;
            case SADDLE -> SADDLE;
            default -> throw new IllegalArgumentException("a player has no slot " + slot);
        };
    }

    /** Named equipment accessors return air when the indexed slot would return null. */
    private ItemStack equipment(int slot) {
        ItemStack item = getItem(slot);
        return item == null ? ItemStack.empty() : item;
    }

    /** What the player used for something. The hand counts as on the bridge. Null when there was nothing. */
    public ItemStack held(int hand, Item item) {
        if (item.id() < 0) {
            return null;
        }
        int slot = hand == 0 ? getHeldItemSlot() : OFF_HAND;
        HostStack used = Stacks.fromWire(item);
        ItemStack there = getItem(slot);
        // Handlers of one event see what the others have taken, also those who ask for the hand instead.
        return used.equals(there) ? there : Mirrors.of(used, () -> read(slot), changed -> write(slot, changed));
    }

    @Override
    public int getHeldItemSlot() {
        if (Live.onServerThread()) {
            Lent.hurry();
        }
        if (hasCurrentOwner()) {
            int slot = Live.region().heldSlot(owner.getEntityId());
            if (slot >= 0 && slot < HOTBAR) {
                return slot;
            }
        }
        return (int) entity.number(Num.HELDSLOT);
    }

    @Override
    public void setHeldItemSlot(int slot) {
        if (slot < 0 || slot >= HOTBAR) {
            throw new IllegalArgumentException("the hotbar has no slot " + slot);
        }
        entity.number(Num.HELDSLOT, slot);
    }

    @Override
    public ItemStack getItemInMainHand() {
        return equipment(getHeldItemSlot());
    }

    @Override
    public void setItemInMainHand(ItemStack item) {
        setItem(getHeldItemSlot(), item);
    }

    @Override
    public ItemStack getItemInOffHand() {
        return equipment(OFF_HAND);
    }

    @Override
    public void setItemInOffHand(ItemStack item) {
        setItem(OFF_HAND, item);
    }

    @Override
    @SuppressWarnings("deprecation")
    public ItemStack getItemInHand() {
        return getItemInMainHand();
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setItemInHand(ItemStack item) {
        setItemInMainHand(item);
    }

    @Override
    public ItemStack getItem(EquipmentSlot slot) {
        return slot == EquipmentSlot.HAND ? getItemInMainHand() : equipment(slotOf(slot));
    }

    @Override
    public void setItem(EquipmentSlot slot, ItemStack item) {
        setItem(slot == EquipmentSlot.HAND ? getHeldItemSlot() : slotOf(slot), item);
    }

    @Override
    public void setItem(EquipmentSlot slot, ItemStack item, boolean silent) {
        setItem(slot, item);
    }

    @Override
    public float getDropChance(EquipmentSlot slot) {
        return 1;
    }

    @Override
    public void setDropChance(EquipmentSlot slot, float chance) {
        throw new UnsupportedOperationException("players have no adjustable equipment drop chances");
    }

    @Override
    public ItemStack getHelmet() {
        return equipment(HEAD);
    }

    @Override
    public void setHelmet(ItemStack item) {
        setItem(HEAD, item);
    }

    @Override
    public ItemStack getChestplate() {
        return equipment(FEET + 2);
    }

    @Override
    public void setChestplate(ItemStack item) {
        setItem(FEET + 2, item);
    }

    @Override
    public ItemStack getLeggings() {
        return equipment(FEET + 1);
    }

    @Override
    public void setLeggings(ItemStack item) {
        setItem(FEET + 1, item);
    }

    @Override
    public ItemStack getBoots() {
        return equipment(FEET);
    }

    @Override
    public void setBoots(ItemStack item) {
        setItem(FEET, item);
    }

    @Override
    public ItemStack[] getArmorContents() {
        return equipment(FEET, OFF_HAND);
    }

    @Override
    public void setArmorContents(ItemStack[] items) {
        int count = OFF_HAND - FEET;
        if (items != null && items.length > count) {
            throw new IllegalArgumentException(items.length + " items do not fit into " + count + " slots");
        }
        List<Item> stored = new ArrayList<>(count);
        for (int i = 0; i < count; i++) {
            stored.add(Stacks.toWire(items != null && i < items.length ? items[i] : null));
        }
        if (Live.onServerThread() && views != null) {
            java.util.Arrays.fill(views, FEET, OFF_HAND, null);
        }
        entity.change(core -> core.entitySetGear(owner.getEntityId(), EquipmentSlot.FEET.ordinal(), stored));
        Lent.changed();
    }

    @Override
    public ItemStack[] getExtraContents() {
        return equipment(OFF_HAND, SIZE);
    }

    private ItemStack[] equipment(int from, int to) {
        List<HostStack> items = inspect();
        ItemStack[] contents = new ItemStack[to - from];
        for (int slot = from; slot < to; slot++) {
            contents[slot - from] = live(slot, items.get(slot));
        }
        return contents;
    }

    @Override
    public void setExtraContents(ItemStack[] items) {
        int from = OFF_HAND, to = SIZE;
        int given = items == null ? 0 : items.length;
        if (given > to - from) {
            throw new IllegalArgumentException(given + " items do not fit into " + (to - from) + " slots");
        }
        for (int slot = from; slot < to; slot++) {
            setItem(slot, slot - from < given ? items[slot - from] : null);
        }
    }

    @Override
    public InventoryType getType() {
        return InventoryType.PLAYER;
    }

    @Override
    public HumanEntity getHolder() {
        return owner;
    }

    @Override
    public HumanEntity getHolder(boolean snapshot) {
        return owner;
    }

    @Override
    public List<HumanEntity> getViewers() {
        return entity.isGone() ? List.of() : new ArrayList<>(List.of(owner));
    }

    @Override
    public Location getLocation() {
        return owner.getLocation();
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostPlayerInventory inventory && inventory.owner.equals(owner);
    }

    @Override
    public int hashCode() {
        return owner.hashCode();
    }

    @Override
    public String toString() {
        return "CraftInventoryPlayer{owner=" + owner.getName() + "}";
    }
}
