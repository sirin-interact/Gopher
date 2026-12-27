package gopher.gen;

/** The transport below {@link Core}. */
public interface Link {
    int MAIN = 0;
    int SYNC = 1;
    int FREE = 2;

    /** Returns the port of the calling thread with an empty buffer. Throws when the thread may not use ops of this class. */
    Port port(int thread);
}
