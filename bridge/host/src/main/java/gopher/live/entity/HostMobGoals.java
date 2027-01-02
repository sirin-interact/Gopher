package gopher.live.entity;

import com.destroystokyo.paper.entity.ai.Goal;
import com.destroystokyo.paper.entity.ai.GoalKey;
import com.destroystokyo.paper.entity.ai.GoalType;
import com.destroystokyo.paper.entity.ai.MobGoals;
import com.destroystokyo.paper.entity.ai.VanillaGoal;
import gopher.live.Live;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.lang.reflect.Field;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.Collections;
import java.util.Comparator;
import java.util.EnumSet;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.function.Predicate;
import java.util.logging.Level;
import org.bukkit.NamespacedKey;
import org.bukkit.entity.Mob;

/**
 * The goals that plugins give to mobs. They run here, once per tick, and the core keeps the goals of the mob itself off the parts
 * of the body that they use. Those of the core have names and can be taken away and given back.
 */
public final class HostMobGoals implements MobGoals {
    private static final GoalType[] LIMBS = {GoalType.MOVE, GoalType.LOOK, GoalType.JUMP, GoalType.TARGET};
    private static final int FREE = Byte.MAX_VALUE;
    /** Ticks between two looks whether a mob still has a will. */
    private static final int LOOKS = 20;
    /** Times that the failure of a goal is told. */
    private static final int COMPLAINTS = 3;

    private static final class Entry {
        private final int priority;
        private final Goal<Mob> goal;
        private final EnumSet<GoalType> types;
        private boolean runs;
        private int failures;

        Entry(int priority, Goal<Mob> goal) {
            this.priority = priority;
            this.goal = goal;
            types = goal.getTypes().isEmpty() ? EnumSet.noneOf(GoalType.class) : EnumSet.copyOf(goal.getTypes());
        }

        boolean uses(int limb) {
            return types.contains(LIMBS[limb]);
        }

        boolean yields() {
            return !(goal instanceof PacedGoal paced) || paced.yields();
        }
    }

    /** A goal that the core follows for its mob. */
    public record CoreGoal(HostMob mob, String name, int rank, int limbs) implements VanillaGoal<Mob> {
        private static Map<String, GoalKey<Mob>> keys;

        @SuppressWarnings("unchecked")
        private static synchronized Map<String, GoalKey<Mob>> keys() {
            if (keys == null) {
                keys = new HashMap<>();
                for (Field field : VanillaGoal.class.getFields()) {
                    try {
                        keys.put(field.getName(), (GoalKey<Mob>) field.get(null));
                    } catch (IllegalAccessException e) {
                        throw new IllegalStateException(e);
                    }
                }
            }
            return keys;
        }

        private Compound state() {
            for (Compound wish : wishes(mob)) {
                if (wish.string("name").equals(name) && wish.integer("rank", 0) == rank) {
                    return wish;
                }
            }
            return Compound.EMPTY;
        }

        void take(boolean away) {
            mob.order("wish", Compound.of("name", name).with("away", Nbt.flag(away)));
        }

        /** What the game does runs in the core, so nobody can start it here. */
        @Override
        public boolean shouldActivate() {
            return state().flag("runs", false);
        }

        @Override
        public GoalKey<Mob> getKey() {
            GoalKey<Mob> known = keys().get(name.toUpperCase(Locale.ROOT));
            return known != null ? known : GoalKey.of(Mob.class, NamespacedKey.minecraft(name));
        }

        @Override
        public EnumSet<GoalType> getTypes() {
            EnumSet<GoalType> types = EnumSet.noneOf(GoalType.class);
            for (int limb = 0; limb < LIMBS.length; limb++) {
                if ((limbs & 1 << limb) != 0) {
                    types.add(LIMBS[limb]);
                }
            }
            if (types.isEmpty()) {
                types.add(GoalType.UNKNOWN_BEHAVIOR);
            }
            return types;
        }
    }

    private static List<Compound> wishes(HostMob mob) {
        return ((Compound) mob.field("wishes")).list("list").stream().map(Compound.class::cast).toList();
    }

