package org.bukkit.craftbukkit.help;

import org.bukkit.command.CommandSender;
import org.bukkit.command.ConsoleCommandSender;
import org.bukkit.help.HelpTopic;

/** A topic made of texts. Command libraries write the help of their commands with it. */
public class CustomHelpTopic extends HelpTopic {
    private final String permissionNode;

    public CustomHelpTopic(String name, String shortText, String fullText, String permissionNode) {
        this.name = name;
        this.shortText = shortText;
        this.fullText = shortText + "\n" + fullText;
        this.permissionNode = permissionNode;
    }

    @Override
    public boolean canSee(CommandSender sender) {
        String needed = amendedPermission != null ? amendedPermission : permissionNode;
        return sender instanceof ConsoleCommandSender || needed == null || needed.isEmpty() || sender.hasPermission(needed);
    }
}
