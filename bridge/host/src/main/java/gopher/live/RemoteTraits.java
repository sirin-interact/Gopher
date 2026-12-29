package gopher.live;

import gopher.boot.HostContext;
import gopher.boot.HostSender;
import gopher.gen.SenderBlock;
import gopher.synth.ClassSpec;
import gopher.synth.HostObject;
import gopher.synth.Synthesizer;
import gopher.value.text.Texts;
import java.util.UUID;
import net.kyori.adventure.text.Component;
import net.md_5.bungee.api.chat.BaseComponent;
import org.bukkit.command.BlockCommandSender;
import org.bukkit.command.CommandSender;
import org.bukkit.command.RemoteConsoleCommandSender;
import org.bukkit.permissions.PermissibleBase;

/** Somebody who sends one command from outside, such as over RCON. What plugins say to them goes to the core, also later. */
public final class RemoteTraits {
    /** This number and all below it stand for such senders. */
    static final int FIRST = -3;
    private static final String CLASS = "org.bukkit.craftbukkit.command.CraftRemoteConsoleCommandSender";
    private static final String BLOCK_CLASS = "org.bukkit.craftbukkit.command.CraftBlockCommandSender";
    private static final String NAME = "Rcon";

    private static CommandSender latest;

    private RemoteTraits() {}

    static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(CLASS).extending(HostSender.CLASS_NAME)
                .implementing(RemoteConsoleCommandSender.class.getName()).traits(RemoteTraits.class.getName()));
        synthesizer.register(ClassSpec.named(BLOCK_CLASS).extending(HostSender.CLASS_NAME)
                .implementing(BlockCommandSender.class.getName())
                .traits(MachineTraits.class.getName(), RemoteTraits.class.getName()));
    }

    /** All that happens during one command has the same sender. */
    static CommandSender of(int id) {
        if (latest == null || idOf(latest) != id) {
            Synthesizer synthesizer = HostContext.current().synthesizer();
            SenderBlock block = Live.core().senderBlock(id);
            HostSender sender = block == null ? synthesizer.instantiate(synthesizer.load(CLASS), id)
                    : synthesizer.instantiate(synthesizer.load(BLOCK_CLASS), MachineTraits.Machine.of(id, block));
            sender.field$perm(new PermissibleBase(sender));
            latest = sender;
        }
        return latest;
    }

    static int idOf(Object sender) {
        Object state = HostObject.stateOf(sender);
        return state instanceof MachineTraits.Machine machine ? machine.id() : (Integer) state;
    }

    public static String getName(Object self) {
        return NAME;
    }

    public static Component name(Object self) {
        return Component.text(NAME);
    }

    public static boolean isOp(Object self) {
        return true;
    }

    public static void setOp(Object self, boolean value) {
        throw new UnsupportedOperationException("whoever knows the password is always an operator");
    }

    public static CommandSender.Spigot spigot(Object self) {
        return new CommandSender.Spigot() {
            @Override
            public void sendMessage(BaseComponent component) {
                RemoteTraits.sendMessage(self, component.toLegacyText());
            }

            @Override
            public void sendMessage(BaseComponent... components) {
                RemoteTraits.sendMessage(self, BaseComponent.toLegacyText(components));
            }
        };
    }

    public static void sendMessage(Object self, Component message) {
        Live.core().playerMessage(idOf(self), Texts.toBytes(message), false);
    }

    public static void sendMessage(Object self, String message) {
        sendMessage(self, Texts.fromLegacy(message));
    }

    public static void sendMessage(Object self, String... messages) {
        for (String message : messages) {
            sendMessage(self, message);
        }
    }

    public static void sendMessage(Object self, UUID source, String message) {
        sendMessage(self, message);
    }

    public static void sendMessage(Object self, UUID source, String... messages) {
        sendMessage(self, messages);
    }
}
