package inlay;

import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.block.Block;
import org.bukkit.block.BlockType;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.inventory.ItemType;
import org.bukkit.inventory.PlayerInventory;
import org.bukkit.persistence.PersistentDataContainer;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.plugin.java.JavaPlugin;

public final class Inlay extends JavaPlugin implements Listener {
    private BlockType pillar;
    private ItemType wand;

    @Override
    public void onEnable() {
        RegistryAccess access = RegistryAccess.registryAccess();
        pillar = access.getRegistry(RegistryKey.BLOCK).getOrThrow(new NamespacedKey("inlay", "pillar"));
        wand = access.getRegistry(RegistryKey.ITEM).getOrThrow(new NamespacedKey("inlay", "wand"));
        getLogger().info("CHECK types=" + pillar.getItemType().getBlockType().key() + " " + wand.key()
                + " limit=" + wand.getMaxStackSize());
        Bukkit.getPluginManager().registerEvents(this, this);
    }

    @EventHandler
    public void join(PlayerJoinEvent event) throws ReflectiveOperationException {
        var player = event.getPlayer();
        Object handle = player.getClass().getField("entity").get(player);
        if (handle == null || handle != player.getClass().getMethod("getHandle").invoke(player)) {
            throw new AssertionError("player handle missing at join");
        }
        Block block = player.getWorld().getBlockAt(0, 100, 0);
        PlayerInventory inventory = player.getInventory();
        Chunk chunk = block.getChunk();
        var saved = new NamespacedKey("inlay", "saved");
        var direct = chunkData(chunk);
        if (block.isEmpty()) {
            direct.set(saved, PersistentDataType.INTEGER, 7);
            block.setBlockData(Bukkit.createBlockData("inlay:pillar[axis=z]"));
            var custom = block.getState();
            block.setType(Material.STONE);
            if (custom.update(false, false)) {
                throw new AssertionError("same material does not mean same block");
            }
            custom.update(true, false);
            inventory.setItem(0, wand.createItemStack(2));
            inventory.setItem(1, pillar.getItemType().createItemStack());
        }
        if (direct.getOrDefault(saved, PersistentDataType.INTEGER, 0) != 7
                || chunk.getPersistentDataContainer().getOrDefault(saved, PersistentDataType.INTEGER, 0) != 7) {
            throw new AssertionError("missing chunk data");
        }
        String result = "CHECK block=" + block.getBlockData().getAsString()
                + " wand=" + wand.createItemStack().isSimilar(inventory.getItem(0));
        // An engine may keep this object for the entire session, without calling getHandle again.
        Object mode = handle.getClass().getField("gameMode").get(handle);
        var ticks = mode.getClass().getDeclaredField("gameTicks");
        ticks.setAccessible(true);
        int joined = ticks.getInt(mode);
        Bukkit.getScheduler().runTaskLater(this, () -> {
            try {
                if (ticks.getInt(mode) == joined) {
                    throw new AssertionError("stale interaction clock");
                }
                getLogger().info(result);
            } catch (IllegalAccessException e) {
                throw new IllegalStateException(e);
            }
        }, 2);
    }

    private static PersistentDataContainer chunkData(Chunk chunk) throws ReflectiveOperationException {
        Class<?> status = Class.forName("net.minecraft.world.level.chunk.status.ChunkStatus");
        Object handle = chunk.getClass().getMethod("getHandle", status).invoke(chunk, status.getField("FULL").get(null));
        Object level = chunk.getClass().getField("level").get(chunk);
        Object copy = chunk.getClass().getConstructor(handle.getClass()).newInstance(handle);
        if (!chunk.equals(copy) || level == null || level != chunk.getClass().getField("level").get(copy)) {
            throw new AssertionError("missing world or wrong chunk");
        }
        return (PersistentDataContainer) handle.getClass().getField("persistentDataContainer").get(handle);
    }
}
