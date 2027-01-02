package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.elsewhere;
import static gopher.value.Check.holds;
import static gopher.value.Check.same;

import com.destroystokyo.paper.ClientOption;
import com.destroystokyo.paper.event.player.PlayerConnectionCloseEvent;
import gopher.gen.Events;
import gopher.gen.Out;
import gopher.live.entity.HostEntity;
import gopher.value.Check;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtWriter;
import io.papermc.paper.connection.PlayerConfigurationConnection;
import io.papermc.paper.connection.PlayerConnection;
import io.papermc.paper.event.connection.PlayerConnectionValidateLoginEvent;
import io.papermc.paper.event.connection.configuration.AsyncPlayerConnectionConfigureEvent;
import io.papermc.paper.event.connection.configuration.PlayerConnectionInitialConfigureEvent;
import io.papermc.paper.event.connection.configuration.PlayerConnectionReconfigureEvent;
import io.papermc.paper.event.player.AsyncPlayerSpawnLocationEvent;
import io.papermc.paper.event.player.PlayerCustomClickEvent;
import io.papermc.paper.mods.ClientMod;
import io.papermc.paper.mods.ModList;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.TimeUnit;
import net.kyori.adventure.identity.Identity;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.resource.ResourcePackInfo;
import net.kyori.adventure.resource.ResourcePackRequest;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.NamespacedKey;
import org.bukkit.ServerLinks;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.event.player.AsyncPlayerPreLoginEvent;

/** Players whose client is still being configured. */
final class GuestChecks {
    private static final UUID ID = new UUID(8, 9);
    private static final UUID PACK = new UUID(1, 2);
    private static final int ASK_COOKIE = 807;
    private static final int RELEASE = 805;

    private GuestChecks() {}

    /** Names what happens, and keeps the connections that the events have shown. */
    private static final class Ear implements Listener {
        private final List<String> heard = new ArrayList<>();
        private final List<PlayerConfigurationConnection> connections = new ArrayList<>();

        private synchronized void hear(String what, PlayerConfigurationConnection connection) {
            heard.add(what);
            connections.add(connection);
        }

        @EventHandler
        public void on(PlayerConnectionInitialConfigureEvent event) {
            hear("begins", event.getConnection());
        }

        @EventHandler
        public void on(AsyncPlayerConnectionConfigureEvent event) {
            hear("waits", event.getConnection());
        }

        @EventHandler
        public void on(AsyncPlayerSpawnLocationEvent event) {
            hear("lands", event.getConnection());
        }

        @EventHandler
        public void on(PlayerConnectionReconfigureEvent event) {
            hear("returns", event.getConnection());
        }

        @EventHandler
        public void on(PlayerCustomClickEvent event) {
            hear("clicks " + event.getIdentifier().asString() + ' ' + event.getDialogResponseView().getText("word"),
                    (PlayerConfigurationConnection) event.getCommonConnection());
        }

        @EventHandler
        public void on(PlayerConnectionCloseEvent event) {
            if (event.getPlayerName().equals("Gwen")) { // what an earlier check has thrown out may still go
                heard.add("Gwen is gone");
            }
        }
    }

    private static void guest(Out out, int id) {
        out.i32(id);
        out.uuid(ID);
        out.str("Gwen");
        out.list(List.<String>of(), Out::str);
        out.str("127.0.0.1:50000");
        out.str("play.example:25570");
        out.bool(true);
        out.str("de_de");
        out.bool(true);
        out.i32(7);
        out.opt("fabric", Out::str);
        out.list(List.of("gopher:test"), Out::str);
    }

    private static void arrives(int id, boolean again) throws InterruptedException {
        elsewhere(() -> core.fire(Events.GuestArrival.NUMBER, out -> {
            guest(out, id);
            out.bool(again);
        }));
    }

    private static void leaves(int id) {
        core.fire(Events.GuestGone.NUMBER, out -> {
            guest(out, id);
            out.bool(false);
        });
    }

    private static Ear listening() {
        Ear ear = new Ear();
        Bukkit.getPluginManager().registerEvents(ear, Anybody.PLUGIN);
        return ear;
    }

    private static int uses(int op) {
        return core.uses().getOrDefault(op, 0);
    }

