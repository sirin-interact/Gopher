package gopher.command;

import java.util.Set;
import java.util.UUID;
import net.kyori.adventure.text.Component;
import org.bukkit.Server;
import org.bukkit.command.CommandSender;
import org.bukkit.command.ProxiedCommandSender;
import org.bukkit.permissions.Permission;
import org.bukkit.permissions.PermissionAttachment;
import org.bukkit.permissions.PermissionAttachmentInfo;
import org.bukkit.plugin.Plugin;

/** Somebody who lets another one run a command, as with execute as. He needs the rights and hears the answers. */
public class ProxiedSender implements ProxiedCommandSender {
    private Object source;
    private CommandSender caller;
    private CommandSender callee;

    public final void describe(Object source, CommandSender caller, CommandSender callee) {
        this.source = source;
        this.caller = caller;
        this.callee = callee;
    }

    /** The official form of the source. */
    public final Object source() {
        return source;
    }

    @Override
    public CommandSender getCaller() {
        return caller;
    }

    @Override
    public CommandSender getCallee() {
        return callee;
    }

    @Override
    public String getName() {
        return callee.getName();
    }

    @Override
    public Component name() {
        return callee.name();
    }

    @Override
    public Server getServer() {
        return callee.getServer();
    }

    @Override
    public void sendMessage(String message) {
        caller.sendMessage(message);
    }

    @Override
    public void sendMessage(String... messages) {
        caller.sendMessage(messages);
    }

    @Override
    public void sendMessage(UUID sender, String message) {
        caller.sendMessage(message);
    }

    @Override
    public void sendMessage(UUID sender, String... messages) {
        caller.sendMessage(messages);
    }

    @Override
    public CommandSender.Spigot spigot() {
        return caller.spigot();
    }

    @Override
    public boolean isOp() {
        return caller.isOp();
    }

    @Override
    public void setOp(boolean value) {
        caller.setOp(value);
    }

    @Override
    public boolean isPermissionSet(String name) {
        return caller.isPermissionSet(name);
    }

    @Override
    public boolean isPermissionSet(Permission permission) {
        return caller.isPermissionSet(permission);
    }

    @Override
    public boolean hasPermission(String name) {
        return caller.hasPermission(name);
    }

    @Override
    public boolean hasPermission(Permission permission) {
        return caller.hasPermission(permission);
    }

    @Override
    public PermissionAttachment addAttachment(Plugin plugin) {
        return caller.addAttachment(plugin);
    }

    @Override
    public PermissionAttachment addAttachment(Plugin plugin, int ticks) {
        return caller.addAttachment(plugin, ticks);
    }

    @Override
    public PermissionAttachment addAttachment(Plugin plugin, String name, boolean value) {
        return caller.addAttachment(plugin, name, value);
    }

    @Override
    public PermissionAttachment addAttachment(Plugin plugin, String name, boolean value, int ticks) {
        return caller.addAttachment(plugin, name, value, ticks);
    }

    @Override
    public void removeAttachment(PermissionAttachment attachment) {
        caller.removeAttachment(attachment);
    }

    @Override
    public void recalculatePermissions() {
        caller.recalculatePermissions();
    }

    @Override
    public Set<PermissionAttachmentInfo> getEffectivePermissions() {
        return caller.getEffectivePermissions();
    }
}
