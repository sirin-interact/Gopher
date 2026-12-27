package gopher.command;

import com.mojang.brigadier.StringReader;
import com.mojang.brigadier.exceptions.CommandSyntaxException;
import java.util.List;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Entity;

/** Finds entities by a selector such as @e[type=cow] outside of a command. */
public final class Selection {
    private Selection() {}

    public static List<Entity> of(CommandSender sender, String selector) {
        try {
            StringReader reader = new StringReader(selector);
            EntitySelector parsed = EntitySelector.read(reader, 0);
            if (reader.canRead()) {
                throw new IllegalArgumentException("Spurious trailing data in selector: " + selector);
            }
            return List.copyOf(parsed.entities(CommandSource.of(sender)));
        } catch (CommandSyntaxException e) {
            throw new IllegalArgumentException("Could not parse selector: " + selector, e);
        }
    }
}
