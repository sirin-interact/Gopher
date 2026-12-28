package gopher.live.event;

/** Passes on what a method handle has thrown. */
final class Failures {
    private Failures() {}

    static RuntimeException unchecked(Throwable failure) {
        if (failure instanceof Error error) {
            throw error;
        }
        return failure instanceof RuntimeException plain ? plain : new IllegalStateException(failure);
    }
}
