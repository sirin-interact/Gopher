package gopher.live.entity;

import com.destroystokyo.paper.entity.ai.Goal;
import com.destroystokyo.paper.entity.ai.GoalKey;
import com.destroystokyo.paper.entity.ai.GoalType;
import com.destroystokyo.paper.entity.ai.MobGoals;
import gopher.live.Live;
import gopher.value.nbt.Compound;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.Comparator;
import java.util.EnumSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.Predicate;
import java.util.logging.Level;
import org.bukkit.entity.Mob;

/**
 * The goals that plugins give to mobs. They run here, once per tick, and the core keeps the goals of the mob itself off the parts
 * of the body that they use. Those of the core are not listed, but can be taken away.
 */
public final class HostMobGoals implements MobGoals {
    private static final GoalType[] LIMBS = {GoalType.MOVE, GoalType.LOOK, GoalType.JUMP, GoalType.TARGET};
    private static final int FREE = Byte.MAX_VALUE;
    /** Ticks between two looks whether a mob still has a will. */
    private static final int LOOKS = 20;

    private static final class Entry {
        private final int priority;
        private final Goal<Mob> goal;
        private final EnumSet<GoalType> types;
        private boolean runs;

        Entry(int priority, Goal<Mob> goal) {
            this.priority = priority;
            this.goal = goal;
            types = goal.getTypes().isEmpty() ? EnumSet.noneOf(GoalType.class) : EnumSet.copyOf(goal.getTypes());
        }

        boolean uses(int limb) {
            return types.contains(LIMBS[limb]);
        }
    }

    private static final class Mind {
        private final List<Entry> entries = new ArrayList<>();
        private int[] ranks = {FREE, FREE, FREE, FREE};
        private boolean able;
    }

    private final Map<HostMob, Mind> minds = new LinkedHashMap<>();
    private int ticks;

    @SuppressWarnings("unchecked")
    private static <T extends Mob> Goal<T> cast(Goal<Mob> goal) {
        return (Goal<T>) goal;
    }

    @Override
    @SuppressWarnings("unchecked")
    public <T extends Mob> void addGoal(T mob, int priority, Goal<T> goal) {
        Mind mind = minds.computeIfAbsent((HostMob) mob, ignored -> new Mind());
        mind.entries.add(new Entry(priority, (Goal<Mob>) goal));
        mind.entries.sort(Comparator.comparingInt(entry -> entry.priority));
    }

    private void remove(Mob mob, Predicate<Entry> which) {
        Mind mind = minds.get((HostMob) mob);
        if (mind == null) {
            return;
        }
        for (Entry entry : List.copyOf(mind.entries)) {
            if (which.test(entry)) {
                mind.entries.remove(entry);
                stop(entry);
            }
        }
        rule((HostMob) mob, mind);
        if (mind.entries.isEmpty()) {
            minds.remove(mob);
        }
    }

    @Override
    public <T extends Mob> void removeGoal(T mob, Goal<T> goal) {
        remove(mob, entry -> entry.goal == goal);
    }

    @Override
    public <T extends Mob> void removeGoal(T mob, GoalKey<T> key) {
        remove(mob, entry -> entry.goal.getKey().equals(key));
    }

    @Override
    public <T extends Mob> void removeAllGoals(T mob) {
        remove(mob, entry -> true);
        ((HostMob) mob).order("mute", Compound.of("all", (byte) 1));
    }

    @Override
    public <T extends Mob> void removeAllGoals(T mob, GoalType type) {
        remove(mob, entry -> entry.types.contains(type));
        int limb = Arrays.asList(LIMBS).indexOf(type);
        if (limb >= 0) {
            ((HostMob) mob).order("mute", Compound.of("limbs", 1 << limb));
        }
    }

    private <T extends Mob> Collection<Goal<T>> all(T mob, Predicate<Entry> which) {
        Mind mind = minds.get((HostMob) mob);
        List<Goal<T>> goals = new ArrayList<>();
        if (mind != null) {
            mind.entries.stream().filter(which).forEach(entry -> goals.add(cast(entry.goal)));
        }
        return goals;
    }

    @Override
    public <T extends Mob> boolean hasGoal(T mob, GoalKey<T> key) {
        return getGoal(mob, key) != null;
    }

    @Override
    public <T extends Mob> Goal<T> getGoal(T mob, GoalKey<T> key) {
        return getGoals(mob, key).stream().findFirst().orElse(null);
    }

    @Override
    public <T extends Mob> Collection<Goal<T>> getGoals(T mob, GoalKey<T> key) {
        return all(mob, entry -> entry.goal.getKey().equals(key));
    }

