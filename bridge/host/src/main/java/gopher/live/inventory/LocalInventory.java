package gopher.live.inventory;

import gopher.boot.HostContext;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import java.util.ArrayList;
import java.util.List;
import java.util.function.Consumer;
import java.util.function.Function;
import org.bukkit.Location;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;

/** The content of a block that a plugin has taken out of the world, such as a shulker box in the hand. */
public abstract class LocalInventory extends SlotInventory {
    private static final String SLOT = "Slot";

    private final List<HostStack> items = new ArrayList<>();
    private InventoryType type;
    private InventoryHolder holder;
    private Consumer<List<Object>> onChange = saved -> { };
    private Runnable whenShown = () -> { };
    private final Mirrors.Handles handles = new Mirrors.Handles();
    /** Has the items since a player looks at them, or null. */
    private HostInventory window;

    /** Reads the list that the block saves. The listener gets the new list after every change. */
    public static LocalInventory of(
            InventoryType type, int size, InventoryHolder holder, List<Object> saved, Consumer<List<Object>> onChange) {
        LocalInventory inventory = HostContext.current().synthesizer().instantiate(
                Inventories.classFor(LocalInventory.class, type), null);
        inventory.type = type;
        inventory.holder = holder;
        for (int i = 0; i < size; i++) {
            inventory.items.add(Stacks.empty());
        }
        for (Object element : saved) {
            Compound item = (Compound) element;
            int slot = item.integer(SLOT, 0) & 0xFF;
            if (slot < size) {
                inventory.items.set(slot, Stacks.fromForeign(item.without(SLOT)));
            }
        }
        inventory.onChange = onChange;
        return inventory;
    }

    private void changed() {
        onChange.accept(saved());
    }

    /** The items in the form in which a block saves them. */
    public List<Object> saved() {
        List<HostStack> now = window == null ? items : window.readAll();
        List<Object> saved = new ArrayList<>();
        for (int i = 0; i < now.size(); i++) {
            if (!now.get(i).isEmpty()) {
                saved.add(Stacks.toTemplate(now.get(i)).with(SLOT, (byte) i));
            }
        }
        return saved;
    }

    /** Runs before the first player sees it. */
    public void whenShown(Runnable action) {
        whenShown = action;
    }

    /** The inventory of the core for windows. The items are only there from now on, or they would be in both. */
    HostInventory window(Function<LocalInventory, HostInventory> make) {
        if (window == null) {
            HostInventory made = make.apply(this);
            made.setContents(getContents());
            window = made;
            whenShown.run();
        }
        return window;
    }

    @Override
    public int getSize() {
        return items.size();
    }

    @Override
    public InventoryType getType() {
        return type;
    }

    @Override
    protected HostStack read(int slot) {
        return window == null ? items.get(slot).clone() : window.read(slot);
    }

    @Override
    protected List<HostStack> readAll() {
        return window == null ? new ArrayList<>(items.stream().map(HostStack::clone).toList()) : window.readAll();
    }

    @Override
    protected void write(int slot, ItemStack item) {
        if (window != null) {
            window.write(slot, item);
            return;
        }
        items.set(slot, item == null ? Stacks.empty() : Stacks.unwrap(item).clone());
        changed();
    }

    @Override
    protected void writeAll(List<ItemStack> replacement) {
        if (window != null) {
            window.writeAll(replacement);
            return;
        }
        for (int i = 0; i < items.size(); i++) {
            ItemStack item = replacement.get(i);
            items.set(i, item == null ? Stacks.empty() : Stacks.unwrap(item).clone());
        }
        changed();
    }

    @Override
    protected ItemStack live(int slot, HostStack content) {
        return window == null ? handles.of(this, slot, content) : window.live(slot, content);
    }

    @Override
    public InventoryHolder getHolder(boolean snapshot) {
        return holder;
    }

    @Override
    public Location getLocation() {
        return null;
    }
}
