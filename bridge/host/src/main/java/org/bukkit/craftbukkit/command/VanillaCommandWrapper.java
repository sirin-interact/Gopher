package org.bukkit.craftbukkit.command;

import gopher.command.CommandSource;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import org.bukkit.command.CommandSender;

/** Command libraries look here for the source that Brigadier commands take. Server internals bring one of their own. */
public final class VanillaCommandWrapper {
    private VanillaCommandWrapper() {}

    public static CommandSourceStack getListener(CommandSender sender) {
        return CommandSource.of(sender);
    }
}
