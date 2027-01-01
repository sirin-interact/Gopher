package gopher.live.inventory;

import gopher.boot.HostContext;
import gopher.gen.InvInfo;
import gopher.gen.Item;
import gopher.gen.Loc;
import gopher.gen.OpException;
import gopher.gen.SlotContent;
import gopher.live.Lent;
import gopher.live.Live;
import gopher.live.world.Places;
import gopher.synth.HostObject;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import gopher.value.text.Texts;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.function.IntConsumer;
import java.util.function.IntFunction;
import net.kyori.adventure.text.Component;
import org.bukkit.Location;
import org.bukkit.block.DoubleChest;
import org.bukkit.entity.Entity;
import org.bukkit.entity.HumanEntity;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.inventory.DoubleChestInventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;

/** An inventory in the core: of a block, of an entity, or made by a plugin. */
public abstract class HostInventory extends SlotInventory {
    /** No number of the core. */
    private static final int OUTSIDE = -1;
    // Only the server thread uses these.
    private static final SlotReads<Item> ITEMS = new SlotReads<>();
    private static final SlotReads<SlotContent> ROWS = new SlotReads<>();

    private int id;
    private InvInfo info;
    private InventoryType type;
    private InventoryHolder holder;
    private Component title;
    private NamedContainer container;
    private HostInventory original;
    private Location openedAt;
    private HostStack result;
    private final Mirrors.Handles handles = new Mirrors.Handles();
    /** Where the items are when the core does not have them, or null. */
    private SlotSource source;
    /** The content at the end, once the player to whom it belongs has left. */
    private volatile List<HostStack> last;

    /** Plugins look for this field in the class of all inventories. */
    public abstract void field$inventory(Object container);

    /** For one that a plugin has made around an object of the official server. */
    public void describe(SlotSource source) {
        this.source = source;
        type = source.type();
        id = OUTSIDE;
        info = new InvInfo(type.name(), source.size(), OUTSIDE, null, null, OUTSIDE);
        setMaxStackSize(source.largestStack());
    }

    public final SlotSource source() {
        return source;
    }

    void describe(int id, InvInfo info, InventoryType type, InventoryHolder holder, Component title) {
        this.id = id;
        this.info = info;
        this.type = type;
        this.holder = holder;
        this.title = title;
        if (title != null) {
            container = NamedContainer.of(title, info.size());
            field$inventory(container);
        }
    }

    /** Reads what plugins may still ask for after the core has forgotten the inventory. */
    public final void remember() {
        last = readAll();
    }

    private HostStack atTheEnd(int slot) {
        List<HostStack> known = last;
        return known == null ? Stacks.empty() : known.get(slot).clone();
    }

    /** The core does not say to whom the crafting grid beside the inventory of a player belongs. */
    final void belongsTo(InventoryHolder owner) {
        if (holder == null) {
            holder = owner;
        }
    }

    public final int id() {
        return original == null ? id : original.id();
    }

    final void id(int renewed) {
        id = renewed;
    }

    final Loc at() {
        return info.at();
    }

    /** A plugin-supplied holder uses a custom window even for a furnace or hopper. */
    final boolean hasMenuSlots() {
        if (info.at() != null) {
            return true;
        }
        return holder == null && source == null && info.holder() < 0 && switch (type) {
            case HOPPER, DISPENSER, DROPPER, FURNACE, BLAST_FURNACE, SMOKER, BREWING, CRAFTER -> true;
            default -> false;
        };
    }

    final void openedBy(HumanEntity player) {
        if (info.at() == null && hasMenuSlots()) {
            openedAt = new Location(player.getWorld(), 0, 0, 0);
        }
    }

    /** Keep the registered inventory alive. Its number can change when the core forgets a block. */
    final HostInventory menuTop() {
        HostInventory top = HostContext.current().synthesizer().instantiate(getClass(), HostObject.stateOf(this));
        top.original = this;
        top.info = info;
        top.type = type;
        top.title = title;
        top.container = container;
        if (container != null) {
            top.field$inventory(container);
        }
        return top;
    }

