package usher;

import com.destroystokyo.paper.event.brigadier.AsyncPlayerSendCommandsEvent;
import com.mojang.brigadier.arguments.IntegerArgumentType;
import com.mojang.brigadier.tree.CommandNode;
import com.mojang.brigadier.tree.RootCommandNode;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import io.papermc.paper.command.brigadier.Commands;
import io.papermc.paper.plugin.lifecycle.event.types.LifecycleEvents;
import java.util.List;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import org.bukkit.Bukkit;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.player.PlayerCommandSendEvent;
import org.bukkit.plugin.java.JavaPlugin;

/** Shows each player other commands. Guest gets fewer and some that do not exist, Knot a tangle, Late his only after some ticks, and Never none. */
public final class Usher extends JavaPlugin implements Listener {
    private int round;

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
        getLifecycleManager().registerEventHandler(LifecycleEvents.COMMANDS, event -> event.registrar().register(Commands.literal("hall")
                .then(Commands.literal("open").executes(context -> says("opens")))
                .then(Commands.literal("keys").then(Commands.argument("count", IntegerArgumentType.integer(1, 9))
                        .executes(context -> says("keys " + IntegerArgumentType.getInteger(context, "count")))))
                .then(Commands.literal("vault").requires(source -> false))
                .then(Commands.literal("back").redirect(event.registrar().getDispatcher().getRoot()))
                .build()));
    }

    private int says(String line) {
        getLogger().info("CHECK hall=" + line);
        return 1;
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        if (label.equals("again")) {
            Player player = getServer().getPlayerExact(arguments[0]);
            player.updateCommands();
            round++;
            player.updateCommands();
        }
        return true;
    }

    @EventHandler(priority = EventPriority.LOW)
    public void first(AsyncPlayerSendCommandsEvent<CommandSourceStack> event) throws InterruptedException {
        String name = event.getPlayer().getName();
        RootCommandNode<CommandSourceStack> root = event.getCommandNode();
        getLogger().info("CHECK " + name + "=async " + event.isAsynchronous() + ", before " + event.hasFiredAsync()
                + ", beside " + !Bukkit.isPrimaryThread() + ", hall " + names(root.getChild("hall")));
        if (!event.isAsynchronous() && event.hasFiredAsync()) {
            return;
        }
        switch (name) {
            case "Guest" -> {
                root.getChild("hall").getChildren().removeIf(node -> node.getName().equals("keys"));
                root.getChildren().removeIf(node -> List.of("bell", "usher:bell", "minecraft:trigger", "me").contains(node.getName()));
                root.addChild(Commands.literal("map").then(Commands.literal("north" + round)).then(Commands.literal("staff").requires(source -> false)).build());
                root.addChild(Commands.literal("me").then(Commands.literal("tea")).build());
                root.getChild("trigger").addChild(Commands.literal("party").build());
            }
            case "Knot" -> {
                CommandNode<CommandSourceStack> end = Commands.literal("end").build();
                CommandNode<CommandSourceStack> start = Commands.literal("start").then(end).build();
                end.addChild(start);
                root.addChild(start);
            }
            case "Late" -> {
                CountDownLatch ticks = new CountDownLatch(1);
                getServer().getScheduler().runTaskLater(this, ticks::countDown, 3);
                root.addChild(Commands.literal(ticks.await(20, TimeUnit.SECONDS) ? "patience" : "haste").build());
            }
            case "Never" -> new CountDownLatch(1).await();
            default -> { }
        }
    }

    @EventHandler(priority = EventPriority.HIGH)
    public void second(AsyncPlayerSendCommandsEvent<CommandSourceStack> event) {
        if (!event.isAsynchronous() && event.getCommandNode().getChild("map") != null) {
            event.getCommandNode().getChild("map").addChild(Commands.literal("south").build());
        }
    }

    @EventHandler
    public void onNames(PlayerCommandSendEvent event) {
        getLogger().info("CHECK names of " + event.getPlayer().getName() + "=" + event.getCommands().contains("map") + " "
                + event.getCommands().contains("bell"));
    }

    private static List<String> names(CommandNode<CommandSourceStack> node) {
        return node == null ? List.of() : node.getChildren().stream().map(CommandNode::getName).toList();
    }
}
