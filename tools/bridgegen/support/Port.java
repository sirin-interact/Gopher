package gopher.gen;

/** A channel to the core as one thread sees it. */
public abstract class Port {
    /** The arguments of the next op. */
    public final Out out = new Out();

    /** Sends an op and waits. The answer is valid until this port is used again. */
    public abstract In call(int op);

    /** The same for an op that changes nothing. */
    public In ask(int op) {
        return call(op);
    }

    /** Sends an op that has no answer. */
    public abstract void send(int op);
}
