package gopher.link;

import gopher.boot.HostModule;
import gopher.gen.Core;
import gopher.gen.EntityInfo;
import gopher.gen.Event;
import gopher.gen.Item;
import gopher.gen.PlayerInfo;
import gopher.gen.Pos;
import gopher.gen.Why;
import gopher.gen.WorldInfo;
import java.util.UUID;
import org.bukkit.command.CommandSender;

/** The module that knows worlds, entities and players. There is exactly one. */
public interface LiveObjects extends HostModule {
    /** Called before anything else. Ops may be used from now on, from any thread. */
    void connect(Core core, Region region);

    /** The sender behind an id of the core. */
    CommandSender sender(int id);

    /** Runs the handlers of an event, on the server thread or, for async events, on a thread of its own. */
    void event(Event event);

    /** Carries out what has been put off. Called on the server thread before every op. */
    void settle();

    /** The core begins a call. Events have no such frame, because they do the same themselves. */
    void enter();

    /** The end of a call, after which the core goes on. */
    void leave();

    void worldAdded(WorldInfo info);

    void worldRemoved(int world);

    /** Does what others wait for, without waiting for the next tick. */
    void turn();

    void playerAdded(PlayerInfo info);

    void entityGone(int entity, Why why, EntityInfo last, double health, double maxHealth);

    /** What is underneath the chunks that a named generator makes for a world, or null when no plugin has it. */
    String generator(String key, String name, String wanted);

    /** What is left of the command of a sign after the plugins had their say, or null for nothing. */
    String signCommand(int player, Pos block, boolean front, String line);

    /** Whether an item is what a plugin wants in one of its recipes. */
    boolean fits(int choice, Item item);

    /** The core made a player an operator, or no longer one. */
    void opChanged(UUID player, boolean op);

    /** The outcome of an op that was given a token. */
    void done(long token, boolean ok);
}