    public static void guestsAreHeard() throws Exception {
        final int id = -7;
        Ear ear = listening();
        List<String> rings = new ArrayList<>();
        core.sendEverything(true);
        try {
            arrives(id, false);
            PlayerConfigurationConnection gwen = ear.connections.getFirst();
            holds(gwen.isConnected() && gwen.isTransferred() && gwen.getAudience() == gwen, "a guest is connected");
            same("Gwen de_de LEFT play.example:25570", gwen.getProfile().getName() + ' ' + gwen.getClientOption(ClientOption.LOCALE) + ' '
                    + gwen.getClientOption(ClientOption.MAIN_HAND) + ' ' + gwen.getVirtualHost().getHostString() + ':' + gwen.getVirtualHost().getPort());
            same("Gwen", gwen.getAudience().get(Identity.NAME).orElse(null));
            same("[gopher:test]", gwen.getListeningPluginChannels().toString());

            core.fire(Events.GuestClick.NUMBER, out -> {
                out.i32(id);
                out.str("a:b");
                out.opt(NbtWriter.network(Compound.of("word", "swordfish")), Out::bytes);
            });
            core.fire(Events.GuestMessage.NUMBER, out -> {
                out.i32(id);
                out.str("minecraft:register");
                out.bytes("a:b\0c:d".getBytes(StandardCharsets.UTF_8));
            });
            same(3, gwen.getListeningPluginChannels().size());

            gwen.getAudience().sendResourcePacks(ResourcePackRequest.resourcePackRequest()
                    .packs(ResourcePackInfo.resourcePackInfo(PACK, URI.create("https://a.example/p.zip"), "0".repeat(40)))
                    .callback((pack, status, audience) -> rings.add(status + " " + pack + ' ' + (audience == gwen))).build());
            for (int status : new int[] {3, 0, 0}) { // accepted, loaded and then once too often
                core.fire(Events.GuestPack.NUMBER, out -> {
                    out.i32(id);
                    out.uuid(PACK);
                    out.u8(status);
                });
            }
            same(List.of("ACCEPTED " + PACK + " true", "SUCCESSFULLY_LOADED " + PACK + " true"), rings);

            NamespacedKey key = new NamespacedKey("a", "b");
            int asked = uses(ASK_COOKIE);
            CompletableFuture<byte[]> cookie = gwen.retrieveCookie(key);
            CompletableFuture<byte[]> same = gwen.retrieveCookie(key);
            same(asked + 1, uses(ASK_COOKIE));
            core.fire(Events.CookieAnswer.NUMBER, out -> {
                out.i32(id);
                out.str("a:b");
                out.opt(new byte[] {5}, Out::bytes);
            });
            same(5, (int) cookie.get(1, TimeUnit.SECONDS)[0]);
            same(5, (int) same.get(1, TimeUnit.SECONDS)[0]);
            CompletableFuture<byte[]> never = gwen.retrieveCookie(key);

            ServerLinks links = Bukkit.getServerLinks().copy();
            links.setLink(ServerLinks.Type.NEWS, URI.create("https://a.example"));
            links.setLink(ServerLinks.Type.NEWS, URI.create("https://b.example"));
            links.addLink(Component.text("Rules"), URI.create("https://c.example"));
            same("https://b.example 2", links.getLink(ServerLinks.Type.NEWS).getUrl() + " " + links.getLinks().size());
            gwen.sendLinks(links);

            leaves(id);
            holds(!gwen.isConnected() && never.get(1, TimeUnit.SECONDS) == null, "gone");
            same(List.of("begins", "waits", "clicks a:b swordfish", "Gwen is gone"), ear.heard);
            holds(ear.connections.stream().allMatch(connection -> connection == gwen), "one connection for all events");
        } finally {
            HandlerList.unregisterAll(ear);
            core.sendEverything(false);
        }
    }

    /** Older versions of the API do not have these types, so only this class may name them. */
    private static final class Modded {
        private static void same(ModList mods, String version) {
            ClientMod mod = mods.mod(Key.key("loader:api"));
            Check.same(version, mod == null ? null : mod.property(Key.key("loader:version")).value());
            Check.same(version == null ? 0 : 1, mods.mods().size());
            holds(mod == null || mod.key().equals(Key.key("loader:api")) && mod.properties().size() == 1 && mod.property(Key.key("a:b")) == null, "a mod");
        }

        private static void same(PlayerConfigurationConnection guest, String version) {
            same(guest.getModList(), version);
        }

        private static void same(Player player, String version) {
            same(player.getModList(), version);
            same(player.getConnection().getModList(), version);
        }
    }

    public static void connectionsKnowWhatWasTypedIn() {
        Player alice = LiveChecks.player("Alice");
        ((HostEntity) alice).field("host", "play.example:25570");
        same("play.example", alice.getConnection().getVirtualHost().getHostString());
        same(25570, alice.getConnection().getVirtualHost().getPort());
    }

    /** Who comes through a proxy in front of the server. */
    private static final class Gate implements Listener {
        final List<String> balancers = new ArrayList<>();

