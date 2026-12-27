package gopher.value.profile;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import gopher.boot.HostContext;
import gopher.gen.Profile;
import gopher.gen.Prop;
import gopher.synth.ClassSpec;
import gopher.value.AliasedClasses;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.Executor;
import org.bukkit.Bukkit;
import org.bukkit.configuration.serialization.ConfigurationSerializable;
import org.bukkit.configuration.serialization.ConfigurationSerialization;

/** Makes player profiles and finds out what is missing in them. */
public final class Profiles {
    private static final String CLASS = "com.destroystokyo.paper.profile.CraftPlayerProfile";
    private static final String TEXTURES = "org.bukkit.craftbukkit.profile.CraftPlayerTextures";
    private static final String ALIAS = "PlayerProfile";
    private static final UUID NO_ID = new UUID(0, 0);

    static final Executor LOOKUPS = task -> Thread.ofVirtual().name("profile lookup").start(task);
    private static volatile ProfileSource source;

    private Profiles() {}

    public static void install(HostContext context) {
        AliasedClasses.alias(context, ClassSpec.named(CLASS + "Base").extending(HostProfile.class.getName()),
                CLASS, ALIAS);
        context.synthesizer().register(ClassSpec.named(TEXTURES).extending(HostTextures.class.getName()));
        source = new MojangProfiles(context.logger());
    }

    /** Lets configuration files name profiles. */
    public static void registerSerialization() {
        ConfigurationSerialization.registerClass(Stored.class, ALIAS);
    }

    static ProfileSource source() {
        return source;
    }

    /** Replaces the place where profiles are looked up. */
    public static void source(ProfileSource replacement) {
        source = replacement;
    }

    static boolean isOnlineMode() {
        return Bukkit.getOnlineMode();
    }

    /** The id that servers in offline mode give to a name. */
    public static UUID offlineId(String name) {
        return UUID.nameUUIDFromBytes(("OfflinePlayer:" + name).getBytes(StandardCharsets.UTF_8));
    }

    public static HostProfile of(UUID id, String name) {
        return of(id, name, List.of());
    }

    public static HostProfile of(UUID id, String name, Collection<ProfileProperty> properties) {
        HostProfile profile = HostContext.current().synthesizer().create(CLASS);
        profile.fill(id, name, properties);
        return profile;
    }

    static HostTextures textures(ProfileProperty property) {
        HostTextures textures = HostContext.current().synthesizer().create(TEXTURES);
        textures.load(property);
        return textures;
    }

    public static HostProfile fromWire(Profile profile) {
        List<ProfileProperty> properties = new ArrayList<>();
        for (Prop property : profile.props()) {
            properties.add(new ProfileProperty(property.name(), property.value(), property.sig()));
        }
        return of(NO_ID.equals(profile.id()) ? null : profile.id(), profile.name(), properties);
    }

    public static Profile toWire(PlayerProfile profile) {
        List<Prop> properties = new ArrayList<>();
        for (ProfileProperty property : profile.getProperties()) {
            properties.add(new Prop(property.getName(), property.getValue(), property.getSignature()));
        }
        return new Profile(profile.getId() == null ? NO_ID : profile.getId(),
                profile.getName() == null ? "" : profile.getName(), properties);
    }

    /** Turns the content of a configuration file into a profile. */
    public abstract static class Stored implements ConfigurationSerializable {
        public static ConfigurationSerializable deserialize(Map<String, Object> map) {
            String id = (String) map.get("uniqueId");
            List<ProfileProperty> properties = new ArrayList<>();
            if (map.get("properties") instanceof List<?> list) {
                for (Object element : list) {
                    Map<?, ?> property = (Map<?, ?>) element;
                    properties.add(new ProfileProperty((String) property.get("name"),
                            (String) property.get("value"), (String) property.get("signature")));
                }
            }
            return of(id == null ? null : UUID.fromString(id), (String) map.get("name"), properties);
        }
    }
}