    @Override
    public int getMaxStackSize() {
        return original == null ? super.getMaxStackSize() : original.getMaxStackSize();
    }

    @Override
    public void setMaxStackSize(int size) {
        if (original == null) {
            super.setMaxStackSize(size);
        } else {
            original.setMaxStackSize(size);
        }
    }

    /** What the window is called when a plugin opens it, or null for the usual name. */
    final Component title() {
        return container == null ? title : container.titleOr(title);
    }

    byte[] titleForWindow(HumanEntity player) {
        Component title = title();
        return Texts.toBytes(title != null ? title : info.title() != null ? Texts.fromBytes(info.title())
                : type.defaultTitle(), player);
    }

    /** The result belongs to the open menu. The underlying crafter still has nine inputs. */
    final boolean hasCrafterResult() {
        return original != null && type == InventoryType.CRAFTER;
    }

    @Override
    public int getSize() {
        return info.size() + (hasCrafterResult() ? 1 : 0);
    }

    @Override
    protected int storageSize() {
        return info.size();
    }

    @Override
    void checkSlot(int slot) {
        if (type == InventoryType.CRAFTER && (slot < 0 || slot >= getSize())) {
            throw new ArrayIndexOutOfBoundsException(slot);
        }
        super.checkSlot(slot);
    }

    @Override
    public ItemStack getItem(int slot) {
        if (hasCrafterResult() && slot >= storageSize()) {
            return result == null || result.isEmpty() ? null : result.view();
        }
        return super.getItem(slot);
    }

    @Override
    public void setItem(int slot, ItemStack item) {
        if (hasCrafterResult() && slot >= storageSize()) {
            result = present(item) == null ? null : Stacks.unwrap(item).clone();
        } else {
            super.setItem(slot, item);
        }
    }

    @Override
    public boolean isEmpty() {
        return hasCrafterResult() ? original.isEmpty() : super.isEmpty();
    }

    @Override
    public void setStorageContents(ItemStack[] items) {
        if (hasCrafterResult()) {
            setContents(items);
        } else {
            super.setStorageContents(items);
        }
    }

    @Override
    public InventoryType getType() {
        return type;
    }

    /**
     * The core forgets the numbers of blocks after a while, and those of windows when they close. A block is asked for
     * its new number. Everything else has nothing in it any more.
     */
    private <T> T ask(IntFunction<T> op, T nothing) {
        if (original != null) {
            return original.ask(op, nothing);
        }
        try {
            return op.apply(id);
        } catch (OpException e) {
            Live.requireGone(e);
        }
        if (info.at() == null || !Live.inventories().renumber(this)) {
            return nothing;
        }
        return op.apply(id);
    }

    private void tell(IntConsumer op) {
        ask(number -> {
            op.accept(number);
            return null;
        }, null);
    }

    final long writeBack(int slot, long revision, HostStack changed) {
        Item item = Stacks.toWire(changed);
        long next = ask(number -> Live.core().invWriteBack(number, slot, revision, item), 0L);
        if (next > 0) {
            Lent.changed();
        }
        return next;
    }

    @Override
    protected List<HostStack> inspect() {
        if (container == null || !Live.onServerThread()) {
            return readAll();
        }
        List<SlotContent> rows = ask(Live.core()::invSlots, null);
        if (rows == null) {
            return Collections.nCopies(getSize(), Stacks.empty());
        }
        List<HostStack> all = new ArrayList<>(rows.size());
        for (int i = 0; i < rows.size(); i++) {
            all.add(container.observed(this, i, rows.get(i)));
        }
        return all;
    }

    @Override
    protected HostStack read(int slot) {
        if (container != null && Live.onServerThread()) {
            SlotContent row = ROWS.read(id(), slot, () -> ask(Live.core()::invSlots, List.of()));
            if (row == null) {
                row = ask(number -> Live.core().invSlot(number, slot), null);
            }
            return row == null ? Stacks.empty() : container.observed(this, slot, row);
        }
        if (source != null) {
            return source.read(slot);
        }
        Item item = Live.onServerThread() ? ITEMS.read(id(), slot, () -> ask(Live.core()::invAll, List.of())) : null;
        if (item == null) {
            item = ask(number -> Live.core().invGet(number, slot), null);
        }
        return item != null ? Stacks.fromWire(item) : atTheEnd(slot);
    }

