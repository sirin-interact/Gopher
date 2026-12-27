package gopher.scenario;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import gopher.boot.HostContext;
import gopher.synth.HostObject;
import java.util.LinkedHashSet;
import java.util.Set;
import java.util.UUID;

/** A profile that is never looked up anywhere. */
final class FakeProfile {
    private record State(UUID id, String name, Set<ProfileProperty> properties) {}

    private FakeProfile() {}

    static PlayerProfile of(UUID id, String name) {
        return HostContext.current().synthesizer().create(PlayerProfile.class.getName(),
                new State(id, name, new LinkedHashSet<>()), Traits.class.getName());
    }

    public static final class Traits {
        private Traits() {}

        private static State state(Object self) {
            return HostObject.stateOf(self);
        }

        public static UUID getId(Object self) {
            return state(self).id;
        }

        public static UUID getUniqueId(Object self) {
            return state(self).id;
        }

        public static String getName(Object self) {
            return state(self).name;
        }

        public static Set<ProfileProperty> getProperties(Object self) {
            return state(self).properties;
        }

        public static boolean isComplete(Object self) {
            return state(self).id != null && state(self).name != null;
        }

        public static boolean completeFromCache(Object self) {
            return isComplete(self);
        }
    }
}
