package gopher.live.inventory;

import gopher.boot.HostContext;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import gopher.value.item.HostStack;
import java.util.ArrayList;
import java.util.List;
import org.bukkit.Location;
import org.bukkit.entity.HumanEntity;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;

/** One side of a double chest. */
public abstract class HalfInventory extends SlotInventory {
    private static final String CLASS = "gopher.impl.HalfInventory";

    private HostInventory whole;
    private int from;
    private Location at;

    static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(CLASS).extending(HalfInventory.class.getName()));
    }

    static HalfInventory of(HostInventory whole, int from, Location at) {
        HalfInventory half = HostContext.current().synthesizer().create(CLASS);
        half.whole = whole;
        half.from = from;
        half.at = at;
        return half;
    }

    @Override
    public int getSize() {
        return whole.getSize() / 2;
    }

    @Override
    protected HostStack read(int slot) {
        return whole.read(from + slot);
    }

    @Override
    protected List<HostStack> readAll() {
        return new ArrayList<>(whole.readAll().subList(from, from + getSize()));
    }

    @Override
    protected void write(int slot, ItemStack item) {
        whole.write(from + slot, item);
    }

    @Override
    protected void writeAll(List<ItemStack> items) {
        for (int i = 0; i < items.size(); i++) {
            write(i, items.get(i));
        }
    }

    @Override
    protected ItemStack live(int slot, HostStack content) {
        return whole.live(from + slot, content);
    }

    @Override
    public InventoryType getType() {
        return InventoryType.CHEST;
    }

    @Override
    public List<HumanEntity> getViewers() {
        return whole.getViewers();
    }

    @Override
    public InventoryHolder getHolder(boolean snapshot) {
        return at.getBlock().getState(snapshot) instanceof InventoryHolder chest ? chest : null;
    }

    @Override
    public Location getLocation() {
        return at.clone();
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HalfInventory half && half.whole.equals(whole) && half.from == from;
    }

    @Override
    public int hashCode() {
        return whole.hashCode() * 2 + (from == 0 ? 0 : 1);
    }
}
