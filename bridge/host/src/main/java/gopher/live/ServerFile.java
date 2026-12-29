package gopher.live;

import gopher.boot.HostContext;
import java.io.IOException;
import java.io.Reader;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.Properties;
import java.util.UUID;
import org.bukkit.packs.ResourcePack;

/** What server.properties said when the server started. The core does not repeat what only plugins ask for. */
final class ServerFile {
    private static final Properties LINES = read();

    private ServerFile() {}

    private record Pack(UUID getId, String getUrl, String getHash, String getPrompt, boolean isRequired) implements ResourcePack {}

    private static Properties read() {
        Properties lines = new Properties();
        try (Reader file = Files.newBufferedReader(
                HostContext.current().serverFolder().resolve("server.properties"), StandardCharsets.UTF_8)) {
            lines.load(file);
        } catch (IOException | IllegalArgumentException e) {
            lines.clear();
        }
        return lines;
    }

    static String text(String key) {
        return LINES.getProperty(key, "").trim();
    }

    static boolean flag(String key, boolean usual) {
        String text = text(key);
        return text.isEmpty() ? usual : Boolean.parseBoolean(text);
    }

    static int number(String key, int usual) {
        try {
            return Integer.parseInt(text(key));
        } catch (NumberFormatException e) {
            return usual;
        }
    }

    /** Null when players are not asked to load any. */
    static ResourcePack pack() {
        String url = text("resource-pack");
        if (url.isEmpty()) {
            return null;
        }
        UUID id;
        try {
            id = UUID.fromString(text("resource-pack-id"));
        } catch (IllegalArgumentException e) {
            id = UUID.nameUUIDFromBytes(url.getBytes(StandardCharsets.UTF_8));
        }
        return new Pack(id, url, text("resource-pack-sha1"), text("resource-pack-prompt"), flag("require-resource-pack", false));
    }
}
