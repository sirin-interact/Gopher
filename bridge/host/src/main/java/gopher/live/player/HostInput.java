package gopher.live.player;

import org.bukkit.Input;

/** The keys that a player holds down, as bits in the order of the game. */
public record HostInput(int keys) implements Input {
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
