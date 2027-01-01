package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.type;

import gopher.value.item.HostStack;
import java.lang.reflect.Field;
import java.util.Queue;
import java.util.concurrent.ConcurrentLinkedQueue;
import org.bukkit.craftbukkit.inventory.CraftItemStack;

/** Keeps a stack of the API and an official one alike, because plugins get at the official one and change it. */
final class StackTwin implements HostStack.Twin {
    private static final Class<?> STACK = type("world.item.ItemStack");
    private static final Field HANDLE = Official.field(CraftItemStack.class, "handle");
    private static final Field ITEM = Official.field(STACK, "item");
    private static final Field COUNT = Official.field(STACK, "count");
    private static final Field COMPONENTS = Official.field(STACK, "components");
    /** Stacks that stand for a place in the core. Nobody else may know them, only the official form. */
    private static final Queue<HostStack> FRESH = new ConcurrentLinkedQueue<>();
    private static final Queue<HostStack> EARLIER = new ConcurrentLinkedQueue<>();

    final Object official;
    private final Footprint print = new Footprint();
    private boolean depleted;

    private StackTwin(Object official) {
        this.official = official;
        print.follow(official);
    }

    static StackTwin of(HostStack stack, Object official) {
        StackTwin twin = new StackTwin(official);
        stack.twin(twin);
        twin.handle(stack, true);
        if (stack.isMirror()) {
            // The plugin can detach its wrapper before we settle the original handle.
            FRESH.add(stack.view());
        }
        return twin;
    }

    /** Before the core goes on, because it must not work with what was there before. */
    static void settle() {
        for (HostStack stack = FRESH.poll(); stack != null; stack = FRESH.poll()) {
            Hollow.attempt(stack::patch);
            EARLIER.add(stack);
        }
    }

    /** Runs once per tick. Whoever changes an official stack later than that has to look at the other one, too. */
    static void tick() {
        for (HostStack stack = EARLIER.poll(); stack != null; stack = EARLIER.poll()) {
            Hollow.attempt(stack::patch);
        }
    }

    /** Generated proxies can read this field directly, without going through readerOf. */
    @Override
    public void handle(HostStack wrapper, boolean attach) {
        Official.write(HANDLE, wrapper, attach ? official : null);
    }

    @Override
    public void pull(HostStack stack) {
        if (print.follow(official)) {
            HostStack fresh = Bridges.fromOfficial(official);
            int count = (int) Official.read(COUNT, official);
            depleted = count <= 0;
            stack.replace(fresh.kind(), count, fresh.patch());
        }
    }

    @Override
    public boolean refill(HostStack stack, int count) {
        if (!depleted) {
            return false;
        }
        Official.write(COUNT, official, count);
        pull(stack);
        return true;
    }

    @Override
    public void pushCount(HostStack stack, int count) {
        Official.write(COUNT, official, count);
        print.follow(official);
    }

    @Override
    public void push(HostStack stack) {
        stack.twin(null);
        try {
            Object fresh = Bridges.toOfficial(stack);
            if (!(boolean) call(fresh, "isEmpty")) {
                Official.write(ITEM, official, Official.read(ITEM, fresh));
                Official.write(COMPONENTS, official, Official.read(COMPONENTS, fresh));
                depleted = false;
            } else if (!stack.kind().isAir()) {
                // A stack with a type can be refilled from the same handle.
                depleted = true;
            }
            Official.write(COUNT, official, Official.read(COUNT, fresh));
            print.follow(official);
        } finally {
            stack.twin(this);
        }
    }
}
