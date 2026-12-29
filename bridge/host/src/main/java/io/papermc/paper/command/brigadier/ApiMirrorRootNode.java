package io.papermc.paper.command.brigadier;

import com.mojang.brigadier.CommandDispatcher;
import com.mojang.brigadier.tree.RootCommandNode;

/** The root of the commands that plugins register. Some look for this class to reach the commands of the game behind it. */
public abstract class ApiMirrorRootNode extends RootCommandNode<CommandSourceStack> {
    public abstract CommandDispatcher<CommandSourceStack> getDispatcher();
}
