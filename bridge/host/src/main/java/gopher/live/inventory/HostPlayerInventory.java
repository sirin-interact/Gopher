package gopher.live.inventory;

import gopher.boot.HostContext;
import gopher.gen.Item;
import gopher.gen.Num;
import gopher.gen.OpException;
import gopher.live.Live;
import gopher.live.entity.HostEntity;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import org.bukkit.Location;
import org.bukkit.entity.HumanEntity;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.PlayerInventory;

/** What a player carries: the hotbar, the storage, armor from the feet up and the off hand. */
public abstract class HostPlayerInventory extends SlotInventory implements PlayerInventory {
    static final String CLASS = "org.bukkit.craftbukkit.inventory.CraftInventoryPlayer";
    static final int STORAGE = 36;
    static final int SIZE = 41;
    private static final int HOTBAR = 9;
    private static final int FEET = 36;
    private static final int HEAD = 39;
    private static final int OFF_HAND = 40;

    private HumanEntity owner;
    private HostEntity entity;
    /** The content at the end, once the player has left. */
    private List<HostStack> last;

    public static HostPlayerInventory of(HumanEntity owner) {
        HostPlayerInventory inventory = HostContext.current().synthesizer().create(CLASS);
        inventory.owner = owner;
        inventory.entity = (HostEntity) owner;
        return inventory;
    }

    public void remember() {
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
    protected int storageSize() {
        return STORAGE;
    }

    @Override
    protected HostStack read(int slot) {
        if (!entity.isGone()) {
            try {
                return Stacks.fromWire(Live.core().playerInvItem(owner.getEntityId(), (short) slot));
            } catch (OpException e) {
                Live.requireGone(e);
            }
        }
        return atTheEnd().get(slot);
    }

    @Override
    protected List<HostStack> readAll() {
        if (entity.isGone()) {
            return atTheEnd();
        }
        try {
            List<HostStack> all = new ArrayList<>(SIZE);
            for (Item item : Live.core().playerInvAll(owner.getEntityId())) {
                all.add(Stacks.fromWire(item));
            }
            return all;
        } catch (OpException e) {
            Live.requireGone(e);
            return atTheEnd();
        }
    }

    @Override
    protected void write(int slot, ItemStack item) {
        if (entity.isGone()) {
            return;
        }
        try {
            Live.core().playerSetInvItem(owner.getEntityId(), (short) slot, Stacks.toWire(item));
        } catch (OpException e) {
            Live.requireGone(e);
        }
    }

    @Override
    protected void writeAll(List<ItemStack> items) {
        if (entity.isGone()) {
            return;
        }
        try {
            Live.core().playerSetInvAll(owner.getEntityId(), items.stream().map(Stacks::toWire).toList());
        } catch (OpException e) {
            Live.requireGone(e);
        }
    }

    @Override
    protected ItemStack live(int slot, HostStack content) {
        return entity.isGone() ? present(content) : Mirrors.of(this, slot, content);
    }

    private static int slotOf(EquipmentSlot slot) {
        return switch (slot) {
            case FEET -> FEET;
            case LEGS -> FEET + 1;
            case CHEST -> FEET + 2;
            case HEAD -> HEAD;
            case OFF_HAND -> OFF_HAND;
            default -> throw new IllegalArgumentException("a player has no slot " + slot);
        };
    }

    /** Hands are never null, so that plugins can ask for their type at once. */
    private ItemStack hand(int slot) {
        ItemStack item = getItem(slot);
        return item == null ? ItemStack.empty() : item;
    }

    /** What the player used for something. The hand counts as on the bridge. Null when there was nothing. */
    public ItemStack held(int hand, Item item) {
        if (item.id() < 0) {
            return null;
        }
        return Mirrors.of(this, hand == 0 ? getHeldItemSlot() : OFF_HAND, Stacks.fromWire(item));
    }

    @Override
    public int getHeldItemSlot() {
        return (int) entity.number(Num.HELDSLOT);
    }

    @Override
    public void setHeldItemSlot(int slot) {
        if (slot < 0 || slot >= HOTBAR) {
            throw new IllegalArgumentException("Slot (" + slot + ") is not between 0 and 8 inclusive");
        }
        entity.number(Num.HELDSLOT, slot);
    }

    @Override
    public ItemStack getItemInMainHand() {
        return hand(getHeldItemSlot());
    }

    @Override
    public void setItemInMainHand(ItemStack item) {
        setItem(getHeldItemSlot(), item);
    }

    @Override
    public ItemStack getItemInOffHand() {
        return hand(OFF_HAND);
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
        return slot == EquipmentSlot.HAND ? getItemInMainHand() : hand(slotOf(slot));
    }

    @Override
    public void setItem(EquipmentSlot slot, ItemStack item) {
        setItem(slot == EquipmentSlot.HAND ? getHeldItemSlot() : slotOf(slot), item);
    }

    @Override
    public ItemStack getHelmet() {
        return getItem(HEAD);
    }

    @Override
    public void setHelmet(ItemStack item) {
        setItem(HEAD, item);
    }

    @Override
    public ItemStack getChestplate() {
        return getItem(FEET + 2);
    }

    @Override
    public void setChestplate(ItemStack item) {
        setItem(FEET + 2, item);
    }

    @Override
    public ItemStack getLeggings() {
        return getItem(FEET + 1);
    }

    @Override
    public void setLeggings(ItemStack item) {
        setItem(FEET + 1, item);
    }

    @Override
    public ItemStack getBoots() {
        return getItem(FEET);
    }

    @Override
    public void setBoots(ItemStack item) {
        setItem(FEET, item);
    }

    @Override
    public ItemStack[] getArmorContents() {
        return Arrays.copyOfRange(getContents(), FEET, OFF_HAND);
    }

    @Override
    public void setArmorContents(ItemStack[] items) {
        replace(items, FEET, OFF_HAND);
    }

    @Override
    public ItemStack[] getExtraContents() {
        return Arrays.copyOfRange(getContents(), OFF_HAND, SIZE);
    }

    @Override
    public void setExtraContents(ItemStack[] items) {
        replace(items, OFF_HAND, SIZE);
    }

    private void replace(ItemStack[] items, int from, int to) {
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
