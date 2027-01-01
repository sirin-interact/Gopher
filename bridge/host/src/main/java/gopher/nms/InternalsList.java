package gopher.nms;

import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.io.Reader;
import java.io.UncheckedIOException;
import java.nio.charset.StandardCharsets;
import java.util.Properties;

/** What is known about plugins that use server internals. */
public final class InternalsList {
    private static final String FILE = "/gopher/nms/plugins.txt";
    private static final String WITH = "with";
    private static final String BETTER_WITH = "better with";
    private static final String WITHOUT = "without";
    private static final String LOOKS_AROUND = "looks around";
    private static final String GLAD_OF = "glad of";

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
        return needsInternals(plugin) && Internals.shortage() != null ? "needs server internals, but " + Internals.shortage() : null;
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
        return Internals.exist() && goesWithout(plugin) || looksAround(plugin);
    }

    boolean goesWithout(String plugin) {
        return WITHOUT.equals(lines.getProperty(plugin));
    }

    /** Whether the plugin does well without them, but takes a server without a trace of them for a broken one. */
    public boolean looksAround(String plugin) {
        return LOOKS_AROUND.equals(lines.getProperty(plugin));
    }

    /** Whether the plugin is known not to miss them. */
    public boolean isFineWithout(String plugin) {
        return goesWithout(plugin) || looksAround(plugin) || GLAD_OF.equals(lines.getProperty(plugin));
    }

    /** Plugins that nobody has tried need them when they name any. */
    boolean mayNeedInternals(String plugin) {
        return lines.getProperty(plugin, WITH).equals(WITH);
    }
}
