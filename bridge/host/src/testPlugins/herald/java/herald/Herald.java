package herald;

import com.mojang.brigadier.context.CommandContext;
import com.mojang.brigadier.exceptions.CommandSyntaxException;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import io.papermc.paper.command.brigadier.Commands;
import io.papermc.paper.command.brigadier.argument.ArgumentTypes;
import io.papermc.paper.command.brigadier.argument.SignedMessageResolver;
import io.papermc.paper.event.player.AsyncChatEvent;
import io.papermc.paper.plugin.lifecycle.event.types.LifecycleEvents;
import java.time.Duration;
import java.time.Instant;
import net.kyori.adventure.chat.ChatType;
import net.kyori.adventure.chat.SignedMessage;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.plugin.java.JavaPlugin;

/** Reads, changes, repeats and deletes what players say. The first word of a message decides what happens to it. */
public final class Herald extends JavaPlugin implements Listener {
    private volatile SignedMessage last;

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
        getLifecycleManager().registerEventHandler(LifecycleEvents.COMMANDS, event -> event.registrar().register(Commands.literal("shout")
                .then(Commands.argument("words", ArgumentTypes.signedMessage()).executes(this::shout)).build()));
    }

    @EventHandler
    public void onChat(AsyncChatEvent event) {
        SignedMessage said = event.signedMessage();
        last = said;
        boolean own = said.identity().uuid().equals(event.getPlayer().getUniqueId());
        boolean recent = Duration.between(said.timestamp(), Instant.now()).abs().toMinutes() < 5;
        getLogger().info("Read \"" + said.message() + "\", signed: " + (said.signature() != null) + ", can go: " + said.canDelete()
                + ", system: " + said.isSystem() + ", own: " + own + ", recent: " + recent);
        switch (said.message().split(" ")[0]) {
            case "swap" -> event.message(Component.text("swapped"));
            case "format" -> event.renderer((source, name, message, viewer) ->
                    Component.text("[" + ((Player) source).getName() + "] ").append(message));
            case "each" -> event.renderer((source, name, message, viewer) ->
                    Component.text("for " + (viewer instanceof Player reader ? reader.getName() : "all") + ": ").append(message));
            case "hide" -> event.setCancelled(true);
            default -> {
            }
        }
    }

    private int shout(CommandContext<CommandSourceStack> context) throws CommandSyntaxException {
        context.getArgument("words", SignedMessageResolver.class).resolveSignedMessage("words", context).thenAccept(said -> {
            getLogger().info("Shouted \"" + said.message() + "\", signed: " + (said.signature() != null));
            for (Player player : getServer().getOnlinePlayers()) {
                player.sendMessage(said, ChatType.CHAT.bind(Component.text("Shouter")));
            }
        });
        return 1;
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] words) {
        SignedMessage said = last;
        switch (words[0]) {
            case "speak" -> Bukkit.getPlayer(words[1]).chat("I am a puppet");
            case "whisper" -> Bukkit.getPlayer(words[1]).performCommand("msg " + words[2] + " like this");
            case "profiles" -> getLogger().info("Secure profiles: " + getServer().isEnforcingSecureProfiles());
            case "delete" -> getServer().deleteMessage(said);
            case "repeat" -> Bukkit.getPlayer(words[1]).sendMessage(said, ChatType.CHAT.bind(Component.text("Repeater")));
            default -> {
                return false;
            }
        }
        return true;
    }
}
