package gopher.live;

import gopher.gen.Pace;
import gopher.gen.PaceChange;
import io.papermc.paper.datapack.Datapack;
import java.util.Collection;
import java.util.List;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;

/** Parts of the server that are the same for all plugins. */
public final class ServerTraits {
    private ServerTraits() {}

    /** How time passes. */
    public static final class Ticking {
        private static final float SLOWEST = 1;
        private static final float FASTEST = 10_000;

        private Ticking() {}

        private static Pace now() {
            return Live.core().tickPace();
        }

        private static boolean change(PaceChange what, float value) {
            return Live.core().tickChange(what.ordinal(), value);
        }

        public static boolean isRunningNormally(Object self) {
            Pace now = now();
            return !now.frozen() || now.steps() > 0;
        }

        public static boolean isStepping(Object self) {
            return now().steps() > 0;
        }

        public static boolean isSprinting(Object self) {
            return now().sprint() > 0;
        }

        public static boolean isFrozen(Object self) {
            return now().frozen();
        }

        /** Players and what they ride go on. */
        public static boolean isFrozen(Object self, Entity entity) {
            return !isRunningNormally(self) && !(entity instanceof Player)
                    && entity.getPassengers().stream().noneMatch(Player.class::isInstance);
        }

        public static void setFrozen(Object self, boolean frozen) {
            change(PaceChange.FROZEN, frozen ? 1 : 0);
        }

        public static float getTickRate(Object self) {
            return now().rate();
        }

        public static void setTickRate(Object self, float rate) {
            if (!(rate >= SLOWEST && rate <= FASTEST)) {
                throw new IllegalArgumentException("a tick rate has to be from 1 to 10000, not " + rate);
            }
            change(PaceChange.RATE, rate);
        }

        public static int getFrozenTicksToRun(Object self) {
            return now().steps();
        }

        public static boolean stepGameIfFrozen(Object self, int ticks) {
            return change(PaceChange.STEP, ticks);
        }

        public static boolean stopStepping(Object self) {
            return change(PaceChange.STOPSTEP, 0);
        }

        public static boolean requestGameToSprint(Object self, int ticks) {
            return change(PaceChange.SPRINT, ticks);
        }

        public static boolean stopSprinting(Object self) {
            return change(PaceChange.STOPSPRINT, 0);
        }
    }

    /** The datapacks of the world and the one of the game. */
    public static final class Packs {
        private Packs() {}

        private static List<Datapack> all(boolean look) {
            return Live.core().dataPacks(look).stream().map(info -> (Datapack) new HostDatapack(info)).toList();
        }

        public static void refreshPacks(Object self) {
            all(true);
        }

        public static Object getPack(Object self, String name) {
            return all(false).stream().filter(pack -> pack.getName().equals(name)).findFirst().orElse(null);
        }

        public static Collection<?> getPacks(Object self) {
            return all(false);
        }

        public static Collection<?> getEnabledPacks(Object self) {
            return all(false).stream().filter(Datapack::isEnabled).toList();
        }
    }
}
