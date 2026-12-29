package doorman;

import com.destroystokyo.paper.ClientOption;
import io.papermc.paper.entity.LookAnchor;
import java.net.URI;
import java.util.List;
import java.util.UUID;
import java.util.function.Consumer;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.resource.ResourcePackInfo;
import net.kyori.adventure.resource.ResourcePackRequest;
import org.bukkit.Bukkit;
import org.bukkit.Color;
import org.bukkit.ServerLinks;
import org.bukkit.entity.Player;

/** Uses what the client of a player can do in the game. */
final class Show {
    private Show() {}

    static void to(Player player, Player other, Consumer<String> say) {
        say.accept("lists " + player.isListed(other) + " " + player.unlistPlayer(other) + " " + player.isListed(other) + " " + player.unlistPlayer(other)
                + " " + player.listPlayer(other));
        player.addCustomChatCompletions(List.of("doorbell"));
        player.lookAt(1, 2, 3, LookAnchor.EYES);
        player.sendHurtAnimation(90);
        player.setWaypointColor(Color.fromRGB(0x102030));
        player.setWaypointStyle(Key.key("doorman", "bell"));
        say.accept("waypoint " + player.getWaypointColor() + " " + player.getWaypointStyle());
        player.resetIdleDuration();
        say.accept("idle for a second: " + (player.getIdleDuration().toMillis() > 1000) + ", forward: " + player.getCurrentInput().isForward());
        say.accept("options " + player.getClientOption(ClientOption.CHAT_VISIBILITY) + " " + player.getClientOption(ClientOption.PARTICLE_VISIBILITY)
                + " cape: " + player.getClientOption(ClientOption.SKIN_PARTS).hasCapeEnabled());
        Bukkit.getServerLinks().setLink(ServerLinks.Type.FORUMS, URI.create("https://forum.example"));
        say.accept("pack status " + player.getResourcePackStatus());
        player.sendResourcePacks(ResourcePackRequest.resourcePackRequest()
                .packs(ResourcePackInfo.resourcePackInfo(new UUID(3, 4), URI.create("https://packs.example/b.zip"), "0".repeat(40)))
                .callback((id, status, audience) -> {
                    if (!status.intermediate()) {
                        say.accept("pack in the game " + status + ", status " + player.getResourcePackStatus());
                    }
                }).build());
    }
}
