package doorman;

import io.papermc.paper.connection.PlayerCommonConnection;
import io.papermc.paper.connection.PlayerConfigurationConnection;
import io.papermc.paper.connection.PlayerConnection;
import io.papermc.paper.dialog.Dialog;
import io.papermc.paper.event.player.PlayerCustomClickEvent;
import io.papermc.paper.registry.data.dialog.ActionButton;
import io.papermc.paper.registry.data.dialog.DialogBase;
import io.papermc.paper.registry.data.dialog.action.DialogAction;
import io.papermc.paper.registry.data.dialog.input.DialogInput;
import io.papermc.paper.registry.data.dialog.type.DialogType;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.TimeUnit;
import java.util.function.Consumer;
import net.kyori.adventure.identity.Identity;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.resource.ResourcePackInfo;
import net.kyori.adventure.resource.ResourcePackRequest;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.event.ClickCallback;
import org.bukkit.Bukkit;
import org.bukkit.NamespacedKey;
import org.bukkit.ServerLinks;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.messaging.PluginMessageListener;

/** Shows somebody everything that a client understands before it is in the game. */
final class Talk {
    static final String CHANNEL = "doorman:bell";
    private static final Key WORD = Key.key("doorman", "word");
    private static final Map<PlayerCommonConnection, CompletableFuture<String>> WAITING = new ConcurrentHashMap<>();

    private Talk() {}

    static void with(PlayerConfigurationConnection connection, Plugin plugin, Consumer<String> say) {
        try {
            connection.clearChat();
            CompletableFuture<String> word = new CompletableFuture<>();
            WAITING.put(connection, word);
            connection.getAudience().showDialog(ask(DialogAction.customClick(WORD, null)));
            say.accept("the word is " + word.get(1, TimeUnit.MINUTES) + ", " + connection.getAudience().get(Identity.NAME).orElse("nobody"));

            CompletableFuture<String> called = new CompletableFuture<>();
            connection.getAudience().showDialog(ask(DialogAction.customClick(
                    (view, audience) -> called.complete(view.getText("word") + ", same: " + (audience == connection)),
                    ClickCallback.Options.builder().uses(1).build())));
            say.accept("called with " + called.get(1, TimeUnit.MINUTES));
            connection.getAudience().closeDialog();

            NamespacedKey key = new NamespacedKey(plugin, "ticket");
            say.accept("no ticket: " + (connection.retrieveCookie(key).get(1, TimeUnit.MINUTES) == null));
            connection.storeCookie(key, "42".getBytes(StandardCharsets.UTF_8));
            say.accept("ticket " + new String(connection.retrieveCookie(key).get(1, TimeUnit.MINUTES), StandardCharsets.UTF_8));

            CompletableFuture<String> loaded = new CompletableFuture<>();
            connection.getAudience().sendResourcePacks(ResourcePackRequest.resourcePackRequest().required(true)
                    .packs(ResourcePackInfo.resourcePackInfo(new UUID(1, 2), URI.create("https://packs.example/a.zip"), "0".repeat(40)))
                    .callback((id, status, audience) -> {
                        if (!status.intermediate()) {
                            loaded.complete(status + " " + id);
                        }
                    }).build());
            say.accept("pack " + loaded.get(1, TimeUnit.MINUTES));

            ServerLinks links = Bukkit.getServerLinks().copy();
            links.setLink(ServerLinks.Type.WEBSITE, URI.create("https://doorman.example"));
            links.addLink(Component.text("House rules"), URI.create("https://doorman.example/rules"));
            connection.sendLinks(links);
            connection.sendReportDetails(Map.of("Door", "front"));
            say.accept("listens to " + connection.getListeningPluginChannels());
            connection.sendPluginMessage(plugin, CHANNEL, "ding".getBytes(StandardCharsets.UTF_8));
            Thread.sleep(500);
        } catch (Exception e) {
            say.accept("the talk broke off: " + e);
        }
    }

    private static Dialog ask(DialogAction action) {
        return Dialog.create(factory -> factory.empty()
                .base(DialogBase.builder(Component.text("Who goes there?"))
                        .inputs(List.of(DialogInput.text("word", Component.text("Password")).build())).build())
                .type(DialogType.notice(ActionButton.builder(Component.text("Knock")).action(action).build())));
    }

    static void clicked(PlayerCustomClickEvent event) {
        CompletableFuture<String> word = WAITING.remove(event.getCommonConnection());
        if (word != null && event.getIdentifier().equals(WORD)) {
            word.complete(event.getDialogResponseView().getText("word"));
        }
    }

    static final class Ear implements PluginMessageListener {
        private final Consumer<String> say;

        Ear(Consumer<String> say) {
            this.say = say;
        }

        @Override
        public void onPluginMessageReceived(String channel, Player player, byte[] message) {
            say.accept(player.getName() + " rings " + new String(message, StandardCharsets.UTF_8));
        }

        @Override
        public void onPluginMessageReceived(String channel, PlayerConnection connection, byte[] message) {
            if (connection instanceof PlayerConfigurationConnection guest) {
                say.accept("guest " + guest.getProfile().getName() + " rings " + new String(message, StandardCharsets.UTF_8));
            } else {
                PluginMessageListener.super.onPluginMessageReceived(channel, connection, message);
            }
        }
    }
}
