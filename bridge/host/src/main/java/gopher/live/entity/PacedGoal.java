package gopher.live.entity;

import com.destroystokyo.paper.entity.ai.Goal;
import org.bukkit.entity.Mob;

/** A goal that keeps to the pace of the game, in which most goals think in every second tick only. */
public interface PacedGoal extends Goal<Mob> {
    /** Comes before the goals of a mob think. */
    void prepare(HostMob mob);

    /** Whether it runs in the ticks between, too. */
    boolean isRestless();

    /** Whether more important goals may end it. */
    boolean yields();
}
