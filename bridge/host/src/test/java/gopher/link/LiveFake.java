package gopher.link;

import gopher.gen.Core;
import gopher.gen.EntityInfo;
import gopher.gen.Event;
import gopher.gen.PlayerInfo;
import gopher.gen.Why;
import gopher.gen.WorldInfo;
import gopher.scenario.FakeModule;
import gopher.scenario.FakePlayer;
import java.util.HashMap;
import java.util.Map;
import java.util.UUID;
import org.bukkit.NamespacedKey;
import org.bukkit.World;
import org.bukkit.command.CommandSender;

/** The worlds and players of the scenario tests, driven by calls of the core. */
public final class LiveFake extends FakeModule implements LiveObjects {
    private static final int CONSOLE = -2;

    private final Map<Integer, CommandSender> players = new HashMap<>();
    private Core core;

    @Override
    public void connect(Core core, Region region) {
        this.core = core;
    }

    @Override
    public CommandSender sender(int id) {
        return id == CONSOLE ? server.getConsoleSender() : players.get(id);
    }

    @Override
    public void worldAdded(WorldInfo info) {
        server.addWorld(info.name(), NamespacedKey.fromString(info.key()), World.Environment.NORMAL);
    }

    @Override
    public void playerAdded(PlayerInfo info) {
        try {
            players.put(info.base().id(), FakePlayer.join(server, info.name()));
        } catch (InterruptedException e) {
            throw new IllegalStateException(e);
        }
    }

    /** Asks the core something, so that a test sees an op arrive from a tick. */
    @Override
    public void heartbeat(long tick) {
        super.heartbeat(tick);
        core.entityGetNumber((int) tick, 0);
    }

    @Override
    public void event(Event event) {}

    @Override
    public void worldRemoved(int world) {}

    @Override
    public void entityGone(int entity, Why why, EntityInfo last) {}

    @Override
    public void opChanged(UUID player, boolean op) {}

    @Override
    public void done(long token, boolean ok) {}
}
