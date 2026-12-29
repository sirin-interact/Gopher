package gopher.live.event;

import gopher.gen.Events;
import gopher.live.Live;
import io.papermc.paper.event.player.PlayerAdvancementCriterionRevokeEvent;
import io.papermc.paper.event.player.PlayerAdvancementRevokeEvent;

/** Events of advancements that older versions do not have. */
final class NewerProgressEvents {
    private NewerProgressEvents() {}

    static void register(EventBridge bridge) {
        bridge.<Events.AdvancementRevoke>on(Events.AdvancementRevoke.NUMBER, e -> EventBridge.call(e,
                new PlayerAdvancementCriterionRevokeEvent(Wire.player(e.p()), Live.advancements().named(e.advancement()), e.criterion())),
                PlayerAdvancementCriterionRevokeEvent.class);
        bridge.<Events.AdvancementUndone>on(Events.AdvancementUndone.NUMBER, e -> EventBridge.call(e,
                new PlayerAdvancementRevokeEvent(Wire.player(e.p()), Live.advancements().named(e.advancement()))),
                PlayerAdvancementRevokeEvent.class);
    }
}
