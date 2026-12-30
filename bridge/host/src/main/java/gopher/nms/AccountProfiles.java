package gopher.nms;

import static gopher.nms.Official.call;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import gopher.value.profile.HostProfile;
import gopher.value.profile.Profiles;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;

/** Profiles of the API and those of the library for accounts. */
public final class AccountProfiles {
    private static final UUID NOBODY = new UUID(0, 0);

    private AccountProfiles() {}

    /** Fills a new profile of the API. */
    public static void fill(Object profile, Object account) {
        ((HostProfile) profile).copy(fromAccount(account));
    }

    public static PlayerProfile fromAccount(Object account) {
        List<ProfileProperty> properties = new ArrayList<>();
        for (Object property : (Iterable<?>) call(call(account, "properties"), "values")) {
            properties.add(new ProfileProperty((String) call(property, "name"), (String) call(property, "value"),
                    (String) call(property, "signature")));
        }
        UUID id = (UUID) call(account, "id");
        return Profiles.of(NOBODY.equals(id) ? null : id, (String) call(account, "name"), properties);
    }

    public static Object toAccount(Object profile) {
        return toAccount((PlayerProfile) profile);
    }

    /** That one always has an id and a name. */
    public static Object toAccount(PlayerProfile profile) {
        PlayerProfile known = profile.clone();
        if (known.getId() == null || known.getName() == null) {
            known = Profiles.of(known.getId() == null ? NOBODY : known.getId(),
                    known.getName() == null ? "" : known.getName(), known.getProperties());
        }
        return Hollow.profileOf(known);
    }
}
