package gopher.live.event;

import gopher.gen.Events;
import gopher.live.Live;
import gopher.live.player.HostPlayer;
import gopher.live.player.PlayerMessage;
import gopher.value.text.Texts;
import io.papermc.paper.chat.ChatRenderer;
import io.papermc.paper.event.player.AbstractChatEvent;
import io.papermc.paper.event.player.AsyncChatCommandDecorateEvent;
import io.papermc.paper.event.player.AsyncChatDecorateEvent;
import io.papermc.paper.event.player.AsyncChatEvent;
import io.papermc.paper.event.player.ChatEvent;
import java.util.HashSet;
import java.util.LinkedHashSet;
import java.util.Set;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.TimeUnit;
import java.util.stream.IntStream;
import net.kyori.adventure.audience.Audience;
import net.kyori.adventure.chat.ChatType;
import net.kyori.adventure.chat.SignedMessage;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.event.player.AsyncPlayerChatEvent;
import org.bukkit.event.player.PlayerChatEvent;

/**
 * A line of chat goes through the oldest events first. What they change is what the newer ones see. The core sends the
 * line, unless it looks different to each reader.
 */
final class Chat {
    private static final String USUAL_FORMAT = "<%1$s> %2$s";
    private static final Key RAW = Key.key("paper:raw");
    private static final long LONGEST_WAIT_MILLIS = 500;
    /** Among those who do not see a line. */
    private static final int CONSOLE = -1;

    private final Events.AsyncChat core;
    private final HostPlayer player;
    private final Component typed;
    private Component original;
    private final Set<Player> readers = new LinkedHashSet<>();
    private Component message;
    private ChatRenderer renderer = ChatRenderer.defaultRenderer();
    private boolean usual = true;

    private Chat(Events.AsyncChat core, HostPlayer player) {
        this.core = core;
        this.player = player;
        typed = Wire.text(core.message());
        original = typed;
        message = original;
        readers.addAll(Live.players().of(core.viewers()));
    }

    static void handle(Events.AsyncChat e) {
        if (!(Live.entities().byId(e.p()) instanceof HostPlayer player)) { // left meanwhile, or at any moment from here on
            e.cancelled(true);
            return;
        }
        Chat chat = new Chat(e, player);
        chat.decorate();
        if (EventBridge.hasListener(AsyncPlayerChatEvent.getHandlerList()) && !chat.askOld()
                || EventBridge.hasListener(PlayerChatEvent.getHandlerList()) && !chat.askOldest()) {
            e.cancelled(true);
            return;
        }
        chat.ask();
    }

    /** Comes before all others, which see what it has made of the line. */
    private void decorate() {
        if (EventBridge.hasListener(AsyncChatDecorateEvent.getHandlerList())) {
            original = decorated(new AsyncChatDecorateEvent(player, original), original);
            message = original;
        }
    }

    private static Component decorated(AsyncChatDecorateEvent event, Component usual) {
        Bukkit.getPluginManager().callEvent(event);
        return event.isCancelled() ? usual : event.result();
    }

    /** The text of a command that says something, such as /msg. The event belongs on another thread, for which the server waits a little. */
    static void decorate(Events.ChatDecorate e) {
        Component usual = Wire.text(e.line());
        Player speaker = Wire.entity(e.p()) instanceof Player player ? player : null;
        CompletableFuture<Component> answer = new CompletableFuture<>();
        Thread.ofPlatform().daemon().name("Chat decoration").start(() -> {
            try {
                answer.complete(decorated(new AsyncChatCommandDecorateEvent(speaker, usual), usual));
            } finally {
                answer.complete(usual);
            }
        });
        Component now = answer.completeOnTimeout(usual, LONGEST_WAIT_MILLIS, TimeUnit.MILLISECONDS).join();
        if (now != usual) {
            e.line(Wire.text(now));
        }
    }

