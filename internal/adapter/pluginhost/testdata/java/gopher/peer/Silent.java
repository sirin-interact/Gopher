package gopher.peer;

/** A host that never connects. */
public final class Silent {
    private Silent() {}

    public static void main(String[] args) throws InterruptedException {
        Thread.sleep(Long.MAX_VALUE);
    }
}
