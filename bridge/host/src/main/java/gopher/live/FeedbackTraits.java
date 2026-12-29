package gopher.live;

import gopher.boot.HostContext;
import gopher.boot.HostSender;
import gopher.synth.ClassSpec;
import gopher.synth.HostObject;
import gopher.synth.Synthesizer;
import gopher.value.text.Texts;
import java.util.UUID;
import java.util.function.Consumer;
import net.kyori.adventure.text.Component;
import org.bukkit.command.CommandSender;
import org.bukkit.permissions.PermissibleBase;

/** Somebody with all rights who hands what he is told to a plugin. */
public final class FeedbackTraits {
    private static final String CLASS = "io.papermc.paper.commands.FeedbackForwardingSender";
    private static final String NAME = "CONSOLE";

    private FeedbackTraits() {}

    static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(CLASS).extending(HostSender.CLASS_NAME).traits(FeedbackTraits.class.getName()));
    }

    static CommandSender of(Consumer<? super Component> receiver) {
        Synthesizer synthesizer = HostContext.current().synthesizer();
        HostSender sender = synthesizer.instantiate(synthesizer.load(CLASS), receiver);
        sender.field$perm(new PermissibleBase(sender));
        return sender;
    }

    static boolean listens(CommandSender sender) {
        return sender instanceof HostSender && HostObject.stateOf(sender) instanceof Consumer<?>;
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
        throw new UnsupportedOperationException("this sender is always an operator");
    }

    public static CommandSender.Spigot spigot(Object self) {
        return new CommandSender.Spigot();
    }

    public static void sendMessage(Object self, Component message) {
        HostObject.<Consumer<? super Component>>stateOf(self).accept(message);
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
