package gopher.live.event;

import com.destroystokyo.paper.event.player.PlayerStartSpectatingEntityEvent;
import com.destroystokyo.paper.event.player.PlayerStopSpectatingEntityEvent;
import gopher.gen.Events;
import gopher.live.LiveServer;
import gopher.live.player.HostPlayer;
import gopher.plugin.PluginHost;
import io.papermc.paper.event.server.ServerResourcesReloadedEvent;
import io.papermc.paper.plugin.lifecycle.event.registrar.ReloadableRegistrarEvent;
import org.bukkit.Bukkit;
import org.bukkit.entity.Entity;

/** Datapacks that were read again, and through whose eyes spectators look. */
final class DataEvents {
    private DataEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.DataRenewed.NUMBER, DataEvents::renewed);
        bridge.always(Events.DataRenewed.NUMBER);
        bridge.on(Events.PlayerSpectate.NUMBER, DataEvents::spectated, PlayerStartSpectatingEntityEvent.class,
                PlayerStopSpectatingEntityEvent.class);
    }

    private static void renewed(Events.DataRenewed e) {
        ((LiveServer) Bukkit.getServer()).dataRenewed(e.files());
        if (!e.plugin()) { // or who has asked for it goes on by itself
            PluginHost.current().collectCommands(ReloadableRegistrarEvent.Cause.RELOAD);
            Bukkit.getPluginManager().callEvent(new ServerResourcesReloadedEvent(ServerResourcesReloadedEvent.Cause.COMMAND));
        }
    }

    private static void spectated(Events.PlayerSpectate e) {
        HostPlayer player = Wire.player(e.p());
        Entity was = Wire.entity(e.was());
        Entity now = Wire.entity(e.now());
        EventBridge.call(e, now == null
                ? new PlayerStopSpectatingEntityEvent(player, was)
                : new PlayerStartSpectatingEntityEvent(player, was == null ? player : was, now));
    }
}
