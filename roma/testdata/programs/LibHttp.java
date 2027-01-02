import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpHandler;
import com.sun.net.httpserver.HttpServer;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HexFormat;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.TreeMap;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;

/** com.sun.net.httpserver.HttpServer driven by java.net.http.HttpClient and HttpURLConnection. */
public class LibHttp {
    static final int BIG = 200 * 1024;

    static java.util.concurrent.ExecutorService pool;

    static final List<HttpClient> clients = new ArrayList<>();

    /** A client keeps a thread alive, so every one of them has to be shut down at the end. */
    static HttpClient client(HttpClient.Builder builder) {
        HttpClient c = builder.build();
        clients.add(c);
        return c;
    }

    public static void main(String[] args) throws Exception {
        HttpServer server = HttpServer.create(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0);
        server.createContext("/", new LibHttpHandler());
        pool = Executors.newFixedThreadPool(16);
        server.setExecutor(pool);
        server.start();
        String base = "http://127.0.0.1:" + server.getAddress().getPort();

        HttpClient client = client(HttpClient.newBuilder()
                .followRedirects(HttpClient.Redirect.NEVER)
                .connectTimeout(java.time.Duration.ofSeconds(5)));

        getAndPrint(client, base + "/echo");
        getAndPrint(client, base + "/echo?q=a%20b&r=2");
        postAndPrint(client, base + "/post", "hello plugin");
        postAndPrint(client, base + "/post", new String(bigBody(), StandardCharsets.ISO_8859_1));
        statusCodes(client, base);
        redirectChain(client, base);
        chunked(client, base);
        headRequest(client, base);
        timeouts(client, base);
        closedPort();
        urlConnection(base);
        bodies(client, base);
        headerValues(client, base);
        async(client, base);

        line("server.address-type", server.getAddress().getAddress().getClass().getSimpleName());
        server.stop(0);
        pool.shutdownNow();
        for (HttpClient c : clients) {
            try {
                c.shutdown();
            } catch (Exception e) {
                line("client.shutdown", report(e));
            }
        }
    }

    // ---- printing helpers ----

