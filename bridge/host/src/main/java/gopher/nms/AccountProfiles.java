package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.callStatic;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import gopher.value.profile.HostProfile;
import gopher.value.profile.Profiles;
import java.net.Proxy;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;

/** Profiles of the API and those of the library for accounts. */
public final class AccountProfiles {
    private static final UUID NOBODY = new UUID(0, 0);
    private static final String SERVICES = "com.mojang.authlib.services.MinecraftServicesDiscoveryService";
    /** The same before 26.3. */
    private static final String OLD_SERVICES = "com.mojang.authlib.yggdrasil.YggdrasilAuthenticationService";

    private AccountProfiles() {}

    /** Where the services of Mojang come from. It fetches nothing until somebody asks one of them for something. */
    static Object services() {
        boolean isOld = AccountProfiles.class.getClassLoader().getResource(OLD_SERVICES.replace('.', '/') + ".class") != null;
        Class<?> services = Official.named(isOld ? OLD_SERVICES : SERVICES);
        return isOld || Official.hasMethod(services, "createOffline", 1) ? callStatic(services, "createOffline", Proxy.NO_PROXY)
                : callStatic(services, "createOffline", Proxy.NO_PROXY, System.getProperty("gopher.version"));
    }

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
