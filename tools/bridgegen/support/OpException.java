package gopher.gen;

/** An op that the core refused. */
public final class OpException extends IllegalStateException {
    private static final long serialVersionUID = 1L;

    public final Err code;

    public OpException(Err code, String message) {
        super(message);
        this.code = code;
    }
}
