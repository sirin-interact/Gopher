package gopher.command;

import com.destroystokyo.paper.brigadier.BukkitBrigadierCommandSource;
import com.mojang.brigadier.exceptions.CommandSyntaxException;
import com.mojang.brigadier.exceptions.SimpleCommandExceptionType;
import gopher.boot.HostContext;
import gopher.live.Live;
import gopher.nms.Internals;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import java.util.List;
import java.util.function.Predicate;
import java.util.logging.Level;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.ComponentLike;
import net.kyori.adventure.text.format.NamedTextColor;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.World;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;

/** Who runs a Brigadier command, where, and on whose behalf. Immutable after creation. */
public abstract class CommandSource implements CommandSourceStack, BukkitBrigadierCommandSource {
    static final String CLASS_NAME = "gopher.impl.CommandSource";
    private static final SimpleCommandExceptionType NEEDS_PLAYER =
            new SimpleCommandExceptionType(new TextMessage(Component.translatable("permissions.requires.player")));
    private static final SimpleCommandExceptionType NEEDS_ENTITY =
            new SimpleCommandExceptionType(new TextMessage(Component.translatable("permissions.requires.entity")));

    private static volatile boolean failed;

    private CommandSender sender;
    private Entity executor;
    private Location location;

    /** A node requirement that remembers whether the client should ask before running the command from a click. */
    public record Requirement(Predicate<CommandSourceStack> check, boolean restricted)
            implements Predicate<CommandSourceStack> {
        @Override
        public boolean test(CommandSourceStack source) {
            return check.test(source);
        }
    }

    public static CommandSourceStack of(CommandSender sender) {
        Entity entity = sender instanceof Entity self ? self : null;
        return create(sender, entity, entity == null ? null : entity.getLocation());
    }

    private static CommandSourceStack create(CommandSender sender, Entity executor, Location location) {
        CommandSourceStack official = null;
        try {
            official = Internals.source(sender, executor, location);
        } catch (RuntimeException e) {
            if (!failed) {
                failed = true;
                Live.logger().log(Level.SEVERE, "The code of Minecraft cannot describe " + sender.getName() + ", who wants to use commands", e);
            }
        }
        return official == null ? plain(sender, executor, location) : official;
    }

    /** One of ours, also when commands get official ones. */
    public static CommandSource plain(CommandSender sender, Entity executor, Location location) {
        CommandSource source = HostContext.current().synthesizer().create(CLASS_NAME);
        source.sender = sender;
        source.executor = executor;
        source.location = location;
        return source;
    }

    @Override
    public CommandSender getSender() {
        return sender;
    }

    @Override
    public Entity getExecutor() {
        return executor;
    }

    @Override
    public Location getLocation() {
        if (location == null) {
            List<World> worlds = Bukkit.getWorlds();
            return new Location(worlds.isEmpty() ? null : worlds.getFirst(), 0, 0, 0);
        }
        return location.clone();
    }

    @Override
    public CommandSender getBukkitSender() {
        return sender;
    }

    @Override
    public Entity getBukkitEntity() {
        return executor;
    }

    @Override
    public World getBukkitWorld() {
        return getLocation().getWorld();
    }

    @Override
    public Location getBukkitLocation() {
        return getLocation();
    }

    @Override
    public Player getPlayerOrThrow() throws CommandSyntaxException {
        if (executor instanceof Player player) {
            return player;
        }
        throw NEEDS_PLAYER.create();
    }

    @Override
    public Entity getEntityOrThrow() throws CommandSyntaxException {
        if (executor == null) {
            throw NEEDS_ENTITY.create();
        }
        return executor;
    }

    @Override
    public CommandSourceStack withLocation(Location location) {
        return create(sender, executor, location.clone());
    }

    @Override
    public CommandSourceStack withExecutor(Entity executor) {
        return create(sender, executor, location);
    }

    @Override
    public void sendReply(ComponentLike message) {
        sender.sendMessage(message);
    }

    @Override
    public void sendSuccess(ComponentLike message, boolean tellOperators) {
        if (tellOperators) {
            Command.broadcastCommandMessage(sender, message.asComponent());
        } else {
            sender.sendMessage(message);
        }
    }

    @Override
    public void sendFailure(ComponentLike message) {
        sender.sendMessage(message.asComponent().colorIfAbsent(NamedTextColor.RED));
    }
}
