package gopher.plugin;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.logging.Level;
import java.util.logging.Logger;
import org.bukkit.permissions.Permission;
import org.bukkit.permissions.PermissionDefault;
import org.bukkit.plugin.PluginManager;
import org.yaml.snakeyaml.LoaderOptions;
import org.yaml.snakeyaml.Yaml;
import org.yaml.snakeyaml.constructor.SafeConstructor;
import org.yaml.snakeyaml.error.YAMLException;

/** The permissions an administrator adds in permissions.yml. */
public final class PermissionFile {
    private static final String NAME = "permissions.yml";

    private final Path file;
    private final PluginManager manager;
    private final Logger logger;
    private final List<Permission> added = new ArrayList<>();

    PermissionFile(Path serverFolder, PluginManager manager, Logger logger) {
        file = serverFolder.resolve(NAME);
        this.manager = manager;
        this.logger = logger;
    }

    public void reload() {
        added.forEach(manager::removePermission);
        added.clear();
        if (!Files.exists(file)) {
            return;
        }
        Object content;
        try {
            content = new Yaml(new SafeConstructor(new LoaderOptions())).load(Files.readString(file));
        } catch (IOException | YAMLException e) {
            logger.log(Level.WARNING, "Cannot read " + file + ", its permissions are not available", e);
            return;
        }
        if (!(content instanceof Map<?, ?> nodes)) {
            return;
        }
        String error = "Permission node '%s' in " + NAME + " is invalid";
        for (Permission permission : Permission.loadPermissions(nodes, error, PermissionDefault.OP)) {
            try {
                manager.addPermission(permission);
                added.add(permission);
            } catch (IllegalArgumentException e) {
                logger.warning(NAME + ": " + e.getMessage());
            }
        }
    }
}
