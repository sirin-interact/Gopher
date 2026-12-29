package stranger;

import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.List;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Player;
import org.bukkit.entity.SpawnCategory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.java.JavaPlugin;

/** Looks around as widely used plugins do that link to nothing but the API. */
public final class StrangerPlugin extends JavaPlugin {
    private static final String CRAFT = Bukkit.getServer().getClass().getPackage().getName();

    private interface Check {
        Object run() throws ReflectiveOperationException;
    }

    private void check(String what, Check check) {
        Object found;
        try {
            found = check.run();
        } catch (ReflectiveOperationException | RuntimeException | LinkageError e) {
            getSLF4JLogger().warn("CHECK {} failed", what, e);
            return;
        }
        getSLF4JLogger().info("CHECK {}={}", what, found);
    }

    private static Class<?> inside(String place, String name) throws ClassNotFoundException {
        return Class.forName(place + "." + name);
    }

    private static Object call(Class<?> type, String name, Class<?> parameter, Object argument) throws ReflectiveOperationException {
        Method method = type.getMethod(name, parameter);
        return method.invoke(null, argument);
    }

    @Override
    public void onEnable() {
        check("paper", () -> Class.forName("com.destroystokyo.paper.VersionHistoryManager$VersionData") != null);
        check("official", () -> inside("net.minecraft.world.item", "ItemStack") != null);
        check("registries", () -> inside(CRAFT, "CraftRegistry").getMethod("getMinecraftRegistry").invoke(null) != null);
        check("meta", () -> {
            Class<?> type = inside(CRAFT, "inventory.CraftMetaItem");
            Field name = type.getDeclaredField("displayName");
            Field lore = type.getDeclaredField("lore");
            return type.isInstance(new ItemStack(Material.STONE).getItemMeta()) + " " + lore.getType().equals(List.class)
                    + " " + name.getType().getSimpleName();
        });
        check("type", () -> {
            Class<?> types = inside(CRAFT, "entity.CraftEntityType");
            Object cow = call(types, "bukkitToMinecraft", EntityType.class, EntityType.COW);
            Class<?> official = inside("net.minecraft.world.entity", "EntityType");
            Object category = official.getMethod("getCategory").invoke(cow);
            return call(types, "minecraftToBukkit", official, cow) + " " + call(inside(CRAFT, "util.CraftSpawnCategory"),
                    "toBukkit", inside("net.minecraft.world.entity", "MobCategory"), category);
        });
        check("permission", () -> {
            getServer().getPluginManager().recalculatePermissionDefaults(null);
            return "none";
        });
        check("limits", () -> call(inside(CRAFT, "util.CraftSpawnCategory"), "isValidForLimits", SpawnCategory.class, SpawnCategory.MISC));
        check("ansi", () -> inside("net.kyori.adventure.text.serializer.ansi", "ANSIComponentSerializer").getMethod("ansi").invoke(null) != null);
        check("asm", () -> inside("org.objectweb.asm", "ClassReader") != null && inside("org.objectweb.asm.commons", "Remapper") != null);
        check("configurate", () -> inside("org.spongepowered.configurate.yaml", "YamlConfigurationLoader").getMethod("builder").invoke(null) != null);
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        Location at = ((Player) sender).getLocation().add(3, 0, 0);
        Cow cow = at.getWorld().spawn(at, Cow.class, one -> one.setAI(false));
        String saved = cow.createSnapshot().getAsString();
        check("waits", () -> cow.createSnapshot().createEntity(at.getWorld()).isValid());
        cow.remove();
        Entity back = Bukkit.getEntityFactory().createEntitySnapshot(saved).createEntity(at);
        check("back", () -> back.getType() + " " + back.isValid() + " " + back.getUniqueId().equals(cow.getUniqueId()));
        return true;
    }
}
