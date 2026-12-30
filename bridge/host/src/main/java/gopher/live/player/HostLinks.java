package gopher.live.player;

import gopher.gen.WebLink;
import gopher.live.Live;
import gopher.value.text.Texts;
import gopher.value.text.Translations;
import java.net.URI;
import java.net.URISyntaxException;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Objects;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.function.Consumer;
import net.kyori.adventure.text.Component;
import org.bukkit.ServerLinks;

/** Links that clients show in the pause menu. */
public final class HostLinks implements ServerLinks {
    private final List<ServerLink> links;
    private final Consumer<ServerLinks> changed;

    private HostLinks(List<? extends ServerLink> links, Consumer<ServerLinks> changed) {
        this.links = new CopyOnWriteArrayList<>(links);
        this.changed = changed;
    }

    /** Those of the server. What plugins change is for everybody who joins later. */
    public static HostLinks ofServer() {
        return new HostLinks(fromWire(Live.core().serverLinks()), links -> Live.core().serverSetLinks(toWire(links)));
    }

    public static HostLinks of(List<WebLink> links) {
        return new HostLinks(fromWire(links), ignored -> {});
    }

    private static List<ServerLink> fromWire(List<WebLink> links) {
        List<ServerLink> list = new ArrayList<>(links.size());
        for (WebLink link : links) {
            try {
                list.add(new Link(link.title() == null ? Type.values()[link.kind()] : null,
                        link.title() == null ? null : Texts.fromBytes(link.title()), new URI(link.url())));
            } catch (URISyntaxException e) {
                Live.logger().warning("The link " + link.url() + " is no address: " + e.getMessage());
            }
        }
        return list;
    }

    public record Link(Type type, Component title, URI url) implements ServerLink {
        public Link {
            Objects.requireNonNull(url, "url");
        }

        @Override
        public Type getType() {
            return type;
        }

        @Override
        public Component displayName() {
            return type == null ? title : Component.translatable("known_server_link." + nameOf(type));
        }

        @Override
        public String getDisplayName() {
            return Texts.toLegacy(displayName());
        }

        @Override
        public URI getUrl() {
            return url;
        }
    }

    private static String nameOf(Type type) {
        return type == Type.REPORT_BUG ? "report_bug" : type.name().toLowerCase(Locale.ROOT);
    }

    /** Works for links of any origin. */
    public static List<WebLink> toWire(ServerLinks links) {
        return links.getLinks().stream().map(link -> new WebLink(link.getType() == null ? 0 : link.getType().ordinal(),
                link.getType() == null ? Translations.toBytes(link.displayName()) : null, link.getUrl().toString())).toList();
    }

    @Override
    public ServerLink getLink(Type type) {
        return links.stream().filter(link -> link.getType() == type).findFirst().orElse(null);
    }

    @Override
    public List<ServerLink> getLinks() {
        return List.copyOf(links);
    }

    @Override
    public ServerLink setLink(Type type, URI url) {
        ServerLink old = getLink(type);
        if (old != null) {
            links.remove(old);
        }
        return addLink(type, url);
    }

    @Override
    public ServerLink addLink(Type type, URI url) {
        return add(new Link(Objects.requireNonNull(type, "type"), null, url));
    }

    @Override
    public ServerLink addLink(Component title, URI url) {
        return add(new Link(null, Objects.requireNonNull(title, "displayName"), url));
    }

    @Override
    public ServerLink addLink(String title, URI url) {
        return addLink(Texts.fromPlainLegacy(title), url);
    }

    private ServerLink add(ServerLink link) {
        links.add(link);
        changed.accept(this);
        return link;
    }

    @Override
    public boolean removeLink(ServerLink link) {
        boolean gone = links.remove(link);
        if (gone) {
            changed.accept(this);
        }
        return gone;
    }

    @Override
    public ServerLinks copy() {
        return new HostLinks(links, ignored -> {});
    }
}
