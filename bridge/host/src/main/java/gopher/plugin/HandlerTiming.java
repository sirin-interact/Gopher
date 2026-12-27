package gopher.plugin;

/** Time one event handler has used since the server started. */
public record HandlerTiming(String plugin, String event, String listener, long calls, long nanos) {}
