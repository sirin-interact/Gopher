package gopher.nms;

import gopher.live.Live;
import gopher.live.entity.HostEntity;
import gopher.live.inventory.HostView;
import gopher.live.player.HostPlayer;
import gopher.live.world.HostBorder;
import gopher.live.world.HostWorld;
import gopher.value.item.HostStack;
import gopher.value.persistent.DataContainer;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.reflect.Field;
import java.lang.reflect.Modifier;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.Queue;
import java.util.Set;
import java.util.UUID;
import java.util.stream.Stream;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Server;
import org.bukkit.World;
import org.bukkit.WorldBorder;
import org.bukkit.attribute.Attribute;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.block.Skull;
import org.bukkit.command.CommandMap;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.inventory.meta.SkullMeta;

/** What the getHandle methods of the CraftBukkit classes and their counterparts in the official classes return. */
public final class Handles {
    private static final StackWalker CALLERS = StackWalker.getInstance(StackWalker.Option.RETAIN_CLASS_REFERENCE);

    private static final int NEVER = -1;
    /** Whether an official object is taking over what the core says. Only the server thread uses it. */
    private static boolean following;

    private Handles() {}

    public static Object server(Object server) {
        return Internals.hollow().server();
    }

    public static Object anyServer() {
        return Internals.hollow().server();
    }

    /** Engines read the original tag files to see which block tags contain other tags. */
    public static synchronized Object packs(Object server) {
        Object packs = Official.get(server, "packRepository");
        if (packs == null) {
            packs = Official.callStatic(Official.type("server.packs.repository.ServerPacksSource"), "createVanillaTrustedRepository");
            Official.call(packs, "reload");
            Official.call(packs, "setSelected", List.of("vanilla"));
            Official.set(server, "packRepository", packs);
        }
        return packs;
    }

    public static Object commands(Object server) {
        return Internals.hollow().commands();
    }

    public static void perform(Object commands, Object source, String line) {
        Bukkit.dispatchCommand((CommandSender) Official.call(source, "getBukkitSender"), line.startsWith("/") ? line.substring(1) : line);
    }

    public static Object overworld(Object server) {
        return level(Bukkit.getWorlds().getFirst());
    }

    public static Iterable<Object> levels(Object server) {
        return Bukkit.getWorlds().stream().map(Handles::level).toList();
    }

    /** Null when there is no such dimension. */
    public static Object levelOf(Object server, Object key) {
        return Bukkit.getWorlds().stream().map(Handles::level).filter(level -> Official.call(level, "dimension") == key)
                .findFirst().orElse(null);
    }

    public static Object playerList(Object server) {
        return Official.get(Internals.hollow().server(), "playerList");
    }

    public static CommandMap commandMap(Object server) {
        return ((Server) server).getCommandMap();
    }

    /** Generated accessors can read CraftEntity.entity without ever calling getHandle. */
    public static void attachEntity(HostEntity host, Object entity) {
        Official.set(host, "entity", entity);
    }

    public static Object player(Object player) {
        HostPlayer host = (HostPlayer) player;
        Object known = host.official();
        Object handle = known == null || !host.isGone() && Hollow.isEarly(known) ? Internals.hollow().playerOf(host) : known;
        if (Bukkit.isPrimaryThread() && !host.isGone() && (!Integer.valueOf(Live.tick()).equals(EntityAccess.get(handle, "refreshed"))
                || EntityAccess.get(handle, "level") != level(host.getWorld()))) {
            EntityAccess.set(handle, "refreshed", Live.tick());
            follow(() -> PlayerAccess.refresh(handle, host));
        }
        return handle;
    }

    /** Classes of plugins may do something of their own when their object follows the core, but that is no news for it. */
    private static void follow(Runnable refresh) {
        boolean outer = following;
        following = true;
        try {
            refresh.run();
        } finally {
            following = outer;
        }
    }

    /** Tells the core what a plugin has changed in the official object. */
    public static void settle(HostEntity host) {
        if (!following) {
            EntityAccess.settle(host);
        }
    }

    /** The official object has to follow the core again, at once when a plugin may hold it. */
    public static void outdated(HostEntity host) {
        if (following) {
            return;
        }
        Object handle = host.official();
        if (handle == null) { // the change has sent it to another world
            return;
        }
        boolean isHeld = Integer.valueOf(Live.tick()).equals(EntityAccess.get(handle, "refreshed"));
        EntityAccess.set(handle, "refreshed", NEVER);
        if (isHeld && Live.onServerThread()) {
            entity(host);
        }
    }

    /**
     * Whoever goes to another world gets a new official object there, as on a real server. The goals and the navigation of the old one
     * were made for the former world and would keep it in memory. Nobody could make the class of a plugin again, so that one goes along.
     */
    public static boolean moved(HostEntity host) {
        Object handle = host.official();
        if (Newcomers.isOwn(handle)) {
            EntityAccess.set(handle, "level", level(host.getWorld()));
            outdated(host);
            return true;
        }
        EntityAccess.forget(host);
        MobMinds.leave(handle);
        LevelEntities.removed(handle, false);
        Newcomers.farewell(handle, "CHANGED_DIMENSION");
        host.official(null);
        return false;
    }

