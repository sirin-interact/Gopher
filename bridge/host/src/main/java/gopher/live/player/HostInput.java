package gopher.live.player;

import org.bukkit.Input;

/** The keys that a player holds down, as bits in the order of the game. */
public record HostInput(int keys) implements Input {
    private static final HostInput[] STATES = new HostInput[1 << 7];

    static {
        for (int keys = 0; keys < STATES.length; keys++) {
            STATES[keys] = new HostInput(keys);
        }
    }

    /** Listeners can keep an immutable value across later packets. */
    public static HostInput of(int keys) {
        return STATES[keys & (STATES.length - 1)];
    }

    private boolean holds(int bit) {
        return (keys & 1 << bit) != 0;
    }

    @Override
    public boolean isForward() {
        return holds(0);
    }

    @Override
    public boolean isBackward() {
        return holds(1);
    }

    @Override
    public boolean isLeft() {
        return holds(2);
    }

    @Override
    public boolean isRight() {
        return holds(3);
    }

    @Override
    public boolean isJump() {
        return holds(4);
    }

    @Override
    public boolean isSneak() {
        return holds(5);
    }

    @Override
    public boolean isSprint() {
        return holds(6);
    }
}
