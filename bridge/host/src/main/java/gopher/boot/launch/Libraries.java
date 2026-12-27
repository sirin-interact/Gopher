package gopher.boot.launch;

import java.io.BufferedReader;
import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.net.MalformedURLException;
import java.net.URI;
import java.net.URL;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardCopyOption;
import java.security.DigestInputStream;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.time.Duration;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.List;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;

/**
 * The jars behind the API of one Minecraft version. None of them comes with Gopher: they are downloaded once, or taken
 * from the libraries folder of an earlier Paper installation, and checked against the hashes we ship.
 */
final class Libraries {
    private static final int PARALLEL = 4;
    private static final int ATTEMPTS = 3;
    private static final Duration PATIENCE = Duration.ofSeconds(30);
    /** Bytes per millisecond that every connection is expected to reach. */
    private static final int SLOWEST = 50;

    /** One jar. The path is that of a Maven repository, like in a libraries folder. */
    record Library(String sha256, long size, String path, URI source) {
        static Library parse(String line) {
            String[] fields = line.split(" ");
            return new Library(fields[0], Long.parseLong(fields[1]), fields[2], URI.create(fields[3] + fields[2]));
        }
    }

    private final List<Library> libraries;
    private final Path folder;
    private final Duration patience;

    Libraries(String version, Path folder) throws IOException {
        this(read(version), folder, PATIENCE);
    }

    Libraries(List<Library> libraries, Path folder, Duration patience) {
        this.libraries = libraries;
        this.folder = folder;
        this.patience = patience;
    }

    private static List<Library> read(String version) throws IOException {
        try (InputStream in = Libraries.class.getResourceAsStream("/gopher/classpath/" + version + ".txt")) {
            if (in == null) {
                throw new IOException("Minecraft " + version + " is not supported by this plugin host");
            }
            return new BufferedReader(new InputStreamReader(in, StandardCharsets.UTF_8)).lines()
                    .map(Library::parse).toList();
        }
    }

    /** Completes the folder. Files that are there with the right size were checked when they arrived. */
    void prepare(List<Path> otherFolders) throws IOException {
        List<Library> missing = new ArrayList<>();
        for (Library library : libraries) {
            Path target = folder.resolve(library.path);
            if (!Files.exists(target) || Files.size(target) != library.size) {
                missing.add(library);
            }
        }
        if (missing.isEmpty()) {
            return;
        }
        System.out.println("Fetching " + missing.size() + " libraries for plugins");
        try (HttpClient client = HttpClient.newBuilder().followRedirects(HttpClient.Redirect.NORMAL).build();
                ExecutorService pool = Executors.newFixedThreadPool(PARALLEL)) {
            List<Future<?>> tasks = new ArrayList<>();
            for (Library library : missing) {
                tasks.add(pool.submit(() -> {
                    fetch(library, otherFolders, client);
                    return null;
                }));
            }
            for (Future<?> task : tasks) {
                task.get();
            }
        } catch (ExecutionException e) {
            throw new IOException(e.getCause().getMessage(), e.getCause());
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IOException("interrupted while fetching libraries", e);
        }
    }

    private void fetch(Library library, List<Path> otherFolders, HttpClient client)
            throws IOException, InterruptedException {
        Path target = folder.resolve(library.path);
        Files.createDirectories(target.getParent());
        Path temporary = Files.createTempFile(target.getParent(), "fetch", ".tmp");
        try {
            if (!copyFrom(otherFolders, library, temporary)) {
                download(library, client, temporary);
            }
            Files.move(temporary, target, StandardCopyOption.REPLACE_EXISTING, StandardCopyOption.ATOMIC_MOVE);
        } finally {
            Files.deleteIfExists(temporary);
        }
    }

    private static boolean copyFrom(List<Path> folders, Library library, Path target) throws IOException {
        for (Path other : folders) {
            Path file = other.resolve(library.path);
            if (Files.isRegularFile(file) && Files.size(file) == library.size) {
                try (InputStream in = Files.newInputStream(file)) {
                    if (store(in, target).equals(library.sha256)) {
                        return true;
                    }
                }
            }
        }
        return false;
    }

    private void download(Library library, HttpClient client, Path target) throws IOException, InterruptedException {
        HttpRequest request = HttpRequest.newBuilder(library.source).header("User-Agent", "Gopher").build();
        IOException failure = null;
        for (int attempt = 0; attempt < ATTEMPTS; attempt++) {
            try {
                HttpResponse<byte[]> response = request(request, client, patience.plusMillis(library.size / SLOWEST));
                if (response.statusCode() != 200) {
                    throw new IOException("status " + response.statusCode());
                }
                String hash = store(new ByteArrayInputStream(response.body()), target);
                if (!hash.equals(library.sha256)) {
                    throw new IOException("the file is not the expected one, its SHA-256 is " + hash);
                }
                return;
            } catch (IOException e) {
                failure = new IOException("Cannot download " + library.source + ": " + e.getMessage(), e);
            }
        }
        throw failure;
    }

    /** The timeout of the client itself ends with the headers, a transfer that stalls later would hang for ever. */
    private static HttpResponse<byte[]> request(HttpRequest request, HttpClient client, Duration limit)
            throws IOException, InterruptedException {
        CompletableFuture<HttpResponse<byte[]>> answer =
                client.sendAsync(request, HttpResponse.BodyHandlers.ofByteArray());
        try {
            return answer.get(limit.toMillis(), TimeUnit.MILLISECONDS);
        } catch (TimeoutException e) {
            throw new IOException("the server did not send the file within " + limit.toSeconds() + " s", e);
        } catch (ExecutionException e) {
            throw new IOException(e.getCause().getMessage(), e.getCause());
        } finally {
            answer.cancel(true);
        }
    }

    private static String store(InputStream in, Path target) throws IOException {
        MessageDigest digest;
        try {
            digest = MessageDigest.getInstance("SHA-256");
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
        Files.copy(new DigestInputStream(in, digest), target, StandardCopyOption.REPLACE_EXISTING);
        return HexFormat.of().formatHex(digest.digest());
    }

    List<URL> urls() throws MalformedURLException {
        List<URL> urls = new ArrayList<>();
        for (Library library : libraries) {
            urls.add(folder.resolve(library.path).toUri().toURL());
        }
        return urls;
    }
}
