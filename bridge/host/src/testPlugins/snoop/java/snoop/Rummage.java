package snoop;

import java.lang.invoke.MethodType;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.util.List;
import java.util.function.Consumer;
import net.kyori.adventure.text.format.NamedTextColor;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.attribute.Attribute;
import org.bukkit.block.Block;
import org.bukkit.block.Container;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemStack;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;

/** Uses one of everything that plugins look for behind the API. Every version of the game has it under the same names. */
final class Rummage {
    private static final String CRAFT = "org.bukkit.craftbukkit.";

    private final Player player;
    private final Consumer<String> complaints;

    Rummage(Player player, Consumer<String> complaints) {
        this.player = player;
        this.complaints = complaints;
    }

    private static boolean fits(Class<?>[] types, Object[] arguments) {
        boolean fits = types.length == arguments.length;
        for (int i = 0; fits && i < types.length; i++) {
            fits = arguments[i] == null || MethodType.methodType(types[i]).wrap().returnType().isInstance(arguments[i]);
        }
        return fits;
    }

    static Object invoke(Object target, String name, Object... arguments) throws ReflectiveOperationException {
        boolean isStatic = target instanceof String;
        Class<?> type = isStatic ? Class.forName((String) target) : target.getClass();
        for (Method method : type.getMethods()) {
            if (method.getName().equals(name) && Modifier.isStatic(method.getModifiers()) == isStatic
                    && fits(method.getParameterTypes(), arguments)) {
                method.setAccessible(true);
                return method.invoke(isStatic ? null : target, arguments);
            }
        }
        throw new NoSuchMethodException(type.getName() + '.' + name);
    }

    private void expect(String what, Object expected, Object found) {
        if (!expected.equals(found)) {
            complaints.accept(what + " is " + found + ", not " + expected);
        }
    }

    private void expectText(String what, String part, Object found) {
        if (!String.valueOf(found).contains(part)) {
            complaints.accept(what + " is " + found + " without " + part);
        }
    }

    /** Leaves gold in the chest, which the caller finds there later. */
    void run(Block chest) throws ReflectiveOperationException {
        blocks(chest);
        constants();
        texts();
        people();
    }

    private void blocks(Block chest) throws ReflectiveOperationException {
        chest.setType(Material.CHEST);
        ((Container) chest.getState()).getInventory().addItem(new ItemStack(Material.DIAMOND, 2));
        Object level = invoke(chest.getWorld(), "getHandle");
        Object position = invoke(chest, "getPosition");
        Object state = invoke(level, "getBlockState", position);
        expectText("The block", "chest", state);
        expect("The lack of a fluid", true, invoke(invoke(level, "getFluidState", position), "isEmpty"));
        expect("The chunk of the block", true, invoke(level, "isLoaded", position));
        Object registries = invoke(CRAFT + "CraftRegistry", "getMinecraftRegistry");
        Object tile = invoke(level, "getBlockEntity", position);
        expectText("The content", "minecraft:diamond", invoke(tile, "saveWithoutMetadata", registries));
        invoke(tile, "setItem", 5, invoke(CRAFT + "inventory.CraftItemStack", "asNMSCopy", new ItemStack(Material.GOLD_INGOT, 3)));
        Block above = chest.getRelative(0, 2, 0);
        invoke(level, "setBlock", invoke(above, "getPosition"), state, 3);
        expect("The block above", Material.CHEST, above.getType());
        invoke(level, "destroyBlock", invoke(above, "getPosition"), false, null, 1);
        expect("The block above", Material.AIR, above.getType());
        invoke(level, "levelEvent", null, 2001, position, 1);
    }

    private void constants() throws ReflectiveOperationException {
        String numbers = CRAFT + "util.CraftMagicNumbers";
        expect("The material", Material.STONE, invoke(numbers, "getMaterial", invoke(numbers, "getItem", Material.STONE)));
        expect("The material", Material.STONE, invoke(numbers, "getMaterial", invoke(numbers, "getBlock", Material.STONE)));
        String attributes = CRAFT + "attribute.CraftAttribute";
        expect("The attribute", Attribute.MAX_HEALTH, invoke(attributes, "minecraftHolderToBukkit",
                invoke(attributes, "bukkitToMinecraftHolder", Attribute.MAX_HEALTH)));
        String enchantments = CRAFT + "enchantments.CraftEnchantment";
        expect("The enchantment", Enchantment.SHARPNESS, invoke(enchantments, "minecraftHolderToBukkit",
                invoke(enchantments, "bukkitToMinecraftHolder", Enchantment.SHARPNESS)));
        PotionEffect speed = new PotionEffect(PotionEffectType.SPEED, 100, 1);
        String potions = CRAFT + "potion.CraftPotionUtil";
        expect("The effect", speed, invoke(potions, "toBukkit", invoke(potions, "fromBukkit", speed)));
        NamespacedKey key = new NamespacedKey("snoop", "key");
        String keys = CRAFT + "util.CraftNamespacedKey";
        expect("The key", key, invoke(keys, "fromMinecraft", invoke(keys, "toMinecraft", key)));
        ItemStack sword = new ItemStack(Material.DIAMOND_SWORD);
        sword.addEnchantment(Enchantment.SHARPNESS, 3);
        sword.editMeta(meta -> meta.getPersistentDataContainer().set(key, PersistentDataType.INTEGER, 7));
        String stacks = CRAFT + "inventory.CraftItemStack";
        expect("The sword", sword, invoke(stacks, "asBukkitCopy", invoke(stacks, "asNMSCopy", sword)));
    }

    private void texts() throws ReflectiveOperationException {
        String messages = CRAFT + "util.CraftChatMessage";
        Object[] lines = (Object[]) invoke(messages, "fromString", "\u00a7aHello\nworld");
        expect("The number of lines", 2, lines.length);
        expect("The number of texts", 1, ((Object[]) invoke(messages, "fromString", "\u00a7aHello\nworld", true)).length);
        expectText("The text", "Hello", invoke(messages, "fromComponent", lines[0]));
        expectText("The text", "Hello", invoke(messages, "toJSON", invoke(messages, "fromJSON", "{\"text\":\"Hello\"}")));
        expectText("The colour", "red", invoke("io.papermc.paper.adventure.PaperAdventure", "asVanilla", NamedTextColor.RED)
                .toString().toLowerCase(java.util.Locale.ROOT).replace("\u00a7c", "red"));
    }

    private void people() throws ReflectiveOperationException {
        Object handle = invoke(player, "getHandle");
        Object list = invoke(player.getServer(), "getHandle");
        expect("The player", handle, invoke(list, "getPlayerByName", player.getName()));
        expect("The player", handle, invoke(list, "getPlayer", player.getUniqueId()));
        expect("The player", true, ((List<?>) invoke(list, "getPlayers")).contains(handle));
        invoke(list, "getPlayerAdvancements", handle);
        invoke(list, "getPlayerStats", handle);
        player.getInventory().setItemInMainHand(new ItemStack(Material.STICK, 4));
        expectText("The hand", "4 minecraft:stick", invoke(handle, "getMainHandItem"));
        expect("The name", player.getName(), invoke(invoke(player, "getProfile"), "name"));
        Object source = invoke(CRAFT + "command.VanillaCommandWrapper", "getListener", player);
        expect("Whoever runs a command", player, invoke(source, "getBukkitSender"));
        expect("The entity", player, invoke(handle, "getBukkitEntity"));
        invoke(invoke(handle, "getEntityData"), "getNonDefaultValues");
    }
}
