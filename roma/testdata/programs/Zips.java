// GZIP, Deflater and Inflater at every level, ZipOutputStream, ZipFile and JarFile.
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.zip.CRC32;
import java.util.zip.Deflater;
import java.util.zip.DeflaterOutputStream;
import java.util.zip.GZIPInputStream;
import java.util.zip.GZIPOutputStream;
import java.util.zip.Inflater;
import java.util.zip.InflaterInputStream;
import java.util.zip.InflaterOutputStream;
import java.util.zip.ZipEntry;
import java.util.zip.ZipFile;
import java.util.zip.ZipInputStream;
import java.util.zip.ZipOutputStream;
import java.util.jar.JarFile;
import java.util.jar.JarOutputStream;
import java.util.jar.Manifest;

public class Zips {
    static Path dir;

    static final class ZipsGzip extends GZIPOutputStream {
        ZipsGzip(java.io.OutputStream out) throws IOException {
            super(out);
        }

        void level(int value) {
            def.setLevel(value);
        }
    }

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void l(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void s(String label, Object value) {
        System.out.println(label + ": " + (value == null ? "null" : value));
    }

    static void b(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getSimpleName() + " " + t.getMessage());
    }

    interface ZipsJob {
        void run() throws Exception;
    }

    static void run(String label, ZipsJob body) {
        try {
            body.run();
        } catch (Throwable t) {
            err(label, t);
        }
    }

    static byte[] payload() {
        byte[] data = new byte[4096];
        for (int k = 0; k < data.length; k++) {
            data[k] = (byte) ((k < 1024) ? 'a' + (k % 7) : (k * 31 + (k / 13)) & 0xff);
        }
        return data;
    }

    static long crc(byte[] data, int len) {
        CRC32 crc = new CRC32();
        crc.update(data, 0, len);
        return crc.getValue();
    }

    public static void main(String[] args) throws Exception {
        dir = Files.createTempDirectory("zips");
        byte[] data = payload();
        l("data.crc", crc(data, data.length));
        deflaterLevels(data);
        inflaterDetails(data);
        gzipStreams(data);
        zipArchives(data);
        jarArchives(data);
        cleanup();
        System.out.println("zips.done: 1");
    }

    static void deflaterLevels(byte[] data) throws java.util.zip.DataFormatException {
        int[] levels = {Deflater.NO_COMPRESSION, 1, 3, 5, 7, 9, Deflater.BEST_COMPRESSION, Deflater.DEFAULT_COMPRESSION};
        for (int level : levels) {
            deflateRound("defl.lvl" + level, data, level, Deflater.DEFAULT_STRATEGY, true);
        }
        int[] strategies = {Deflater.DEFAULT_STRATEGY, Deflater.FILTERED, Deflater.HUFFMAN_ONLY};
        for (int strategy : strategies) {
            deflateRound("defl.strat" + strategy, data, 6, strategy, false);
        }
        run("defl.empty", () -> {
            byte[] packed = new byte[64];
            Deflater def = new Deflater(9);
            def.setInput(new byte[0]);
            def.finish();
            int n = def.deflate(packed);
            b("defl.empty.finished", def.finished());
            def.end();
            byte[] back = new byte[0];
            Inflater inf = new Inflater(true);
            inf.setInput(packed, 0, n);
            i("defl.empty.got", inf.inflate(back));
            b("defl.empty.done", inf.finished());
            inf.end();
        });
        run("defl.noFinish", () -> {
            byte[] packed = new byte[128];
            Deflater def = new Deflater(9);
            def.setInput(data, 0, 64);
            def.finish();
            int n = def.deflate(packed);
            def.end();
            byte[] back = new byte[64];
            Inflater inf = new Inflater(true);
            inf.setInput(packed, 0, n);
            i("defl.noFinish.got", inf.inflate(back));
            l("defl.noFinish.crc", crc(back, 64));
            inf.end();
        });
    }