        void hear(String what, PlayerConnection connection) {
            balancers.add(what + ' ' + connection.getHAProxyAddress() + ' ' + connection.getClientAddress().getPort());
        }

        @EventHandler
        public void on(AsyncPlayerPreLoginEvent event) {
            hear("early", event.getConnection());
        }

        @EventHandler
        public void on(PlayerConnectionValidateLoginEvent event) {
            hear("late", event.getConnection());
        }

        @EventHandler
        public void on(PlayerConnectionInitialConfigureEvent event) {
            hear("guest", event.getConnection());
        }
    }

    public static void connectionsKnowTheProxyInFront() throws InterruptedException {
        final int id = -23;
        Player alice = LiveChecks.player("Alice");
        same(null, alice.getHAProxyAddress());
        ((HostEntity) alice).field("balancer", "192.0.2.9:41000");
        same("/192.0.2.9:41000", alice.getHAProxyAddress().toString());
        same("/192.0.2.9:41000", alice.getConnection().getHAProxyAddress().toString());
        ((HostEntity) alice).field("balancer", "");
        Gate gate = new Gate();
        Bukkit.getPluginManager().registerEvents(gate, Anybody.PLUGIN);
        try {
            for (String balancer : List.of("", "[2001:db8::1]:9")) {
                core.guests.put("balancer", balancer);
                core.join("Balanced");
                Bukkit.getPlayer("Balanced").kick();
                arrives(id, false);
                leaves(id);
            }
        } finally {
            core.guests.clear();
            HandlerList.unregisterAll(gate);
        }
        String seen = "/[2001:db8:0:0:0:0:0:1]:9 50000";
        same(List.of("early null 50000", "late null 50000", "guest null 50000", "early " + seen, "late " + seen, "guest " + seen), gate.balancers);
    }

    public static void clientsNameTheirMods() throws InterruptedException {
        if (Arrays.stream(Player.class.getMethods()).noneMatch(method -> method.getName().equals("getModList"))) {
            return;
        }
        final int id = -19;
        Compound mods = Compound.of("loader:api", Compound.of("loader:version", "1.2"));
        Player alice = LiveChecks.player("Alice");
        Modded.same(alice, null);
        ((HostEntity) alice).field("mods", mods);
        Modded.same(alice, "1.2");
        ((HostEntity) alice).field("mods", Compound.EMPTY);
        Ear ear = listening();
        try {
            arrives(id, false);
            PlayerConfigurationConnection gwen = ear.connections.getFirst();
            core.guests.put("mods", mods);
            Modded.same(gwen, "1.2");
            core.guests.clear();
            leaves(id);
            Modded.same(gwen, null);
        } finally {
            core.guests.clear();
            HandlerList.unregisterAll(ear);
        }
    }

    /** Who comes back from the game stays until a plugin lets him go on, unless no plugin is there to do so. */
    public static void returningGuestsAreHeld() throws InterruptedException {
        Ear ear = listening();
        int released = uses(RELEASE);
        try {
            arrives(-8, true);
            same(List.of("returns"), ear.heard);
            same(released, uses(RELEASE));
            ear.connections.getFirst().completeReconfiguration();
            same(released + 1, uses(RELEASE));
        } finally {
            HandlerList.unregisterAll(ear);
        }
        leaves(-8);
        core.sendEverything(true);
        arrives(-9, true);
        core.sendEverything(false);
        same(released + 2, uses(RELEASE));
        leaves(-9);
    }

    /** The events of a guest run on other threads, so the news that he is gone may be faster. */
    public static void guestsWhoAreGoneStayAway() throws Exception {
        core.sendEverything(true);
        Ear ear = listening();
        try {
            leaves(-11);
            arrives(-11, false);
            arrives(-11, true);
            elsewhere(() -> core.fire(Events.PlayerConfigured.NUMBER, out -> {
                guest(out, -11);
                out.bool(true);
                out.i32(0);
                for (double number : new double[] {1, 64, 1}) {
                    out.f64(number);
                }
                out.f32(0);
                out.f32(0);
                out.opt(null, Out::bytes);
            }));
            same(List.of("Gwen is gone"), ear.heard);
            same(null, Live.guests().find(-11));
        } finally {
            HandlerList.unregisterAll(ear);
            core.sendEverything(false);
        }
    }

    public static void guestsAreSentAway() throws InterruptedException {
        Ear ear = listening();
        try {
            arrives(-10, false);
            ear.connections.getFirst().disconnect(Component.text("no"));
            holds(!ear.connections.getFirst().isConnected(), "still here");
            leaves(-10);
        } finally {
            HandlerList.unregisterAll(ear);
        }
    }
}
