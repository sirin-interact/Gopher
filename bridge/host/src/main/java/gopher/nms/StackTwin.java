package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.type;

import gopher.value.item.HostStack;
import java.lang.invoke.MethodHandle;
import java.lang.ref.WeakReference;
import java.lang.reflect.Field;
import java.util.Queue;
import java.util.concurrent.ConcurrentLinkedQueue;

/** Keeps a stack of the API and an official one alike, because plugins get at the official one and change it. */
final class StackTwin implements HostStack.Twin {
    private static final Class<?> STACK = type("world.item.ItemStack");
    private static final Field ITEM = Official.field(STACK, "item");
    private static final Field COUNT = Official.field(STACK, "count");
    private static final Field COMPONENTS = Official.field(STACK, "components");
    private static final MethodHandle PATCH = Official.handle(STACK, "getComponentsPatch");
    /** Stacks whose official form may still change without anybody asking for the other one. */
    private static final Queue<WeakReference<HostStack>> FRESH = new ConcurrentLinkedQueue<>();

    final Object official;
    private Object item;
    private int count;
    private Object patch;

    private StackTwin(Object official) {
        this.official = official;
        remember();
    }

    static StackTwin of(HostStack stack, Object official) {
        StackTwin twin = new StackTwin(official);
        stack.twin(twin);
        FRESH.add(new WeakReference<>(stack));
        return twin;
    }

    /** Runs once per tick. Whoever changes an official stack later than that has to look at the other one, too. */
    static void settle() {
        for (int left = FRESH.size(); left > 0; left--) {
            HostStack stack = FRESH.remove().get();
            if (stack != null) {
                Hollow.attempt(stack::patch);
            }
        }
    }

    private Object patchNow() {
        try {
            return PATCH.invoke(official);
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    private boolean remember() {
        Object itemNow = Official.read(ITEM, official);
        int countNow = (int) Official.read(COUNT, official);
        Object patchNow = patchNow();
        if (itemNow == item && countNow == count && patchNow.equals(patch)) {
            return false;
        }
        item = itemNow;
        count = countNow;
        patch = patchNow;
        return true;
    }

    @Override
    public void pull(HostStack stack) {
        if (remember()) {
            HostStack fresh = Bridges.fromOfficial(official);
            stack.replace(fresh.kind(), count, fresh.patch());
        }
    }

    @Override
    public void push(HostStack stack) {
        stack.twin(null);
        try {
            Object fresh = Bridges.toOfficial(stack);
            if (!(boolean) call(fresh, "isEmpty")) {
                Official.write(ITEM, official, Official.read(ITEM, fresh));
                Official.write(COMPONENTS, official, Official.read(COMPONENTS, fresh));
            }
            Official.write(COUNT, official, Official.read(COUNT, fresh));
            remember();
        } finally {
            stack.twin(this);
        }
    }
}
