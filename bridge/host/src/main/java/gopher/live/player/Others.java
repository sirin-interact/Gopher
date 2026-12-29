package gopher.live.player;

import gopher.live.Live;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Objects;

/** What clients are told about other servers and about this one, whether they are in the game yet or not. */
final class Others {
    private static final int MOST_PORTS = 65535;

    private Others() {}

    static void transfer(int who, String host, int port) {
        Objects.requireNonNull(host, "host");
        if (port < 0 || port > MOST_PORTS) {
            throw new IllegalArgumentException("there is no port " + port);
        }
        Live.core().whoTransfer(who, host, port);
    }

    static void details(int who, Map<String, String> details) {
        List<String> titles = new ArrayList<>(details.keySet());
        Live.core().whoDetails(who, titles, titles.stream().map(details::get).toList());
    }
}
