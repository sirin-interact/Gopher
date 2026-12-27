package gopher.value.data;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import gopher.value.nbt.Compound;
import gopher.value.profile.HostProfile;
import gopher.value.profile.StoredProfiles;
import io.papermc.paper.datacomponent.item.ResolvableProfile;
import java.util.Collection;
import java.util.List;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.function.Consumer;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.object.PlayerHeadObjectContents;
import org.bukkit.profile.PlayerTextures;

/** The profile component: whose head it is and what the head looks like instead. */
public final class ProfileValues {
    private static final List<String> SKIN_PARTS = List.of("texture", "cape", "elytra", "model");

    private ProfileValues() {}

    private static Compound compound(Object self) {
        return (Compound) ValueObjects.of(self).value();
    }

    private static Compound skin(Compound profile) {
        Compound.Builder skin = Compound.builder();
        SKIN_PARTS.forEach(part -> skin.put(part, profile.get(part)));
        return skin.build();
    }

    static ResolvableProfile.SkinPatch skinPatch(Compound skin) {
        return (ResolvableProfile.SkinPatch) ValueObjects.create(ResolvableProfile.SkinPatch.class, skin, null);
    }

    public static final class Profile {
        private Profile() {}

        public static UUID uuid(Object self) {
            return StoredProfiles.toProfile(compound(self)).getId();
        }

        public static Collection<ProfileProperty> properties(Object self) {
            return List.copyOf(StoredProfiles.toProfile(compound(self)).getProperties());
        }

        /** The client looks up profiles that only have a name or an id. */
        public static boolean dynamic(Object self) {
            Compound profile = compound(self);
            return !profile.has("properties") && profile.has("name") != profile.has("id");
        }

        public static CompletableFuture<PlayerProfile> resolve(Object self) {
            HostProfile profile = StoredProfiles.toProfile(compound(self));
            return dynamic(self) ? profile.update() : CompletableFuture.completedFuture(profile);
        }

        public static ResolvableProfile.SkinPatch skinPatch(Object self) {
            return ProfileValues.skinPatch(skin(compound(self)));
        }

        public static void applySkinToPlayerHeadContents(Object self, PlayerHeadObjectContents.Builder contents) {
            contents.id(uuid(self)).name(compound(self).string("name"));
            contents.profileProperties(properties(self).stream().map(property -> PlayerHeadObjectContents.property(
                    property.getName(), property.getValue(), property.getSignature())).toList());
            if (compound(self).string("texture") instanceof String texture) {
                contents.texture(Key.key(texture));
            }
        }
    }

    public static final class ProfileBuilder {
        private ProfileBuilder() {}

        public static Object uuid(Object self, UUID id) {
            Builders.draft(self).set("id", id == null ? null : Forms.stored(id));
            return self;
        }

        public static Object addProperty(Object self, ProfileProperty property) {
            Builders.draft(self).add("properties", Forms.toStored(property));
            return self;
        }

        public static Object addProperties(Object self, Collection<ProfileProperty> properties) {
            properties.forEach(property -> addProperty(self, property));
            return self;
        }

        public static Object skinPatch(Object self, ResolvableProfile.SkinPatch patch) {
            SKIN_PARTS.forEach(part -> Builders.draft(self).set(part, compound(patch).get(part)));
            return self;
        }

        public static Object skinPatch(Object self, Consumer<ResolvableProfile.SkinPatchBuilder> change) {
            ResolvableProfile.SkinPatchBuilder builder = skinPatchBuilder();
            change.accept(builder);
            return skinPatch(self, builder.build());
        }
    }

    static ResolvableProfile.SkinPatchBuilder skinPatchBuilder() {
        return (ResolvableProfile.SkinPatchBuilder)
                Builders.create(ResolvableProfile.SkinPatchBuilder.class, null, Compound.EMPTY);
    }

    public static final class Skin {
        private Skin() {}

        public static Key body(Object self) {
            return key(self, "texture");
        }

        public static Key cape(Object self) {
            return key(self, "cape");
        }

        public static Key elytra(Object self) {
            return key(self, "elytra");
        }

        private static Key key(Object self, String part) {
            return compound(self).string(part) instanceof String name ? Key.key(name) : null;
        }

        public static PlayerTextures.SkinModel model(Object self) {
            return compound(self).get("model") instanceof String model
                    ? EnumForms.find(PlayerTextures.SkinModel.class, model) : null;
        }
    }

    public static final class SkinBuilder {
        private SkinBuilder() {}

        public static Object body(Object self, Key texture) {
            Builders.draft(self).set("texture", texture == null ? null : texture.asString());
            return self;
        }

        public static Object build(Object self) {
            return skinPatch((Compound) Builders.draft(self).value());
        }
    }

    static ResolvableProfile of(PlayerProfile profile) {
        String component = "minecraft:profile";
        return (ResolvableProfile) ValueObjects.create(ResolvableProfile.class,
                DataComponents.toStored(component, StoredProfiles.stored(profile)), null);
    }
}
