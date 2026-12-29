package gopher.nms;

import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.Reader;
import java.io.UncheckedIOException;
import java.nio.charset.StandardCharsets;
import java.util.Properties;
import java.util.Set;

/** What is known about plugins that use server internals. */
public final class InternalsList {
    private static final String FILE = "/gopher/nms/plugins.txt";
    private static final String WITH = "with";
    private static final String BETTER_WITH = "better with";
    private static final String WITHOUT = "without";

    private final Properties lines = new Properties();

    public InternalsList() {
        try (InputStream in = InternalsList.class.getResourceAsStream(FILE);
                Reader reader = new InputStreamReader(in, StandardCharsets.UTF_8)) {
            lines.load(reader);
        } catch (IOException e) {
            throw new UncheckedIOException("reading " + FILE, e);
        }
    }

    /** Why a plugin cannot work, or null. */
    public String refusal(String plugin) {
        String line = lines.getProperty(plugin, WITHOUT);
        return switch (line) {
            case WITHOUT, BETTER_WITH -> null;
            case WITH -> Internals.shortage() == null ? null : "needs server internals, but " + Internals.shortage();
            default -> line;
        };
    }

    /**
     * Whether a plugin failed because it names official classes like Spigot does. Paper translates that with data that is not
     * ours to give away. The names are those of internals that some class of the plugin links to and that do not exist here.
     */
    public static boolean lacksTranslation(Set<String> unknown, Throwable failure) {
        return lacksTranslation(Differences.here(), unknown, failure);
    }

    static boolean lacksTranslation(Differences version, Set<String> unknown, Throwable failure) {
        String place = version.spigot;
        if (place == null || unknown.stream().noneMatch(name -> name.startsWith(place))) {
            return false;
        }
        for (Throwable cause = failure; cause != null; cause = cause.getCause()) {
            String about = String.valueOf(cause.getMessage()).replace('/', '.');
            if (cause instanceof LinkageError && (about.contains("net.minecraft.") || about.contains(place))) {
                return true;
            }
        }
        return false;
    }

    /** The refusal of a plugin that comes while the server runs. By then it is too late to prepare anything. */
    public String lateRefusal(String plugin) {
        String reason = refusal(plugin);
        return reason != null || !needsInternals(plugin) || Internals.exist() ? reason
                : "needs server internals, which are only prepared when the server starts";
    }

    /** Whether the plugin is known not to work without them, even when it does not link to them. */
    boolean needsInternals(String plugin) {
        return WITH.equals(lines.getProperty(plugin));
    }

    /** Whether the plugin is known to look for them. */
    boolean wantsInternals(String plugin) {
        return needsInternals(plugin) || BETTER_WITH.equals(lines.getProperty(plugin));
    }

    /** Whether they are here for others, while this plugin is known to work without them. */
    public boolean hides(String plugin) {
        return Internals.exist() && WITHOUT.equals(lines.getProperty(plugin));
    }

    /** Plugins that nobody has tried need them when they name any. */
    boolean mayNeedInternals(String plugin) {
        return lines.getProperty(plugin, WITH).equals(WITH);
    }
}
