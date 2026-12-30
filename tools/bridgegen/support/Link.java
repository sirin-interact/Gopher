package gopher.gen;

/** The transport below {@link Core}. */
public interface Link {
    int MAIN = 0;
    int SYNC = 1;
    int FREE = 2;

    /** Returns the port of the calling thread with an empty buffer. Throws when the thread may not use ops of this class. */
    Port port(int thread);

    /**
     * For the server thread only: as long as this number stays the same, the core would answer every question as before. The server
     * waits for that thread meanwhile. Whatever still waits to be told to the core goes there first, as before every op. 0 when nobody
     * knows.
     */
    default long moment() {
        return 0;
    }

    /** The same number at once, although something may still wait to be told to the core. */
    default long lastMoment() {
        return 0;
    }
}