    static void deflateRound(String label, byte[] data, int level, int strategy, boolean nowrap) throws java.util.zip.DataFormatException {
        byte[] packed = new byte[data.length * 2 + 64];
        Deflater def = new Deflater(level, nowrap);
        def.setStrategy(strategy);
        def.setInput(data);
        def.finish();
        int packedLen = def.deflate(packed);
        i(label + ".packedNonZero", packedLen > 0 ? 1 : 0);
        def.end();
        byte[] back = new byte[data.length + 16];
        Inflater inf = new Inflater(nowrap);
        inf.setInput(packed, 0, packedLen);
        int got = inf.inflate(back);
        i(label + ".inflated", got);
        l(label + ".crc", crc(back, got));
        b(label + ".finished", inf.finished());
        inf.end();
    }

    static void inflaterDetails(byte[] data) {
        byte[] packed = new byte[data.length * 2 + 64];
        Deflater def = new Deflater(9);
        def.setInput(data);
        def.finish();
        int packedLen = def.deflate(packed);
        def.end();
        run("infl.oneByteAtATime", () -> {
            Inflater inf = new Inflater(true);
            byte[] out = new byte[data.length];
            int total = 0;
            int feeds = 0;
            while (total < out.length) {
                int take = Math.min(1, packedLen - feeds);
                if (take <= 0) {
                    break;
                }
                inf.setInput(packed, feeds, take);
                feeds += take;
                int n = inf.inflate(out, total, out.length - total);
                if (n > 0) {
                    total += n;
                } else if (inf.needsInput() && feeds >= packedLen) {
                    break;
                }
            }
            i("infl.oneByte.total", total);
            l("infl.oneByte.crc", crc(out, total));
            b("infl.oneByte.finished", inf.finished());
            inf.end();
        });
        run("infl.truncated", () -> {
            Inflater inf = new Inflater(true);
            inf.setInput(packed, 0, packedLen / 2);
            byte[] out = new byte[data.length];
            int total = 0;
            int guard = 0;
            while (guard++ < 100000) {
                int n = inf.inflate(out, total, out.length - total);
                total += n;
                if (inf.finished()) {
                    break;
                }
                if (n == 0 && inf.needsInput()) {
                    break;
                }
            }
            i("infl.truncated.total", total);
            b("infl.truncated.finished", inf.finished());
            b("infl.truncated.needsInput", inf.needsInput());
            inf.end();
        });
        run("infl.stream", () -> {
            ByteArrayOutputStream raw = new ByteArrayOutputStream();
            try (DeflaterOutputStream dos = new DeflaterOutputStream(raw, new Deflater(Deflater.BEST_COMPRESSION))) {
                dos.write(data);
            }
            byte[] back = new byte[data.length];
            try (InflaterInputStream iis = new InflaterInputStream(new java.io.ByteArrayInputStream(raw.toByteArray()))) {
                int got = iis.readAllBytes().length;
                i("infl.stream.len", got);
            }
            ByteArrayOutputStream sink = new ByteArrayOutputStream();
            try (InflaterOutputStream ios = new InflaterOutputStream(sink)) {
                ios.write(raw.toByteArray());
            }
            i("infl.stream.outLen", sink.size());
            l("infl.stream.outCrc", crc(sink.toByteArray(), sink.size()));
        });
    }

