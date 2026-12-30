package grotto;

import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.block.CreatureSpawner;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.block.BlockCookEvent;
import org.bukkit.event.entity.CreatureSpawnEvent;
import org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason;
import org.bukkit.event.entity.EntityChangeBlockEvent;
import org.bukkit.event.entity.SpawnerSpawnEvent;
import org.bukkit.event.entity.TrialSpawnerSpawnEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.java.JavaPlugin;

/** Tells the log about blocks that do something by themselves, and changes what it can. */
public final class GrottoPlugin extends JavaPlugin implements Listener {
    private int released;

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
    }

    private void saw(String text) {
        getLogger().info("Saw " + text);
    }

    private static String place(Block block) {
        return block.getX() + " " + block.getY() + " " + block.getZ();
    }

    /** Only the second one may come. */
    @EventHandler
    void released(SpawnerSpawnEvent event) {
        CreatureSpawner spawner = event.getSpawner();
        if (spawner == null) {
            saw("a minecart let out " + event.getEntityType());
            return;
        }
        released++;
        event.setCancelled(released != 2);
        if (released <= 2) {
            saw("the spawner at " + place(spawner.getBlock()) + " of " + spawner.getSpawnedType() + " let out number " + released + ", "
                    + event.getEntityType());
        }
    }

    @EventHandler
    void tried(TrialSpawnerSpawnEvent event) {
        saw("the trial at " + place(event.getTrialSpawner().getBlock()) + " send " + event.getEntityType());
    }

    @EventHandler
    void spawned(CreatureSpawnEvent event) {
        if (event.getSpawnReason() == SpawnReason.SPAWNER) {
            saw(event.getEntityType() + " come from a spawner after " + released);
        }
    }

    @EventHandler
    void cooked(BlockCookEvent event) {
        saw(event.getSource().getType() + " become " + event.getResult().getType() + " by "
                + (event.getRecipe() == null ? "nothing" : event.getRecipe().getKey()));
        event.setResult(new ItemStack(Material.DIAMOND));
    }

    @EventHandler
    void changed(EntityChangeBlockEvent event) {
        saw(event.getEntity().getName() + " turn " + event.getBlock().getType() + " at " + place(event.getBlock()) + " into " + event.getTo());
    }
}