    private boolean askOld() {
        String text = Texts.toLegacy(message);
        AsyncPlayerChatEvent event = new AsyncPlayerChatEvent(true, player, text, new HashSet<>(readers));
        Bukkit.getPluginManager().callEvent(event);
        take(text, event.getMessage(), event.getFormat(), event.getRecipients());
        return !event.isCancelled();
    }

    /** This one belongs on the server thread. */
    private boolean askOldest() {
        String text = Texts.toLegacy(message);
        PlayerChatEvent event = new PlayerChatEvent(player, text, USUAL_FORMAT, new HashSet<>(readers));
        EventBridge.callOnServerThread(event);
        take(text, event.getMessage(), event.getFormat(), event.getRecipients());
        return !event.isCancelled();
    }

    private void take(String before, String now, String format, Set<Player> recipients) {
        if (!now.equals(before)) {
            message = Texts.fromPlainLegacy(now);
        }
        if (!format.equals(USUAL_FORMAT)) {
            usual = false;
            renderer = ChatRenderer.viewerUnaware((source, name, text) -> Texts.fromPlainLegacy(
                    String.format(format, Texts.toLegacy(name), Texts.toLegacy(text))));
        }
        readers.retainAll(recipients);
        readers.addAll(recipients);
    }

    private void ask() {
        Set<Audience> viewers = new LinkedHashSet<>(readers);
        viewers.add(Bukkit.getConsoleSender());
        SignedMessage signed = core.signed()
                ? new PlayerMessage(player.getUniqueId(), core.time(), core.salt(), core.proof(),
                        PlainTextComponentSerializer.plainText().serialize(typed), original.equals(typed) ? null : original)
                : SignedMessage.system(PlainTextComponentSerializer.plainText().serialize(original), original);
        AsyncChatEvent first = new AsyncChatEvent(true, player, viewers, renderer, original, message, signed);
        first.message(message);
        if (!EventBridge.call(core, first)) {
            return;
        }
        AbstractChatEvent event = first;
        if (EventBridge.hasListener(ChatEvent.getHandlerList())) {
            event = new ChatEvent(player, first.viewers(), first.renderer(), first.message(), original, signed);
            event.message(first.message());
            EventBridge.callOnServerThread(event);
            if (event.isCancelled()) {
                core.cancelled(true);
                return;
            }
        }
        if (!event.message().equals(typed)) {
            core.message(Wire.text(event.message()));
        }
        boolean sameForAll = event.renderer() == renderer || event.renderer() instanceof ChatRenderer.ViewerUnaware;
        boolean named = !player.displayName().equals(player.name());
        if (event.renderer() != renderer || !usual || named) {
            core.line(Wire.text(render(event, Bukkit.getConsoleSender())));
        }
        Set<Player> kept = new HashSet<>();
        for (Audience viewer : event.viewers()) {
            if (viewer instanceof Player reader) {
                kept.add(reader);
                if (!sameForAll || !readers.contains(reader)) {
                    tell(reader, render(event, reader));
                }
            } else if (viewer != Bukkit.getConsoleSender()) {
                viewer.sendMessage(render(event, viewer));
            }
        }
        IntStream hiddenPlayers = Live.players().of(core.viewers()).stream().filter(reader -> !sameForAll || !kept.contains(reader))
                .mapToInt(Player::getEntityId);
        boolean logged = event.viewers().contains(Bukkit.getConsoleSender());
        int[] hidden = (logged ? hiddenPlayers : IntStream.concat(hiddenPlayers, IntStream.of(CONSOLE))).toArray();
        if (hidden.length > 0) {
            core.hidden(hidden);
        }
    }

    private void tell(Player reader, Component line) {
        if (core.signed() && reader instanceof HostPlayer host) {
            host.quote(core.proof(), line, ChatType.chatType(RAW).bind(player.displayName()));
        } else {
            reader.sendMessage(line);
        }
    }

    private Component render(AbstractChatEvent event, Audience viewer) {
        return event.renderer().render(player, player.displayName(), event.message(), viewer);
    }
}
