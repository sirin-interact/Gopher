package gopher.scenario;

import gopher.boot.HostContext;
import gopher.boot.HostModule;
import gopher.boot.HostSender;
import gopher.boot.HostServer;
import gopher.boot.HostUnsafe;
import gopher.command.CommandHub;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import java.util.List;
import org.bukkit.NamespacedKey;
import org.bukkit.World;
import org.bukkit.damage.DamageSource;
import org.bukkit.damage.DamageType;
import org.bukkit.inventory.ItemStack;
import org.bukkit.permissions.PermissibleBase;

/** Stands in for the core: worlds and players that exist only here. */
public class FakeModule implements HostModule {
    static final String HUMAN = "org.bukkit.craftbukkit.entity.CraftHumanEntity";
    static final String PLAYER = "org.bukkit.craftbukkit.entity.CraftPlayer";
    static final String WORLD = "gopher.impl.FakeWorld";
    static final String SCHEDULER = "gopher.impl.FakeScheduler";
    static final String ITEMS = "gopher.impl.FakeItemFactory";
    private static final String DISPLAYS = "io.papermc.paper.datacomponent.item.attribute.AttributeModifierDisplayBridge";
    static FakeModule instance;

    protected FakeServer server;

    public FakeModule() {
        instance = this;
    }

    /** The part of UnsafeValues that plugin loading does not need. */
    public abstract static class Unsafe extends HostUnsafe {
        @Override
        public int getDataVersion() {
            return 5141;
        }

        /** Older versions of the API ask here instead of in InternalAPIBridge. */
        public ItemStack createEmptyStack() {
            return FakeItems.empty();
        }

        /** Older versions of the API ask here instead of in InternalAPIBridge. */
        public DamageSource.Builder createDamageSourceBuilder(DamageType type) {
            return FakeBridge.damageSource(type);
        }
    }

    @Override
    public void install(HostContext context) {
        Synthesizer synthesizer = context.synthesizer();
        context.serverBase(FakeServer.class.getName());
        context.unsafeBase(Unsafe.class.getName());
        context.elementTraits("item", FakeItems.TypeTraits.class.getName());
        context.elementTraits("enchantment", FakeItems.EnchantmentTraits.class.getName());
        context.provider("io.papermc.paper.InternalAPIBridge", FakeBridge.class.getName());
        context.provider(DISPLAYS, Object.class.getName());
        synthesizer.register(ClassSpec.named(HUMAN).extending(FakePlayer.class.getName())
                .field(HostSender.PERMISSION_FIELD, PermissibleBase.class.getName()).open());
        synthesizer.register(ClassSpec.named(PLAYER).extending(HUMAN)
                .implementing("org.bukkit.entity.Player").traits(FakePlayer.Traits.class.getName()));
        synthesizer.register(ClassSpec.named(WORLD).extending(FakeWorld.class.getName()));
        synthesizer.register(ClassSpec.named(SCHEDULER).extending(FakeScheduler.class.getName()));
        synthesizer.register(ClassSpec.named(ITEMS).extending(FakeItems.class.getName()));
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
