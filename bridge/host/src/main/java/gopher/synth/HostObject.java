package gopher.synth;

/** Implemented by every generated class: one slot in which traits find their state. */
public interface HostObject {
    Object gopher$state();

    void gopher$state(Object state);

    @SuppressWarnings("unchecked")
    static <T> T stateOf(Object self) {
        return (T) ((HostObject) self).gopher$state();
    }
}
