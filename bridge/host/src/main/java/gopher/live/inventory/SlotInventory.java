package gopher.live.inventory;

import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.ListIterator;
import java.util.NoSuchElementException;
import java.util.function.Predicate;
import org.bukkit.Material;
import org.bukkit.entity.HumanEntity;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;

/** Everything that follows from being able to read and write slots. An empty slot is null towards plugins. */
public abstract class SlotInventory implements Inventory {
    private static final int NOTHING = -1;
    private static final int LARGEST_STACK = 99;

    private int maxStackSize = LARGEST_STACK;

    /** The content of all slots, never null. Changing a stack does not change the inventory. */
    protected abstract List<HostStack> readAll();

    /** For read-only scans. Use live to expose stacks and readAll to edit them. */
    protected List<HostStack> inspect() {
        return readAll();
    }

    /** Transfers may resize an existing stack before replacing the slot. */
    protected List<HostStack> transferSlots() {
        return readAll();
    }

    protected HostStack resize(int slot, HostStack stack, int amount) {
        stack.setAmount(amount);
        return stack;
    }

    protected abstract HostStack read(int slot);

    protected abstract void write(int slot, ItemStack item);

    protected abstract void writeAll(List<ItemStack> items);

    /** The first slots, into which items go by themselves. */
    protected int storageSize() {
        return getSize();
    }

    /** What a plugin gets. Editing it edits the slot, but only for as long as the slot has not got another content. */
    protected ItemStack live(int slot, HostStack content) {
        return content.isEmpty() ? null : content;
    }

    static ItemStack present(ItemStack item) {
        return item == null || item.isEmpty() ? null : item;
    }

    void checkSlot(int slot) {
        if (slot < 0 || slot >= getSize()) {
            throw new ArrayIndexOutOfBoundsException(slot);
        }
    }

    @Override
    public int getMaxStackSize() {
        return maxStackSize;
    }

    @Override
    public void setMaxStackSize(int size) {
        maxStackSize = size;
    }

    @Override
    public ItemStack getItem(int slot) {
        checkSlot(slot);
        return live(slot, read(slot));
    }

    @Override
    public void setItem(int slot, ItemStack item) {
        checkSlot(slot);
        write(slot, item);
    }

    private ItemStack[] contents(int size) {
        List<HostStack> all = inspect();
        ItemStack[] contents = new ItemStack[Math.min(size, all.size())];
        for (int i = 0; i < contents.length; i++) {
            contents[i] = live(i, all.get(i));
        }
        return contents;
    }

    @Override
    public ItemStack[] getContents() {
        return contents(getSize());
    }

    @Override
    public ItemStack[] getStorageContents() {
        return contents(storageSize());
    }

    @Override
    public void setContents(ItemStack[] items) {
        if (items.length > getSize()) {
            throw new IllegalArgumentException(items.length + " items do not fit into " + getSize() + " slots");
        }
        List<ItemStack> all = new ArrayList<>(getSize());
        for (int i = 0; i < getSize(); i++) {
            all.add(i < items.length ? items[i] : null);
        }
        writeAll(all);
    }

    @Override
    public void setStorageContents(ItemStack[] items) {
        if (items.length > storageSize()) {
            throw new IllegalArgumentException(items.length + " items do not fit into " + storageSize() + " slots");
        }
        List<ItemStack> all = new ArrayList<>(readAll());
        for (int i = 0; i < storageSize(); i++) {
            all.set(i, i < items.length ? items[i] : null);
        }
        writeAll(all);
    }

    private static void requireAll(Object[] items) {
        for (Object item : items) {
            if (item == null) {
                throw new IllegalArgumentException("null is no item");
            }
        }
    }

    /** Fills up stacks of the same item first, then empty slots. Answers what did not fit. */
    @Override
    public HashMap<Integer, ItemStack> addItem(ItemStack... items) {
        requireAll(items);
        HashMap<Integer, ItemStack> left = new HashMap<>();
        List<HostStack> slots = transferSlots();
        for (int i = 0; i < items.length; i++) {
            if (items[i].isEmpty()) {
                continue;
            }
            int amount = add(slots, items[i]);
            if (amount > 0) {
                left.put(i, items[i]);
            }
        }
        return left;
    }

