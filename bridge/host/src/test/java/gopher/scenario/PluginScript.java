package gopher.scenario;

import gopher.boot.HostRuntime;
import gopher.boot.HostSender;
import gopher.command.CommandHub;
import gopher.command.TreeNode;
import gopher.live.Live;
import gopher.live.core.MemoryCore;
import gopher.value.nbt.NbtReader;
import java.io.IOException;
import java.lang.reflect.Field;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import net.kyori.adventure.text.event.ClickEvent;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.command.PluginIdentifiableCommand;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.PluginManager;
import org.bukkit.plugin.SimplePluginManager;

/** Loads the plugins of the server folder and runs a script of console commands. */
final class PluginScript {
    private static final int TICKS_AFTER_COMMAND = 10;

    private final HostRuntime runtime;
    private final MemoryCore core;
    private long tick;

    private PluginScript(HostRuntime runtime, MemoryCore core) {
        this.runtime = runtime;
        this.core = core;
        core.meanwhile(this::tick);
    }

    static void run(HostRuntime runtime, MemoryCore core, Path script) throws IOException, InterruptedException {
        new PluginScript(runtime, core).run(script);
    }

    private void run(Path script) throws IOException, InterruptedException {
        long start = System.nanoTime();
        Scenario.result("loaded", runtime.load());
        runtime.enable(false);
        core.addWorld("minecraft:overworld", "world", 0);
        core.addWorld("minecraft:the_nether", "world_nether", 1);
        core.addWorld("minecraft:the_end", "world_the_end", 2);
        runtime.enable(true);
        Scenario.result("enable.ms", (System.nanoTime() - start) / 1_000_000);
        for (Plugin plugin : Bukkit.getPluginManager().getPlugins()) {
            Scenario.result("plugin", plugin.getName() + " " + (plugin.isEnabled() ? "enabled" : "disabled"));
        }
        ticks(TICKS_AFTER_COMMAND);
        for (String line : Files.readAllLines(script)) {
            Scenario.LOG.info("> " + line);
            step(line);
            ticks(TICKS_AFTER_COMMAND);
        }
        runtime.plugins().timings().stream().limit(3).forEach(timing -> Scenario.result("timing", timing));
        List<Plugin> last = Arrays.stream(Bukkit.getPluginManager().getPlugins()).filter(Plugin::isEnabled).toList();
        runtime.disable();
        Scenario.result("threads", threadsLeft());
        for (Plugin plugin : last) {
            Scenario.result("late class", sees(plugin, plugin.getClass().getName() + "$Late"));
        }
    }

    /**
     * Lines: "join NAME", "quit NAME", "as NAME COMMAND", "complete NAME LINE", "tree NAME", "wait TICKS",
     * "measure events", "core NAME" to add a command of the core, "dispatch NAME LINE" to run a command the way a
     * plugin does, "disable PLUGIN", "unload PLUGIN" and "load FILE" to do what plugin managers do,
     * "sees PLUGIN CLASS", "click NAME" to click on a callback, "say NAME TEXT", "dig NAME X Y Z",
     * "place NAME X Y Z MATERIAL", "move NAME X Y Z", "slot NAME NUMBER" to click into a window, "close NAME",
     * "reload TYPE" to unload and load all entities of a type, "setting NAME" to see one of the core, or a console command.
     */
    private void step(String line) throws InterruptedException {
        String[] words = line.split(" ", 3);
        switch (words[0]) {
            case "join" -> {
                int player = core.join(words[1]);
                Scenario.result("join", words[1] + " " + (player < 0 ? "refused" : permissions(player(words[1]))));
            }
            case "quit" -> {
                if (player(words[1]) != null) {
                    core.quit(core.players(words[1]));
                }
            }
            case "as" -> as(words[1], words[2]);
            case "dispatch" -> Bukkit.dispatchCommand(player(words[1]), words[2]);
            case "disable" ->
                    Bukkit.getPluginManager().disablePlugin(Bukkit.getPluginManager().getPlugin(words[1]));
            case "unload" -> unload(Bukkit.getPluginManager().getPlugin(words[1]));
            case "sees" -> Scenario.result("sees", sees(Bukkit.getPluginManager().getPlugin(words[1]), words[2]));
            case "complete" -> Scenario.result("complete", runtime.commands().complete(player(words[1]), words[2]));
            case "tree" -> {
                List<TreeNode> nodes = runtime.commands().tree(player(words[1]));
                for (; nodes == TreeNode.LATER; nodes = runtime.commands().tree(player(words[1]))) {
                    ticks(1);
                }
                nodes.forEach(node -> Scenario.result("node", node));
            }
            case "wait" -> ticks(Integer.parseInt(words[1]));
            case "core" -> runtime.commands().addCoreCommands(
                    List.of(new CommandHub.CoreCommand(words[1], "A command of the core", "")),
                    (sender, command) -> {
                        Scenario.result("core", sender.getName() + " " + command);
                        return true;
                    });
            case "click" -> click(player(words[1]));
            case "measure" -> EventCost.run(Bukkit.getPluginManager().getPlugins()[0]);
            case "say" -> Scenario.result("said", !core.chat(core.players(words[1]), words[2]).cancelled());
            case "dig" -> {
                int[] at = numbers(words[2]);
                Scenario.result("dug", core.dig(core.players(words[1]), at[0], at[1], at[2]));
            }
            case "place" -> {
                int[] at = numbers(words[2].substring(0, words[2].lastIndexOf(' ')));
                Material material = Material.valueOf(words[2].substring(words[2].lastIndexOf(' ') + 1));
                Scenario.result("placed", core.place(core.players(words[1]), at[0], at[1], at[2], material));
            }
            case "move" -> {
                int[] at = numbers(words[2]);
                Scenario.result("moved", core.move(core.players(words[1]), at[0] + 0.5, at[1], at[2] + 0.5));
            }
            case "slot" -> Scenario.result("clicked slot",
                    core.click(core.players(words[1]), Integer.parseInt(words[2])));
            case "reload" -> core.reload(words[1]);
            case "setting" -> Scenario.result("setting", NbtReader.network(Live.core().serverGet(words[1])));
            case "load" -> Scenario.result("load", load(Path.of(words[1])));
            case "close" -> core.closeWindow(core.players(words[1]), "PLAYER");
            default -> Scenario.result("command", runtime.commands().execute(Bukkit.getConsoleSender(), line));
        }
    }

