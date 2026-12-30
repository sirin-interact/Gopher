package gopher.nms;

import static gopher.nms.Official.type;

import java.lang.invoke.MethodHandle;

/** What an official stack was when somebody last looked at it. */
final class Footprint {
    private static final Class<?> STACK = type("world.item.ItemStack");
    private static final MethodHandle ITEM = Official.getter(STACK, "item");
    private static final MethodHandle COUNT = Official.getter(STACK, "count");
    private static final MethodHandle PATCH = Official.handle(STACK, "getComponentsPatch");

    private Object item;
    private int count;
    private Object patch;

    /** Answers whether this is something else than the last time. */
    boolean follow(Object stack) {
        try {
            Object itemNow = ITEM.invoke(stack);
            int countNow = (int) COUNT.invoke(stack);
            Object patchNow = PATCH.invoke(stack);
            if (itemNow == item && countNow == count && patchNow.equals(patch)) {
                return false;
            }
            item = itemNow;
            count = countNow;
            patch = patchNow;
            return true;
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }
}
