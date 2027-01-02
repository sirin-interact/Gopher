package inlay;

import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import java.util.Set;
import java.util.stream.Stream;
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
        try {
            checkEntry("ITEM", "inlay", "wand", 7);
            checkEntry("ITEM", "inlay", "pillar", 64);
            checkEntry("BLOCK", "inlay", "pillar", 0);
            checkEntry("ITEM", "minecraft", "stone", 64);
            checkEntry("ITEM", "minecraft", "andesite_slab", 64);
            checkEntry("ITEM", "minecraft", "paper", 64);
            checkEntry("ITEM", "minecraft", "bow", 1);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
        RegistryAccess access = RegistryAccess.registryAccess();
        pillar = access.getRegistry(RegistryKey.BLOCK).getOrThrow(new NamespacedKey("inlay", "pillar"));
        wand = access.getRegistry(RegistryKey.ITEM).getOrThrow(new NamespacedKey("inlay", "wand"));
        getLogger().info("CHECK types=" + pillar.getItemType().getBlockType().key() + " " + wand.key()
                + " limit=" + wand.getMaxStackSize());
        Bukkit.getPluginManager().registerEvents(this, this);
    }

    /** Like a second item engine, enumerate the tags of new entries before the first player joins. */
    private static void checkEntry(String registry, String namespace, String path, int stack)
            throws ReflectiveOperationException {
        Class<?> registries = Class.forName("net.minecraft.core.registries.BuiltInRegistries");
        Class<?> identifier = Class.forName("net.minecraft.resources.Identifier");
        Object key = identifier.getMethod("fromNamespaceAndPath", String.class, String.class).invoke(null, namespace, path);
        Object table = registries.getField(registry).get(null);
        Object entry = table.getClass().getMethod("getValue", identifier).invoke(table, key);
        Object holder = entry.getClass().getMethod("builtInRegistryHolder").invoke(entry);
        var tags = (Stream<?>) holder.getClass().getMethod("tags").invoke(holder);
        if (stack > 0 && (int) entry.getClass().getMethod("getDefaultMaxStackSize").invoke(entry) != stack) {
            throw new AssertionError("wrong default stack size for " + key);
        }
        if (namespace.equals("inlay") && tags.findAny().isPresent()) {
            throw new AssertionError("unexpected tag on " + registry + " " + key);
        }
    }

    @EventHandler
    public void join(PlayerJoinEvent event) throws ReflectiveOperationException {
        checkAttribute();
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
        checkLevel(chunk, handle, player.isOp());
        if (block.isEmpty()) {
            direct.set(saved, PersistentDataType.INTEGER, 7);
            block.setBlockData(Bukkit.createBlockData("inlay:pillar[axis=z]"));
            var custom = block.getState();
            block.setType(Material.STONE);
            if (custom.update(false, false)) {
                throw new AssertionError("same material does not mean same block");
            }
            custom.update(true, false);
            // The first visitor to another dimension can already have things in the hotbar.
            inventory.addItem(wand.createItemStack(2), pillar.getItemType().createItemStack());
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

    /** A model can request the same attribute twice. Exercise a blank map so no entity supplies the attribute. */
    private static void checkAttribute() throws ReflectiveOperationException {
        String root = "net.minecraft.world.entity.ai.attributes.";
        Class<?> holder = Class.forName("net.minecraft.core.Holder");
        Class<?> supplier = Class.forName(root + "AttributeSupplier");
        Class<?> type = Class.forName(root + "AttributeMap");
        Object builder = supplier.getMethod("builder").invoke(null);
        Object map = type.getConstructor(supplier).newInstance(builder.getClass().getMethod("build").invoke(builder));
        Object step = Class.forName(root + "Attributes").getField("STEP_HEIGHT").get(null);
        var register = type.getMethod("registerAttribute", holder);
        var get = type.getMethod("getInstance", holder);
        register.invoke(map, step);
        Object instance = get.invoke(map, step);
        Set<?> changed = (Set<?>) type.getMethod("getAttributesToUpdate").invoke(map);
        changed.clear();
        instance.getClass().getMethod("setBaseValue", double.class).invoke(instance, 1.25);
        register.invoke(map, step);
        if (instance != get.invoke(map, step) || !changed.contains(instance)
                || (double) type.getMethod("getBaseValue", holder).invoke(map, step) != 1.25) {
            throw new AssertionError("lost a registered attribute or its change notification");
        }
    }

    /** Model culling calls Level directly. A block engine also checks protection before digging. */
    private static void checkLevel(Chunk chunk, Object player, boolean operator) throws ReflectiveOperationException {
        Object level = chunk.getClass().getField("level").get(chunk);
        var loaded = Class.forName("net.minecraft.world.level.Level")
                .getMethod("getChunkIfLoadedImmediately", int.class, int.class);
        if (loaded.invoke(level, chunk.getX(), chunk.getZ()) == null) {
            throw new AssertionError("missing loaded chunk");
        }
        Object server = level.getClass().getMethod("getServer").invoke(level);
        Class<?> position = Class.forName("net.minecraft.core.BlockPos");
        var check = server.getClass().getMethod("isUnderSpawnProtection",
                Class.forName("net.minecraft.server.level.ServerLevel"), position,
                Class.forName("net.minecraft.world.entity.player.Player"));
        var spawn = chunk.getWorld().getSpawnLocation();
        Object at = position.getConstructor(int.class, int.class, int.class)
                .newInstance(spawn.getBlockX(), spawn.getBlockY(), spawn.getBlockZ());
        boolean protect = Bukkit.getSpawnRadius() > 0 && !operator && !Bukkit.getOperators().isEmpty();
        if (server.getClass().getMethod("getRespawnData").invoke(server) == null
                || (boolean) check.invoke(server, level, at, player) != protect) {
            throw new AssertionError("wrong spawn protection");
        }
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
