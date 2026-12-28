package gopher.live.inventory;

import gopher.gen.InvInfo;
import gopher.gen.Item;
import gopher.gen.Loc;
import gopher.gen.OpException;
import gopher.live.Live;
import gopher.live.world.Places;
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
import org.bukkit.entity.Entity;
import org.bukkit.entity.HumanEntity;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;

/** An inventory in the core: of a block, of an entity, or made by a plugin. */
public abstract class HostInventory extends SlotInventory {
    private int id;
    private InvInfo info;
    private InventoryType type;
    private InventoryHolder holder;
    private Component title;

    void describe(int id, InvInfo info, InventoryType type, InventoryHolder holder, Component title) {
        this.id = id;
        this.info = info;
        this.type = type;
        this.holder = holder;
        this.title = title;
    }

    public final int id() {
        return id;
    }

    final void id(int renewed) {
        id = renewed;
    }

    final Loc at() {
        return info.at();
    }

    /** What the window is called when a plugin opens it, or null for the usual name. */
    final Component title() {
        return title;
    }

    byte[] titleForWindow() {
        return Texts.toBytes(title != null ? title : info.title() != null ? Texts.fromBytes(info.title())
                : type.defaultTitle());
    }

    @Override
    public int getSize() {
        return info.size();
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

    @Override
    protected HostStack read(int slot) {
        return Stacks.fromWire(ask(number -> Live.core().invGet(number, slot), Item.EMPTY));
    }

    @Override
    protected List<HostStack> readAll() {
        List<HostStack> all = new ArrayList<>(getSize());
        for (Item item : ask(Live.core()::invAll, Collections.nCopies(getSize(), Item.EMPTY))) {
            all.add(Stacks.fromWire(item));
        }
        return all;
    }

    @Override
    protected void write(int slot, ItemStack item) {
        tell(number -> Live.core().invSet(number, slot, Stacks.toWire(item)));
    }

    @Override
    protected void writeAll(List<ItemStack> items) {
        tell(number -> Live.core().invSetAll(number, items.stream().map(Stacks::toWire).toList()));
    }

    @Override
    protected ItemStack live(int slot, HostStack content) {
        return Mirrors.of(this, slot, content);
    }

    @Override
    public List<HumanEntity> getViewers() {
        return new ArrayList<>(Live.players().of(ask(Live.core()::invViewers, new int[0])));
    }

    /** Blocks and entities are looked up when somebody asks, because they come and go. */
    @Override
    public InventoryHolder getHolder(boolean snapshot) {
        if (holder != null) {
            return holder;
        }
        if (info.holder() >= 0) {
            return Live.entities().byId(info.holder()) instanceof InventoryHolder entity ? entity : null;
        }
        return info.at() != null && getLocation().getBlock().getState(snapshot) instanceof InventoryHolder block
                ? block : null;
    }

    @Override
    public Location getLocation() {
        if (info.at() != null) {
            return Places.toJava(info.at());
        }
        return holder == null && getHolder() instanceof Entity entity ? entity.getLocation() : null;
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostInventory inventory && inventory.id == id;
    }

    @Override
    public int hashCode() {
        return id;
    }

    @Override
    public String toString() {
        return getClass().getSimpleName() + "{type=" + type + ", size=" + getSize() + ", id=" + id + "}";
    }
}
