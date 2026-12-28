package gopher.scenario;

import gopher.boot.HostContext;
import gopher.boot.HostModule;
import gopher.boot.HostSender;
import gopher.boot.HostServer;
import gopher.command.CommandHub;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import java.util.List;
import org.bukkit.NamespacedKey;
import org.bukkit.World;
import org.bukkit.permissions.PermissibleBase;

/** Stands in for the core: worlds and players that exist only here. */
public class FakeModule implements HostModule {
    static final String HUMAN = "org.bukkit.craftbukkit.entity.CraftHumanEntity";
    static final String PLAYER = "org.bukkit.craftbukkit.entity.CraftPlayer";
    static final String WORLD = "gopher.impl.FakeWorld";
    static final String SCHEDULER = "gopher.impl.FakeScheduler";
    static FakeModule instance;

    protected FakeServer server;

    public FakeModule() {
        instance = this;
    }

    @Override
    public void install(HostContext context) {
        Synthesizer synthesizer = context.synthesizer();
        context.serverBase(FakeServer.class.getName());
        synthesizer.register(ClassSpec.named(HUMAN).extending(FakePlayer.class.getName())
                .field(HostSender.PERMISSION_FIELD, PermissibleBase.class.getName()).open());
        synthesizer.register(ClassSpec.named(PLAYER).extending(HUMAN)
                .implementing("org.bukkit.entity.Player").traits(FakePlayer.Traits.class.getName()));
        synthesizer.register(ClassSpec.named(WORLD).extending(FakeWorld.class.getName()));
        synthesizer.register(ClassSpec.named(SCHEDULER).extending(FakeScheduler.class.getName()));
    }

    @Override
    public void started(HostServer server) {
        this.server = (FakeServer) server;
        server.commands().addCoreCommands(
                List.of(new CommandHub.CoreCommand("plain", "A plugin replaces the short form", "")),
                (sender, line) -> true);
    }

    void openWorlds() {
        server.addWorld("world", NamespacedKey.minecraft("overworld"), World.Environment.NORMAL);
        server.addWorld("world_nether", NamespacedKey.minecraft("the_nether"), World.Environment.NETHER);
    }

    @Override
    public void heartbeat(long tick) {
        server.getScheduler().tick();
    }

    @Override
    public void stopped() {
        server.getScheduler().stop();
    }
}
