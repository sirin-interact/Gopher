package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.create;
import static gopher.nms.Official.get;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import com.destroystokyo.paper.entity.ai.GoalKey;
import com.destroystokyo.paper.entity.ai.GoalType;
import gopher.live.Live;
import gopher.live.LiveServer;
import gopher.live.entity.HostEntity;
import gopher.live.entity.HostMob;
import gopher.live.entity.HostMobGoals;
import gopher.live.entity.PacedGoal;
import gopher.value.nbt.Compound;
import java.lang.invoke.MethodHandle;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collections;
import java.util.EnumSet;
import java.util.HashSet;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.Predicate;
import org.bukkit.Bukkit;
import org.bukkit.NamespacedKey;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Mob;
import org.bukkit.event.entity.EntityTargetEvent.TargetReason;

/**
 * The minds of the official objects behind mobs. The core does what the game itself has put in there. Goals of plugins run here, and
 * wherever they send the mob, the real one goes.
 */
public final class MobMinds {
    private static final Class<?> MOB = type("world.entity.Mob");
    private static final Class<?> GOAL = type("world.entity.ai.goal.Goal");
    private static final MethodHandle BEGINS = Official.handle(GOAL, "canUse");
    private static final MethodHandle STAYS = Official.handle(GOAL, "canContinueToUse");
    private static final MethodHandle STARTS = Official.handle(GOAL, "start");
    private static final MethodHandle STOPS = Official.handle(GOAL, "stop");
    private static final MethodHandle TICKS = Official.handle(GOAL, "tick");
    private static final MethodHandle RESTLESS = Official.handle(GOAL, "requiresUpdateEveryTick");
    private static final MethodHandle YIELDS = Official.handle(GOAL, "isInterruptable");
    private static final MethodHandle FLAGS = Official.handle(GOAL, "getFlags");
    private static final MethodHandle GOAL_IN = Official.handle(type("world.entity.ai.goal.WrappedGoal"), "getGoal");
    private static final MethodHandle AVAILABLE = Official.handle(type("world.entity.ai.goal.GoalSelector"),
            Grafts.REPLACED + "getAvailableGoals");
    private static final MethodHandle GOALS = Official.getter(MOB, "goalSelector");
    private static final MethodHandle HUNTS = Official.getter(MOB, "targetSelector");
    private static final Object WAITS = Official.constant(type("world.entity.ai.control.MoveControl$Operation"), "WAIT");
    private static final String OFFICIAL = "net.minecraft.";
    private static final String MIND = "lentMind";
    private static final String OWNER = "mob";
    private static final String TARGET = "target";
    private static final double MIDDLE = 0.5;
    /** Goals that are the same whoever makes them, so the core has a better one. */
    private static final Set<String> PLAIN = Set.of("float", "random_stroll", "water_avoiding_random_stroll", "look_at_player",
            "random_look_around", "panic", "breed", "follow_parent", "eat_block", "hurt_by", "melee_attack", "flee_sun", "open_door",
            "creeper_swell", "follow_owner", "sit_when_ordered_to", "owner_hurt_by");
    /** The names of the goals that the game gives to mobs of a kind. */
    private static final Map<Object, List<Set<String>>> USUAL = new ConcurrentHashMap<>();

    private MobMinds() {}

    /** One of the two lists of goals of a mob. */
    private static final class Wishes {
        private final Mind mind;
        private final boolean hunts;
        private final Set<Object> own = Collections.newSetFromMap(new IdentityHashMap<>());
        private final Map<Object, PacedGoal> given = new IdentityHashMap<>();
        private final AtomicBoolean heard = new AtomicBoolean();
        private Object selector;
        private GoalSet shown;

        Wishes(Mind mind, boolean hunts) {
            this.mind = mind;
            this.hunts = hunts;
        }

        private Object now() {
            Object now = read(hunts ? HUNTS : GOALS, mind.official);
            if (now != selector && now != null) {
                set(now, MIND, this);
                selector = now;
            }
            return now;
        }

