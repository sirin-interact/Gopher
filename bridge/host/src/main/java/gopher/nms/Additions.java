package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.callStatic;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.get;
import static gopher.nms.Official.named;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import com.google.common.collect.Multimap;
import com.google.gson.JsonElement;
import gopher.live.LiveServer;
import gopher.live.player.HostOfflinePlayer;
import it.unimi.dsi.fastutil.shorts.Short2ObjectMap;
import it.unimi.dsi.fastutil.shorts.ShortSet;
import java.lang.invoke.MethodHandle;
import java.lang.reflect.Array;
import java.lang.reflect.RecordComponent;
import java.util.Collections;
import java.util.EnumSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Optional;
import java.util.Properties;
import java.util.UUID;
import java.util.WeakHashMap;
import java.util.function.Consumer;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.OfflinePlayer;
import org.bukkit.Server;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.block.Block;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.EquipmentSlotGroup;

/** Small methods that a real server has on top of the official ones. Most of them are shortcuts. */
public final class Additions {
    /** By the scoreboards of the API. */
    private static final Map<Object, Object> BOARDS = Collections.synchronizedMap(new WeakHashMap<>());
    private static final Class<?> STACK = type("world.item.ItemStack");
    private static final Class<?> PLAYER = type("server.level.ServerPlayer");
    private static final Class<?> LEVEL = type("server.level.ServerLevel");
    private static final MethodHandle WEAR = Official.handle(STACK, "hurtAndBreak", int.class, LEVEL, PLAYER, Consumer.class);
    private static final Class<?> INFO = type("network.protocol.game.ClientboundPlayerInfoUpdatePacket");

    private Additions() {}

    // ---- items ----

    /** Only what a player wears out counts for statistics. */
    public static void wear(Object stack, int amount, Object level, Object wearer, Consumer<?> broken) {
        try {
            WEAR.invoke(stack, amount, level, PLAYER.isInstance(wearer) ? wearer : null, broken);
        } catch (Throwable e) {
            throw Official.rethrow(e);
        }
    }

    public static void wear(Object stack, int amount, Object level, Object wearer, Consumer<?> broken, boolean force) {
        wear(stack, amount, level, wearer, broken);
    }

    public static void item(Object stack, Object kind) {
        boolean direct = Official.field(STACK, "item").getType().isInstance(kind);
        set(stack, "item", direct ? kind : call(kind, "builtInRegistryHolder"));
    }

    public static Object tagOf(Object custom) {
        return get(custom, "tag");
    }

    public static boolean contains(Object custom, String key) {
        return (boolean) call(get(custom, "tag"), "contains", key);
    }

    public static Object ingredientOf(List<?> stacks) {
        // Display stacks may contain empty slots. They cannot be ingredients.
        List<?> items = stacks.stream().filter(stack -> stack != null && !(boolean) call(stack, "isEmpty"))
                .map(stack -> call(stack, "getItem")).distinct().toList();
        return items.isEmpty() ? null : callStatic(type("world.item.crafting.Ingredient"), "of", items.stream());
    }

    public static void reloadRecipes(Object players) {
        Bukkit.getServer().updateRecipes();
    }

    /** Recipes of the game come to the core and to other plugins as recipes of the API. */
    public static void addRecipe(Object manager, Object holder) {
        Class<?> recipes = type("world.item.crafting.Recipe");
        String codec = Official.hasField(recipes, "DIRECT_CODEC") ? "DIRECT_CODEC" : "CODEC";
        JsonElement form = Bridges.toJson(constant(recipes, codec), call(holder, "value"));
        ((LiveServer) Bukkit.getServer()).addRecipe(Constants.keyOfRecipe(holder), form.getAsJsonObject());
    }

    /** A detached map is also used to prepare a batch of recipes before registration. */
    @SuppressWarnings("unchecked")
    public static void addToMap(Object map, Object holder) {
        Map<Object, Object> byKey = (Map<Object, Object>) get(map, "byKey");
        Object id = call(holder, "id");
        if (byKey.containsKey(id)) {
            throw new IllegalStateException("Duplicate recipe " + id);
        }
        Multimap<Object, Object> byType = (Multimap<Object, Object>) get(map, "byType");
        byType.put(call(call(holder, "value"), "getType"), holder);
        byKey.put(id, holder);
    }

    public static boolean removeFromMap(Object map, Object key) {
        Object holder = ((Map<?, ?>) get(map, "byKey")).remove(key);
        if (holder == null) {
            return false;
        }
        ((Multimap<?, ?>) get(map, "byType")).remove(call(call(holder, "value"), "getType"), holder);
        return true;
    }

