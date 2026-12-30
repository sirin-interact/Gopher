package gopher.live.event;

import gopher.gen.Events;
import gopher.live.Live;
import io.papermc.paper.event.connection.configuration.PlayerCodeOfConductSendEvent;
import java.util.Objects;

/** Events before the game that older versions do not have. */
final class NewerLoginEvents {
    private NewerLoginEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.RulesSend.NUMBER, NewerLoginEvents::bound, PlayerCodeOfConductSendEvent.class);
    }

    private static void bound(Events.RulesSend e) {
        PlayerCodeOfConductSendEvent event = new PlayerCodeOfConductSendEvent(Live.guests().meet(e.who()), e.rules());
        EventBridge.call(e, event);
        if (!Objects.equals(event.getCodeOfConduct(), e.rules())) {
            e.rules(event.getCodeOfConduct());
        }
    }
}
