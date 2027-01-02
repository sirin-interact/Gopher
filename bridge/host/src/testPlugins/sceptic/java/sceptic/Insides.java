package sceptic;

import java.lang.invoke.MethodType;
import java.lang.reflect.Field;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.block.Block;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Mob;
import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemStack;

/** The classes of the official server, through which plugins change things without telling anybody. */
final class Insides {
    private static final String CRAFT = "org.bukkit.craftbukkit.";
    /** The start of these names is how the server finds out what a plugin needs. */
    private static final String INTERNALS = "net/minecraft/";

    private record Wanted(Class<?> type, String name, int arguments) {}

    private static final Map<Wanted, Method[]> METHODS = new ConcurrentHashMap<>();

    private Insides() {}

    private static boolean fits(Class<?>[] types, Object[] arguments) {
        for (int i = 0; i < types.length; i++) {
            if (arguments[i] != null && !MethodType.methodType(types[i]).wrap().returnType().isInstance(arguments[i])) {
                return false;
            }
        }
        return true;
    }

    static Object invoke(Object target, String name, Object... arguments) {
        try {
            boolean isStatic = target instanceof String;
            Class<?> type = isStatic ? Class.forName((String) target) : target.getClass();
            for (Method method : METHODS.computeIfAbsent(new Wanted(type, name, arguments.length), wanted ->
                    java.util.Arrays.stream(type.getMethods()).filter(one -> one.getName().equals(name) && one.getParameterCount() == arguments.length
                            && Modifier.isStatic(one.getModifiers()) == isStatic).toArray(Method[]::new))) {
                if (fits(method.getParameterTypes(), arguments)) {
                    method.setAccessible(true);
                    return method.invoke(isStatic ? null : target, arguments);
                }
            }
            throw new IllegalStateException(type.getName() + " has no " + name + " in " + INTERNALS);
        } catch (InvocationTargetException e) {
            throw e.getCause() instanceof RuntimeException failure ? failure : new IllegalStateException(e.getCause());
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    static Object handle(Object of) {
        return invoke(of, "getHandle");
    }

    static Object official(ItemStack item) {
        return invoke(CRAFT + "inventory.CraftItemStack", "asNMSCopy", item);
    }

    /** The official stack inside one of the API. */
    static Object inside(ItemStack item) {
        try {
            Field handle = Class.forName(CRAFT + "inventory.CraftItemStack").getDeclaredField("handle");
            handle.setAccessible(true);
            return handle.get(item);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    static ItemStack item(Object official) {
        return (ItemStack) invoke(CRAFT + "inventory.CraftItemStack", "asBukkitCopy", official);
    }

    static Object pack(Player player) {
        return invoke(handle(player), "getInventory");
    }

    static ItemStack carried(Player player, int slot) {
        return item(invoke(pack(player), "getItem", slot));
    }

    /** Changes a stack in the hands of its owner. */
    static void resize(Player player, int slot, int count) {
        invoke(invoke(pack(player), "getItem", slot), "setCount", count);
    }

    static void put(Player player, int slot, ItemStack item) {
        invoke(pack(player), "setItem", slot, official(item));
    }

    /** Writes the data of plugins into the stack itself, like libraries for NBT. */
    static void mark(Player player, int slot, String word) {
        Object stack = invoke(pack(player), "getItem", slot);
        if ((boolean) invoke(stack, "isEmpty")) {
            return;
        }
        Object tag = invoke("net.minecraft.nbt.TagParser", "parseCompoundFully", "{word:\"" + word + "\"}");
        Object kind = constant("net.minecraft.core.component.DataComponents", "CUSTOM_DATA");
        invoke(stack, "set", kind, invoke("net.minecraft.world.item.component.CustomData", "of", tag));
    }

    static Object constant(String type, String name) {
        try {
            return Class.forName(type).getField(name).get(null);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    static void setBlock(Block block, org.bukkit.block.data.BlockData data) {
        invoke(handle(block.getWorld()), "setBlock", invoke(block, "getPosition"), invoke(data, "getState"), 3);
    }

    static org.bukkit.block.data.BlockData block(Block block) {
        return (org.bukkit.block.data.BlockData) invoke(invoke(handle(block.getWorld()), "getBlockState", invoke(block, "getPosition")), "asBlockData");
    }

    static void move(Entity entity, double x, double y, double z) {
        invoke(handle(entity), "setPos", x, y, z);
    }

    /** Gives a mob something to do that the core knows nothing of. */
    static void occupy(Mob mob) {
        Object handle = handle(mob);
        try {
            Object goal = Class.forName("net.minecraft.world.entity.ai.goal.RestrictSunGoal").getConstructors()[0].newInstance(handle);
            invoke(handle.getClass().getField("goalSelector").get(handle), "addGoal", 1, goal);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    static List<Object> place(Entity entity) {
        Object handle = handle(entity);
        return List.of(x(handle), invoke(handle, "getY"), invoke(handle, "getZ"));
    }

    static Object x(Object handle) {
        return invoke(handle, "getX");
    }

    static String mode(Player player) {
        try {
            Object handle = handle(player);
            return ((Enum<?>) invoke(handle.getClass().getField("gameMode").get(handle), "getGameModeForPlayer")).name();
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    static Object level(Entity entity) {
        return world(handle(entity));
    }

    static Object world(Object handle) {
        return invoke(invoke(handle, "level"), "getWorld");
    }

    /** The world in which a player may break blocks. */
    static Object workplace(Object handle) {
        try {
            Object mode = handle.getClass().getField("gameMode").get(handle);
            Field level = mode.getClass().getDeclaredField("level");
            level.setAccessible(true);
            return invoke(level.get(mode), "getWorld");
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }
}
