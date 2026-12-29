package gopher.live.schedule;

/** Something that waits for a task on the server thread and goes on right after it. */
public interface Turn {
    /** Does the work of the task. */
    void take(Runnable work);

    /** The task will not run any more, whether it has done its work or not. */
    void pass();
}
