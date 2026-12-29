package gopher.value;

import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Snbt;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Objects;
import org.bukkit.inventory.ItemStack;

/** Assertions for checks that run inside the process of the plugin host. */
public final class Check {
    private Check() {}

    /** Thrown where a check needs data that only a real version pack has. */
    public static final class NeedsPack extends RuntimeException {}

    public static boolean hasPack() {
        return Values.current().host().pack().tables().table("item").rows() > 0;
    }

    public static void needsPack() {
        if (!hasPack()) {
            throw new NeedsPack();
        }
    }

    public static void same(Object expected, Object actual) {
        boolean equal = expected instanceof Object[] array && actual instanceof Object[] other
                ? Arrays.deepEquals(array, other) : Objects.equals(expected, actual);
        if (!equal) {
            throw new AssertionError("expected " + expected + " but was " + actual);
        }
    }

    public static void holds(boolean condition, String what) {
        if (!condition) {
            throw new AssertionError(what);
        }
    }

    /** Every value the checks made, kept for a comparison with what the codecs of the game write. */
    static final List<String> WRITTEN = new ArrayList<>();

    public static void written(String kind, Object value) {
        WRITTEN.add(kind + ' ' + Snbt.print(value));
    }

    /** The components of a stack that differ from its type, written as in a command. */
    public static void patch(String expected, ItemStack stack) {
        Compound actual = Stacks.unwrap(stack).patch();
        written("item", Stacks.toTemplate(stack));
        same(Snbt.print(Snbt.parse(expected)), Snbt.print(actual));
    }

    public static void fails(Class<? extends Throwable> type, Runnable action) {
        try {
            action.run();
        } catch (Throwable e) {
            if (type.isInstance(e)) {
                return;
            }
            throw new AssertionError("expected " + type.getSimpleName() + " but got " + e, e);
        }
        throw new AssertionError("expected " + type.getSimpleName());
    }
}
