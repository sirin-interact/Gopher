package stranger;

import com.mojang.brigadier.CommandDispatcher;
import com.mojang.brigadier.builder.LiteralArgumentBuilder;
import io.papermc.paper.world.damagesource.CombatEntry;
import io.papermc.paper.world.damagesource.CombatTracker;
import io.papermc.paper.world.damagesource.FallLocationType;
import java.io.File;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.function.Consumer;
import org.bukkit.Bukkit;
import org.bukkit.FeatureFlag;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.attribute.Attribute;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.damage.DamageSource;
import org.bukkit.damage.DamageType;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Item;
import org.bukkit.entity.Player;
import org.bukkit.entity.SpawnCategory;
import org.bukkit.help.HelpTopic;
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
        check("head", () -> new ItemStack(Material.PLAYER_HEAD).getItemMeta().getClass().getDeclaredField("profile").getName());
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
        check("folders", () -> (getDataFolder().getPath() + " " + Bukkit.getPluginsFolder() + " " + Bukkit.getWorldContainer() + " "
                + Bukkit.getWorlds().getFirst().getWorldFolder().getPath().startsWith("./world".replace('/', File.separatorChar))).replace('\\', '/'));
        check("help", () -> {
            Object topic = inside(CRAFT, "help.CustomHelpTopic").getConstructor(String.class, String.class, String.class, String.class)
                    .newInstance("Deep", "short", "long", "");
            return inside(CRAFT, "help.SimpleHelpMap").isInstance(Bukkit.getHelpMap()) + " " + ((HelpTopic) topic).getFullText(Bukkit.getConsoleSender())
                    .replace('\n', '/');
        });
        check("commands", () -> {
            Object official = Bukkit.getServer().getClass().getMethod("getServer").invoke(Bukkit.getServer());
            Object commands = official.getClass().getMethod("getCommands").invoke(official);
            boolean newer = Arrays.stream(commands.getClass().getMethods()).noneMatch(method -> method.getName().equals("getDispatcher"));
            @SuppressWarnings("unchecked")
            CommandDispatcher<Object> dispatcher = (CommandDispatcher<Object>) (newer
                    ? commands.getClass().getField("upstreamDispatcher").get(commands)
                    : commands.getClass().getMethod("getDispatcher").invoke(commands));
            dispatcher.register(LiteralArgumentBuilder.literal("deep").executes(context -> {
                check("deep", () -> ((CommandSender) context.getSource().getClass().getMethod("getBukkitSender")
                        .invoke(context.getSource())).getName());
                return 1;
            }));
            return "taken";
        });
        check("limits", () -> call(inside(CRAFT, "util.CraftSpawnCategory"), "isValidForLimits", SpawnCategory.class, SpawnCategory.MISC));
        check("ansi", () -> inside("net.kyori.adventure.text.serializer.ansi", "ANSIComponentSerializer").getMethod("ansi").invoke(null) != null);
        check("asm", () -> inside("org.objectweb.asm", "ClassReader") != null && inside("org.objectweb.asm.commons", "Remapper") != null);
        check("configurate", () -> inside("org.spongepowered.configurate.yaml", "YamlConfigurationLoader").getMethod("builder").invoke(null) != null);
    }

    /** Puts an attribute into the official map, which no method of the API knows about. */
    @SuppressWarnings("unchecked")
    private static void grow(Object official, Attribute attribute) throws ReflectiveOperationException {
        Object holder = call(inside(CRAFT, "attribute.CraftAttribute"), "bukkitToMinecraftHolder", Attribute.class, attribute);
        Class<?> type = inside("net.minecraft.world.entity.ai.attributes", "AttributeInstance");
        Object instance = type.getConstructors()[0].newInstance(holder, (Consumer<Object>) changed -> {});
        Object map = official.getClass().getMethod("getAttributes").invoke(official);
        Field all = map.getClass().getDeclaredField("attributes");
        all.setAccessible(true);
        ((Map<Object, Object>) all.get(map)).put(holder, instance);
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        Location at = ((Player) sender).getLocation().add(3, 0, 0);
        Cow cow = at.getWorld().spawn(at, Cow.class, one -> one.setAI(false));
        String saved = cow.createSnapshot().getAsString();
        check("waits", () -> cow.createSnapshot().createEntity(at.getWorld()).isValid());
        check("attribute", () -> {
            cow.registerAttribute(Attribute.LUCK);
            cow.getAttribute(Attribute.LUCK).setBaseValue(3);
            Object official = cow.getClass().getMethod("getHandle").invoke(cow);
            grow(official, Attribute.FLYING_SPEED);
            return cow.getAttribute(Attribute.LUCK).getValue() + " " + (cow.getAttribute(Attribute.FLYING_SPEED) != null);
        });
        check("creature", () -> {
            Class<?> creature = inside(CRAFT, "entity.CraftCreature");
            return creature.isInstance(cow) + " " + creature.getSuperclass().getSimpleName() + " "
                    + creature.getMethod("getHandle").invoke(cow).getClass().getSimpleName();
        });
        check("hurt", () -> {
            Object official = cow.getClass().getMethod("getHandle").invoke(cow);
            Object sources = official.getClass().getMethod("damageSources").invoke(official);
            Object source = sources.getClass().getMethod("generic").invoke(sources);
            Object done = official.getClass().getMethod("hurtOrSimulate", source.getClass(), float.class).invoke(official, source, 4f);
            return done + " " + cow.getHealth();
        });
        check("fight", () -> {
            CombatTracker fight = cow.getCombatTracker();
            CombatEntry first = fight.getCombatEntries().getFirst();
            String found = first.getDamage() + " " + first.getDamageSource().getDamageType().getKey().getKey() + " " + fight.isTakingDamage()
                    + " " + fight.isInCombat();
            fight.addCombatEntry(CombatEntry.combatEntry(DamageSource.builder(DamageType.FALL).build(), 3, FallLocationType.GENERIC, 9));
            found += " " + fight.getCombatEntries().size() + " " + fight.computeMostSignificantFall().getFallDistance();
            fight.resetCombatState();
            return found + " " + fight.getCombatEntries().size();
        });
        check("item", () -> {
            Item item = (Item) at.getWorld().spawnEntity(at, EntityType.ITEM);
            String found = item.getItemStack().getType() + " " + item.getPickupDelay();
            item.remove();
            return found;
        });
        check("features", () -> {
            Object official = Bukkit.getServer().getClass().getMethod("getServer").invoke(Bukkit.getServer());
            Object data = official.getClass().getMethod("getWorldData").invoke(official);
            Class<?> flags = inside("net.minecraft.world.flag", "FeatureFlagSet");
            return ((Set<?>) call(inside("io.papermc.paper.world.flag", "PaperFeatureFlagProviderImpl"), "fromNms", flags,
                    data.getClass().getMethod("enabledFeatures").invoke(data))).contains(FeatureFlag.VANILLA);
        });
        check("lookup", () -> {
            Object level = at.getWorld().getClass().getMethod("getHandle").invoke(at.getWorld());
            Object entities = level.getClass().getMethod("moonrise$getEntityLookup").invoke(level);
            Object found = entities.getClass().getMethod("get", int.class).invoke(entities, cow.getEntityId());
            return found.getClass().getSimpleName() + " " + inside(CRAFT, "entity.CraftEntity").getMethod("getUniqueId").invoke(cow).equals(cow.getUniqueId());
        });
        check("save", () -> {
            Object level = at.getWorld().getClass().getMethod("getHandle").invoke(at.getWorld());
            level.getClass().getMethod("save", inside("net.minecraft.util", "ProgressListener"), boolean.class, boolean.class)
                    .invoke(level, null, true, false);
            return "done";
        });
        cow.remove();
        Entity back = Bukkit.getEntityFactory().createEntitySnapshot(saved).createEntity(at);
        check("back", () -> back.getType() + " " + back.isValid() + " " + back.getUniqueId().equals(cow.getUniqueId()));
        return true;
    }
}
