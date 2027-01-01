package gopher.value.item;

import gopher.gen.Item;
import gopher.value.Values;
import gopher.value.component.ComponentShapes;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtException;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.VarHandle;
import java.util.function.Consumer;
import org.bukkit.Material;
import org.bukkit.inventory.ItemStack;

/** Item stacks in the forms they have on the bridge, inside other values and in the API. */
public final class Stacks {
    private static final byte[] NO_COMPONENTS = {};
    /** The one component with a list whose order means nothing. */
    private static final String TOOLTIP = "minecraft:tooltip_display";
    private static final VarHandle DELEGATE = delegate();

    private Stacks() {}

    private static VarHandle delegate() {
        try {
            return MethodHandles.privateLookupIn(ItemStack.class, MethodHandles.lookup())
                    .findVarHandle(ItemStack.class, "craftDelegate", ItemStack.class);
        } catch (ReflectiveOperationException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    /** The stack that does the work. The API's own class only wraps one of ours. */
    public static HostStack unwrap(ItemStack stack) {
        ItemStack inner = stack;
        while (!(inner instanceof HostStack host)) {
            inner = (ItemStack) DELEGATE.get(inner);
            if (inner == null) {
                return copied(stack);
            }
        }
        return host;
    }

    /** A subclass of a plugin that answers all questions itself. */
    private static HostStack copied(ItemStack stack) {
        HostStack copy = of(stack.getType(), stack.getAmount());
        if (stack.hasItemMeta()) {
            copy.setItemMeta(stack.getItemMeta());
        }
        return copy;
    }

    public static HostStack empty() {
        return new HostStack(Values.current().items().air(), 0, Compound.EMPTY);
    }

    public static HostStack of(Material material, int amount) {
        ItemKind kind = Values.current().items().of(material);
        if (kind == null) {
            throw new IllegalArgumentException(material + " is not an item");
        }
        return of(kind, amount);
    }

    public static HostStack of(ItemKind kind, int amount) {
        return new HostStack(kind, amount, Compound.EMPTY);
    }

    public static HostStack fromWire(Item item) {
        if (item.id() < 0 || item.count() <= 0) {
            return empty();
        }
        return of(item.id(), item.count(), item.patch().length == 0 ? Compound.EMPTY : (Compound) NbtReader.network(item.patch()));
    }

    /** A stack with components in the form of the wire. */
    public static HostStack of(int id, int count, Compound patch) {
        Compound known = patch.get(TOOLTIP) instanceof Object display
                ? patch.with(TOOLTIP, Values.current().shapes().shape(TOOLTIP).normalise(display)) : patch;
        return new HostStack(Values.current().items().byId(id), count, known);
    }

    /** A stack that reports every change, for slots whose content plugins edit in place. */
    public static HostStack mirror(Item item, Consumer<HostStack> onChange) {
        HostStack stack = fromWire(item);
        stack.onChange(onChange);
        return stack;
    }

    /** A fresh view of a decoded stack shares its immutable components, never its writeback. */
    public static HostStack mirror(HostStack source, Consumer<HostStack> onChange) {
        HostStack stack = source.clone();
        stack.onChange(onChange);
        return stack;
    }

    public static Item toWire(ItemStack stack) {
        if (stack == null) {
            return Item.EMPTY;
        }
        HostStack host = unwrap(stack);
        if (host.isEmpty()) {
            return Item.EMPTY;
        }
        Compound patch = host.patch();
        return new Item(host.kind().id(), host.getAmount(), patch.isEmpty() ? NO_COMPONENTS : NbtWriter.network(patch));
    }

    /** The form in which other values contain a stack. Empty stacks cannot be written this way. */
    public static Compound toTemplate(ItemStack stack) {
        HostStack host = unwrap(stack);
        Compound patch = host.storedPatch();
        return Compound.builder().put("id", host.kind().name()).put("count", host.getAmount())
                .put("components", patch.isEmpty() ? null : patch).build();
    }

    /** Reads a form that has been normalised. */
    public static HostStack fromTemplate(Compound template) {
        ItemKind kind = Values.current().items().byName(template.string("id"));
        if (kind == null) {
            throw new NbtException("there is no item " + template.get("id"));
        }
        Compound patch = template.compound("components");
        return new HostStack(kind, template.integer("count", 1),
                patch == null ? Compound.EMPTY : kind.withoutDefaults(patch));
    }

    /** Reads a form that somebody else has written. */
    public static HostStack fromForeign(Compound template) {
        ComponentShapes shapes = Values.current().shapes();
        return fromTemplate((Compound) shapes.item().normalise(template));
    }
}
