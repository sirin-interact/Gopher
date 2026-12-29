package gopher.live.event;

import gopher.gen.Events;
import gopher.live.Live;
import gopher.live.player.HostPlayer;
import gopher.live.player.PlayerMessage;
import gopher.value.text.Texts;
import io.papermc.paper.chat.ChatRenderer;
import io.papermc.paper.event.player.AsyncChatEvent;
import java.util.HashSet;
import java.util.LinkedHashSet;
import java.util.Set;
import java.util.concurrent.CompletableFuture;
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

    private final Events.AsyncChat core;
    private final HostPlayer player;
    private final Component original;
    private final Set<Player> readers = new LinkedHashSet<>();
    private Component message;
    private ChatRenderer renderer = ChatRenderer.defaultRenderer();
    private boolean usual = true;

    private Chat(Events.AsyncChat core, HostPlayer player) {
        this.core = core;
        this.player = player;
        original = Wire.text(core.message());
        message = original;
        readers.addAll(Live.players().of(core.viewers()));
    }

    static void handle(Events.AsyncChat e) {
        if (!(Live.entities().byId(e.p()) instanceof HostPlayer player)) { // left meanwhile, or at any moment from here on
            e.cancelled(true);
            return;
        }
        Chat chat = new Chat(e, player);
        if (EventBridge.hasListener(AsyncPlayerChatEvent.getHandlerList()) && !chat.askOld()
                || EventBridge.hasListener(PlayerChatEvent.getHandlerList()) && !chat.askOldest()) {
            e.cancelled(true);
            return;
        }
        chat.ask();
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
        CompletableFuture<Void> done = new CompletableFuture<>();
        Live.nextTick(() -> {
            try {
                Bukkit.getPluginManager().callEvent(event);
            } finally {
                done.complete(null);
            }
        });
        done.join();
        take(text, event.getMessage(), event.getFormat(), event.getRecipients());
        return !event.isCancelled();
    }

    private void take(String before, String now, String format, Set<Player> recipients) {
        if (!now.equals(before)) {
            message = Texts.fromLegacy(now);
        }
        if (!format.equals(USUAL_FORMAT)) {
            usual = false;
            renderer = ChatRenderer.viewerUnaware((source, name, text) -> Texts.fromLegacy(
                    String.format(format, Texts.toLegacy(name), Texts.toLegacy(text))));
        }
        readers.retainAll(recipients);
        readers.addAll(recipients);
    }

    private void ask() {
        Set<Audience> viewers = new LinkedHashSet<>(readers);
        viewers.add(Bukkit.getConsoleSender());
        String said = PlainTextComponentSerializer.plainText().serialize(original);
        SignedMessage signed = core.signed()
                ? new PlayerMessage(player.getUniqueId(), core.time(), core.salt(), core.proof(), said)
                : SignedMessage.system(said, original);
        AsyncChatEvent event = new AsyncChatEvent(true, player, viewers, renderer, original, message, signed);
        event.message(message);
        if (!EventBridge.call(core, event)) {
            return;
        }
        if (!event.message().equals(original)) {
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
        int[] hidden = Live.players().of(core.viewers()).stream().filter(reader -> !sameForAll || !kept.contains(reader))
                .mapToInt(Player::getEntityId).toArray();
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

    private Component render(AsyncChatEvent event, Audience viewer) {
        return event.renderer().render(player, player.displayName(), event.message(), viewer);
    }
}
