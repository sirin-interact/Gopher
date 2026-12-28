package gopher.link;

import gopher.gen.Err;
import gopher.gen.In;
import gopher.gen.OpException;
import gopher.gen.Out;
import java.util.Locale;
import java.util.logging.Level;
import java.util.logging.Logger;

/** The payload of an ERROR record. */
final class Failure {
    private static final Logger LOG = Logger.getLogger("Gopher");
    private static final int LONGEST = 2000;

    private Failure() {}

    static void write(Out out, Throwable failure) {
        Err code = failure instanceof OpException op ? op.code : Err.INTERNAL;
        String text = describe(failure);
        out.reset();
        out.u8(code.ordinal());
        out.str(text.length() > LONGEST ? text.substring(0, LONGEST) : text);
    }

    /** Exceptions of plugins may fail to describe themselves. */
    private static String describe(Throwable failure) {
        try {
            return String.valueOf(failure.toString());
        } catch (Throwable e) {
            return failure.getClass().getName();
        }
    }

    /** Never throws: after an overflow there may be too little stack left for a log line, but the answer has to go out. */
    static void log(String what, Throwable failure) {
        try {
            LOG.log(Level.SEVERE, what + " failed", failure);
        } catch (Throwable e) {
            return;
        }
    }

    static OpException read(In in) {
        Err code = Err.read(in);
        String text = in.str();
        return new OpException(code, !text.isEmpty() ? text : code == Err.UNSUPPORTED
                ? "Gopher does not support this yet" : "the core refused: " + code.name().toLowerCase(Locale.ROOT));
    }
}
