package clerk;

import com.destroystokyo.paper.event.server.GS4QueryEvent;
import com.destroystokyo.paper.loottable.LootableInventory;
import com.destroystokyo.paper.loottable.LootableInventoryReplenishEvent;
import java.util.List;
import java.util.UUID;
import org.bukkit.Chunk;
import org.bukkit.NamespacedKey;
import org.bukkit.World;
import org.bukkit.block.Container;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Entity;
import org.bukkit.entity.minecart.StorageMinecart;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.plugin.java.JavaPlugin;

/** Knows how old chunks are, who has looked into chests, and what strangers may know. */
public final class Clerk extends JavaPlugin implements Listener {
    private boolean generous;

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
    }

    @EventHandler
    public void onQuery(GS4QueryEvent event) {
        GS4QueryEvent.QueryResponse answer = event.getResponse();
        getLogger().info(event.getQueryType() + " question from " + event.getQuerierAddress().getHostAddress() + ": " + answer.getMotd() + ", "
                + answer.getPlayers() + ", " + answer.getCurrentPlayers() + " of " + answer.getMaxPlayers() + " in " + answer.getMap()
                + (getServer().isPrimaryThread() ? "" : " aside"));
        event.setResponse(answer.toBuilder().map("den").clearPlayers().players(List.of("Nobody")).build());
    }

    @EventHandler
    public void onReplenish(LootableInventoryReplenishEvent event) {
        getLogger().info(event.getPlayer().getName() + " refills, cancelled: " + event.isCancelled() + ", " + event.getInventory().getLootTable().getKey());
        event.setCancelled(!generous);
    }

    private static void check(boolean right, String what) {
        if (!right) {
            throw new IllegalStateException(what);
        }
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] words) {
        World world = getServer().getWorlds().getFirst();
        switch (words[0]) {
            case "age" -> {
                Chunk chunk = world.getChunkAt(40, 40);
                check(chunk.getInhabitedTime() == 0, "a new chunk has an age");
                chunk.setInhabitedTime(3600000);
                check(chunk.getInhabitedTime() == 3600000, "the age is " + chunk.getInhabitedTime());
                sender.sendMessage("the far chunk is old, slimes: " + chunk.isSlimeChunk());
            }
            case "here" -> sender.sendMessage("players were here: " + (world.getChunkAt(0, 0).getInhabitedTime() > 0));
            case "generous" -> {
                generous = true;
                sender.sendMessage("the next refill may come");
            }
            case "count" -> sender.sendMessage("the chest is empty: " + ((Container) world.getBlockAt(Integer.parseInt(words[1]),
                    Integer.parseInt(words[2]), Integer.parseInt(words[3])).getState(false)).getInventory().isEmpty());
            case "chest" -> tell(sender, (LootableInventory) world.getBlockAt(Integer.parseInt(words[1]), Integer.parseInt(words[2]), Integer.parseInt(words[3])).getState(false));
            case "cart" -> {
                for (Entity cart : world.getEntitiesByClass(StorageMinecart.class)) {
                    tell(sender, (LootableInventory) cart);
                }
            }
            default -> { }
        }
        return true;
    }

    private void tell(CommandSender sender, LootableInventory chest) {
        UUID alice = getServer().getPlayer("Alice").getUniqueId();
        UUID other = new UUID(1, 2);
        boolean filled = chest.hasBeenFilled();
        sender.sendMessage("enabled " + chest.isRefillEnabled() + ", filled " + filled + ", pending " + chest.hasPendingRefill() + ", looted "
                + chest.hasPlayerLooted(alice) + ", may loot " + chest.canPlayerLoot(alice) + ", table "
                + (chest.getLootTable() == null ? null : chest.getLootTable().getKey().equals(NamespacedKey.minecraft("chests/simple_dungeon"))));
        if (!filled) {
            return;
        }
        long now = System.currentTimeMillis();
        check(chest.getLastFilled() <= now && chest.getLastFilled() > now - 600000, "it was filled at " + chest.getLastFilled());
        check(chest.getLastLooted(alice) == chest.getLastFilled(), "Alice came at " + chest.getLastLooted(alice));
        check(chest.getLastLooted(other) == null && !chest.setHasPlayerLooted(other, true) && chest.setHasPlayerLooted(other, false), "somebody else was here");
        check(!chest.hasPlayerLooted(other) && chest.canPlayerLoot(other), "somebody else is still remembered");
        long next = chest.getNextRefill();
        check(next > now + 3000000, "the next refill is at " + next);
        check(chest.setNextRefill(now) == next && chest.getNextRefill() == now, "the refill has not moved");
        sender.sendMessage("the refill is due now");
    }
}
