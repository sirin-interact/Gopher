package gopher.boot;

/** What the operator has set for plugins. The core reads the configuration and hands these over as system properties. */
public final class HostSettings {
    /** Inside the plugin folder. Empty when nobody wants updates from there. */
    public static final String UPDATE_FOLDER = System.getProperty("gopher.plugins.update", "update");
    public static final String PERMISSION_FILE = System.getProperty("gopher.permissions.file", "permissions.yml");
    /** Whether the permissions of that file exist before any plugin is enabled, or after all are. */
    public static final boolean PERMISSIONS_FIRST =
            Boolean.parseBoolean(System.getProperty("gopher.permissions.first", "true"));
    /** Plugins made for an older API are refused. Empty for any. */
    public static final String MINIMUM_API = System.getProperty("gopher.api.minimum", "");
    public static final boolean CONSOLE_MAY_ALL = Boolean.getBoolean("gopher.console.all");

    /** What a sender reads who may not use a command, in MiniMessage. */
    public static final String REFUSAL =
            System.getProperty("gopher.permissions.message", "<red>You do not have permission to perform this command.");

    /** The answer to a command that nobody knows, with section signs. Null for the message of the game. */
    public static final String UNKNOWN_COMMAND = System.getProperty("gopher.commands.unknown");

    private HostSettings() {}
}