    /** What plugin managers have done since the first versions of Bukkit. */
    private static void unload(Plugin plugin) {
        PluginManager manager = Bukkit.getPluginManager();
        manager.disablePlugin(plugin);
        ((List<?>) hidden(manager, "plugins")).remove(plugin);
        ((Map<?, ?>) hidden(manager, "lookupNames")).remove(plugin.getName());
        Bukkit.getCommandMap().getKnownCommands().values().removeIf(command ->
                command instanceof PluginIdentifiableCommand own && own.getPlugin() == plugin);
        Scenario.result("unloaded", manager.getPlugin(plugin.getName()) + " " + manager.getPlugins().length);
    }

    private static Object hidden(PluginManager manager, String name) {
        try {
            Field field = SimplePluginManager.class.getDeclaredField(name);
            field.setAccessible(true);
            return field.get(manager);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    /** The way of a command that a player enters: other plugins may see and change it first. */
    private void as(String name, String line) {
        String entered = core.command(core.players(name), line.startsWith("/") ? line.substring(1) : line);
        if (entered != null) {
            Scenario.result("as", runtime.commands().execute(player(name), entered));
        }
    }

    private static String load(Path jar) {
        try {
            Plugin plugin = Bukkit.getPluginManager().loadPlugin(jar.toFile());
            Bukkit.getPluginManager().enablePlugin(plugin);
            return plugin.getName();
        } catch (Exception e) {
            return e.getMessage();
        }
    }

    private static int[] numbers(String text) {
        return Arrays.stream(text.split(" ")).mapToInt(Integer::parseInt).toArray();
    }

    private static Player player(String name) {
        return Bukkit.getPlayerExact(name);
    }

    private static boolean sees(Plugin plugin, String className) {
        try {
            return plugin.getClass().getClassLoader().loadClass(className) != null;
        } catch (ClassNotFoundException e) {
            return false;
        }
    }

    /** The callback may be used once. The second click must do nothing. */
    private void click(Player player) {
        ClickEvent<?> event = ClickEvent.callback(clicked -> Scenario.result("clicked", clicked == player));
        Matcher command = Pattern.compile("/(gopher:callback [0-9a-f-]+)").matcher(event.toString());
        Scenario.result("callback", command.find());
        runtime.commands().execute(player, command.group(1));
        runtime.commands().execute(player, command.group(1));
    }

    private static String permissions(Player player) {
        return "accepted with " + ((HostSender) player).field$perm().getClass().getName();
    }

    private void ticks(int count) throws InterruptedException {
        for (int i = 0; i < count; i++) {
            tick();
            Thread.sleep(5);
        }
    }

    private void tick() {
        runtime.heartbeat(++tick);
        core.tick();
    }

    /** Threads that keep a process alive, apart from this one. */
    private static long threadsLeft() {
        return Thread.getAllStackTraces().keySet().stream()
                .filter(thread -> !thread.isDaemon() && thread != Thread.currentThread())
                .filter(thread -> !thread.getName().equals("DestroyJavaVM"))
                .count();
    }
}
