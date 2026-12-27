package gopher.scenario;

import gopher.boot.HostRuntime;
import gopher.command.CommandHub;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import net.kyori.adventure.text.event.ClickEvent;
import org.bukkit.Bukkit;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.permissions.PermissibleBase;
import org.bukkit.plugin.Plugin;

/** Loads the plugins of the server folder and runs a script of console commands. */
final class PluginScript {
    private static final int TICKS_AFTER_COMMAND = 10;
    private static long tick;

    private PluginScript() {}

    /**
     * Lines: "join NAME", "as NAME COMMAND", "complete NAME LINE", "tree NAME", "wait TICKS", "measure events",
     * "dispatch NAME LINE" to run a command the way a plugin does, "disable PLUGIN", "sees PLUGIN CLASS", "core COMMAND"
     * to enter a command of the core, "click NAME" to click on a callback, or a console command.
     */
    static void run(HostRuntime runtime, Path script) throws IOException, InterruptedException {
        long start = System.nanoTime();
        Scenario.result("loaded", runtime.load());
        runtime.enable(false);
        FakeModule.instance.openWorlds();
        runtime.enable(true);
        Scenario.result("enable.ms", (System.nanoTime() - start) / 1_000_000);
        for (Plugin plugin : Bukkit.getPluginManager().getPlugins()) {
            Scenario.result("plugin", plugin.getName() + " " + (plugin.isEnabled() ? "enabled" : "disabled"));
        }
        ticks(runtime, TICKS_AFTER_COMMAND);
        for (String line : Files.readAllLines(script)) {
            Scenario.LOG.info("> " + line);
            step(runtime, line);
            ticks(runtime, TICKS_AFTER_COMMAND);
        }
        runtime.plugins().timings().stream().limit(3).forEach(timing -> Scenario.result("timing", timing));
        runtime.disable();
        Scenario.result("threads", threadsLeft());
    }

    private static void step(HostRuntime runtime, String line) throws InterruptedException {
        String[] words = line.split(" ", 3);
        FakeServer server = FakeModule.instance.server;
        switch (words[0]) {
            case "join" -> {
                Player player = FakePlayer.join(server, words[1]);
                Scenario.result("join", words[1] + " " + (player == null ? "refused" : permissions(player)));
            }
            case "as" -> runtime.commands().execute(server.getPlayerExact(words[1]), words[2]);
            case "dispatch" -> Bukkit.dispatchCommand(server.getPlayerExact(words[1]), words[2]);
            case "disable" ->
                    Bukkit.getPluginManager().disablePlugin(Bukkit.getPluginManager().getPlugin(words[1]));
            case "sees" -> Scenario.result("sees", sees(Bukkit.getPluginManager().getPlugin(words[1]), words[2]));
            case "complete" -> Scenario.result("complete",
                    runtime.commands().complete(server.getPlayerExact(words[1]), words[2]));
            case "tree" -> runtime.commands().tree(server.getPlayerExact(words[1]))
                    .forEach(node -> Scenario.result("node", node));
            case "wait" -> ticks(runtime, Integer.parseInt(words[1]));
            case "core" -> runtime.commands().addCoreCommands(
                    List.of(new CommandHub.CoreCommand(words[1], "A command of the core", "")),
                    (sender, command) -> {
                        Scenario.result("core", sender.getName() + " " + command);
                        return true;
                    });
            case "click" -> click(runtime, server.getPlayerExact(words[1]));
            case "measure" -> EventCost.run(Bukkit.getPluginManager().getPlugins()[0]);
            default -> {
                CommandSender console = server.getConsoleSender();
                Scenario.result("command", runtime.commands().execute(console, line));
            }
        }
    }

    private static boolean sees(Plugin plugin, String className) {
        try {
            return plugin.getClass().getClassLoader().loadClass(className) != null;
        } catch (ClassNotFoundException e) {
            return false;
        }
    }

    /** The callback may be used once. The second click must do nothing. */
    private static void click(HostRuntime runtime, Player player) {
        ClickEvent<?> event = ClickEvent.callback(clicked -> Scenario.result("clicked", clicked == player));
        Matcher command = Pattern.compile("/(gopher:callback [0-9a-f-]+)").matcher(event.toString());
        Scenario.result("callback", command.find());
        runtime.commands().execute(player, command.group(1));
        runtime.commands().execute(player, command.group(1));
    }

    private static String permissions(Player player) {
        PermissibleBase permissions = ((FakePlayer) player).field$perm();
        return "accepted with " + permissions.getClass().getName();
    }

    private static void ticks(HostRuntime runtime, int count) throws InterruptedException {
        for (int i = 0; i < count; i++) {
            runtime.heartbeat(++tick);
            Thread.sleep(5);
        }
    }

    /** Threads that keep a process alive, apart from this one. */
    private static long threadsLeft() {
        return Thread.getAllStackTraces().keySet().stream()
                .filter(thread -> !thread.isDaemon() && thread != Thread.currentThread())
                .filter(thread -> !thread.getName().equals("DestroyJavaVM"))
                .count();
    }
}
