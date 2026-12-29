package gopher.boot;

/** A part of the plugin host that adds implementations of API types. Found through ServiceLoader. */
public interface HostModule {
    /** Registers classes, providers and traits. No API type may be initialised yet. */
    void install(HostContext context);

    /** The server object exists and every API constant is initialised, but the core may have no game yet and refuse to answer. */
    default void started(HostServer server) {}

    /** The core has a game, and no plugin has been created. */
    default void begun() {}

    /** Runs on the server thread once per tick. */
    default void heartbeat(long tick) {}

    /** Plugins are disabled. Stop every thread this module started. */
    default void stopped() {}
}
