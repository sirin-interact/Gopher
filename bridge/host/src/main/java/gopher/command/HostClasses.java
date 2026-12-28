package gopher.command;

import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;

/** The classes of this package that need a generated subclass. */
public final class HostClasses {
    private HostClasses() {}

    public static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(CommandSource.CLASS_NAME).extending(CommandSource.class.getName()));
        synthesizer.register(ClassSpec.named(PluginCommands.CLASS_NAME).extending(PluginCommands.class.getName())
                .field(PluginCommands.CLOSED_FIELD, "boolean"));
    }
}
