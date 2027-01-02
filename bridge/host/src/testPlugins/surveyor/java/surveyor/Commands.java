package surveyor;

import io.papermc.paper.command.CommandBlockHolder;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import org.bukkit.block.Block;
import org.bukkit.block.CommandBlock;
import org.bukkit.entity.minecart.CommandMinecart;

/** What command blocks and minecarts with them remember. */
final class Commands extends Part {
    private static String about(CommandBlockHolder holder) {
        return PlainTextComponentSerializer.plainText().serialize(holder.lastOutput()) + ' ' + holder.getSuccessCount();
    }

    @Override
    void survey(int x, int y, int z) {
        Block block = put(x, y, z, "command_block");
        CommandBlockHolder copy = (CommandBlockHolder) block.getState();
        String fresh = about(copy);
        copy.lastOutput(Component.text("well"));
        copy.setSuccessCount(7);
        String before = about((CommandBlockHolder) block.getState());
        ((CommandBlock) copy).update();
        say("command block", fresh, before, about((CommandBlockHolder) block.getState(false)));
        copy.setCommand("say hi");
        say("another command", copy.getCommand(), copy.getSuccessCount());
        CommandMinecart cart = world.spawn(block.getLocation().add(0.5, 1, 0.5), CommandMinecart.class);
        fresh = about(cart);
        cart.lastOutput(Component.text("fine"));
        cart.setSuccessCount(3);
        say("command minecart", fresh, about(cart));
        cart.lastOutput(null);
        cart.setCommand("say hi");
        cart.setName("Ann");
        say("no output", about(cart), cart.getCommand(), cart.getName());
        cart.remove();
    }
}
