package gopher.boot;

import java.util.Set;
import org.bukkit.Bukkit;
import org.bukkit.Server;
import org.bukkit.command.CommandSender;
import org.bukkit.permissions.PermissibleBase;
import org.bukkit.permissions.Permission;
import org.bukkit.permissions.PermissionAttachment;
import org.bukkit.permissions.PermissionAttachmentInfo;
import org.bukkit.plugin.Plugin;

/**
 * A sender whose permissions live in the declared field perm. Permission plugins replace the object in that field, so
 * every check goes through it.
 */
public abstract class HostSender implements CommandSender {
    public static final String CLASS_NAME = "org.bukkit.craftbukkit.command.ServerCommandSender";
    public static final String PERMISSION_FIELD = "perm";

    public abstract PermissibleBase field$perm();

    public abstract void field$perm(PermissibleBase permissions);

    @Override
    public Server getServer() {
        return Bukkit.getServer();
    }

    @Override
    public boolean isPermissionSet(String name) {
        return field$perm().isPermissionSet(name);
    }

    @Override
    public boolean isPermissionSet(Permission permission) {
        return field$perm().isPermissionSet(permission);
    }

    @Override
    public boolean hasPermission(String name) {
        return field$perm().hasPermission(name);
    }

    @Override
    public boolean hasPermission(Permission permission) {
        return field$perm().hasPermission(permission);
    }

    @Override
    public PermissionAttachment addAttachment(Plugin plugin) {
        return field$perm().addAttachment(plugin);
    }

    @Override
    public PermissionAttachment addAttachment(Plugin plugin, int ticks) {
        return field$perm().addAttachment(plugin, ticks);
    }

    @Override
    public PermissionAttachment addAttachment(Plugin plugin, String name, boolean value) {
        return field$perm().addAttachment(plugin, name, value);
    }

    @Override
    public PermissionAttachment addAttachment(Plugin plugin, String name, boolean value, int ticks) {
        return field$perm().addAttachment(plugin, name, value, ticks);
    }

    @Override
    public void removeAttachment(PermissionAttachment attachment) {
        field$perm().removeAttachment(attachment);
    }

    @Override
    public void recalculatePermissions() {
        PermissibleBase permissions = field$perm();
        if (permissions != null) {
            permissions.recalculatePermissions();
        }
    }

    @Override
    public Set<PermissionAttachmentInfo> getEffectivePermissions() {
        return field$perm().getEffectivePermissions();
    }
}
