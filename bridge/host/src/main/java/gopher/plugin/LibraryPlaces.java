package gopher.plugin;

import java.io.IOException;
import java.net.URI;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.TimeUnit;
import org.eclipse.aether.repository.RemoteRepository;
import org.eclipse.aether.transfer.TransferCancelledException;
import org.eclipse.aether.transfer.TransferEvent;
import org.eclipse.aether.transfer.TransferListener;

/**
 * The two places that have everything of Maven Central. Either of them turns away some networks, such as those of hosters,
 * so the other one is asked first from then on, also after the next start.
 */
final class LibraryPlaces {
    static final String TWINS = "https://maven-central.storage-download.googleapis.com/maven2 https://repo.maven.apache.org/maven2";
    private static final String OTHER_NAME = "https://repo1.maven.org/maven2";
    private static final long REFUSED = TimeUnit.HOURS.toMillis(6);
    private static final long BROKEN = TimeUnit.MINUTES.toMillis(5);
    private static final int FORBIDDEN = 403;
    private static final int TOO_MANY = 429;

    private final List<String> twins;
    private final Path file;
    /** Until when a host comes last, in milliseconds. */
    private final Map<String, Long> last = new ConcurrentHashMap<>();
    /** At least one library has come over the network. */
    volatile boolean fetched;

    /** The file has a line for each host with the second until which it comes last. The core writes it, too. It may be null. */
    LibraryPlaces(String twins, Path file) {
        this.twins = List.of(twins.split(" "));
        this.file = file;
        if (file == null || !Files.isRegularFile(file)) {
            return;
        }
        try {
            for (String line : Files.readAllLines(file)) {
                String[] words = line.split(" ");
                long until = words.length == 2 && words[1].matches("\\d{1,12}") ? Long.parseLong(words[1]) * 1000 : 0;
                if (until <= System.currentTimeMillis() + REFUSED) { // the clock may have been wrong
                    last.put(words[0], until);
                }
            }
        } catch (IOException e) {
            last.clear(); // it is learnt again
        }
    }

    /** Which of the two a repository is, or -1. */
    private int twin(String url) {
        String plain = url.endsWith("/") ? url.substring(0, url.length() - 1) : url;
        plain = plain.startsWith("http://repo") ? "https" + plain.substring("http".length()) : plain;
        return twins.indexOf(plain.equals(OTHER_NAME) ? twins.getLast() : plain);
    }

    private boolean isLast(int twin) {
        return System.currentTimeMillis() < last.getOrDefault(host(twin), 0L);
    }

    private String host(int twin) {
        return URI.create(twins.get(twin)).getAuthority();
    }

    boolean isTwin(RemoteRepository repository) {
        return repository != null && twin(repository.getUrl()) >= 0;
    }

    private static boolean refuses(Exception e) {
        int status = LibrarySource.statusOf(e);
        return status == FORBIDDEN || status == TOO_MANY;
    }

    /** A host does not give out files at the moment. */
    private void avoid(int twin, Exception reason) {
        boolean refuses = refuses(reason);
        long now = System.currentTimeMillis();
        long until = now + (refuses ? REFUSED : BROKEN);
        Long before = last.merge(host(twin), until, Math::max);
        if (refuses && file != null && before == until) {
            save();
        }
    }

    private synchronized void save() {
        StringBuilder text = new StringBuilder();
        new TreeMap<>(last).forEach((host, until) -> text.append(host).append(' ').append(until / 1000).append('\n'));
        try {
            Files.writeString(file, text);
        } catch (IOException e) {
            return; // the next start learns it again
        }
    }

    /** Learns from every transfer of one resolver, and knows the order in which that one asks. */
    final class Ear implements TransferListener {
        private final TransferListener next;
        private volatile int first = -1;

        Ear(TransferListener next) {
            this.next = next;
        }

        /** Puts the other one next to each of the two, in the order in which they should be asked. */
        List<RemoteRepository> arrange(List<RemoteRepository> wanted) {
            List<RemoteRepository> all = new ArrayList<>();
            RemoteRepository named = null;
            RemoteRepository other = null;
            int at = 0;
            for (RemoteRepository repository : wanted) {
                int twin = twin(repository.getUrl());
                if (named == null && twin >= 0) {
                    named = repository;
                    at = all.size();
                } else if (other == null && twin >= 0 && twin != twin(named.getUrl())) {
                    other = repository;
                } else {
                    all.add(repository);
                }
            }
            if (named == null) {
                return wanted;
            }
            int one = twin(named.getUrl());
            if (other == null) {
                other = new RemoteRepository.Builder(named).setId(named.getId() + "-twin").setUrl(twins.get(1 - one)).build();
            }
            boolean turn = isLast(one) && !isLast(1 - one);
            first = turn ? 1 - one : one;
            all.addAll(at, turn ? List.of(other, named) : List.of(named, other));
            return all;
        }

        /** Leaves out a place that has refused something since the order was made. */
        @Override
        public void transferInitiated(TransferEvent event) throws TransferCancelledException {
            int twin = twin(event.getResource().getRepositoryUrl());
            if (twin >= 0 && twin == first && isLast(twin) && !isLast(1 - twin)) {
                throw new TransferCancelledException(host(twin) + " does not give out files at the moment");
            }
            if (next != null) {
                next.transferInitiated(event);
            }
        }

        @Override
        public void transferStarted(TransferEvent event) throws TransferCancelledException {
            if (next != null) {
                next.transferStarted(event);
            }
        }

        @Override
        public void transferProgressed(TransferEvent event) throws TransferCancelledException {
            if (next != null) {
                next.transferProgressed(event);
            }
        }

        @Override
        public void transferCorrupted(TransferEvent event) throws TransferCancelledException {
            if (next != null) {
                next.transferCorrupted(event);
            }
        }

        @Override
        public void transferSucceeded(TransferEvent event) {
            fetched |= event.getResource().getResourceName().endsWith(".jar");
            if (next != null) {
                next.transferSucceeded(event);
            }
        }

        @Override
        public void transferFailed(TransferEvent event) {
            int twin = twin(event.getResource().getRepositoryUrl());
            Exception reason = event.getException();
            if (twin >= 0 && !(reason instanceof TransferCancelledException) && (refuses(reason) || LibrarySource.mayPass(reason))) {
                avoid(twin, reason);
            }
            if (next != null) {
                next.transferFailed(event);
            }
        }
    }
}