        /** Any thread. */
        synchronized GoalSet show(Set<Object> goals) {
            if (shown == null || !shown.shows(goals)) {
                shown = new GoalSet(goals, this::hear);
            }
            return shown;
        }

        /** Any thread. Whoever changes the list has often not finished yet. */
        private void hear() {
            if (heard.compareAndSet(false, true)) {
                Live.nextTick(() -> {
                    heard.set(false);
                    if (!mind.mob.isGone()) {
                        settle();
                    }
                });
            }
        }

        private void take(String name, boolean away) {
            mind.mob.order("wish", wish(name, away));
        }

        /** Whether the core has such a goal for this mob, which it follows from now on. */
        private boolean give(String name) {
            return PLAIN.contains(name) && mind.mob.did("wish", wish(name, false));
        }

        private Compound wish(String name, boolean away) {
            return Compound.builder().put("name", name).put("hunts", hunts).put("away", away).build();
        }

        private void lose(Set<String> gone) {
            if (own.isEmpty() && !gone.isEmpty()) {
                take("", true);
                return;
            }
            own.forEach(goal -> gone.remove(nameOf(goal)));
            gone.forEach(name -> take(name, true));
        }

        /** Server thread only. Compares what is in the list with what was there. */
        void settle() {
            Object selector = now();
            if (selector == null) {
                return;
            }
            Set<?> wrapped = goalsOf(selector);
            synchronized (wrapped) {
                if (wrapped.size() != own.size() + given.size() || !knowsAll(wrapped)) {
                    settle(wrapped);
                }
            }
        }

        private void settle(Set<?> wrapped) {
            Set<Object> now = Collections.newSetFromMap(new IdentityHashMap<>());
            wrapped.forEach(each -> now.add(goalIn(each)));
            Set<String> gone = new HashSet<>();
            for (Object goal : List.copyOf(own)) {
                if (!now.contains(goal)) {
                    own.remove(goal);
                    gone.add(nameOf(goal));
                }
            }
            lose(gone);
            for (Object goal : List.copyOf(given.keySet())) {
                if (!now.contains(goal)) {
                    goals().removeGoal(mind.mob, given.remove(goal));
                }
            }
            for (Object each : List.copyOf(wrapped)) {
                Object goal = goalIn(each);
                if (knows(goal)) {
                    continue;
                }
                if (isOfficial(goal) && give(nameOf(goal))) {
                    own.add(goal);
                } else {
                    PacedGoal paced = (PacedGoal) paperGoal(goal);
                    given.put(goal, paced);
                    goals().addGoal(mind.mob, (int) call(each, "getPriority"), paced);
                }
            }
        }

        private boolean knowsAll(Set<?> wrapped) {
            for (Object each : wrapped) {
                if (!knows(goalIn(each))) {
                    return false;
                }
            }
            return true;
        }

        private boolean knows(Object goal) {
            return own.contains(goal) || given.containsKey(goal);
        }
    }

    private static final class Mind {
        private final Object official;
        private final HostMob mob;
        private final Wishes goals = new Wishes(this, false);
        private final Wishes hunts = new Wishes(this, true);
        /** The way that a plugin has seen or chosen last. */
        private Object path;
        /** The block that the path was found for. */
        private Object goal;
        /** The core lets this mob hunt nobody, but goals of plugins may. */
        private boolean stubborn;

        Mind(Object official, HostMob mob) {
            this.official = official;
            this.mob = mob;
        }

        void settle() {
            goals.settle();
            hunts.settle();
        }
    }

    // ---- which goals there are ----

    /** Any thread. The game has just made this object, with all goals that mobs of its kind have. */
    static void adopt(Object official, HostEntity host) {
        if (host instanceof HostMob mob && MOB.isInstance(official)) {
            Mind mind = new Mind(official, mob);
            for (Wishes each : List.of(mind.goals, mind.hunts)) {
                goalsOf(each.now()).forEach(wrapped -> each.own.add(goalIn(wrapped)));
            }
            set(official, MIND, mind);
        }
    }

