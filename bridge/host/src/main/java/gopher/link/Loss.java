package gopher.link;

/** What to do when the connection to the core cannot be used any more. */
@FunctionalInterface
interface Loss {
    void of(int exitCode, String reason, Throwable cause);
}
