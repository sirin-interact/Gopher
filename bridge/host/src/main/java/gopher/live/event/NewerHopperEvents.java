package gopher.live.event;

import gopher.gen.Events;
import gopher.live.Live;
import io.papermc.paper.event.block.JukeboxPlaylistAdvanceEvent;
import io.papermc.paper.event.inventory.PrepareHopperTransferEvent;

/** Events of hoppers and jukeboxes that older versions do not have. */
final class NewerHopperEvents {
    private static final int MOST_SLOTS = Long.SIZE;

    private NewerHopperEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.HopperChoice.NUMBER, NewerHopperEvents::chosen, PrepareHopperTransferEvent.class);
        if (EventBridge.exists("io.papermc.paper.event.block.JukeboxPlaylistAdvanceEvent")) {
            NewerRecords.register(bridge);
        }
    }

    private static void chosen(Events.HopperChoice e) {
        var from = Live.inventories().byId(e.from());
        PrepareHopperTransferEvent event = new PrepareHopperTransferEvent(from, Live.inventories().byId(e.to()), !e.pull());
        EventBridge.call(e, event);
        long barred = 0;
        for (int slot = 0; slot < Math.min(from.getSize(), MOST_SLOTS); slot++) {
            if (!event.isSlotAllowed(slot)) {
                barred |= 1L << slot;
            }
        }
        if (barred != 0) {
            e.barred(barred);
        }
    }

    /** Not every version that has the event above has this one. */
    private static final class NewerRecords {
        private NewerRecords() {}

        static void register(EventBridge bridge) {
            bridge.on(Events.PlaylistTurn.NUMBER, NewerRecords::turned, JukeboxPlaylistAdvanceEvent.class);
        }

        private static void turned(Events.PlaylistTurn e) {
            EventBridge.call(e, new JukeboxPlaylistAdvanceEvent(Wire.block(e.w(), e.block()),
                    Live.inventories().byId(e.list()), e.slot(), Wire.item(e.next()), Wire.item(e.now())));
        }
    }
}