    @Override
    public <T extends Mob> Collection<Goal<T>> getAllGoals(T mob) {
        return all(mob, entry -> true);
    }

    @Override
    public <T extends Mob> Collection<Goal<T>> getAllGoals(T mob, GoalType type) {
        return all(mob, entry -> entry.types.contains(type));
    }

    @Override
    public <T extends Mob> Collection<Goal<T>> getAllGoalsWithout(T mob, GoalType type) {
        return all(mob, entry -> !entry.types.contains(type));
    }

    @Override
    public <T extends Mob> Collection<Goal<T>> getRunningGoals(T mob) {
        return all(mob, entry -> entry.runs);
    }

    @Override
    public <T extends Mob> Collection<Goal<T>> getRunningGoals(T mob, GoalType type) {
        return all(mob, entry -> entry.runs && entry.types.contains(type));
    }

    @Override
    public <T extends Mob> Collection<Goal<T>> getRunningGoalsWithout(T mob, GoalType type) {
        return all(mob, entry -> entry.runs && !entry.types.contains(type));
    }

    // ---- once per tick ----

    /** Server thread only. A mob that comes back from the disk is another one, to which plugins give their goals again. */
    public void tick() {
        if (minds.isEmpty()) {
            return;
        }
        ticks++;
        minds.keySet().removeIf(mob -> !mob.isValid());
        for (Map.Entry<HostMob, Mind> each : List.copyOf(minds.entrySet())) {
            HostMob mob = each.getKey();
            if ((ticks + mob.getEntityId()) % LOOKS == 0 || !each.getValue().able) {
                each.getValue().able = mob.isValid() && mob.hasAI() && mob.isAware();
            }
            if (each.getValue().able) {
                think(mob, each.getValue());
            }
        }
    }

    private static boolean asks(Entry entry, boolean begins) {
        try {
            return begins ? entry.goal.shouldActivate() : entry.goal.shouldStayActive();
        } catch (Throwable e) {
            complain(entry, e);
            return false;
        }
    }

    private static void complain(Entry entry, Throwable e) {
        Live.logger().log(Level.SEVERE, "The goal " + entry.goal.getKey() + " of a plugin failed", e);
    }

    private static void run(Entry entry, Runnable what) {
        try {
            what.run();
        } catch (Throwable e) {
            complain(entry, e);
        }
    }

    private static void stop(Entry entry) {
        if (entry.runs) {
            entry.runs = false;
            run(entry, entry.goal::stop);
        }
    }

    private void think(HostMob mob, Mind mind) {
        List<Entry> entries = List.copyOf(mind.entries);
        for (Entry entry : entries) {
            if (entry.runs && !asks(entry, false)) {
                stop(entry);
            }
        }
        int[] own = null;
        for (Entry entry : entries) {
            if (entry.runs || !mind.entries.contains(entry) || !yields(entries, entry) || !asks(entry, true)) {
                continue;
            }
            if (!entry.types.isEmpty() && own == null) {
                own = mob.field("ranks") instanceof Compound now && now.get("ranks") instanceof int[] ranks ? ranks : new int[] {FREE, FREE, FREE, FREE};
            }
            if (!beats(entry, own)) {
                continue;
            }
            for (Entry other : entries) {
                if (other.runs && shares(entry, other)) {
                    stop(other);
                }
            }
            entry.runs = true;
            run(entry, entry.goal::start);
        }
        rule(mob, mind);
        for (Entry entry : entries) {
            if (entry.runs) {
                run(entry, entry.goal::tick);
            }
        }
    }

    private static boolean shares(Entry one, Entry other) {
        return one.types.stream().anyMatch(other.types::contains);
    }

    /** Whether all goals that run on the same parts are less important. */
    private static boolean yields(List<Entry> entries, Entry entry) {
        return entries.stream().noneMatch(other -> other.runs && other.priority <= entry.priority && shares(entry, other));
    }

    /** The same for the goals of the mob itself. */
    private static boolean beats(Entry entry, int[] own) {
        for (int limb = 0; limb < LIMBS.length; limb++) {
            if (entry.uses(limb) && own[limb] < entry.priority) {
                return false;
            }
        }
        return true;
    }

    private static void rule(HostMob mob, Mind mind) {
        int[] ranks = {FREE, FREE, FREE, FREE};
        for (Entry entry : mind.entries) {
            for (int limb = 0; limb < LIMBS.length; limb++) {
                if (entry.runs && entry.uses(limb)) {
                    ranks[limb] = Math.clamp(entry.priority, 0, ranks[limb]);
                }
            }
        }
        if (!Arrays.equals(ranks, mind.ranks) && mob.isValid()) {
            mind.ranks = ranks;
            mob.order("rule", Compound.of("value", ranks));
        }
    }
}
