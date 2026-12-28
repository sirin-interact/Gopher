package gopher.value.profile;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParseException;
import com.google.gson.JsonParser;
import com.google.gson.JsonPrimitive;
import java.io.IOException;
import java.net.ConnectException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.net.http.HttpTimeoutException;
import java.time.Duration;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;
import java.util.logging.Logger;

/** Profiles from the public services of Mojang. Answers are kept for a while, because the services limit requests. */
public final class MojangProfiles implements ProfileSource {
    private static final URI NAMES = URI.create("https://api.minecraftservices.com/minecraft/profile/lookup/name/");
    private static final URI PROFILES = URI.create("https://sessionserver.mojang.com/session/minecraft/profile/");
    private static final Duration TIMEOUT = Duration.ofSeconds(5);
    /** How long nobody asks after there was no answer. Many plugins look up lists of players on the server thread. */
    private static final Duration SILENCE = Duration.ofSeconds(30);
    private static final long KEPT_NANOS = Duration.ofMinutes(10).toNanos();
    private static final int MAX_KEPT = 1000;

    private final URI names;
    private final URI profiles;
    private final Logger logger;
    private final Duration timeout;
    private volatile Long silentSince;
    private final Map<String, Answer> answers = Collections.synchronizedMap(new LinkedHashMap<>() {
        @Override
        protected boolean removeEldestEntry(Map.Entry<String, Answer> eldest) {
            return size() > MAX_KEPT;
        }
    });

    private record Answer(JsonObject content, long time) {}

    private static final class Client {
        private static final HttpClient HTTP = HttpClient.newBuilder()
                .connectTimeout(TIMEOUT).followRedirects(HttpClient.Redirect.NORMAL).build();
    }

    public MojangProfiles(Logger logger) {
        this(logger, NAMES, PROFILES, TIMEOUT);
    }

    MojangProfiles(Logger logger, URI names, URI profiles, Duration timeout) {
        this.timeout = timeout;
        this.logger = logger;
        this.names = names;
        this.profiles = profiles;
    }

    @Override
    public PlayerProfile cached(UUID id, String name) {
        return null;
    }

    @Override
    public PlayerProfile find(UUID id, String name) {
        String compact = id == null ? idOf(name) : id.toString().replace("-", "");
        if (compact == null) {
            return null;
        }
        JsonObject profile = ask(profiles.resolve(compact + "?unsigned=false"));
        UUID known = profile == null ? null : idFrom(text(profile, "id"));
        String present = profile == null ? null : text(profile, "name");
        return known == null || present == null ? null : Profiles.of(known, present, propertiesOf(profile));
    }

    private static List<ProfileProperty> propertiesOf(JsonObject profile) {
        List<ProfileProperty> properties = new ArrayList<>();
        if (profile.get("properties") instanceof JsonArray elements) {
            for (JsonElement element : elements) {
                if (element instanceof JsonObject property && text(property, "name") instanceof String name
                        && text(property, "value") instanceof String value) {
                    properties.add(new ProfileProperty(name, value, text(property, "signature")));
                }
            }
        }
        return properties;
    }

    private static String text(JsonObject object, String field) {
        return object.get(field) instanceof JsonPrimitive primitive ? primitive.getAsString() : null;
    }

    private String idOf(String name) {
        if (name == null || !name.matches("[A-Za-z0-9_]{1,16}")) {
            return null;
        }
        JsonObject answer = ask(names.resolve(name.toLowerCase(Locale.ROOT)));
        String compact = answer == null ? null : text(answer, "id");
        return idFrom(compact) == null ? null : compact;
    }

    private static UUID idFrom(String compact) {
        return compact == null || !compact.matches("[0-9a-f]{32}") ? null : new UUID(
                Long.parseUnsignedLong(compact, 0, 16, 16),
                Long.parseUnsignedLong(compact, 16, 32, 16));
    }

    /** The answer as JSON, or null when there is none. */
    private JsonObject ask(URI address) {
        Answer known = answers.get(address.toString());
        if (known != null && System.nanoTime() - known.time < KEPT_NANOS) {
            return known.content;
        }
        Long silent = silentSince;
        if (silent != null && System.nanoTime() - silent < SILENCE.toNanos()) {
            return null;
        }
        HttpRequest request = HttpRequest.newBuilder(address).timeout(timeout).header("User-Agent", "Gopher").build();
        try {
            HttpResponse<String> response = Client.HTTP.send(request, HttpResponse.BodyHandlers.ofString());
            silentSince = null;
            JsonObject content = response.statusCode() == 200 && !response.body().isEmpty()
                    ? JsonParser.parseString(response.body()).getAsJsonObject() : null;
            if (content != null || response.statusCode() == 204 || response.statusCode() == 404) {
                answers.put(address.toString(), new Answer(content, System.nanoTime()));
            } else {
                logger.warning("Looking up a profile failed with status " + response.statusCode());
            }
            return content;
        } catch (HttpTimeoutException | ConnectException e) {
            silentSince = System.nanoTime();
            logger.warning("Profiles cannot be looked up, the next try is in "
                    + SILENCE.toSeconds() + " seconds: " + e);
            return null;
        } catch (IOException | JsonParseException | IllegalStateException e) {
            logger.warning("Looking up a profile failed: " + e);
            return null;
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            return null;
        }
    }
}
