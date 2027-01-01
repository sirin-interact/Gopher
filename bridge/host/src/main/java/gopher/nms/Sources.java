package gopher.nms;

import static gopher.nms.Official.allocate;
import static gopher.nms.Official.call;
import static gopher.nms.Official.callStatic;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.get;
import static gopher.nms.Official.hasField;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import com.mojang.brigadier.exceptions.CommandSyntaxException;
import com.mojang.brigadier.suggestion.Suggestions;
import gopher.command.CommandSource;
import gopher.command.ProxiedSender;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import java.lang.reflect.Proxy;
import java.util.List;
import java.util.Map;
import java.util.Optional;
import java.util.concurrent.Executor;
import java.util.function.Predicate;
import java.util.function.Supplier;
import net.kyori.adventure.text.ComponentLike;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.World;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.scoreboard.Objective;

/**
 * Whoever runs a command, as an object of the official class. Command libraries compare the class, so it cannot be one of ours. What
 * the API wants to know comes from an object of ours that is made for the question.
 */
public final class Sources {
    private Sources() {}

    static Object of(CommandSender sender, Entity executor, Location place) {
        Object source = allocate(type("commands.CommandSourceStack"));
        Location at = place == null ? Bukkit.getWorlds().getFirst().getSpawnLocation() : place;
        set(source, "source", voice(sender));
        set(source, "server", Internals.hollow().server());
        set(source, "level", Handles.level(at.getWorld()));
        set(source, "worldPosition", create(type("world.phys.Vec3"), at.getX(), at.getY(), at.getZ()));
        set(source, "rotation", create(type("world.phys.Vec2"), at.getPitch(), at.getYaw()));
        set(source, "permissions", constant(type("server.permissions.PermissionSet"),
                sender.isOp() ? "ALL_PERMISSIONS" : "NO_PERMISSIONS"));
        set(source, "entity", executor == null ? null : Handles.entity(executor));
        set(source, "anchor", constant(type("commands.arguments.EntityAnchorArgument$Anchor"), "FEET"));
        set(source, "resultCallback", constant(type("commands.CommandResultCallback"), "EMPTY"));
        set(source, "signingContext", constant(type("commands.CommandSigningContext"), "ANONYMOUS"));
        set(source, "chatMessageChainer", callStatic(type("util.TaskChainer"), "immediate", (Executor) Runnable::run));
        Object name = Bridges.toOfficial(sender.name());
        if (hasField(source.getClass(), "namesProvider")) {
            set(source, "namesProvider", Stand.in(type("commands.CommandSourceStack$NamesProvider"),
                    Map.of("displayName", name, "textName", sender.getName())));
        } else {
            set(source, "displayName", name);
            set(source, "textName", sender.getName());
        }
        return source;
    }

    /** Says to the sender what the game says to the source, and knows him. */
    private static Object voice(CommandSender sender) {
        Class<?> voice = type("commands.CommandSource");
        return Proxy.newProxyInstance(voice.getClassLoader(), new Class<?>[] {voice, Supplier.class}, (self, method, arguments) ->
                switch (method.getName()) {
                    case "get" -> sender;
                    case "sendSystemMessage" -> {
                        sender.sendMessage(Bridges.fromOfficialText(arguments[0]));
                        yield null;
                    }
                    case "acceptsSuccess", "acceptsFailure", "shouldInformAdmins" -> true;
                    case "alwaysAccepts" -> false;
                    case "equals" -> self == arguments[0];
                    case "hashCode" -> System.identityHashCode(self);
                    default -> sender.getName();
                });
    }

    /** Fills the sender that libraries for commands make when somebody lets another one run a command. */
    public static void proxy(Object sender, Object source, CommandSender caller, CommandSender callee) {
        ((ProxiedSender) sender).describe(source, caller, callee);
    }

    public static Object ofProxy(Object sender) {
        return ((ProxiedSender) sender).source();
    }

    /** What the game makes of a source has the same voice. */
    public static CommandSender sender(Object source) {
        return senderOf(get(source, "source"));
    }

    private static CommandSender senderOf(Object voice) {
        return voice instanceof Supplier<?> sender ? (CommandSender) sender.get() : Bukkit.getConsoleSender();
    }

    private static CommandSource ours(Object source) {
        Object entity = get(source, "entity");
        return CommandSource.plain(sender(source), entity == null ? null : (Entity) Handles.entityOf(entity), location(source));
    }

    public static Location location(Object source) {
        Object at = get(source, "worldPosition");
        Object turn = get(source, "rotation");
        return new Location(LevelAccess.world(get(source, "level")), (double) get(at, "x"), (double) get(at, "y"), (double) get(at, "z"),
                (float) get(turn, "y"), (float) get(turn, "x"));
    }

    public static World world(Object source) {
        return LevelAccess.world(get(source, "level"));
    }

    public static Entity executor(Object source) {
        return ours(source).getExecutor();
    }

    public static CommandSourceStack withLocation(Object source, Location location) {
        return ours(source).withLocation(location);
    }

    public static CommandSourceStack withExecutor(Object source, Entity executor) {
        return ours(source).withExecutor(executor);
    }

    public static Player playerOrThrow(Object source) throws CommandSyntaxException {
        return ours(source).getPlayerOrThrow();
    }

    public static Entity entityOrThrow(Object source) throws CommandSyntaxException {
        return ours(source).getEntityOrThrow();
    }

    // ---- what words are proposed from ----

    public static Object server(Object source) {
        return get(source, "server");
    }

    public static Object level(Object source) {
        return get(source, "level");
    }

    public static Object entity(Object source) {
        return get(source, "entity");
    }

    public static Object position(Object source) {
        return get(source, "worldPosition");
    }

    public static Object objectives(Object source, Object context, Object words) {
        List<String> names = Bukkit.getScoreboardManager().getMainScoreboard().getObjectives().stream().map(Objective::getName).toList();
        return callStatic(type("commands.suggestions.SuggestionContext"), "suggest", names, words);
    }

    public static Object nothing(Object source, Object context) {
        return Suggestions.empty();
    }

    public static Object entries(Object source, Object context, Object registry, Object kind, Object words, Predicate<?> wanted) {
        ((Optional<?>) call(call(source, "holderLookups"), "lookup", registry))
                .ifPresent(entries -> call(source, "suggestRegistryElements", entries, kind, words, wanted));
        return call(words, "buildFuture");
    }

    public static void broadcast(Object source, Object message) {
        Command.broadcastCommandMessage(sender(source), Bridges.fromOfficialText(message), false);
    }

    /** Plugins on 26.4 pass the server and the command source to the instance method. */
    public static void broadcast(Object source, Object server, Object voice, Object displayName, Object message) {
        Command.broadcastCommandMessage(senderOf(voice), Bridges.fromOfficialText(message), false);
    }

    public static void reply(Object source, ComponentLike message) {
        ours(source).sendReply(message);
    }

    public static void success(Object source, ComponentLike message, boolean tellOperators) {
        ours(source).sendSuccess(message, tellOperators);
    }

    public static void failure(Object source, ComponentLike message) {
        ours(source).sendFailure(message);
    }
}