    /** Answers how many are left over. */
    private int add(List<HostStack> slots, ItemStack item) {
        int left = item.getAmount();
        int most = Math.min(getMaxStackSize(), item.getMaxStackSize());
        int size = storageSize();
        int next = 0;
        boolean intoEmpty = false;
        while (left > 0) {
            if (next == size) {
                if (intoEmpty) {
                    break;
                }
                intoEmpty = true;
                next = 0;
                continue;
            }
            int slot = next++;
            HostStack stack = slots.get(slot);
            int room = most - (intoEmpty ? 0 : stack.getAmount());
            if (room <= 0 || (intoEmpty ? !stack.isEmpty() : !stack.isSimilar(item))) {
                continue;
            }
            int moved = Math.min(room, left);
            left -= moved;
            HostStack filled = intoEmpty ? Stacks.unwrap(item).clone() : stack;
            filled = resize(slot, filled, most - room + moved);
            slots.set(slot, filled);
            write(slot, filled);
            if (left > 0) {
                item.setAmount(left);
                // Reducing a live input can open up room even in a slot we already passed.
                if (left < most && item instanceof HostStack input && input.isMirror()) {
                    intoEmpty = false;
                    next = 0;
                }
            }
        }
        return left;
    }

    @Override
    public HashMap<Integer, ItemStack> removeItem(ItemStack... items) {
        return remove(storageSize(), items);
    }

    @Override
    public HashMap<Integer, ItemStack> removeItemAnySlot(ItemStack... items) {
        return remove(getSize(), items);
    }

    private HashMap<Integer, ItemStack> remove(int size, ItemStack... items) {
        requireAll(items);
        HashMap<Integer, ItemStack> missing = new HashMap<>();
        List<HostStack> slots = transferSlots();
        for (int i = 0; i < items.length; i++) {
            int wanted = items[i].getAmount();
            for (int slot = 0; slot < size && wanted > 0; slot++) {
                HostStack stack = slots.get(slot);
                if (stack.isSimilar(items[i])) {
                    int taken = Math.min(wanted, stack.getAmount());
                    wanted -= taken;
                    stack = resize(slot, stack, stack.getAmount() - taken);
                    slots.set(slot, stack);
                    write(slot, stack);
                }
            }
            if (wanted > 0) {
                items[i].setAmount(wanted);
                missing.put(i, items[i]);
            }
        }
        return missing;
    }

    private int find(Predicate<HostStack> wanted, int size) {
        List<HostStack> slots = inspect();
        for (int i = 0; i < size; i++) {
            if (wanted.test(slots.get(i))) {
                return i;
            }
        }
        return NOTHING;
    }

    private boolean has(Predicate<HostStack> wanted, int amount) {
        int left = amount;
        List<HostStack> slots = inspect();
        for (int slot = 0, end = Math.min(storageSize(), slots.size()); slot < end; slot++) {
            HostStack stack = slots.get(slot);
            if (!stack.isEmpty() && wanted.test(stack)) {
                left -= stack.getAmount();
                if (left <= 0) {
                    return true;
                }
            }
        }
        return false;
    }

    private HashMap<Integer, ItemStack> all(Predicate<HostStack> wanted) {
        HashMap<Integer, ItemStack> found = new HashMap<>();
        List<HostStack> slots = inspect();
        for (int i = 0, end = Math.min(storageSize(), slots.size()); i < end; i++) {
            if (!slots.get(i).isEmpty() && wanted.test(slots.get(i))) {
                found.put(i, live(i, slots.get(i)));
            }
        }
        return found;
    }

    private void clear(Predicate<HostStack> unwanted) {
        List<HostStack> slots = readAll();
        for (int i = 0, end = Math.min(storageSize(), slots.size()); i < end; i++) {
            if (!slots.get(i).isEmpty() && unwanted.test(slots.get(i))) {
                write(i, null);
            }
        }
    }

