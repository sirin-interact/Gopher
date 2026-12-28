package gopher.value.registry;

import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.UncheckedIOException;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.Map;

/** The names that enchantments and effects had in the first versions of the API, which getName still returns. */
final class OldConstants {
    private static final String TABLE = "/gopher/relink/renamed-constants.txt";
    private static final Map<String, String> NAMES = new HashMap<>();

    static {
        try (InputStream in = OldConstants.class.getResourceAsStream(TABLE);
                BufferedReader lines = new BufferedReader(new InputStreamReader(in, StandardCharsets.UTF_8))) {
            lines.lines().map(line -> line.split(" ")).forEach(line ->
                    NAMES.putIfAbsent(line[0].substring(line[0].lastIndexOf('/') + 1) + '.' + line[2], line[1]));
        } catch (IOException e) {
            throw new UncheckedIOException("reading " + TABLE, e);
        }
    }

    private OldConstants() {}

    static String name(String type, String presentName) {
        return NAMES.getOrDefault(type + '.' + presentName, presentName);
    }
}