    @Override
    protected List<HostStack> transferSlots() {
        return container == null ? readAll() : new ArrayList<>(inspect());
    }

    @Override
    protected HostStack resize(int slot, HostStack stack, int amount) {
        if (container == null || !stack.isMirror()) {
            return super.resize(slot, stack, amount);
        }
        // The transfer writes the replacement once. Earlier wrappers keep the adjusted stack.
        container.replaced(slot);
        if (amount == 0) {
            return Stacks.empty();
        }
        stack.setAmount(amount);
        return stack.clone();
    }

    @Override
    protected List<HostStack> readAll() {
        List<HostStack> all = new ArrayList<>(getSize());
        if (source != null) {
            for (int i = 0; i < getSize(); i++) {
                all.add(source.read(i));
            }
            return all;
        }
        List<Item> items = ask(Live.core()::invAll, null);
        for (int i = 0; i < (items == null ? getSize() : items.size()); i++) {
            all.add(items == null ? atTheEnd(i) : Stacks.fromWire(items.get(i)));
        }
        return all;
    }

    @Override
    protected void write(int slot, ItemStack item) {
        if (source != null) {
            source.write(slot, item);
        } else {
            tell(number -> Live.core().invSet(number, slot, Stacks.toWire(item)));
            if (container != null && Live.onServerThread()) {
                container.replaced(slot);
            }
            Lent.changed();
        }
    }

    @Override
    protected void writeAll(List<ItemStack> items) {
        if (hasCrafterResult() && items.size() > storageSize()) {
            original.writeAll(items.subList(0, storageSize()));
            setItem(storageSize(), items.get(storageSize()));
            return;
        }
        if (source != null) {
            for (int i = 0; i < items.size(); i++) {
                source.write(i, items.get(i));
            }
            return;
        }
        tell(number -> Live.core().invSetAll(number, items.stream().map(Stacks::toWire).toList()));
        if (container != null && Live.onServerThread()) {
            container.replacedAll();
        }
        Lent.changed();
    }

    @Override
    protected ItemStack live(int slot, HostStack content) {
        if (container != null && content.isMirror()) {
            return content.isEmpty() ? null : content.view();
        }
        if (original != null && container == null) {
            return original.live(slot, content);
        }
        return handles.of(this, slot, content);
    }

    @Override
    public List<HumanEntity> getViewers() {
        if (source != null) {
            return source.viewers();
        }
        return new ArrayList<>(Live.players().of(ask(Live.core()::invViewers, new int[0])));
    }

    /** Blocks and entities are looked up when somebody asks, because they come and go. */
    @Override
    public InventoryHolder getHolder(boolean snapshot) {
        if (holder != null || source != null) {
            return source == null ? holder : source.holder();
        }
        if (info.holder() >= 0) {
            return Live.entities().byId(info.holder()) instanceof InventoryHolder entity ? entity : null;
        }
        if (this instanceof DoubleChestInventory both) {
            return new DoubleChest(both);
        }
        return info.at() != null && getLocation().getBlock().getState(snapshot) instanceof InventoryHolder block
                ? block : null;
    }

    @Override
    public Location getLocation() {
        if (original != null) {
            return original.getLocation();
        }
        if (openedAt != null) {
            return openedAt.clone();
        }
        if (info.at() != null) {
            return Places.toJava(info.at());
        }
        if (type == InventoryType.CRAFTING && holder instanceof HumanEntity player) {
            return player.getLocation();
        }
        return holder == null && getHolder() instanceof Entity entity ? entity.getLocation() : null;
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostInventory inventory && inventory.id() == id()
                && (source == null ? inventory.source == null : inventory.source != null && inventory.source.container() == source.container());
    }

    @Override
    public int hashCode() {
        return source == null ? id() : System.identityHashCode(source.container());
    }

    @Override
    public String toString() {
        return getClass().getSimpleName() + "{type=" + type + ", size=" + getSize() + ", id=" + id() + "}";
    }
}
