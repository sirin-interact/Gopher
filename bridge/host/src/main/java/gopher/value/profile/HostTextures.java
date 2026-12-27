package gopher.value.profile;

import com.destroystokyo.paper.profile.ProfileProperty;
import com.google.gson.JsonObject;
import com.google.gson.JsonParseException;
import com.google.gson.JsonParser;
import java.net.MalformedURLException;
import java.net.URI;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.Base64;
import java.util.Objects;
import org.bukkit.profile.PlayerTextures;

/** Skin and cape of a profile, decoded from its property. Changes reach the profile through setTextures. */
public abstract class HostTextures implements PlayerTextures {
    static final String PROPERTY = "textures";
    private static final String SKIN = "SKIN";
    private static final String CAPE = "CAPE";

    private JsonObject content = new JsonObject();
    private ProfileProperty property;

    void load(ProfileProperty property) {
        this.property = property;
        if (property == null) {
            return;
        }
        try {
            String json = new String(Base64.getDecoder().decode(property.getValue()), StandardCharsets.UTF_8);
            content = JsonParser.parseString(json).getAsJsonObject();
        } catch (IllegalArgumentException | IllegalStateException | JsonParseException e) {
            content = new JsonObject();
        }
    }

    /** The property as it came, with its signature, as long as nothing was changed. */
    ProfileProperty property() {
        if (property == null && !isEmpty()) {
            String json = content.toString();
            property = new ProfileProperty(PROPERTY,
                    Base64.getEncoder().encodeToString(json.getBytes(StandardCharsets.UTF_8)));
        }
        return property;
    }

    private JsonObject textures() {
        return content.get(PROPERTY) instanceof JsonObject textures ? textures : new JsonObject();
    }

    private URL url(String kind) {
        if (!(textures().get(kind) instanceof JsonObject texture) || !texture.has("url")) {
            return null;
        }
        try {
            return URI.create(texture.get("url").getAsString()).toURL();
        } catch (MalformedURLException | IllegalArgumentException e) {
            return null;
        }
    }

    private void set(String kind, JsonObject texture) {
        JsonObject textures = textures();
        if (texture == null) {
            textures.remove(kind);
        } else {
            textures.add(kind, texture);
        }
        content = new JsonObject();
        content.add(PROPERTY, textures);
        property = null;
    }

    private static JsonObject texture(URL url) {
        JsonObject texture = new JsonObject();
        texture.addProperty("url", url.toExternalForm());
        return texture;
    }

    @Override
    public boolean isEmpty() {
        return textures().isEmpty();
    }

    @Override
    public void clear() {
        content = new JsonObject();
        property = null;
    }

    @Override
    public URL getSkin() {
        return url(SKIN);
    }

    @Override
    public void setSkin(URL skin) {
        setSkin(skin, SkinModel.CLASSIC);
    }

    @Override
    public void setSkin(URL skin, SkinModel model) {
        JsonObject texture = skin == null ? null : texture(skin);
        if (texture != null && model == SkinModel.SLIM) {
            JsonObject metadata = new JsonObject();
            metadata.addProperty("model", "slim");
            texture.add("metadata", metadata);
        }
        set(SKIN, texture);
    }

    @Override
    public SkinModel getSkinModel() {
        boolean slim = textures().get(SKIN) instanceof JsonObject skin
                && skin.get("metadata") instanceof JsonObject metadata
                && metadata.has("model") && metadata.get("model").getAsString().equals("slim");
        return slim ? SkinModel.SLIM : SkinModel.CLASSIC;
    }

    @Override
    public URL getCape() {
        return url(CAPE);
    }

    @Override
    public void setCape(URL cape) {
        set(CAPE, cape == null ? null : texture(cape));
    }

    @Override
    public long getTimestamp() {
        return content.has("timestamp") ? content.get("timestamp").getAsLong() : 0;
    }

    @Override
    public boolean isSigned() {
        return property != null && property.isSigned();
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostTextures textures && Objects.equals(getSkin(), textures.getSkin())
                && getSkinModel() == textures.getSkinModel() && Objects.equals(getCape(), textures.getCape());
    }

    @Override
    public int hashCode() {
        return Objects.hash("" + getSkin(), getSkinModel(), "" + getCape());
    }

    @Override
    public String toString() {
        return "PlayerTextures" + textures();
    }
}
