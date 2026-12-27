package gopher.link;

import sun.misc.Signal;
import sun.misc.SignalHandler;

/** Leaves signals to the core. It saves the world first and then ends this process. */
final class Signals {
    private Signals() {}

    static void ignore() {
        for (String name : new String[] {"TERM", "INT", "HUP"}) {
            try {
                Signal.handle(new Signal(name), SignalHandler.SIG_IGN);
            } catch (IllegalArgumentException unknownHere) {
                continue;
            }
        }
    }
}
