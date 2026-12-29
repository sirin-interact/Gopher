package gopher.plugin;

import java.io.IOException;
import java.lang.reflect.Field;
import java.util.HashMap;
import java.util.Map;
import java.util.logging.Logger;

/**
 * Fetches the libraries of plugins. The server starts only after that, and by default a connection that has gone silent
 * would hold it up for half an hour.
 */
final class LibrarySource {
    /** Names of the fields in the API and in the resolver of Maven, and of the setting that says how long to wait. */
    private static final String SESSION = "session";
    private static final String PROPERTIES = "configProperties";
    static final String LIMIT = "aether.connector.requestTimeout";
    private static final int SILENCE = Integer.getInteger("gopher.libraries.silence", 10_000);
    /** For each file. What has arrived stays, so the next try goes on where the one before has stopped. */
    private static final int TRIES = 5;

    interface Fetch<T> {
        T run() throws Exception;
    }

    private LibrarySource() {}

    static <T> T fetch(Object source, String plugin, Logger logger, Fetch<T> fetch) throws Exception {
        limit(source, logger);
        Map<String, Integer> tries = new HashMap<>();
        while (true) {
            try {
                return fetch.run();
            } catch (Exception e) {
                String trouble = trouble(e);
                if (trouble == null || tries.merge(trouble, 1, Integer::sum) == TRIES) {
                    throw e;
                }
                logger.warning("Fetching the libraries of " + plugin + " once more: " + trouble);
            }
        }
    }

    /** What went wrong with a connection, and for which file. Null when that was not the reason. */
    private static String trouble(Throwable e) {
        for (Throwable reason = e; reason != null; reason = reason.getCause()) {
            if (reason.getCause() instanceof IOException) {
                return reason.getMessage();
            }
        }
        return null;
    }

    @SuppressWarnings("unchecked")
    private static void limit(Object source, Logger logger) {
        try {
            Field session = source.getClass().getDeclaredField(SESSION);
            session.setAccessible(true);
            Object state = session.get(source);
            Field properties = state.getClass().getDeclaredField(PROPERTIES);
            properties.setAccessible(true);
            ((Map<String, Object>) properties.get(state)).putIfAbsent(LIMIT, SILENCE);
        } catch (NoSuchFieldException e) {
            logger.fine("no limit for " + source.getClass() + ": " + e);
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }
}