    static void line(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    /** Exception messages carry the address and port, which are not the same everywhere. */
    static String mask(String s) {
        if (s == null) return "null";
        char[] c = s.toCharArray();
        for (int i = 0; i < c.length; i++) {
            if (c[i] >= '0' && c[i] <= '9') c[i] = '#';
        }
        return new String(c);
    }

    static String report(Exception e) {
        return e.getClass().getName() + " " + mask(e.getMessage());
    }

    static String hex(byte[] b) {
        return HexFormat.of().formatHex(b);
    }

    static String sha256(byte[] b) throws Exception {
        return hex(MessageDigest.getInstance("SHA-256").digest(b));
    }

    static String hexOf(byte[] b) {
        try {
            return sha256(b);
        } catch (Exception e) {
            return "none";
        }
    }

    static byte[] bigBody() {
        byte[] b = new byte[BIG];
        for (int i = 0; i < b.length; i++) b[i] = (byte) (i * 31 + 7);
        return b;
    }

    static byte[] readAll(InputStream in) throws IOException {
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        byte[] buf = new byte[8192];
        int n;
        while ((n = in.read(buf)) > 0) out.write(buf, 0, n);
        return out.toByteArray();
    }

    static void getAndPrint(HttpClient client, String url) throws Exception {
        HttpRequest req = HttpRequest.newBuilder(URI.create(url))
                .GET()
                .header("X-Alpha", "alpha")
                .header("X-Beta", "beta")
                .build();
        HttpResponse<byte[]> res = client.send(req, HttpResponse.BodyHandlers.ofByteArray());
        String label = "get:" + url.substring(url.indexOf('/', 8));
        line(label + ".status", res.statusCode());
        line(label + ".version", res.version());
        line(label + ".previous", res.previousResponse().map(r -> Integer.toString(r.statusCode())).orElse("-"));
        showHeaders(label, res.headers());
        line(label + ".body", new String(res.body(), StandardCharsets.UTF_8));
        line(label + ".sha", sha256(res.body()));
    }

    static void postAndPrint(HttpClient client, String url, String body) throws Exception {
        HttpRequest req = HttpRequest.newBuilder(URI.create(url))
                .POST(HttpRequest.BodyPublishers.ofString(body, StandardCharsets.ISO_8859_1))
                .header("X-Alpha", "alpha")
                .build();
        HttpResponse<byte[]> res = client.send(req, HttpResponse.BodyHandlers.ofByteArray());
        String label = "post:" + body.length();
        line(label + ".status", res.statusCode());
        line(label + ".body", new String(res.body(), StandardCharsets.UTF_8));
    }

    static void statusCodes(HttpClient client, String base) throws Exception {
        for (int code : new int[] {200, 201, 204, 301, 304, 400, 404, 500}) {
            HttpRequest req = HttpRequest.newBuilder(URI.create(base + "/status/" + code)).GET().build();
            HttpResponse<String> res = client.send(req, HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
            line("status." + code, res.statusCode() + " " + res.body().length() + " " + res.body());
        }
    }

    static void redirectChain(HttpClient client, String base) throws Exception {
        HttpRequest req = HttpRequest.newBuilder(URI.create(base + "/redirect/2")).GET().build();
        HttpResponse<String> res = client.send(req, HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
        line("redirect.never.status", res.statusCode());
        line("redirect.never.body", res.body());

        HttpClient follow = client(HttpClient.newBuilder().followRedirects(HttpClient.Redirect.NORMAL));
        HttpResponse<String> after = follow.send(req, HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
        line("redirect.follow.status", after.statusCode());
        line("redirect.follow.body", after.body());
        line("redirect.follow.count", after.previousResponse().map(r -> Integer.toString(r.statusCode())).orElse("-"));

        HttpRequest loop = HttpRequest.newBuilder(URI.create(base + "/loop")).GET().build();
        HttpResponse<String> lres = follow.send(loop, HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
        line("redirect.loop.status", lres.statusCode());
    }

    static void chunked(HttpClient client, String base) throws Exception {
        HttpRequest req = HttpRequest.newBuilder(URI.create(base + "/chunked")).GET().build();
        HttpResponse<byte[]> res = client.send(req, HttpResponse.BodyHandlers.ofByteArray());
        line("chunked.status", res.statusCode());
        line("chunked.length", res.body().length);
        line("chunked.body", new String(res.body(), StandardCharsets.UTF_8));
        line("chunked.encoding", res.headers().firstValue("transfer-encoding").orElse("-"));
    }

    static void headRequest(HttpClient client, String base) throws Exception {
        HttpRequest req = HttpRequest.newBuilder(URI.create(base + "/echo")).method("HEAD", HttpRequest.BodyPublishers.noBody()).build();
        HttpResponse<byte[]> res = client.send(req, HttpResponse.BodyHandlers.ofByteArray());
        line("head.status", res.statusCode());
        line("head.length", res.body().length);
        line("head.content-length", res.headers().firstValue("content-length").orElse("-"));
    }

    static void timeouts(HttpClient client, String base) {
        HttpClient quick = client(HttpClient.newBuilder()
                .connectTimeout(java.time.Duration.ofSeconds(20)));
        HttpRequest req = HttpRequest.newBuilder(URI.create(base + "/slow"))
                .timeout(java.time.Duration.ofMillis(600))
                .GET()
                .build();
        try {
            HttpResponse<byte[]> res = quick.send(req, HttpResponse.BodyHandlers.ofByteArray());
            line("timeout.read", "no timeout " + res.statusCode());
        } catch (Exception e) {
            line("timeout.read", report(e));
        }
        HttpRequest late = HttpRequest.newBuilder(URI.create(base + "/echo"))
                .timeout(java.time.Duration.ofSeconds(20))
                .GET()
                .build();
        try {
            HttpResponse<byte[]> res = quick.send(late, HttpResponse.BodyHandlers.ofByteArray());
            line("timeout.ok", Integer.toString(res.statusCode()));
        } catch (Exception e) {
            line("timeout.ok", report(e));
        }
    }

    static void closedPort() throws Exception {
        HttpServer spare = HttpServer.create(new InetSocketAddress(InetAddress.getLoopbackAddress(), 0), 0);
        spare.start();
        int port = spare.getAddress().getPort();
        spare.stop(0);
        HttpClient client = client(HttpClient.newBuilder()
                .connectTimeout(java.time.Duration.ofSeconds(2)));
        HttpRequest req = HttpRequest.newBuilder(URI.create("http://127.0.0.1:" + port + "/echo")).GET().build();
        try {
            HttpResponse<byte[]> res = client.send(req, HttpResponse.BodyHandlers.ofByteArray());
            line("closed.status", res.statusCode());
        } catch (Exception e) {
            line("closed", report(e));
        }
        Throwable root = e0(client, req);
        line("closed.root", root == null ? "-" : root.getClass().getName());
    }

    static Throwable e0(HttpClient client, HttpRequest req) {
        try {
            client.send(req, HttpResponse.BodyHandlers.ofByteArray());
            return null;
        } catch (Exception e) {
            Throwable t = e;
            while (t.getCause() != null) t = t.getCause();
            return t;
        }
    }

    static void showHeaders(String label, java.net.http.HttpHeaders headers) {
        TreeMap<String, List<String>> sorted = new TreeMap<>();
        headers.map().forEach((k, v) -> {
            if (k.startsWith("x-") || k.equalsIgnoreCase("content-type")
                    || k.equalsIgnoreCase("transfer-encoding")
                    || k.equalsIgnoreCase("location")) {
                sorted.put(k.toLowerCase(Locale.ROOT), v);
            }
        });
        line(label + ".size", sorted.size());
        for (Map.Entry<String, List<String>> e : sorted.entrySet()) {
            line(label + "." + e.getKey(), String.join(",", e.getValue()));
        }
    }

    /** The bodies come back through java.net.http, this client only shows the request side. */
    static void urlConnection(String base) throws Exception {
        HttpURLConnection conn = (HttpURLConnection) URI.create(base + "/echo").toURL().openConnection();
        conn.setRequestProperty("X-Alpha", "alpha");
        conn.setRequestProperty("X-Beta", "beta");
        conn.setConnectTimeout(2000);
        conn.setReadTimeout(2000);
        line("url.get.code", conn.getResponseCode());
        line("url.get.path", conn.getURL().getPath());
        line("url.get.method", conn.getRequestMethod());
        line("url.get.length", conn.getContentLengthLong());
        line("url.get.type", conn.getContentType());
        showHeaderNames("url.get.headers", conn.getHeaderFields());
        conn.disconnect();

        HttpURLConnection post = (HttpURLConnection) URI.create(base + "/post").toURL().openConnection();
        post.setRequestMethod("POST");
        post.setDoOutput(true);
        post.setFixedLengthStreamingMode(5);
        try (OutputStream out = post.getOutputStream()) {
            out.write("fixed".getBytes(StandardCharsets.US_ASCII));
        }
        line("url.post.code", post.getResponseCode());
        line("url.post.type", post.getContentType());
        post.disconnect();

        HttpURLConnection streamed = (HttpURLConnection) URI.create(base + "/post").toURL().openConnection();
        streamed.setRequestMethod("POST");
        streamed.setDoOutput(true);
        streamed.setChunkedStreamingMode(1024);
        byte[] big = bigBody();
        try (OutputStream out = streamed.getOutputStream()) {
            for (int off = 0; off < big.length; off += 4096) {
                out.write(big, off, Math.min(4096, big.length - off));
            }
        }
        line("url.streamed.code", streamed.getResponseCode());
        line("url.streamed.method", streamed.getRequestMethod());
        streamed.disconnect();

        HttpURLConnection err = (HttpURLConnection) URI.create(base + "/status/500").toURL().openConnection();
        line("url.error.code", err.getResponseCode());
        line("url.error.type", err.getContentType());
        line("url.error.errorStream", err.getErrorStream() != null);
        err.disconnect();

        HttpURLConnection loop = (HttpURLConnection) URI.create(base + "/redirect/2").toURL().openConnection();
        line("url.loop.follow", loop.getInstanceFollowRedirects());
        line("url.loop.code", loop.getResponseCode());
        line("url.loop.path", loop.getURL().getPath());
        loop.disconnect();

        HttpURLConnection read = (HttpURLConnection) URI.create(base + "/slow").toURL().openConnection();
        read.setReadTimeout(40);
        try {
            line("url.timeout.code", read.getResponseCode());
        } catch (Exception e) {
            line("url.timeout", report(e));
        }
        read.disconnect();

        HttpURLConnection missing = (HttpURLConnection) URI.create(base + "/status/404").toURL().openConnection();
        line("url.missing.code", missing.getResponseCode());
        line("url.missing.errorStream", missing.getErrorStream() != null);
        missing.disconnect();
    }

    static void showHeaderNames(String label, Map<String, List<String>> headers) {
        List<String> names = new ArrayList<>();
        for (String k : headers.keySet()) {
            if (k != null) names.add(k.toLowerCase(Locale.ROOT));
        }
        Collections.sort(names);
        line(label + ".names", String.join(",", names));
    }

    static void async(HttpClient client, String base) throws Exception {
        List<CompletableFuture<String>> futures = new ArrayList<>();
        for (String path : new String[] {"/echo", "/chunked", "/status/404", "/nope"}) {
            HttpRequest req = HttpRequest.newBuilder(URI.create(base + path)).GET().build();
            futures.add(client.sendAsync(req, HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8))
                    .thenApply(r -> r.statusCode() + " " + r.body().length()));
        }
        CompletableFuture<Void> all = CompletableFuture.allOf(futures.toArray(new CompletableFuture[0]));
        try {
            all.get(5, TimeUnit.SECONDS);
        } catch (ExecutionException e) {
            Throwable c = e.getCause();
            line("async.error", c == null ? e.getClass().getName() : c.getClass().getName());
        }
        for (int i = 0; i < futures.size(); i++) {
            line("async." + i, futures.get(i).isDone() ? futures.get(i).get() : "pending");
        }
    }

    static void bodies(HttpClient client, String base) throws Exception {
        for (int n : new int[] {0, 1, 15, 999}) {
            byte[] data = new byte[n];
            for (int i = 0; i < n; i++) data[i] = (byte) i;
            HttpRequest req = HttpRequest.newBuilder(URI.create(base + "/post"))
                    .POST(HttpRequest.BodyPublishers.ofByteArray(data))
                    .build();
            HttpResponse<String> res = client.send(req, HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
            line("bodies." + n + ".status", res.statusCode());
            line("bodies." + n + ".body", res.body());
        }
        HttpRequest streamed = HttpRequest.newBuilder(URI.create(base + "/post"))
                .POST(HttpRequest.BodyPublishers.ofInputStream(() -> new java.io.ByteArrayInputStream(bigBody())))
                .build();
        HttpResponse<Void> res = client.send(streamed, HttpResponse.BodyHandlers.discarding());
        line("bodies.streamed.status", res.statusCode());
        line("bodies.streamed.answer", res.headers().firstValue("x-answer").orElse("-"));

        HttpRequest lines = HttpRequest.newBuilder(URI.create(base + "/chunked")).GET().build();
        List<String> text = client.send(lines, HttpResponse.BodyHandlers.ofLines()).body().toList();
        line("bodies.lines.count", text.size());
        for (int i = 0; i < text.size(); i++) line("bodies.lines." + i, text.get(i));
    }

    static void headerValues(HttpClient client, String base) throws Exception {
        HttpRequest req = HttpRequest.newBuilder(URI.create(base + "/echo"))
                .header("X-Alpha", "one")
                .header("X-Beta", "two")
                .header("X-Gamma", "three")
                .header("X-Delta", "four")
                .GET()
                .build();
        HttpResponse<byte[]> res = client.send(req, HttpResponse.BodyHandlers.ofByteArray());
        String[] parts = new String(res.body(), StandardCharsets.UTF_8).split(" ");
        for (String p : parts) line("headers." + parts[0] + "." + p.length(), p);
        line("headers.answer", res.headers().firstValue("x-answer").orElse("-"));
        line("headers.count", res.headers().map().size());
    }

    static final class LibHttpHandler implements HttpHandler {
        public void handle(HttpExchange ex) throws IOException {
            String path = ex.getRequestURI().getPath();
            try {
                if (path.equals("/echo")) {
                    echo(ex);
                } else if (path.equals("/post")) {
                    post(ex);
                } else if (path.equals("/chunked")) {
                    chunked(ex);
                } else if (path.startsWith("/status/")) {
                    send(ex, Integer.parseInt(path.substring(8)), "text/plain", ("status " + path.substring(8)).getBytes(StandardCharsets.UTF_8));
                } else if (path.startsWith("/redirect/")) {
                    int left = Integer.parseInt(path.substring(10));
                    String next = left > 0 ? "/redirect/" + (left - 1) : "/echo";
                    ex.getResponseHeaders().set("Location", next);
                    send(ex, 302, "text/plain", ("to " + next).getBytes(StandardCharsets.UTF_8));
                } else if (path.equals("/loop")) {
                    ex.getResponseHeaders().set("Location", "/loop");
                    send(ex, 302, "text/plain", "loop".getBytes(StandardCharsets.UTF_8));
                } else if (path.equals("/slow")) {
                    try {
                        Thread.sleep(3000);
                    } catch (InterruptedException e) {
                        Thread.currentThread().interrupt();
                    }
                    send(ex, 200, "text/plain", "slow".getBytes(StandardCharsets.UTF_8));
                } else if (path.equals("/nope")) {
                    send(ex, 404, "text/plain", "nope".getBytes(StandardCharsets.UTF_8));
                } else {
                    send(ex, 400, "text/plain", path.getBytes(StandardCharsets.UTF_8));
                }
            } catch (RuntimeException e) {
                send(ex, 500, "text/plain", e.getClass().getSimpleName().getBytes(StandardCharsets.UTF_8));
            } finally {
                ex.close();
            }
        }

        void echo(HttpExchange ex) throws IOException {
            if (ex.getRequestMethod().equals("HEAD")) {
                ex.getResponseHeaders().set("X-Answer", "head");
                send(ex, 200, "text/plain", new byte[0]);
                return;
            }
            StringBuilder b = new StringBuilder();
            b.append(ex.getRequestMethod()).append(' ').append(ex.getRequestURI().getPath());
            b.append(" query=").append(ex.getRequestURI().getQuery() == null ? "-" : ex.getRequestURI().getQuery());
            b.append(" proto=").append(ex.getProtocol());
            b.append(" length=").append(ex.getRequestHeaders().get("X-Alpha"));
            TreeMap<String, String> seen = new TreeMap<>();
            ex.getRequestHeaders().forEach((k, v) -> {
                if (k.toLowerCase(Locale.ROOT).startsWith("x-")) seen.put(k.toLowerCase(Locale.ROOT), String.join(",", v));
            });
            for (Map.Entry<String, String> e : seen.entrySet()) b.append(' ').append(e.getKey()).append('=').append(e.getValue());
            ex.getResponseHeaders().set("X-Answer", "echo");
            send(ex, 200, "text/plain;charset=UTF-8", b.toString().getBytes(StandardCharsets.UTF_8));
        }

        void post(HttpExchange ex) throws IOException {
            byte[] body;
            try {
                body = readAll(ex.getRequestBody());
            } catch (IOException e) {
                body = new byte[0];
            }
            String text = "len " + body.length + " sha " + hexOf(body)
                    + " head " + (body.length > 3 ? hex(new byte[] {body[0], body[1], body[2]}) : "-");
            ex.getResponseHeaders().set("X-Answer", "post");
            send(ex, 201, "text/plain", text.getBytes(StandardCharsets.UTF_8));
        }

        void chunked(HttpExchange ex) throws IOException {
            ex.getResponseHeaders().set("X-Answer", "chunked");
            ex.getResponseHeaders().set("Content-Type", "text/plain");
            ex.sendResponseHeaders(200, 0);
            OutputStream out = ex.getResponseBody();
            out.write("first\n".getBytes(StandardCharsets.UTF_8));
            out.flush();
            out.write("second\n".getBytes(StandardCharsets.UTF_8));
            out.flush();
            out.write("third\n".getBytes(StandardCharsets.UTF_8));
            out.close();
        }

        static void send(HttpExchange ex, int code, String type, byte[] body) throws IOException {
            ex.getResponseHeaders().set("Content-Type", type);
            if (code == 204 || code == 304) {
                ex.sendResponseHeaders(code, -1);
                return;
            }
            ex.sendResponseHeaders(code, body.length);
            try (OutputStream out = ex.getResponseBody()) {
                out.write(body);
            }
        }
    }
}