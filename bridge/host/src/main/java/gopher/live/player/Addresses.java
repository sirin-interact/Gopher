package gopher.live.player;

import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.util.regex.Pattern;
import org.bukkit.Bukkit;

/** Addresses as the core writes them: 127.0.0.1:25565, [::1]:25565 or without a port. */
public final class Addresses {
    /** The network card of a local address, which Java only takes when it knows the card under the same name. */
    private static final Pattern ZONE = Pattern.compile("%[^\\]]*");

    /** The field with the address of the proxy through which somebody has come. */
    static final String BALANCER = "balancer";

    private Addresses() {}

    static InetSocketAddress balancer(Object field) {
        return field instanceof String text && !text.isEmpty() ? parse(text) : null;
    }

    public static InetSocketAddress parse(String text) {
        int colon = text.lastIndexOf(':');
        boolean withPort = colon > 0 && (text.indexOf(':') == colon || text.charAt(colon - 1) == ']');
        String host = withPort ? text.substring(0, colon) : text;
        InetAddress address = InetAddress.ofLiteral(ZONE.matcher(host).replaceFirst("").replace("[", "").replace("]", ""));
        return new InetSocketAddress(address, withPort ? Integer.parseInt(text.substring(colon + 1)) : 0);
    }

    /** What somebody has typed to get here, or null when nobody knows. */
    static InetSocketAddress typed(String host) {
        int colon = host.lastIndexOf(':');
        return host.isEmpty() ? null : colon < 0 ? InetSocketAddress.createUnresolved(host, Bukkit.getPort())
                : InetSocketAddress.createUnresolved(host.substring(0, colon), Integer.parseInt(host.substring(colon + 1)));
    }
}
