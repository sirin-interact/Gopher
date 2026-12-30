package net.minecraft.world.entity.ai.goal;

import java.util.EnumSet;

/** Only for the compiler. The server brings the real one. */
public abstract class Goal {
    public enum Flag { MOVE, LOOK, JUMP, TARGET }

    public abstract boolean canUse();

    public boolean canContinueToUse() {
        return canUse();
    }

    public void tick() {}

    public void setFlags(EnumSet<Flag> flags) {}
}
