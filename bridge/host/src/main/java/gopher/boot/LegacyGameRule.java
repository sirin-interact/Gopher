package gopher.boot;

import gopher.synth.HostObject;
import java.util.function.Function;
import org.bukkit.GameRule;
import org.bukkit.NamespacedKey;

/** A constant from before a rule was renamed or inverted: a view of the rule that replaced it. */
public record LegacyGameRule(
        GameRule<?> modern, Function<Object, Object> toModern, Function<Object, Object> toLegacy, Class<?> type) {

    /** The view behind an API constant, or null when the constant is an ordinary rule. */
    public static LegacyGameRule of(GameRule<?> rule) {
        return HostObject.stateOf(rule) instanceof LegacyGameRule view ? view : null;
    }

    public static final class Traits {
        private Traits() {}

        private static LegacyGameRule view(Object self) {
            return HostObject.stateOf(self);
        }

        public static NamespacedKey getKey(Object self) {
            return view(self).modern.getKey();
        }

        public static String getName(Object self) {
            return view(self).modern.getName();
        }

        public static Class<?> getType(Object self) {
            return view(self).type;
        }

        public static Object getDefaultValue(Object self) {
            LegacyGameRule view = view(self);
            return view.toLegacy.apply(view.modern.getDefaultValue());
        }

        public static String translationKey(Object self) {
            return view(self).modern.translationKey();
        }

        public static String toString(Object self) {
            return getName(self);
        }
    }
}
