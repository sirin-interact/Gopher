package gopher.boot;

import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.Reader;
import java.io.UncheckedIOException;
import java.nio.charset.StandardCharsets;
import java.util.OptionalInt;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** What the API jar says about itself: 26.4.1 and 26.4.1.build.91-beta. */
public record ApiVersion(String minecraft, String api) {
    private static final String RESOURCE = "apiVersioning.json";
    private static final Pattern BUILD = Pattern.compile("build\\.(\\d+)");

    static ApiVersion read(ClassLoader loader) {
        try (InputStream in = loader.getResourceAsStream(RESOURCE)) {
            if (in == null) {
                throw new IllegalStateException("paper-api has no " + RESOURCE);
            }
            Reader reader = new InputStreamReader(in, StandardCharsets.UTF_8);
            JsonObject json = JsonParser.parseReader(reader).getAsJsonObject();
            return new ApiVersion(json.get("currentApiVersion").getAsString(), json.get("version").getAsString());
        } catch (IOException e) {
            throw new UncheckedIOException("reading " + RESOURCE, e);
        }
    }

    OptionalInt build() {
        Matcher matcher = BUILD.matcher(api);
        return matcher.find() ? OptionalInt.of(Integer.parseInt(matcher.group(1))) : OptionalInt.empty();
    }
}
