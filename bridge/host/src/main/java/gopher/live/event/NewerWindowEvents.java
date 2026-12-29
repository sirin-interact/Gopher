package gopher.live.event;

import gopher.gen.Events;
import gopher.live.inventory.HostView;
import io.papermc.paper.datacomponent.DataComponentTypes;
import io.papermc.paper.event.inventory.PlayerBundleItemSelectEvent;
import java.util.List;
import org.bukkit.inventory.ItemStack;

/** Events of windows that older versions do not have. */
final class NewerWindowEvents {
    /** A shorter list is over before one can tell which way somebody went. */
    private static final int TELLS_THE_WAY = 3;

    private NewerWindowEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.BundleChoice.NUMBER, NewerWindowEvents::scrolled, PlayerBundleItemSelectEvent.class);
    }

    private static void scrolled(Events.BundleChoice e) {
        HostView view = Wire.player(e.p()).view(e.view());
        ItemStack bundle = Wire.item(e.it());
        var content = bundle.getData(DataComponentTypes.BUNDLE_CONTENTS);
        List<ItemStack> items = content == null ? List.of() : content.contents();
        EventBridge.call(e, new PlayerBundleItemSelectEvent(view, bundle, e.raw(), at(items, e.was()), at(items, e.now()),
                e.was(), e.now(), way(items.size(), e.was(), e.now())));
    }

    private static ItemStack at(List<ItemStack> items, int index) {
        return index < 0 || index >= items.size() ? ItemStack.empty() : items.get(index);
    }

    private static PlayerBundleItemSelectEvent.Direction way(int items, int was, int now) {
        if (items < TELLS_THE_WAY || was < 0 || now < 0) {
            return PlayerBundleItemSelectEvent.Direction.UNKNOWN;
        }
        if ((was + 1) % items == now) {
            return PlayerBundleItemSelectEvent.Direction.FORWARD;
        }
        return (now + 1) % items == was
                ? PlayerBundleItemSelectEvent.Direction.BACKWARD : PlayerBundleItemSelectEvent.Direction.UNKNOWN;
    }
}
