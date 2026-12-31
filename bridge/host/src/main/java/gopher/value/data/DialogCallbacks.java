package gopher.value.data;

import gopher.value.nbt.Compound;
import gopher.value.nbt.Snbt;
import io.papermc.paper.dialog.DialogResponseView;
import io.papermc.paper.registry.data.dialog.action.DialogAction;
import io.papermc.paper.registry.data.dialog.action.DialogActionCallback;
import java.time.Duration;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicLong;
import net.kyori.adventure.audience.Audience;
import net.kyori.adventure.nbt.api.BinaryTagHolder;
import net.kyori.adventure.text.event.ClickCallback;

/** Buttons of dialogs that run plugin code. The click carries the id of the callback in its payload. */
public final class DialogCallbacks {
    /** The id of the custom clicks that belong to callbacks. */
    public static final String CLICK = "gopher:dialog_callback";
    private static final String CALLBACK = "gopher_callback";
    private static final long SWEEP_NANOS = Duration.ofSeconds(10).toNanos();
    private static final Map<UUID, Callback> CALLBACKS = new ConcurrentHashMap<>();
    private static final AtomicLong LAST_SWEEP = new AtomicLong(System.nanoTime());

    private DialogCallbacks() {}

    private record Callback(DialogActionCallback action, CallbackUses uses) {}

    static DialogAction.CustomClickAction register(DialogActionCallback action, ClickCallback.Options options) {
        sweep();
        UUID id = UUID.randomUUID();
        CALLBACKS.put(id, new Callback(action, new CallbackUses(options)));
        return DialogValues.customClick(CLICK, Compound.of(CALLBACK, id.toString()));
    }

    /** Looks at all callbacks only now and then, because plugins make thousands that nobody ever clicks. */
    private static void sweep() {
        long now = System.nanoTime();
        long last = LAST_SWEEP.get();
        if (now - last >= SWEEP_NANOS && LAST_SWEEP.compareAndSet(last, now)) {
            CALLBACKS.values().removeIf(callback -> callback.uses.expired());
        }
    }

    static int waiting() {
        return CALLBACKS.size();
    }

    /** Runs the callback of a custom click. Returns false for clicks that belong to none. */
    public static boolean run(String click, Compound payload, Audience player) {
        if (!CLICK.equals(click) || !(payload.string(CALLBACK) instanceof String text)) {
            return false;
        }
        UUID id;
        try {
            id = UUID.fromString(text);
        } catch (IllegalArgumentException e) {
            return false;
        }
        Callback callback = CALLBACKS.get(id);
        boolean allowed = callback != null && !callback.uses.expired() && callback.uses.use();
        if (callback != null && callback.uses.usedUp()) {
            CALLBACKS.remove(id);
        }
        if (allowed) {
            callback.action.accept(new Response(payload.without(CALLBACK)), player);
        }
        return allowed;
    }

    /** What a player has entered. */
    public static DialogResponseView response(Compound payload) {
        return new Response(payload);
    }

    public record Response(Compound content) implements DialogResponseView {
        @Override
        public BinaryTagHolder payload() {
            return BinaryTagHolder.binaryTagHolder(Snbt.print(content));
        }

        @Override
        public String getText(String key) {
            return content.string(key);
        }

        @Override
        public Boolean getBoolean(String key) {
            return content.get(key) instanceof Number number ? number.byteValue() != 0 : null;
        }

        @Override
        public Float getFloat(String key) {
            return content.get(key) instanceof Number number ? number.floatValue() : null;
        }
    }
}
