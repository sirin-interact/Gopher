package io.papermc.paper.command.brigadier.bukkit;

import com.mojang.brigadier.Command;
import com.mojang.brigadier.tree.LiteralCommandNode;
import io.papermc.paper.command.brigadier.CommandSourceStack;

/** Command libraries ask whether a node stands for a command of the older kind. Such commands have no nodes here. */
public abstract class BukkitCommandNode extends LiteralCommandNode<CommandSourceStack> {
    private BukkitCommandNode(String literal, Command<CommandSourceStack> command) {
        super(literal, command, source -> true, null, null, false);
    }

    public abstract static class BukkitBrigCommand implements Command<CommandSourceStack> {}
}