    /** Server thread only. A plugin has made this object, and may have other goals in mind. */
    static void adoptOwn(Object official, HostEntity host) {
        if (!(host instanceof HostMob mob) || !MOB.isInstance(official)) {
            return;
        }
        Mind mind = new Mind(official, mob);
        List<Set<String>> usual = usual(official);
        for (Wishes each : List.of(mind.goals, mind.hunts)) {
            Set<String> names = usual.get(each.hunts ? 1 : 0);
            goalsOf(each.now()).stream().map(MobMinds::goalIn)
                    .filter(goal -> isOfficial(goal) && names.contains(nameOf(goal))).forEach(each.own::add);
            each.lose(new HashSet<>(names));
        }
        set(official, MIND, mind);
        mind.settle();
    }

    /** Server thread only. The mob gets another official object, and the goals that plugins have given to this one end with it. */
    static void leave(Object official) {
        if (!MOB.isInstance(official) || !(get(official, MIND) instanceof Mind mind)) {
            return;
        }
        set(official, MIND, null);
        for (Wishes each : List.of(mind.goals, mind.hunts)) {
            set(each.selector, MIND, null);
            each.given.values().forEach(goal -> goals().removeGoal(mind.mob, goal));
        }
    }

    private static List<Set<String>> usual(Object official) {
        Object kind = call(official, "getType");
        return USUAL.computeIfAbsent(kind, ignored -> {
            Object one = call(get(kind, "factory"), "create", kind, call(official, "level"));
            List<Set<String>> names = new ArrayList<>();
            for (String selector : List.of("goalSelector", "targetSelector")) {
                Set<String> all = ConcurrentHashMap.newKeySet();
                goalsOf(get(one, selector)).forEach(wrapped -> all.add(nameOf(goalIn(wrapped))));
                names.add(all);
            }
            return names;
        });
    }

    static void settle(Object official) {
        if (MOB.isInstance(official) && get(official, MIND) instanceof Mind mind && !mind.mob.isGone()) {
            mind.settle();
        }
    }

    private static void changed(Object selector) {
        if (!(get(selector, MIND) instanceof Wishes wishes)) {
            return;
        }
        if (Live.onServerThread()) {
            wishes.settle();
        } else {
            wishes.hear();
        }
    }

    @SuppressWarnings("unchecked")
    public static Set<?> goals(Object selector) {
        Set<Object> goals = (Set<Object>) goalsOf(selector);
        return get(selector, MIND) instanceof Wishes wishes ? wishes.show(goals) : goals;
    }

    public static void added(Object selector, int priority, Object goal) {
        call(selector, Grafts.REPLACED + "addGoal", priority, goal);
        changed(selector);
    }

    public static void removed(Object selector, Object goal) {
        call(selector, Grafts.REPLACED + "removeGoal", goal);
        changed(selector);
    }

    public static void removed(Object selector, Predicate<?> which) {
        call(selector, Grafts.REPLACED + "removeAllGoals", which);
        changed(selector);
    }

    /** Some mobs have no goals, but other habits. */
    public static void lame(Object official) {
        call(official, Grafts.REPLACED + "removeFreeWill");
        if (mindOf(official) instanceof Mind mind) {
            mind.settle();
            mind.goals.take("", true);
            mind.hunts.take("", true);
        }
    }

