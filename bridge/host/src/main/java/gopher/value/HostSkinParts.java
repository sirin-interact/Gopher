package gopher.value;

import com.destroystokyo.paper.SkinParts;
import gopher.boot.HostContext;
import gopher.synth.HostObject;

/** The second layer of a skin, one bit for each part. */
public final class HostSkinParts {
    public static final int ALL = 0x7F;
    private static final int CAPE = 1;
    private static final int JACKET = 1 << 1;
    private static final int LEFT_SLEEVE = 1 << 2;
    private static final int RIGHT_SLEEVE = 1 << 3;
    private static final int LEFT_PANTS = 1 << 4;
    private static final int RIGHT_PANTS = 1 << 5;
    private static final int HAT = 1 << 6;

    private HostSkinParts() {}

    public static SkinParts.Mutable of(int bits) {
        return HostContext.current().synthesizer().create(
                SkinParts.Mutable.class.getName(), bits, Traits.class.getName());
    }

    public static final class Traits {
        private Traits() {}

        public static int getRaw(Object self) {
            return HostObject.<Integer>stateOf(self);
        }

        private static boolean has(Object self, int part) {
            return (getRaw(self) & part) != 0;
        }

        private static void set(Object self, int part, boolean enabled) {
            ((HostObject) self).gopher$state(enabled ? getRaw(self) | part : getRaw(self) & ~part);
        }

        public static boolean hasCapeEnabled(Object self) {
            return has(self, CAPE);
        }

        public static boolean hasJacketEnabled(Object self) {
            return has(self, JACKET);
        }

        public static boolean hasLeftSleeveEnabled(Object self) {
            return has(self, LEFT_SLEEVE);
        }

        public static boolean hasRightSleeveEnabled(Object self) {
            return has(self, RIGHT_SLEEVE);
        }

        public static boolean hasLeftPantsEnabled(Object self) {
            return has(self, LEFT_PANTS);
        }

        public static boolean hasRightPantsEnabled(Object self) {
            return has(self, RIGHT_PANTS);
        }

        public static boolean hasHatsEnabled(Object self) {
            return has(self, HAT);
        }

        public static void setCapeEnabled(Object self, boolean enabled) {
            set(self, CAPE, enabled);
        }

        public static void setJacketEnabled(Object self, boolean enabled) {
            set(self, JACKET, enabled);
        }

        public static void setLeftSleeveEnabled(Object self, boolean enabled) {
            set(self, LEFT_SLEEVE, enabled);
        }

        public static void setRightSleeveEnabled(Object self, boolean enabled) {
            set(self, RIGHT_SLEEVE, enabled);
        }

        public static void setLeftPantsEnabled(Object self, boolean enabled) {
            set(self, LEFT_PANTS, enabled);
        }

        public static void setRightPantsEnabled(Object self, boolean enabled) {
            set(self, RIGHT_PANTS, enabled);
        }

        public static void setHatsEnabled(Object self, boolean enabled) {
            set(self, HAT, enabled);
        }

        public static SkinParts immutableCopy(Object self) {
            return of(getRaw(self));
        }

        public static SkinParts.Mutable mutableCopy(Object self) {
            return of(getRaw(self));
        }

        public static boolean equals(Object self, Object other) {
            return other instanceof SkinParts parts && parts.getRaw() == getRaw(self);
        }

        public static int hashCode(Object self) {
            return getRaw(self);
        }
    }
}
