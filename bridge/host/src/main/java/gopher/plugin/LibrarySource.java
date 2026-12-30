package gopher.plugin;

import java.io.IOException;
import java.lang.reflect.Field;
import java.nio.file.Path;
import java.util.List;
import java.util.Map;
import java.util.concurrent.TimeUnit;
import java.util.logging.Logger;
import org.apache.http.client.HttpResponseException;
import org.eclipse.aether.repository.RemoteRepository;
import org.eclipse.aether.resolution.ArtifactResolutionException;
import org.eclipse.aether.resolution.ArtifactResult;
import org.eclipse.aether.transfer.ArtifactNotFoundException;
import org.eclipse.aether.transfer.TransferCancelledException;
import org.eclipse.aether.transfer.TransferListener;

/**
 * Fetches the libraries of plugins. The server starts only after that, and by default a connection that has gone silent
 * would hold it up for half an hour, and a place that refuses everything for half a minute with each file.
 */
final class LibrarySource {
    /** Names of the fields in the API and in the resolver of Maven, and of the settings of the latter. */
    private static final String SESSION = "session";
    private static final String REPOSITORIES = "repositories";
    private static final String PROPERTIES = "configProperties";
    private static final String LISTENER = "transferListener";
    static final String LIMIT = "aether.connector.requestTimeout";
    static final String REPEATS = "aether.connector.http.retryHandler.count.";
    private static final String LONGEST_PAUSE = "aether.connector.http.retryHandler.intervalMax";

    private static final int SILENCE = Integer.getInteger("gopher.libraries.silence", 10_000);
    private static final long PATIENCE = TimeUnit.MINUTES.toMillis(5);
    /** So many files may use up the patience before a plugin has to go without its libraries. */
    private static final int MOST_FILES = 3;
    private static final int FIRST_PAUSE = 1000;
    private static final int MOST_PAUSE = 30_000;
    private static final int TIMEOUT = 408;
    private static final int TOO_MANY = 429;
    private static final int BROKEN = 500;

    private static LibrarySource usual;

    private final LibraryPlaces places;
    private final long patience;
    private final int pause;
    /** Nothing could be had for so long that nobody should wait again. */
    private volatile boolean exhausted;

    interface Fetch<T> {
        T run() throws Exception;
    }

    /** What went wrong with a connection, and for which file. */
    private record Trouble(String file, String text, boolean refused, boolean skipped) {}

    LibrarySource(LibraryPlaces places, long patience, int pause) {
        this.places = places;
        this.patience = patience;
        this.pause = pause;
    }

    /** One for all plugins, so that each of them knows what has happened to the others. */
    static synchronized LibrarySource usual() {
        if (usual == null) {
            String file = System.getProperty("gopher.libraries.refused");
            usual = new LibrarySource(new LibraryPlaces(System.getProperty("gopher.libraries.twins", LibraryPlaces.TWINS),
                    file == null ? null : Path.of(file)), PATIENCE, FIRST_PAUSE);
        }
        return usual;
    }

    boolean hasFetched() {
        return places.fetched;
    }

    /** Must not run twice at once with the same source. */
    <T> T fetch(Object source, String plugin, Logger logger, Fetch<T> fetch) throws Exception {
        String before = null;
        long end = 0;
        long last = 0;
        boolean skipped = false;
        int next = pause;
        while (true) {
            prepare(source, logger);
            try {
                return fetch.run();
            } catch (Exception e) {
                Trouble trouble = trouble(e);
                if (trouble == null) {
                    throw e;
                }
                long now = System.nanoTime();
                long most = TimeUnit.MILLISECONDS.toNanos(patience);
                if (!trouble.file.equals(before)) {
                    last = before == null ? now + MOST_FILES * most : last;
                    end = Math.min(now + most, last);
                    before = trouble.file;
                    next = pause;
                } else if (trouble.refused) {
                    next = Math.max(next, Math.min(30 * pause, MOST_PAUSE));
                }
                long left = TimeUnit.NANOSECONDS.toMillis(end - now);
                if (exhausted || left < next) {
                    exhausted = true;
                    throw e;
                }
                if (trouble.skipped && !skipped) {
                    skipped = true;
                    continue;
                }
                skipped = false;
                logger.warning("The libraries of " + plugin + " cannot be fetched at the moment: " + trouble.text + ". The next try is in "
                        + (next + 999) / 1000 + " s, and the last one in " + (left + 999) / 1000 + " s");
                Thread.sleep(next);
                next = Math.min(2 * next, MOST_PAUSE);
            }
        }
    }