    private static List<CoreGoal> own(HostMob mob, boolean running) {
        return wishes(mob).stream().filter(wish -> !wish.flag("taken", false) && (!running || wish.flag("runs", false)))
                .map(wish -> new CoreGoal(mob, wish.string("name"), wish.integer("rank", 0), wish.integer("uses", 0))).toList();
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
        if ((Goal<?>) goal instanceof CoreGoal own) {
            own.take(false);
            return;
        }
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
        if ((Goal<?>) goal instanceof CoreGoal own) {
            own.take(true);
        }
        remove(mob, entry -> entry.goal == goal);
    }

    @Override
    public <T extends Mob> void removeGoal(T mob, GoalKey<T> key) {
        remove(mob, entry -> entry.goal.getKey().equals(key));
        own((HostMob) mob, false).stream().filter(goal -> goal.getKey().equals(key)).forEach(goal -> goal.take(true));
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
        } else {
            own((HostMob) mob, false).stream().filter(goal -> goal.getTypes().contains(type)).forEach(goal -> goal.take(true));
        }
    }

    private <T extends Mob> Collection<Goal<T>> all(T mob, boolean running, Predicate<Goal<Mob>> which) {
        Mind mind = minds.get((HostMob) mob);
        List<Goal<T>> goals = new ArrayList<>();
        if (mind != null) {
            mind.entries.stream().filter(entry -> !running || entry.runs).map(entry -> entry.goal).filter(which)
                    .forEach(goal -> goals.add(cast(goal)));
        }
        own((HostMob) mob, running).stream().filter(which).forEach(goal -> goals.add(cast(goal)));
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
        return all(mob, false, goal -> goal.getKey().equals(key));
    }

    @Override
    public <T extends Mob> Collection<Goal<T>> getAllGoals(T mob) {
        return all(mob, false, goal -> true);
    }

    @Override
    public <T extends Mob> Collection<Goal<T>> getAllGoals(T mob, GoalType type) {
        return all(mob, false, goal -> goal.getTypes().contains(type));
    }

    @Override
    public <T extends Mob> Collection<Goal<T>> getAllGoalsWithout(T mob, GoalType type) {
        return all(mob, false, goal -> !goal.getTypes().contains(type));
    }

    @Override
    public <T extends Mob> Collection<Goal<T>> getRunningGoals(T mob) {
        return all(mob, true, goal -> true);
    }

    @Override
    public <T extends Mob> Collection<Goal<T>> getRunningGoals(T mob, GoalType type) {
        return all(mob, true, goal -> goal.getTypes().contains(type));
    }

    @Override
    public <T extends Mob> Collection<Goal<T>> getRunningGoalsWithout(T mob, GoalType type) {
        return all(mob, true, goal -> !goal.getTypes().contains(type));
    }

    /** Server thread only. In another world a mob goes on with nothing but the goals that the game gives to its kind. */
    void moved(HostMob mob) {
        Mind mind = minds.remove(mob);
        if (mind != null) {
            mind.entries.forEach(entry -> entry.runs = false);
            mind.entries.clear();
        }
        mob.order("renew", Compound.EMPTY);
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

    /** One that always fails must not fill the log. */
    private static void complain(Entry entry, Throwable e) {
        if (entry.failures++ >= COMPLAINTS) {
            return;
        }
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
        boolean between = false; // only goals of that kind rest then
        for (Entry entry : entries) {
            if (entry.goal instanceof PacedGoal paced) {
                between = (mob.getTicksLived() + mob.getEntityId()) % 2 != 0;
                paced.prepare(mob);
                break; // they all share this
            }
        }
        for (Entry entry : entries) {
            if (entry.runs && !rests(entry, between) && !asks(entry, false)) {
                stop(entry);
            }
        }
        int[] own = null;
        for (Entry entry : entries) {
            if (entry.runs || rests(entry, between) || !mind.entries.contains(entry) || !yields(entries, entry) || !asks(entry, true)) {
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
            if (entry.runs && (!rests(entry, between) || ((PacedGoal) entry.goal).isRestless())) {
                run(entry, entry.goal::tick);
            }
        }
    }

    private static boolean rests(Entry entry, boolean between) {
        return between && entry.goal instanceof PacedGoal;
    }

    private static boolean shares(Entry one, Entry other) {
        return !Collections.disjoint(one.types, other.types);
    }

    /** Whether all goals that run on the same parts are less important. */
    private static boolean yields(List<Entry> entries, Entry entry) {
        for (Entry other : entries) {
            if (other.runs && (other.priority <= entry.priority || !other.yields()) && shares(entry, other)) {
                return false;
            }
        }
        return true;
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
