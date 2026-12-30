package gopher.command;

import com.mojang.brigadier.exceptions.CommandSyntaxException;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import org.bukkit.command.SimpleCommandMap;

/** The classes of this package that need a generated subclass. */
public final class HostClasses {
    static final String COMMAND_MAP = "org.bukkit.craftbukkit.command.CraftCommandMap";

    private HostClasses() {}

    public static void install(Synthesizer synthesizer) {
        CommandSyntaxException.BUILT_IN_EXCEPTIONS = new Wording();
        synthesizer.register(ClassSpec.named(COMMAND_MAP).extending(SimpleCommandMap.class.getName())
                .traits(KnownCommands.class.getName()));
        synthesizer.register(ClassSpec.named(CommandSource.CLASS_NAME).extending(CommandSource.class.getName()));
        synthesizer.register(ClassSpec.named(PluginCommands.CLASS_NAME).extending(PluginCommands.class.getName())
                .field(PluginCommands.CLOSED_FIELD, "boolean"));
    }
}