    static void gzipStreams(byte[] data) {
        int[] levels = {0, 1, 2, 5, 9};
        for (int level : levels) {
            run("gzip.lvl" + level, () -> {
                ByteArrayOutputStream raw = new ByteArrayOutputStream();
                try (ZipsGzip gzos = new ZipsGzip(raw)) {
                    gzos.level(level);
                    gzos.write(data);
                }
                byte[] back = new byte[data.length];
                int got = 0;
                try (GZIPInputStream giz = new GZIPInputStream(new java.io.ByteArrayInputStream(raw.toByteArray()))) {
                    int n;
                    while ((n = giz.read(back, got, back.length - got)) > 0) {
                        got += n;
                    }
                }
                i("gzip.lvl" + level + ".len", got);
                l("gzip.lvl" + level + ".crc", crc(back, got));
            });
        }
        run("gzip.empty", () -> {
            ByteArrayOutputStream raw = new ByteArrayOutputStream();
            try (GZIPOutputStream gzos = new GZIPOutputStream(raw)) {
                gzos.write(new byte[0]);
            }
            try (GZIPInputStream giz = new GZIPInputStream(new java.io.ByteArrayInputStream(raw.toByteArray()))) {
                i("gzip.empty.len", giz.readAllBytes().length);
            }
        });
        run("gzip.badMagic", () -> {
            try (GZIPInputStream giz = new GZIPInputStream(new java.io.ByteArrayInputStream(new byte[] {1, 2, 3, 4, 5, 6, 7, 8, 9, 10}))) {
                i("gzip.badMagic.len", giz.readAllBytes().length);
            }
        });
        run("gzip.trailer", () -> {
            ByteArrayOutputStream raw = new ByteArrayOutputStream();
            try (GZIPOutputStream gzos = new GZIPOutputStream(raw)) {
                gzos.write(data);
            }
            byte[] cut = raw.toByteArray();
            byte[] shortStream = new byte[cut.length - 4];
            System.arraycopy(cut, 0, shortStream, 0, shortStream.length);
            try (GZIPInputStream giz = new GZIPInputStream(new java.io.ByteArrayInputStream(shortStream))) {
                byte[] back = giz.readAllBytes();
                i("gzip.trailer.len", back.length);
            }
        });
    }

    static void zipArchives(byte[] data) throws IOException {
        Path zipPath = dir.resolve("test.zip");
        byte[] stored = new byte[64];
        for (int k = 0; k < stored.length; k++) {
            stored[k] = (byte) k;
        }
        try (ZipOutputStream zos = new ZipOutputStream(Files.newOutputStream(zipPath))) {
            zos.setLevel(1);
            zos.setComment("zips-comment");
            ZipEntry text = new ZipEntry("entry.txt");
            zos.putNextEntry(text);
            zos.write(data);
            zos.closeEntry();
            ZipEntry bin = new ZipEntry("stored.bin");
            bin.setMethod(ZipEntry.STORED);
            bin.setSize(stored.length);
            bin.setCrc(crc(stored, stored.length));
            bin.setCompressedSize(stored.length);
            zos.putNextEntry(bin);
            zos.write(stored);
            zos.closeEntry();
            zos.putNextEntry(new ZipEntry("a/b.txt"));
            zos.write("nested".getBytes(java.nio.charset.StandardCharsets.US_ASCII));
            zos.closeEntry();
            zos.putNextEntry(new ZipEntry("dup.txt"));
            zos.write("first-second".getBytes(java.nio.charset.StandardCharsets.US_ASCII));
            zos.closeEntry();
        }
        try (ZipFile zf = new ZipFile(zipPath.toFile())) {
            s("zip.comment", zf.getComment());
            l("zip.count", zf.size());
            List<String> names = new ArrayList<>();
            var entries = zf.entries();
            while (entries.hasMoreElements()) {
                names.add(entries.nextElement().getName());
            }
            names.sort(java.util.Comparator.naturalOrder());
            s("zip.names", names.toString());
            for (var en = zf.entries(); en.hasMoreElements(); ) {
                ZipEntry e = en.nextElement();
                String name = e.getName();
                i("zip.method." + name, e.getMethod());
                l("zip.size." + name, e.getSize());
            }
            try (ZipInputStream zis = new ZipInputStream(Files.newInputStream(zipPath))) {
                ZipEntry e;
                while ((e = zis.getNextEntry()) != null) {
                    byte[] content = zis.readAllBytes();
                    i("zip.read." + e.getName(), content.length);
                    l("zip.readcrc." + e.getName(), crc(content, content.length));
                }
            }
        }
        run("zip.duplicate", () -> {
            Path plain = dir.resolve("plain.zip");
            try (ZipOutputStream zos = new ZipOutputStream(Files.newOutputStream(plain))) {
                zos.putNextEntry(new ZipEntry("x"));
                zos.closeEntry();
                zos.putNextEntry(new ZipEntry("x"));
                zos.write(1);
                zos.closeEntry();
            }
            l("zip.duplicate.written", Files.size(plain));
        });
        run("zip.putAfterClose", () -> {
            Path plain = dir.resolve("after.zip");
            try (ZipOutputStream zos = new ZipOutputStream(Files.newOutputStream(plain))) {
                zos.putNextEntry(new ZipEntry("y"));
                zos.closeEntry();
            }
            try (ZipOutputStream zos = new ZipOutputStream(Files.newOutputStream(plain))) {
                zos.close();
                zos.putNextEntry(new ZipEntry("z"));
                i("zip.putAfterClose", 1);
            }
        });
    }

