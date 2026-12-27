package gopher.helper;

import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.game;

import java.io.PrintStream;

final class Bootstrap {
    private static boolean done;

    private Bootstrap() {
    }

    /** Fills the built-in registries once, without letting the game wrap the output streams for good. */
    static synchronized void run() {
        if (done) {
            return;
        }
        PrintStream out = System.out;
        PrintStream err = System.err;
        callStatic(game("SharedConstants"), "tryDetectVersion");
        callStatic(game("server.Bootstrap"), "bootStrap");
        System.setOut(out);
        System.setErr(err);
        done = true;
    }
}