    private static Predicate<HostStack> of(Material type) {
        if (type == null) {
            throw new IllegalArgumentException("null is no material");
        }
        return stack -> stack.getType() == type;
    }

    @Override
    public boolean contains(Material type) {
        return contains(type, 1);
    }

    @Override
    public boolean contains(Material type, int amount) {
        Predicate<HostStack> wanted = of(type);
        return amount <= 0 || has(wanted, amount);
    }

    @Override
    public boolean contains(ItemStack item) {
        return first(item) != NOTHING;
    }

    /** Counts whole stacks, not items. */
    @Override
    public boolean contains(ItemStack item, int amount) {
        if (item == null) {
            return false;
        }
        if (amount <= 0) {
            return true;
        }
        List<HostStack> slots = inspect();
        for (int i = 0, end = Math.min(storageSize(), slots.size()); i < end; i++) {
            HostStack stack = slots.get(i);
            if (!stack.isEmpty() && stack.equals(item) && --amount == 0) {
                return true;
            }
        }
        return false;
    }

    @Override
    public boolean containsAtLeast(ItemStack item, int amount) {
        return item != null && (amount <= 0 || has(stack -> stack.isSimilar(item), amount));
    }

    @Override
    public HashMap<Integer, ? extends ItemStack> all(Material type) {
        return all(of(type));
    }

    @Override
    public HashMap<Integer, ? extends ItemStack> all(ItemStack item) {
        return item == null ? new HashMap<>() : all(stack -> stack.equals(item));
    }

    @Override
    public int first(Material type) {
        return type == Material.AIR ? NOTHING : find(of(type), storageSize());
    }

    @Override
    public int first(ItemStack item) {
        return item == null ? NOTHING : find(stack -> !stack.isEmpty() && stack.equals(item), storageSize());
    }

    @Override
    public int firstEmpty() {
        return find(HostStack::isEmpty, storageSize());
    }

    @Override
    public boolean isEmpty() {
        return find(stack -> !stack.isEmpty(), getSize()) == NOTHING;
    }

    @Override
    public void remove(Material type) {
        clear(of(type));
    }

    @Override
    public void remove(ItemStack item) {
        if (item != null) {
            clear(stack -> stack.equals(item));
        }
    }

    @Override
    public void clear(int slot) {
        setItem(slot, null);
    }

    @Override
    public void clear() {
        setContents(new ItemStack[0]);
    }

    @Override
    public List<HumanEntity> getViewers() {
        return List.of();
    }

    @Override
    public int close() {
        List<HumanEntity> viewers = getViewers();
        viewers.forEach(HumanEntity::closeInventory);
        return viewers.size();
    }

    @Override
    public InventoryHolder getHolder() {
        return getHolder(true);
    }

    @Override
    public ListIterator<ItemStack> iterator() {
        return new SlotIterator(0);
    }

    @Override
    public ListIterator<ItemStack> iterator(int from) {
        return new SlotIterator(from < 0 ? getSize() + from + 1 : from);
    }

    private final class SlotIterator implements ListIterator<ItemStack> {
        private int next;
        private int last = NOTHING;

        SlotIterator(int from) {
            next = from;
        }

        @Override
        public boolean hasNext() {
            return next < getSize();
        }

        @Override
        public ItemStack next() {
            if (!hasNext()) {
                throw new NoSuchElementException();
            }
            last = next++;
            return getItem(last);
        }

        @Override
        public boolean hasPrevious() {
            return next > 0;
        }

        @Override
        public ItemStack previous() {
            if (!hasPrevious()) {
                throw new NoSuchElementException();
            }
            last = --next;
            return getItem(last);
        }

        @Override
        public int nextIndex() {
            return next;
        }

        @Override
        public int previousIndex() {
            return next - 1;
        }

        @Override
        public void set(ItemStack item) {
            if (last == NOTHING) {
                throw new IllegalStateException("next or previous has to come first");
            }
            setItem(last, item);
        }

        @Override
        public void remove() {
            throw new UnsupportedOperationException("an inventory keeps its size");
        }

        @Override
        public void add(ItemStack item) {
            throw new UnsupportedOperationException("an inventory keeps its size");
        }
    }
}
