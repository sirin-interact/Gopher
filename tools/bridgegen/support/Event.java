package gopher.gen;

/** An event of the core. Setters mark what the answer has to carry. */
public abstract class Event {
    public final int number;
    public final boolean cancellable;
    int changed;
    private boolean cancelled;

    Event(int number, boolean cancellable) {
        this.number = number;
        this.cancellable = cancellable;
    }

    public final boolean cancelled() {
        return cancelled;
    }

    public final void cancelled(boolean v) {
        if (!cancellable) {
            throw new IllegalStateException(getClass().getSimpleName() + " cannot be cancelled");
        }
        cancelled = v;
    }

    /** Writes the changed fields. */
    public final void answer(Out out) {
        out.i32(cancelled ? changed | 1 << 31 : changed);
        body(out);
    }

    abstract void body(Out out);
}
