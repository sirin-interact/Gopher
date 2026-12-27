package gopher.link;

import gopher.gen.Err;
import gopher.gen.In;
import gopher.gen.OpException;
import gopher.gen.Out;

/** The payload of an ERROR record. */
final class Failure {
    private static final int LONGEST = 2000;

    private Failure() {}

    static void write(Out out, Throwable failure) {
        Err code = failure instanceof OpException op ? op.code : Err.INTERNAL;
        String text = failure.toString();
        out.reset();
        out.u8(code.ordinal());
        out.str(text.length() > LONGEST ? text.substring(0, LONGEST) : text);
    }

    static OpException read(In in) {
        return new OpException(Err.read(in), in.str());
    }
}