    public static boolean removeRecipe(Object manager, Object key) {
        return Bukkit.removeRecipe(Bridges.fromOfficialNamespacedKey(call(key, "identifier")));
    }

    public static Object fertilize(Object use) {
        Block block = LevelAccess.block(call(use, "getLevel"), call(use, "getClickedPos"));
        boolean grows = block.applyBoneMeal(Spots.face(call(use, "getClickedFace")));
        if (grows) {
            call(call(use, "getItemInHand"), "shrink", 1);
        }
        return constant(type("world.InteractionResult"), grows ? "SUCCESS" : "PASS");
    }

    // ---- blocks and levels ----

    public static boolean isBlock(Object state, Object block) {
        return call(state, "getBlock") == block;
    }

    public static boolean isFluid(Object state, Object fluid) {
        return call(state, "getType") == fluid;
    }

    public static Material materialOf(Object state) {
        return Constants.ofBlock(call(state, "getBlock"));
    }

    public static Object levelOf(Object access) {
        return LEVEL.isInstance(access) ? access : call(access, "getLevel");
    }

    public static Object stateIfLoaded(Object level, Object position) {
        return LevelAccess.isLoaded(level, position) ? LevelAccess.blockState(level, position) : null;
    }

    public static Object blockIfLoaded(Object level, Object position) {
        Object state = stateIfLoaded(level, position);
        return state == null ? null : call(state, "getBlock");
    }

    public static Object fluidIfLoaded(Object level, Object position) {
        return LevelAccess.isLoaded(level, position) ? LevelAccess.fluidState(level, position) : null;
    }

    public static Object chunkIfLoaded(Object level, Object position) {
        return LevelChunks.loadedIn(level, (int) call(position, "getX") >> 4, (int) call(position, "getZ") >> 4);
    }

    public static Server server(Object level) {
        return Bukkit.getServer();
    }

    /** The settings of server.properties with other values. The options of the command line change none of them here. */
    public static Object reload(Object settings, Object registries, Properties values, Object options) {
        return call(settings, "reload", registries, values);
    }

    public static void nothing(Object self, boolean answer) {}

    // ---- entities ----

    public static float yaw(Object entity) {
        return (float) call(entity, "getYRot");
    }

    public static void push(Object entity, double x, double y, double z, Object pusher) {
        call(entity, "push", x, y, z);
    }

    public static void enter(Object player, Object level) {
        if (level != null) {
            call(player, "setServerLevel", level);
        }
    }

    // ---- packets ----

    public static void blocks(Object packet, Object section, ShortSet places, Object states) {
        set(packet, "sectionPos", section);
        set(packet, "positions", places.toShortArray());
        set(packet, "states", states);
    }

    public static void blocks(Object packet, Object section, Short2ObjectMap<?> states) {
        Object[] all = (Object[]) Array.newInstance(type("world.level.block.state.BlockState"), states.size());
        short[] places = new short[all.length];
        int i = 0;
        for (Short2ObjectMap.Entry<?> entry : states.short2ObjectEntrySet()) {
            places[i] = entry.getShortKey();
            all[i++] = entry.getValue();
        }
        set(packet, "sectionPos", section);
        set(packet, "positions", places);
        set(packet, "states", all);
    }

    @SuppressWarnings("unchecked")
    public static Object listed(UUID player, boolean listed) {
        return info(EnumSet.of(action("UPDATE_LISTED")), entry(player, null, listed));
    }

