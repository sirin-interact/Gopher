package gopher.live.player;

import java.net.InetAddress;
import java.net.InetSocketAddress;

/** Addresses as the core writes them: 127.0.0.1:25565, [::1]:25565 or without a port. */
public final class Addresses {
    private Addresses() {}

    public static InetSocketAddress parse(String text) {
        int colon = text.lastIndexOf(':');
        boolean withPort = colon > 0 && (text.indexOf(':') == colon || text.charAt(colon - 1) == ']');
        String host = withPort ? text.substring(0, colon) : text;
        InetAddress address = InetAddress.ofLiteral(host.replace("[", "").replace("]", ""));
        return new InetSocketAddress(address, withPort ? Integer.parseInt(text.substring(colon + 1)) : 0);
    }
}