    /** Null when no connection was the reason, or when trying again is of no use. */
    private Trouble trouble(Throwable e) {
        for (Throwable reason = e; reason != null; reason = reason.getCause()) {
            if (reason instanceof ArtifactResolutionException unresolved) {
                return trouble(unresolved);
            }
            if (reason.getCause() instanceof IOException cause && mayPass(cause)) {
                return new Trouble(String.valueOf(reason.getMessage()), String.valueOf(reason.getMessage()), statusOf(cause) == TOO_MANY, false);
            }
        }
        return null;
    }

    private Trouble trouble(ArtifactResolutionException unresolved) {
        Trouble first = null;
        for (ArtifactResult result : unresolved.getResults()) {
            if (result.isResolved()) {
                continue;
            }
            Exception passing = null;
            for (Exception reason : result.getExceptions()) {
                if (reason instanceof ArtifactNotFoundException missing && places.isTwin(missing.getRepository())) {
                    return null; // the other place has nothing else
                }
                if (passing == null && mayPass(reason)) {
                    passing = reason;
                }
            }
            if (passing == null) {
                return null;
            }
            if (first == null) {
                first = new Trouble(String.valueOf(result.getRequest().getArtifact()), passing.getMessage(), statusOf(passing) == TOO_MANY, result.getExceptions().stream().anyMatch(LibrarySource::isSkipped));
            }
        }
        return first;
    }

    static boolean mayPass(Throwable e) {
        int status = statusOf(e);
        if (status > 0) {
            return status == TIMEOUT || status == TOO_MANY || status >= BROKEN;
        }
        for (Throwable reason = e; reason != null; reason = reason.getCause()) {
            if (reason instanceof IOException || reason instanceof TransferCancelledException) {
                return true;
            }
        }
        return false;
    }

    /** What a server has answered, or 0. */
    static int statusOf(Throwable e) {
        for (Throwable reason = e; reason != null; reason = reason.getCause()) {
            if (reason instanceof HttpResponseException answer) {
                return answer.getStatusCode();
            }
        }
        return 0;
    }

    /** The place was left out, and comes last with the next try. */
    private static boolean isSkipped(Throwable e) {
        for (Throwable reason = e; reason != null; reason = reason.getCause()) {
            if (reason instanceof TransferCancelledException) {
                return true;
            }
        }
        return false;
    }

    private void prepare(Object source, Logger logger) {
        try {
            Object session = field(source, SESSION).get(source);
            Map<String, Object> properties = value(session, PROPERTIES);
            properties.putIfAbsent(LIMIT, SILENCE);
            properties.putIfAbsent(LONGEST_PAUSE, MOST_PAUSE);
            Field listener = field(session, LISTENER);
            LibraryPlaces.Ear ear = listener.get(session) instanceof LibraryPlaces.Ear known ? known
                    : places.new Ear((TransferListener) listener.get(session));
            listener.set(session, ear);
            List<RemoteRepository> repositories = value(source, REPOSITORIES);
            List<RemoteRepository> arranged = ear.arrange(List.copyOf(repositories));
            for (RemoteRepository repository : arranged) {
                if (places.isTwin(repository)) {
                    properties.putIfAbsent(REPEATS + repository.getId(), 0); // the other one has the file, too
                }
            }
            if (!arranged.equals(repositories)) {
                repositories.clear();
                repositories.addAll(arranged);
            }
        } catch (NoSuchFieldException | UnsupportedOperationException e) {
            logger.fine("no changes for " + source.getClass() + ": " + e);
        } catch (IllegalAccessException e) {
            throw new IllegalStateException(e);
        }
    }

    private static Field field(Object of, String name) throws NoSuchFieldException {
        Field field = of.getClass().getDeclaredField(name);
        field.setAccessible(true);
        return field;
    }

    @SuppressWarnings("unchecked")
    private static <T> T value(Object of, String name) throws NoSuchFieldException, IllegalAccessException {
        return (T) field(of, name).get(of);
    }
}