    /** Plugins can read from what is behind an entity that is no player. Where it is and how it looks they can change, too. */
    public static Object entity(Object entity) {
        if (entity instanceof HostPlayer) {
            return player(entity);
        }
        HostEntity host = (HostEntity) entity;
        Object handle = Internals.hollow().entityOf(host);
        if (host.isGone() && (boolean) EntityAccess.get(handle, "valid")) {
            Newcomers.farewell(handle, "DISCARDED");
        }
        if (Bukkit.isPrimaryThread() && !host.isGone() && !Integer.valueOf(Live.tick()).equals(EntityAccess.get(handle, "refreshed"))) {
            EntityAccess.set(handle, "refreshed", Live.tick());
            follow(() -> EntityAccess.refresh(handle, host));
        }
        return handle;
    }

    public static Object entityBehind(Object server, Object official) {
        return official == null ? null : entityOf(official);
    }

    /** Runs work on the server thread like the official server: at once when this is it, otherwise in the next tick. */
    @SuppressWarnings("unchecked")
    public static void execute(Object server, Runnable work) {
        if (Bukkit.isPrimaryThread()) {
            work.run();
        } else {
            ((Queue<Runnable>) Official.get(server, "processQueue")).add(work);
        }
    }

    /** What the official server knows of somebody who runs a command. */
    public static Object commandSource(CommandSender sender) {
        Entity self = sender instanceof Entity entity ? entity : null;
        return Sources.of(sender, self, self == null ? null : self.getLocation());
    }

    public static void nothing(Object self) {}

    public static void nothing(Object self, String about) {}

    public static void nothing(Object self, String about, Runnable work) {}

    public static boolean never(Object self) {
        return false;
    }

    public static Object same(Object value) {
        return value;
    }

    /** Players in the game are kicked by the core. Whoever still logs in is told by the official code. */
    public static void disconnect(Object listener, Object details) {
        if (Official.hasField(listener.getClass(), "player") && Official.get(listener, "player") != null) {
            Player player = (Player) entityOf(Official.get(listener, "player"));
            Component reason = Bridges.fromOfficialText(Official.call(details, "reason"));
            Live.nextTick(() -> player.kick(reason));
        } else {
            Official.call(listener, Grafts.REPLACED + "disconnect", details);
        }
    }

    public static Collection<String> playerNames(Object source) {
        return Bukkit.getOnlinePlayers().stream().map(Player::getName).toList();
    }

    public static Collection<String> noNames(Object source) {
        return List.of();
    }

    public static Stream<Object> noKeys(Object source) {
        return Stream.of();
    }

    public static Object validation(Object source, Object holder, Object parameters) {
        Object context = Official.callStatic(Official.type("commands.ParseContext"), "of", source);
        return Official.call(context, "getOrCreateValidationWrapper", holder, parameters);
    }

    public static Object registries() {
        return Internals.hollow().data().access;
    }

    public static void runCommand(Object listener, String line) {
        ((Player) entityOf(Official.get(listener, "player"))).performCommand(line.startsWith("/") ? line.substring(1) : line);
    }

    /** Lets a player say something. Signatures are of no use here. */
    public static void chat(Object listener, String text, Object message, boolean async) {
        Player player = (Player) entityOf(Official.get(listener, "player"));
        if (Bukkit.isPrimaryThread()) {
            player.chat(text);
        } else {
            Live.nextTick(() -> player.chat(text));
        }
    }

    public static Object dataOf(Object entity) {
        return ((org.bukkit.entity.Entity) entity).getPersistentDataContainer();
    }

    public static Object dataTag(Object container) {
        return Bridges.toTag(((DataContainer) container).toNbt());
    }

    @SuppressWarnings("unchecked")
    public static Map<String, Object> dataEntries(Object container) {
        return new DataEntries((DataContainer) container, (Map<String, Object>) Official.get(dataTag(container), "tags"));
    }

    public static void putData(Object container, String key, Object tag) {
        DataContainer data = (DataContainer) container;
        data.replaceAll(data.toNbt().with(key, Tags.fromTag(tag)));
    }

    public static void putData(Object container, Object tag) {
        ((DataContainer) container).putAll(Bridges.fromTag(tag));
    }

    /** Paper lets the caller choose whether plugins hear of these. Nobody would, because the entity is not in the core. */
    public static void sitInPose(Object animal, boolean sits, boolean announced) {
        Official.call(animal, "setInSittingPose", sits);
    }

    public static void sit(Object fox, boolean sits, boolean announced) {
        Official.call(fox, "setSitting", sits);
    }

    public static void useItem(Object living, Object hand, boolean again) {
        Official.call(living, "startUsingItem", hand);
    }

    public static Object blockState(Object state) {
        return Bridges.toOfficial(((BlockState) state).getBlockData());
    }

