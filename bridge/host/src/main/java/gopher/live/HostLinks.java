package gopher.live;

import gopher.value.text.Texts;
import java.net.URI;
import java.util.ArrayList;
import java.util.List;
import net.kyori.adventure.text.Component;
import org.bukkit.ServerLinks;

/** Addresses that clients show in their menu. */
final class HostLinks implements ServerLinks {
    private record Link(Type getType, Component displayName, URI getUrl) implements ServerLink {
        @Override
        @SuppressWarnings("deprecation")
        public String getDisplayName() {
            return displayName == null ? "" : Texts.toLegacy(displayName);
        }
    }

    private final List<ServerLink> links = new ArrayList<>();

    @Override
    public synchronized ServerLink getLink(Type type) {
        return links.stream().filter(link -> link.getType() == type).findFirst().orElse(null);
    }

    @Override
    public synchronized List<ServerLink> getLinks() {
        return List.copyOf(links);
    }

    @Override
    public synchronized ServerLink setLink(Type type, URI url) {
        links.removeIf(link -> link.getType() == type);
        return addLink(type, url);
    }

    private synchronized ServerLink add(ServerLink link) {
        links.add(link);
        return link;
    }

    @Override
    public ServerLink addLink(Type type, URI url) {
        return add(new Link(type, Component.text(type.name()), url));
    }

    @Override
    public ServerLink addLink(Component name, URI url) {
        return add(new Link(null, name, url));
    }

    @Override
    @SuppressWarnings("deprecation")
    public ServerLink addLink(String name, URI url) {
        return addLink(Texts.fromLegacy(name), url);
    }

    @Override
    public synchronized boolean removeLink(ServerLink link) {
        return links.remove(link);
    }

    @Override
    public synchronized ServerLinks copy() {
        HostLinks copy = new HostLinks();
        copy.links.addAll(links);
        return copy;
    }
}