    public static Object beginning(Object player, boolean listed) {
        Object packet = callStatic(INFO, "createPlayerInitializing", List.of(player));
        Object known = ((List<?>) call(packet, "entries")).getFirst();
        return info((EnumSet<?>) call(packet, "actions"), entry((UUID) call(known, "profileId"), known, listed));
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private static Enum action(String name) {
        return Enum.valueOf((Class) named(INFO.getName() + "$Action"), name);
    }

    private static Object info(EnumSet<?> actions, Object entry) {
        return create(INFO, actions, List.of(entry));
    }

    /** Like another entry, or an empty one, except for whether it is in the list. */
    private static Object entry(UUID player, Object known, boolean listed) {
        Class<?> entry = named(INFO.getName() + "$Entry");
        RecordComponent[] parts = entry.getRecordComponents();
        Object[] values = new Object[parts.length];
        for (int i = 0; i < values.length; i++) {
            Class<?> kind = parts[i].getType();
            values[i] = switch (parts[i].getName()) {
                case "profileId" -> player;
                case "listed" -> listed;
                case String name when known != null -> call(known, name);
                case String name when kind == int.class -> 0;
                case String name when kind == boolean.class -> false;
                default -> null;
            };
        }
        return create(entry, values);
    }

    // ---- constants ----

    public static EquipmentSlot slot(Object official) {
        return Bridges.fromOfficialSlot(official);
    }

    public static EquipmentSlot hand(Object official) {
        return official.toString().equals("OFF_HAND") ? EquipmentSlot.OFF_HAND : EquipmentSlot.HAND;
    }

    public static Object hand(EquipmentSlot slot) {
        return constant(type("world.InteractionHand"), switch (slot) {
            case HAND -> "MAIN_HAND";
            case OFF_HAND -> "OFF_HAND";
            default -> throw new IllegalArgumentException(slot + " is no hand");
        });
    }

    /** Model engines request the attribute again when restoring a saved entity. Keep any existing base and modifiers. */
    public static void registerAttribute(Object map, Object holder) {
        if ((boolean) call(map, "hasAttribute", holder)) {
            return;
        }
        @SuppressWarnings("unchecked")
        Map<Object, Object> instances = (Map<Object, Object>) get(map, "attributes");
        Consumer<Object> changed = instance -> call(map, "onAttributeModified", instance);
        Object instance = create(type("world.entity.ai.attributes.AttributeInstance"), holder, changed);
        instances.put(holder, instance);
        changed.accept(instance);
    }

    public static Object modifier(AttributeModifier modifier) {
        String operation = switch (modifier.getOperation()) {
            case ADD_NUMBER -> "ADD_VALUE";
            case ADD_SCALAR -> "ADD_MULTIPLIED_BASE";
            case MULTIPLY_SCALAR_1 -> "ADD_MULTIPLIED_TOTAL";
        };
        Class<?> official = type("world.entity.ai.attributes.AttributeModifier");
        return create(official, Bridges.toOfficial(modifier.getKey()), modifier.getAmount(),
                constant(named(official.getName() + "$Operation"), operation));
    }

    public static AttributeModifier modifier(Object official) {
        AttributeModifier.Operation operation = switch (call(official, "operation").toString().toUpperCase(Locale.ROOT)) {
            case "ADD_VALUE" -> AttributeModifier.Operation.ADD_NUMBER;
            case "ADD_MULTIPLIED_BASE" -> AttributeModifier.Operation.ADD_SCALAR;
            default -> AttributeModifier.Operation.MULTIPLY_SCALAR_1;
        };
        NamespacedKey key = Bridges.fromOfficialNamespacedKey(call(official, "id"));
        return new AttributeModifier(key, (double) call(official, "amount"), operation, EquipmentSlotGroup.ANY);
    }

    // ---- players ----

    /** Somebody who has been here, or null. */
    public static Object known(Object resolver, String name) {
        OfflinePlayer player = Bukkit.getOfflinePlayerIfCached(name);
        return player == null || player.getName() == null ? null
                : create(type("server.players.NameAndId"), player.getUniqueId(), player.getName());
    }

    public static Optional<Object> find(Object resolver, String name) {
        return Optional.ofNullable(known(resolver, name));
    }

    public static Optional<Object> find(Object resolver, UUID id) {
        return Optional.ofNullable(known(id));
    }

    private static Object known(UUID id) {
        OfflinePlayer player = Bukkit.getOfflinePlayer(id);
        return player.getName() == null ? null : create(type("server.players.NameAndId"), id, player.getName());
    }

    /** Plugins make somebody up for accounts that belong to no player. */
    public static void describe(Object offline, Object server, Object who) {
        ((HostOfflinePlayer) offline).describe((UUID) call(who, "id"), (String) call(who, "name"));
    }

    /** Teams of plugins that only exist in their packets. Plugins look there for those that they have made before. */
    public static Object board(Object scoreboard) {
        return BOARDS.computeIfAbsent(scoreboard, ignored -> create(type("world.scores.Scoreboard")));
    }

    // ---- threads ----

    public static boolean stopping(Object server) {
        return Bukkit.isStopping();
    }

    public static boolean isServerThread() {
        return Bukkit.isPrimaryThread();
    }

    public static boolean isServerThread(Object what) {
        return Bukkit.isPrimaryThread();
    }

    public static boolean isServerThread(Object level, Object place) {
        return Bukkit.isPrimaryThread();
    }

    public static boolean isServerThread(Object level, int x, int z) {
        return Bukkit.isPrimaryThread();
    }

    public static boolean isServerThread(Object level, double x, double z) {
        return Bukkit.isPrimaryThread();
    }
}
