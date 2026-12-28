package gopher.value.profile;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import gopher.value.data.Forms;
import gopher.value.nbt.Compound;
import java.util.ArrayList;
import java.util.List;

/** Profiles in the form of the component that player heads have. */
public final class StoredProfiles {
    private StoredProfiles() {}

    public static HostProfile toProfile(Compound stored) {
        return Profiles.of(stored.get("id") instanceof int[] id ? Forms.uuid(id) : null,
                stored.string("name"), properties(stored));
    }

    static List<ProfileProperty> properties(Compound stored) {
        List<ProfileProperty> properties = new ArrayList<>();
        for (Object element : stored.list("properties")) {
            Compound property = (Compound) element;
            properties.add(new ProfileProperty(property.string("name"), property.string("value"),
                    property.string("signature")));
        }
        return properties;
    }

    public static Compound stored(PlayerProfile profile) {
        return Compound.builder()
                .put("id", profile.getId() == null ? null : Forms.stored(profile.getId()))
                .put("name", profile.getName())
                .put("properties", profile.getProperties().isEmpty() ? null : Forms.toStored(profile.getProperties()))
                .build();
    }
}