    public static Object position(Object block) {
        Block at = (Block) block;
        return Official.create(Official.type("core.BlockPos"), at.getX(), at.getY(), at.getZ());
    }

    public static Object craftWorld(Object block) {
        return ((Block) block).getWorld();
    }

    public static Object levelAt(Object block) {
        return level(((Block) block).getWorld());
    }

    public static Object level(Object world) {
        return Internals.hollow().levels().of((World) world);
    }

    public static void attachBorder(Object border, Object world) {
        ((HostBorder) border).attach((HostWorld) world);
    }

    public static WorldBorder borderOf(Object world) {
        Object override = Official.get(world, "worldBorder");
        return override instanceof WorldBorder border ? border : ((HostWorld) world).originalBorder();
    }

    public static Object worldOf(Object level) {
        return Official.get(level, "bukkitWorld");
    }

    public static List<Object> playersIn(Object level) {
        return Internals.hollow().levels().players((World) worldOf(level));
    }

    public static List<Object> players(Object playerList) {
        return Bukkit.getOnlinePlayers().stream().map(Handles::player).toList();
    }

    public static int playerCount(Object playerList) {
        return Bukkit.getOnlinePlayers().size();
    }

    public static Object playerById(Object playerList, UUID id) {
        Player player = Bukkit.getPlayer(id);
        return player == null ? null : player(player);
    }

    public static Object playerByName(Object playerList, String name) {
        Player player = Bukkit.getPlayerExact(name);
        return player == null ? null : player(player);
    }

    public static Object statistics(Object players, Object player) {
        return Internals.hollow().emptyStatistics();
    }

    public static Object advancements(Object players, Object player) {
        return Hollow.emptyAdvancements();
    }

    /** Makes the next look for changes find this one, even if the value is the old one. */
    public static void markDirty(Object entityData, Object accessor) {
        Official.call(Official.call(entityData, "getItem", accessor), "setDirty", true);
        Official.set(entityData, "isDirty", true);
    }

    /** Stands in for Field.get in plugins, because no field can hold what an item stack is at the moment. */
    public static Object read(Field field, Object target) throws IllegalAccessException {
        if (target instanceof HostStack && field.getName().equals("handle")) {
            return Bridges.handleOf(target);
        }
        if (target instanceof SkullMeta skull && field.getName().equals("profile")) {
            return Bridges.profileOf(skull);
        }
        if (target instanceof Skull head && field.getName().equals("profile")) {
            return Bridges.profileOf(head);
        }
        if (target instanceof HostView view && field.getName().equals("container")) {
            return Menus.of(view);
        }
        try {
            return field.get(target);
        } catch (IllegalAccessException refusedToUs) {
            return readAs(CALLERS.getCallerClass(), field, target);
        }
    }

    /** Stand in for the methods of a lookup that make readers of a field. */
    public static MethodHandle getter(MethodHandles.Lookup lookup, Field field) throws IllegalAccessException {
        return Bridges.readerOf(field.getDeclaringClass(), field.getName(), lookup.unreflectGetter(field));
    }

    public static MethodHandle getter(MethodHandles.Lookup lookup, Class<?> owner, String name, Class<?> type)
            throws NoSuchFieldException, IllegalAccessException {
        return Bridges.readerOf(owner, name, lookup.findGetter(owner, name, type));
    }

    /** The plugin may read more than we may, such as its own private fields. */
    private static Object readAs(Class<?> reader, Field field, Object target) throws IllegalAccessException {
        MethodHandle getter = MethodHandles.privateLookupIn(reader, MethodHandles.lookup()).unreflectGetter(field);
        try {
            return Modifier.isStatic(field.getModifiers()) ? getter.invoke() : getter.invoke(target);
        } catch (RuntimeException | Error e) {
            throw e;
        } catch (Throwable e) {
            throw new IllegalStateException(e);
        }
    }

    public static Object profile(Object player) {
        return Official.get(player(player), "gameProfile");
    }

    /** Whether the official entity has an attribute. Plugins add some there that the kind of entity does not have. */
    public static boolean knows(Object official, Attribute attribute) {
        return official != null // it may just have gone to another world
                && (boolean) Official.call(Official.call(official, "getAttributes"), "hasAttribute", Constants.holderOf(attribute));
    }

    public static Object entityOf(Object official) {
        Object entity = EntityAccess.get(official, "bukkitEntity");
        if (entity == null) {
            if (!Official.type("server.level.ServerPlayer").isInstance(official)) {
                return Newcomers.prepare(official);
            }
            // characters of plugins, which only exist in their packets
            return Official.create(Official.named("org.bukkit.craftbukkit.entity.CraftPlayer"), Bukkit.getServer(), official);
        }
        return entity;
    }

    public static Object connectionOf(Object listener) {
        return Official.get(listener, "connection");
    }

    public static Set<String> channels(Object player) {
        return ((Player) player).getListeningPluginChannels();
    }

    public static void step(Object effects, int step, Object place) {
        Official.call(effects, "advanceStep", step);
    }
}
