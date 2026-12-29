package mason;

import com.destroystokyo.paper.event.player.PlayerStartSpectatingEntityEvent;
import com.destroystokyo.paper.event.player.PlayerStopSpectatingEntityEvent;
import io.papermc.paper.event.server.ServerResourcesReloadedEvent;
import java.io.File;
import java.io.IOException;
import java.util.Random;
import org.bukkit.Bukkit;
import org.bukkit.GameMode;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.block.structure.Mirror;
import org.bukkit.block.structure.StructureRotation;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.StonecuttingRecipe;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.structure.Structure;
import org.bukkit.structure.StructureManager;

/** Works with structures, datapacks and spectators. */
public final class MasonPlugin extends JavaPlugin implements Listener {
    private static final Random DICE = new Random(3);
    private boolean refuses;

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
        Bukkit.addRecipe(new StonecuttingRecipe(new NamespacedKey(this, "own"), new ItemStack(Material.STICK), Material.DIRT));
        Bukkit.getUnsafe().loadAdvancement(new NamespacedKey(this, "own"), "{\"criteria\":{\"mine\":{\"trigger\":\"minecraft:impossible\"}}}");
    }

    private void say(Object text) {
        getLogger().info(text.toString());
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] words) {
        try {
            work(words);
        } catch (IOException e) {
            say("failed: " + e);
        }
        return true;
    }

    private Location corner(String[] words, int from) {
        return new Location(Bukkit.getWorlds().getFirst(), Integer.parseInt(words[from]), Integer.parseInt(words[from + 1]),
                Integer.parseInt(words[from + 2]));
    }

    private void work(String[] words) throws IOException {
        StructureManager structures = Bukkit.getStructureManager();
        switch (words[0]) {
            case "copy" -> { // name x y z x y z
                Structure made = structures.createStructure();
                made.fill(corner(words, 2), corner(words, 5), true);
                NamespacedKey key = NamespacedKey.fromString(words[1]);
                structures.registerStructure(key, made);
                structures.saveStructure(key);
                say("copied " + made.getPalettes().getFirst().getBlockCount() + " blocks and " + made.getEntityCount() + " entities to "
                        + structures.getStructureFile(key).getParentFile().getName());
            }
            case "place" -> { // name x y z
                Structure found = structures.loadStructure(NamespacedKey.fromString(words[1]));
                if (found == null) {
                    say("no " + words[1]);
                    return;
                }
                found.place(corner(words, 2), true, StructureRotation.CLOCKWISE_90, Mirror.NONE, -1, 1, DICE);
                say("placed " + words[1] + " of " + found.getSize());
            }
            case "file" -> { // file x y z
                Structure found = structures.loadStructure(new File(words[1]));
                found.place(corner(words, 2), true, StructureRotation.NONE, Mirror.NONE, 0, 1, DICE);
                say("read " + found.getPalettes().getFirst().getBlocks().stream().map(state -> state.getType().getKey().getKey()).toList());
            }
            case "reload" -> {
                Bukkit.reloadData();
                say("reloaded");
            }
            case "about" -> { // what the datapack has
                NamespacedKey soft = NamespacedKey.fromString("a:soft");
                say("tag " + (Bukkit.getTag("blocks", soft, Material.class) == null ? null : Bukkit.getTag("blocks", soft, Material.class).getValues())
                        + ", recipe " + (Bukkit.getRecipe(NamespacedKey.fromString("a:gem")) != null)
                        + ", own " + (Bukkit.getRecipe(new NamespacedKey(this, "own")) != null)
                        + ", feats " + Bukkit.getAdvancement(NamespacedKey.fromString("a:first")).getCriteria()
                        + Bukkit.getAdvancement(new NamespacedKey(this, "own")).getCriteria()
                        + ", packs " + Bukkit.getDatapackManager().getEnabledPacks().stream().map(pack -> pack.getName()).toList());
            }
            case "watch" -> { // player and whom
                Player player = Bukkit.getPlayerExact(words[1]);
                player.setGameMode(GameMode.SPECTATOR);
                Entity target = words[2].equals("nobody") ? null : player.getNearbyEntities(9, 9, 9).stream()
                        .filter(entity -> entity.getType().name().equalsIgnoreCase(words[2])).findFirst().orElseThrow();
                player.setSpectatorTarget(target);
                say("watches " + (player.getSpectatorTarget() == null ? null : player.getSpectatorTarget().getType()));
            }
            case "refuse" -> say("refuses " + (refuses = !refuses));
            default -> say("unknown");
        }
    }

    @EventHandler
    public void onReload(ServerResourcesReloadedEvent event) {
        say("hears of a reload by " + event.getCause());
    }

    @EventHandler
    public void onStart(PlayerStartSpectatingEntityEvent event) {
        event.setCancelled(refuses);
        say("start " + event.getCurrentSpectatorTarget().getType() + " to " + event.getNewSpectatorTarget().getType());
    }

    @EventHandler
    public void onStop(PlayerStopSpectatingEntityEvent event) {
        say("stop " + event.getSpectatorTarget().getType());
    }
}
