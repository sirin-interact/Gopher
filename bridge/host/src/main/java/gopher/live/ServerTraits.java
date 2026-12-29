package gopher.live;

import java.util.List;
import java.util.Collection;
import org.bukkit.entity.Entity;

/** Parts of the server that are always the same here. What would change them is named in the log and does nothing. */
public final class ServerTraits {
    private ServerTraits() {}

    /** The core ticks twenty times in a second and never stands still. */
    public static final class Ticking {
        private static final float RATE = 20;

        private Ticking() {}

        public static boolean isRunningNormally(Object self) {
            return true;
        }

        public static boolean isStepping(Object self) {
            return false;
        }

        public static boolean isSprinting(Object self) {
            return false;
        }

        public static boolean isFrozen(Object self) {
            return false;
        }

        public static boolean isFrozen(Object self, Entity entity) {
            return false;
        }

        public static float getTickRate(Object self) {
            return RATE;
        }

        public static int getFrozenTicksToRun(Object self) {
            return 0;
        }

        public static boolean stepGameIfFrozen(Object self, int ticks) {
            return false;
        }

        public static boolean stopStepping(Object self) {
            return false;
        }

        public static boolean stopSprinting(Object self) {
            return false;
        }
    }

    /** Data packs are read once, before the plugins start. */
    public static final class Packs {
        private Packs() {}

        public static void refreshPacks(Object self) {}

        public static Object getPack(Object self, String name) {
            return null;
        }

        public static Collection<?> getPacks(Object self) {
            return List.of();
        }

        public static Collection<?> getEnabledPacks(Object self) {
            return List.of();
        }
    }
}