    static void jarArchives(byte[] data) throws IOException {
        Path jarPath = dir.resolve("test.jar");
        Manifest man = new Manifest();
        man.getMainAttributes().putValue("Manifest-Version", "1.0");
        man.getMainAttributes().putValue("Main-Class", "Zips");
        man.getMainAttributes().putValue("Roma-Flavor", "plain");
        try (JarOutputStream jos = new JarOutputStream(Files.newOutputStream(jarPath), man)) {
            jos.putNextEntry(new ZipEntry("zips/"));
            jos.putNextEntry(new ZipEntry("zips/Inside.txt"));
            jos.write("inside".getBytes(java.nio.charset.StandardCharsets.US_ASCII));
            jos.closeEntry();
            jos.putNextEntry(new ZipEntry("bin/x.bin"));
            jos.write(data, 0, 512);
            jos.closeEntry();
        }
        try (JarFile jf = new JarFile(jarPath.toFile())) {
            Manifest jm = jf.getManifest();
            s("jar.mainClass", jm.getMainAttributes().getValue("Main-Class"));
            s("jar.flavor", jm.getMainAttributes().getValue("Roma-Flavor"));
            s("jar.version", jm.getMainAttributes().getValue("Manifest-Version"));
            l("jar.entryCount", jf.size());
            List<String> names = new ArrayList<>();
            var entries = jf.entries();
            while (entries.hasMoreElements()) {
                names.add(entries.nextElement().getName());
            }
            names.sort(java.util.Comparator.naturalOrder());
            s("jar.names", names.toString());
            ZipEntry inside = jf.getEntry("zips/Inside.txt");
            s("jar.entryName", inside.getName());
            try (var in = jf.getInputStream(inside)) {
                s("jar.entryText", new String(in.readAllBytes(), java.nio.charset.StandardCharsets.US_ASCII));
            }
            ZipEntry binary = jf.getEntry("bin/x.bin");
            try (var in = jf.getInputStream(binary)) {
                byte[] back = in.readAllBytes();
                i("jar.entryLen", back.length);
                l("jar.entryCrc", crc(back, back.length));
            }
        }
        run("jar.missing", () -> {
            try (JarFile jf = new JarFile(jarPath.toFile())) {
                s("jar.missing", jf.getEntry("nope.txt"));
            }
        });
    }

    static void cleanup() throws IOException {
        try (var walk = Files.walk(dir)) {
            List<Path> doomed = new ArrayList<>();
            walk.sorted(java.util.Comparator.reverseOrder()).forEach(doomed::add);
            doomed.remove(doomed.size() - 1);
            for (Path p : doomed) {
                Files.deleteIfExists(p);
            }
        }
        Files.deleteIfExists(dir);
    }
}