    private static Object read(MethodHandle part, Object whole) {
        try {
            return part.invokeExact(whole);
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    private static Object goalIn(Object wrapped) {
        return read(GOAL_IN, wrapped);
    }

    private static Set<?> goalsOf(Object selector) {
        try {
            return (Set<?>) AVAILABLE.invokeExact(selector);
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    private static boolean isOfficial(Object goal) {
        return goal.getClass().getName().startsWith(OFFICIAL);
    }

    private static final ClassValue<String> NAMES = new ClassValue<>() {
        @Override
        protected String computeValue(Class<?> type) {
            return nameOf(type);
        }
    };

    private static final ClassValue<GoalKey<Mob>> KEYS = new ClassValue<>() {
        @Override
        protected GoalKey<Mob> computeValue(Class<?> type) {
            return GoalKey.of(Mob.class, NamespacedKey.minecraft(NAMES.get(type).replaceAll("[^a-z0-9_]", "_")));
        }
    };

    static String nameOf(Object goal) {
        return NAMES.get(goal.getClass());
    }

    /** The name in the plugin API follows from that of the class. */
    private static String nameOf(Class<?> type) {
        Class<?> named = type;
        while (named.isAnonymousClass()) {
            named = named.getSuperclass();
        }
        String name = named.getSimpleName().replaceFirst("(?:Target)?Goal$", "");
        return name.isEmpty() ? "goal" : name.replaceAll("(?<=[a-z0-9])(?=[A-Z])", "_").toLowerCase(Locale.ROOT);
    }

    private static HostMobGoals goals() {
        return ((LiveServer) Bukkit.getServer()).getMobGoals();
    }

    private static Mind mindOf(Object official) {
        return get(official, MIND) instanceof Mind mind && !mind.mob.isGone() && Live.onServerThread() ? mind : null;
    }

    /** For the parts of an official mob, which all know whose they are. */
    private static Mind owner(Object part) {
        return mindOf(get(part, OWNER));
    }

    // ---- goals of official classes ----

    public static final class OfficialGoal implements PacedGoal {
        private final Object goal;
        private final GoalKey<Mob> key;

        OfficialGoal(Object goal) {
            this.goal = goal;
            key = KEYS.get(goal.getClass());
        }

        private boolean ask(MethodHandle question) {
            try {
                return (boolean) question.invokeExact(goal);
            } catch (Throwable e) {
                throw Official.rethrow(e);
            }
        }

        private void tell(MethodHandle order) {
            try {
                order.invokeExact(goal);
            } catch (Throwable e) {
                throw Official.rethrow(e);
            }
        }

        @Override
        public void prepare(HostMob mob) {
            Object official = Handles.entity(mob);
            EntityAccess.set(official, "tickCount", mob.getTicksLived());
        }

        @Override
        public boolean isRestless() {
            return ask(RESTLESS);
        }

        @Override
        public boolean yields() {
            return ask(YIELDS);
        }

        @Override
        public boolean shouldActivate() {
            return ask(BEGINS);
        }

        @Override
        public boolean shouldStayActive() {
            return ask(STAYS);
        }

        @Override
        public void start() {
            tell(STARTS);
        }

        @Override
        public void stop() {
            tell(STOPS);
        }

        @Override
        public void tick() {
            tell(TICKS);
        }

        @Override
        public GoalKey<Mob> getKey() {
            return key;
        }

        @Override
        public EnumSet<GoalType> getTypes() {
            EnumSet<GoalType> types = EnumSet.noneOf(GoalType.class);
            try {
                for (Object flag : (EnumSet<?>) FLAGS.invokeExact(goal)) {
                    types.add(GoalType.valueOf(((Enum<?>) flag).name()));
                }
            } catch (Throwable e) {
                throw Official.rethrow(e);
            }
            return types;
        }
    }

    /** The same one each time, because plugins take it away again. */
    public static Object paperGoal(Object goal) {
        Object known = Official.read(Official.field(GOAL, MIND), goal);
        if (known == null) {
            known = new OfficialGoal(goal);
            Official.write(Official.field(GOAL, MIND), goal, known);
        }
        return known;
    }

    // ---- whom it hunts ----

    public static Object target(Object official) {
        Mind mind = mindOf(official);
        if (mind == null) {
            return call(official, Grafts.REPLACED + "getTarget");
        }
        LivingEntity target = mind.mob.getTarget();
        if (target != null) {
            return Handles.entity(target);
        }
        Object wanted = mind.stubborn ? get(official, TARGET) : null;
        return wanted != null && call(wanted, "getBukkitEntity") instanceof LivingEntity being && being.isValid() ? Handles.entity(being) : null;
    }

    public static boolean aim(Object official, Object target, TargetReason reason) {
        if (target(official) == target) {
            return false;
        }
        if (mindOf(official) instanceof Mind mind) {
            LivingEntity to = target == null ? null : (LivingEntity) call(target, "getBukkitEntity");
            mind.mob.setTarget(to, reason);
            LivingEntity chosen = mind.mob.getTarget();
            mind.stubborn = false;
            call(official, Grafts.REPLACED + "setTarget", chosen == null ? null : Handles.entity(chosen));
            return chosen == to;
        }
        call(official, Grafts.REPLACED + "setTarget", target);
        return true;
    }

    public static void aim(Object official, Object target) {
        call(official, Grafts.REPLACED + "setTarget", target);
        if (mindOf(official) instanceof Mind mind) {
            mind.mob.setTarget(target == null ? null : (LivingEntity) call(target, "getBukkitEntity"));
            mind.stubborn = target != null && mind.mob.getTarget() == null;
        }
    }

    // ---- where it goes ----

    public static Object find(Object navigation, Set<?> places, int wider, boolean above, int reach, float range) {
        Mind mind = owner(navigation);
        if (mind == null) {
            return call(navigation, Grafts.REPLACED + "createPath", places, wider, above, reach, range);
        }
        Object best = null;
        double least = Double.MAX_VALUE;
        for (Object place : places) {
            double far = (double) call(place, "distToCenterSqr", mind.mob.getX(), mind.mob.getY(), mind.mob.getZ());
            if (far < least) {
                best = place;
                least = far;
            }
        }
        if (best != null && best.equals(mind.goal) && !rests(mind)) {
            return way(mind);
        }
        if (best == null || !(mind.mob.order("findWay", to(best).with("reach", reach)) instanceof Compound way)) {
            return null;
        }
        mind.goal = best;
        return path(way, best);
    }

    private static Compound to(Object place) {
        return Compound.of("to", List.of((int) call(place, "getX") + MIDDLE, (double) (int) call(place, "getY"), (int) call(place, "getZ") + MIDDLE));
    }

    private static Object path(Compound way, Object to) {
        if (!(way.get("places") instanceof int[] places) || places.length == 0) {
            return null;
        }
        List<Object> nodes = new ArrayList<>();
        for (int i = 0; i + 2 < places.length; i += 3) {
            nodes.add(create(type("world.level.pathfinder.Node"), places[i], places[i + 1], places[i + 2]));
        }
        int end = places.length - 3;
        Object target = to != null ? to : create(type("core.BlockPos"), places[end], places[end + 1], places[end + 2]);
        Object path = create(type("world.level.pathfinder.Path"), nodes, target, way.flag("reaches", false));
        call(path, "setNextNodeIndex", way.integer("next", 0));
        return path;
    }

    private static int[] placesOf(Object path) {
        int[] places = new int[3 * (int) call(path, "getNodeCount")];
        for (int i = 0; i < places.length; i += 3) {
            Object node = call(path, "getNode", i / 3);
            places[i] = (int) get(node, "x");
            places[i + 1] = (int) get(node, "y");
            places[i + 2] = (int) get(node, "z");
        }
        return places;
    }

    public static boolean follow(Object navigation, Object path, double pace) {
        Mind mind = owner(navigation);
        if (mind == null) {
            return (boolean) call(navigation, Grafts.REPLACED + "moveTo", path, pace);
        }
        call(navigation, Grafts.REPLACED + "setSpeedModifier", pace);
        if (path != null && path == mind.path && !rests(mind)) {
            mind.mob.order("pace", pace);
            return true;
        }
        mind.path = path;
        if (path == null || (boolean) call(path, "isDone")) {
            mind.mob.order("halt", Compound.EMPTY);
            return false;
        }
        return mind.mob.did("follow", Compound.builder().putAll(to(call(path, "getTarget")))
                .put("places", placesOf(path)).put("next", call(path, "getNextNodeIndex")).put("pace", pace).build());
    }

    public static void hurry(Object navigation, double pace) {
        Mind mind = owner(navigation);
        call(navigation, Grafts.REPLACED + "setSpeedModifier", pace);
        if (mind != null) {
            mind.mob.order("pace", pace);
        }
    }

    public static Object way(Object navigation) {
        Mind mind = owner(navigation);
        return mind == null ? call(navigation, Grafts.REPLACED + "getPath") : way(mind);
    }

    private static Object way(Mind mind) {
        if (!(mind.mob.field("way") instanceof Compound way) || way.isEmpty()) {
            return null;
        }
        if (mind.path != null && Arrays.equals(placesOf(mind.path), (int[]) way.get("places"))) {
            call(mind.path, "setNextNodeIndex", way.integer("next", 0));
        } else {
            mind.path = path(way, null);
        }
        return mind.path;
    }

    /** Whoever hears that the mob walks may look for the path in the field, such as the tick of the official class. */
    public static boolean rests(Object navigation) {
        Mind mind = owner(navigation);
        if (mind == null) {
            return (boolean) call(navigation, Grafts.REPLACED + "isDone");
        }
        Object way = way(mind);
        set(navigation, "path", way);
        return way == null;
    }

    private static boolean rests(Mind mind) {
        return ((Compound) mind.mob.field("walks")).isEmpty();
    }


    public static void halt(Object navigation) {
        Mind mind = owner(navigation);
        call(navigation, Grafts.REPLACED + "stop");
        if (mind != null) {
            mind.mob.order("halt", Compound.EMPTY);
        }
    }

    public static void steer(Object control, double x, double y, double z, double pace) {
        Mind mind = owner(control);
        call(control, Grafts.REPLACED + "setWantedPosition", x, y, z, pace); // plugins read it there again
        if (mind != null) {
            set(control, "operation", WAITS);
            mind.mob.order("steer", Compound.of("to", List.of(x, y, z)).with("pace", pace));
        }
    }

    public static void look(Object control, double x, double y, double z, float turn, float lift) {
        Mind mind = owner(control);
        if (mind == null) {
            call(control, Grafts.REPLACED + "setLookAt", x, y, z, turn, lift);
        } else {
            mind.mob.order("gaze", Compound.of("to", List.of(x, y, z)).with("turn", (double) turn));
        }
    }

    public static void hop(Object control) {
        Mind mind = owner(control);
        if (mind == null) {
            call(control, Grafts.REPLACED + "jump");
        } else {
            mind.mob.order("hop", Compound.EMPTY);
        }
    }

    // ---- what plugins ask it besides ----

    public static boolean isStill(Object official) {
        Mind mind = mindOf(official);
        return mind == null ? (boolean) call(official, Grafts.REPLACED + "isNoAi") : !mind.mob.hasAI();
    }

    public static void still(Object official, boolean still) {
        call(official, Grafts.REPLACED + "setNoAi", still);
        if (mindOf(official) instanceof Mind mind) {
            mind.mob.setAI(!still);
        }
    }

    public static boolean isAngry(Object official) {
        Mind mind = mindOf(official);
        return mind == null ? (boolean) call(official, Grafts.REPLACED + "isAggressive") : mind.mob.isAggressive();
    }

    public static void anger(Object official, boolean angry) {
        call(official, Grafts.REPLACED + "setAggressive", angry);
        if (mindOf(official) instanceof Mind mind) {
            mind.mob.setAggressive(angry);
        }
    }
}
