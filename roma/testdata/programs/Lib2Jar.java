// Jar and zip archives, gzip, deflate with a dictionary and the checksums,
// all in a temporary folder that the program removes again.
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.FileSystems;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.jar.Attributes;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.jar.JarInputStream;
import java.util.jar.JarOutputStream;
import java.util.jar.Manifest;
import java.util.zip.Adler32;
import java.util.zip.CRC32;
import java.util.zip.Checksum;
import java.util.zip.Deflater;
import java.util.zip.DeflaterOutputStream;
import java.util.zip.GZIPInputStream;
import java.util.zip.GZIPOutputStream;
import java.util.zip.Inflater;
import java.util.zip.InflaterInputStream;
import java.util.zip.ZipEntry;
import java.util.zip.ZipFile;
import java.util.zip.ZipInputStream;
import java.util.zip.ZipOutputStream;

public class Lib2Jar {
    static Path dir;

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

    interface Lib2JarJob {
        void run() throws Exception;
    }

    static void run(String label, Lib2JarJob body) {
        try {
            body.run();
        } catch (Throwable t) {
            err(label, t);
        }
    }

    static byte[] payload() {
        byte[] data = new byte[3000];
        for (int k = 0; k < data.length; k++) {
            data[k] = (byte) ((k < 512) ? 'a' + (k % 5) : (k * 37 + (k / 7)) & 0xff);
        }
        return data;
    }

    static byte[] text(String value) {
        return value.getBytes(StandardCharsets.UTF_8);
    }

    static long crc(byte[] data, int len) {
        CRC32 crc = new CRC32();
        crc.update(data, 0, len);
        return crc.getValue();
    }

    static long crc32c(byte[] data, int len) {
        java.util.zip.CRC32C checksum = new java.util.zip.CRC32C();
        checksum.update(data, 0, len);
        return checksum.getValue();
    }

    static long adler(byte[] data, int len) {
        Adler32 adler = new Adler32();
        adler.update(data, 0, len);
        return adler.getValue();
    }

    public static void main(String[] args) throws Exception {
        dir = Files.createTempDirectory("lib2jar");
        byte[] data = payload();
        l("payload.length", data.length);
        l("payload.crc32", crc(data, data.length));
        l("payload.crc32c", crc32c(data, data.length));
        l("payload.adler32", adler(data, data.length));
        checksums(data);
        gzip(data);
        deflateWithDictionary(data);
        zips(data);
        jars(data);
        cleanup();
        System.out.println("lib2jar.done: 1");
    }

    static void checksums(byte[] data) {
        Checksum[] all = {new CRC32(), new java.util.zip.CRC32C(), new Adler32()};
        String[] names = {"crc32", "crc32c", "adler32"};
        for (int k = 0; k < all.length; k++) {
            l("checksum." + names[k] + ".empty", all[k].getValue());
            all[k].update(data);
            l("checksum." + names[k] + ".full", all[k].getValue());
            all[k].reset();
            l("checksum." + names[k] + ".reset", all[k].getValue());
            all[k].update(data, 0, 0);
            l("checksum." + names[k] + ".zero", all[k].getValue());
            all[k].update(data, 0, 10);
            l("checksum." + names[k] + ".prefix", all[k].getValue());
        }
        CRC32 split = new CRC32();
        split.update(data, 0, 1000);
        split.update(data, 1000, 1000);
        split.update(data, 2000, 1000);
        l("checksum.splitEqualsWhole", split.getValue() == crc(data, data.length) ? 1 : 0);
        CRC32 zeros = new CRC32();
        zeros.update(new byte[16]);
        l("checksum.zeros", zeros.getValue());
        CRC32 oneByte = new CRC32();
        oneByte.update(new byte[] {0});
        l("checksum.oneZeroByte", oneByte.getValue());
        CRC32 oneByteOne = new CRC32();
        oneByteOne.update(new byte[] {1});
        l("checksum.oneByte", oneByteOne.getValue());
        run("checksum.negativeRange", () -> {
            CRC32 bad = new CRC32();
            bad.update(data, -1, 4);
            l("checksum.negativeRange.value", bad.getValue());
        });
        run("checksum.pastEnd", () -> {
            CRC32 bad = new CRC32();
            bad.update(data, 2990, 20);
            l("checksum.pastEnd.value", bad.getValue());
        });
    }

    static void gzip(byte[] data) throws IOException {
        ByteArrayOutputStream compressed = new ByteArrayOutputStream();
        GZIPOutputStream out = new GZIPOutputStream(compressed);
        out.write(data);
        out.finish();
        out.close();
        byte[] packed = compressed.toByteArray();
        l("gzip.length", packed.length);
        l("gzip.headerFirstByte", packed[0] & 0xff);
        l("gzip.headerSecondByte", packed[1] & 0xff);
        byte[] back = new byte[data.length + 8];
        try (InputStream in = new GZIPInputStream(new ByteArrayInputStream(packed))) {
            int total = 0;
            int read;
            while ((read = in.read(back, total, back.length - total)) > 0) {
                total += read;
            }
            l("gzip.roundTrip", total);
            l("gzip.roundTripCrc", crc(back, total));
        }
        ByteArrayOutputStream levels = new ByteArrayOutputStream();
        Lib2JarGzip fast = new Lib2JarGzip(levels);
        fast.level(Deflater.BEST_SPEED);
        fast.write(data);
        fast.finish();
        fast.close();
        l("gzip.bestSpeedLength", levels.size());
        ByteArrayOutputStream best = new ByteArrayOutputStream();
        Lib2JarGzip slow = new Lib2JarGzip(best);
        slow.level(Deflater.BEST_COMPRESSION);
        slow.write(data);
        slow.finish();
        slow.close();
        l("gzip.bestCompressionLength", best.size());
        try (InputStream in = new GZIPInputStream(new ByteArrayInputStream(best.toByteArray()))) {
            l("gzip.bestCompressionRead", in.readNBytes(data.length + 1).length);
        }
        run("gzip.truncated", () -> {
            byte[] shortInput = new byte[packed.length / 2];
            System.arraycopy(packed, 0, shortInput, 0, shortInput.length);
            try (InputStream in = new GZIPInputStream(new ByteArrayInputStream(shortInput))) {
                l("gzip.truncated.value", in.read(new byte[data.length]));
            }
        });
        run("gzip.empty", () -> {
            ByteArrayOutputStream emptyOut = new ByteArrayOutputStream();
            GZIPOutputStream empty = new GZIPOutputStream(emptyOut);
            empty.finish();
            empty.close();
            try (InputStream in = new GZIPInputStream(new ByteArrayInputStream(emptyOut.toByteArray()))) {
                l("gzip.empty.value", in.read(new byte[4]));
                l("gzip.emptyCrc", in.readNBytes(1).length);
            }
        });
        run("gzip.notGzip", () -> {
            try (InputStream in = new GZIPInputStream(new ByteArrayInputStream(data))) {
                l("gzip.notGzip.value", in.read(new byte[4]));
            }
        });
        Path gzipFile = dir.resolve("stream.gz");
        try (java.io.OutputStream disk = Files.newOutputStream(gzipFile)) {
            GZIPOutputStream onDisk = new GZIPOutputStream(disk);
            onDisk.write(data);
            onDisk.finish();
            onDisk.close();
        }
        l("gzip.fileSize", Files.size(gzipFile));
        try (InputStream in = Files.newInputStream(gzipFile)) {
            GZIPInputStream fromFile = new GZIPInputStream(in);
            byte[] read = fromFile.readNBytes(data.length + 1);
            l("gzip.fileRoundTrip", read.length);
            l("gzip.fileCrc", crc(read, read.length));
        }
    }

    static final class Lib2JarGzip extends GZIPOutputStream {
        Lib2JarGzip(java.io.OutputStream out) throws IOException {
            super(out);
        }

        void level(int value) {
            def.setLevel(value);
        }
    }

    static void deflateWithDictionary(byte[] data) throws IOException, java.util.zip.DataFormatException {
        byte[] dictionary = text("the quick brown fox jumps over the lazy dog ");
        byte[] repeated = new byte[600];
        for (int k = 0; k < repeated.length; k++) {
            repeated[k] = text("the quick brown fox")[k % 19];
        }
        run("deflate.withDictionary", () -> {
            ByteArrayOutputStream packedOut = new ByteArrayOutputStream();
            Deflater deflater = new Deflater(9, true);
            deflater.setDictionary(dictionary);
            deflater.setInput(repeated);
            deflater.finish();
            byte[] step = new byte[256];
            while (!deflater.finished()) {
                int produced = deflater.deflate(step);
                packedOut.write(step, 0, produced);
            }
            byte[] packed = packedOut.toByteArray();
            l("deflate.dictPacked", packed.length);
            l("deflate.dictCrc", crc(repeated, repeated.length));
            deflater.end();
            Inflater inflater = new Inflater(true);
            inflater.setDictionary(dictionary);
            inflater.setInput(packed, 0, packed.length);
            byte[] back = new byte[repeated.length + 16];
            int inflated = inflater.inflate(back);
            l("deflate.dictInflated", inflated);
            l("deflate.dictRoundTrip", crc(back, inflated));
            b("deflate.dictFinished", inflater.finished());
            inflater.end();
            Inflater missing = new Inflater(true);
            missing.setInput(packed, 0, packed.length);
            byte[] out = new byte[64];
            i("deflate.needsDictionary.value", missing.inflate(out));
            b("deflate.needsDictionary.needsDict", missing.needsDictionary());
            missing.end();
        });
        ByteArrayOutputStream wrapped = new ByteArrayOutputStream();
        Deflater wrappedDeflater = new Deflater(9);
        wrappedDeflater.setDictionary(dictionary);
        DeflaterOutputStream wrappedOut = new DeflaterOutputStream(wrapped, wrappedDeflater);
        wrappedOut.write(repeated);
        wrappedOut.finish();
        wrappedOut.close();
        l("deflate.wrappedLength", wrapped.size());
        byte[] unwrapped = new byte[repeated.length + 64];
        Deflater plain = new Deflater(9, true);
        plain.setInput(repeated);
        plain.finish();
        int plainLength = plain.deflate(unwrapped);
        plain.end();
        l("deflate.plainPacked", plainLength);
        Inflater plainInflater = new Inflater(true);
        plainInflater.setInput(unwrapped, 0, plainLength);
        byte[] plainBack = new byte[repeated.length + 16];
        l("deflate.plainInflated", plainInflater.inflate(plainBack));
        l("deflate.plainRoundTrip", crc(plainBack, repeated.length));
        plainInflater.end();
        ByteArrayOutputStream streamed = new ByteArrayOutputStream();
        DeflaterOutputStream deflating = new DeflaterOutputStream(streamed, new Deflater(9, true));
        deflating.write(data);
        deflating.finish();
        deflating.close();
        byte[] streamPacked = streamed.toByteArray();
        l("deflate.streamLength", streamPacked.length);
        try (InputStream in = new InflaterInputStream(new ByteArrayInputStream(streamPacked), new Inflater(true))) {
            byte[] got = in.readNBytes(data.length + 1);
            l("deflate.streamRoundTrip", got.length);
            l("deflate.streamCrc", crc(got, got.length));
        }
        run("deflate.truncatedInput", () -> {
            Inflater truncated = new Inflater(true);
            truncated.setInput(streamPacked, 0, streamPacked.length / 2);
            byte[] partial = new byte[data.length];
            int total = truncated.inflate(partial);
            l("deflate.truncatedInput.value", total);
            b("deflate.truncatedInput.finished", truncated.finished());
            truncated.end();
        });
        run("deflate.wrappedRoundTrip", () -> {
            try (InputStream in = new InflaterInputStream(new ByteArrayInputStream(wrapped.toByteArray()), wrappedInflater(dictionary))) {
                byte[] got = in.readNBytes(repeated.length + 1);
                l("deflate.wrappedRoundTrip.value", got.length);
                l("deflate.wrappedCrc", crc(got, repeated.length));
            }
        });
        run("deflate.emptyInput", () -> {
            Inflater empty = new Inflater();
            empty.setInput(new byte[0]);
            byte[] out = new byte[8];
            i("deflate.emptyInput.value", empty.inflate(out));
            b("deflate.emptyInput.needsInput", empty.needsInput());
            empty.end();
        });
    }

    static Inflater wrappedInflater(byte[] dictionary) {
        Inflater inflater = new Inflater();
        inflater.setDictionary(dictionary);
        return inflater;
    }

    static void zips(byte[] data) throws IOException {
        Path zip = dir.resolve("archive.zip");
        ZipOutputStream out = new ZipOutputStream(Files.newOutputStream(zip));
        ZipEntry stored = new ZipEntry("stored.txt");
        stored.setMethod(ZipEntry.STORED);
        stored.setSize(data.length);
        stored.setCompressedSize(data.length);
        stored.setCrc(crc(data, data.length));
        out.putNextEntry(stored);
        out.write(data);
        out.closeEntry();
        ZipEntry deflated = new ZipEntry("folder/deflated.txt");
        out.putNextEntry(deflated);
        out.write(data);
        out.closeEntry();
        ZipEntry empty = new ZipEntry("empty.txt");
        out.putNextEntry(empty);
        out.closeEntry();
        ZipEntry withComment = new ZipEntry("commented.txt");
        withComment.setComment("a comment");
        out.putNextEntry(withComment);
        out.write(text("content"));
        out.closeEntry();
        out.finish();
        out.close();
        l("zip.fileSize", Files.size(zip));
        try (ZipFile file = new ZipFile(zip.toFile())) {
            l("zip.entryCount", file.size());
            List<String> names = new ArrayList<>();
            file.stream().map(ZipEntry::getName).sorted().forEach(names::add);
            s("zip.names", String.join(";", names));
            ZipEntry read = file.getEntry("folder/deflated.txt");
            l("zip.deflatedSize", read.getSize());
            l("zip.deflatedCompressed", read.getCompressedSize());
            l("zip.deflatedCrc", read.getCrc());
            i("zip.deflatedMethod", read.getMethod());
            b("zip.deflatedDirectory", read.isDirectory());
            ZipEntry plain = file.getEntry("stored.txt");
            i("zip.storedMethod", plain.getMethod());
            l("zip.storedCrc", plain.getCrc());
            s("zip.comment", file.getEntry("commented.txt").getComment());
            s("zip.missingEntry", file.getEntry("nope.txt"));
            try (InputStream in = file.getInputStream(read)) {
                byte[] got = in.readNBytes(data.length + 1);
                l("zip.readLength", got.length);
                l("zip.readCrc", crc(got, got.length));
            }
        }
        try (ZipInputStream in = new ZipInputStream(Files.newInputStream(zip))) {
            ZipEntry entry;
            int total = 0;
            long sum = 0;
            while ((entry = in.getNextEntry()) != null) {
                total++;
                byte[] got = in.readNBytes(data.length + 1);
                sum += crc(got, got.length);
                s("zip.stream." + entry.getName(), got.length);
            }
            l("zip.streamEntries", total);
            l("zip.streamSum", sum);
        }
        run("zip.streamFromStream", () -> {
            ByteArrayOutputStream copy = new ByteArrayOutputStream();
            try (ZipInputStream source = new ZipInputStream(Files.newInputStream(zip));
                 ZipOutputStream target = new ZipOutputStream(copy)) {
                ZipEntry entry;
                while ((entry = source.getNextEntry()) != null) {
                    target.putNextEntry(new ZipEntry(entry.getName()));
                    target.write(source.readNBytes(data.length + 1));
                    target.closeEntry();
                }
            }
            l("zip.recopiedSize", copy.size());
            try (ZipFile again = new ZipFile(zip.toFile())) {
                l("zip.recopiedEntries", again.size());
            }
        });
        Path nested = dir.resolve("nested.zip");
        Map<String, Object> env = Map.of("create", "true");
        try (java.nio.file.FileSystem fs = FileSystems.newFileSystem(nested, env)) {
            Path root = fs.getPath("/");
            Path file = fs.getPath("/inner/data.txt");
            Files.createDirectories(file.getParent());
            Files.write(file, data);
            Path other = fs.getPath("/inner/other.txt");
            Files.write(other, text("other"));
            l("zip.fs.written", Files.size(file));
            List<String> listed = new ArrayList<>();
            try (java.util.stream.Stream<Path> walk = Files.walk(root)) {
                walk.sorted().forEach(p -> listed.add(p.toString()));
            }
            s("zip.fs.entries", String.join(";", listed));
        }
        l("zip.fs.fileSize", Files.size(nested));
        try (ZipFile onDisk = new ZipFile(nested.toFile())) {
            l("zip.fs.entryCount", onDisk.size());
            s("zip.fs.firstEntry", onDisk.entries().nextElement().getName());
            l("zip.fs.readLength", onDisk.getInputStream(onDisk.getEntry("inner/data.txt")).readNBytes(data.length + 1).length);
        }
        run("zip.notAZip", () -> {
            Path plainFile = dir.resolve("plain.txt");
            Files.write(plainFile, data);
            try (ZipFile wrong = new ZipFile(plainFile.toFile())) {
                l("zip.notAZip.value", wrong.size());
            }
        });
        run("zip.emptyZip", () -> {
            Path emptyZip = dir.resolve("empty.zip");
            try (ZipOutputStream emptyOut = new ZipOutputStream(Files.newOutputStream(emptyZip))) {
                emptyOut.finish();
            }
            try (ZipFile emptyFile = new ZipFile(emptyZip.toFile())) {
                l("zip.emptyZip.value", emptyFile.size());
            }
        });
    }

    static void jars(byte[] data) throws IOException {
        Path jar = dir.resolve("lib.jar");
        Manifest manifest = new Manifest();
        Attributes main = manifest.getMainAttributes();
        main.put(Attributes.Name.MANIFEST_VERSION, "1.0");
        main.put(Attributes.Name.MAIN_CLASS, "Lib2Jar");
        main.putValue("Multi-Release", "true");
        Attributes named = new Attributes();
        named.putValue("Specification-Title", "roma");
        named.putValue("Implementation-Title", "roma-lib");
        Map<String, Attributes> sections = manifest.getEntries();
        Attributes section = sections.get("Lib2Jar");
        if (section == null) {
            section = new Attributes();
            sections.put("Lib2Jar", section);
        }
        section.putAll(named);
        s("jar.sectionNames", sections.keySet().toString());
        JarOutputStream jarOut = new JarOutputStream(Files.newOutputStream(jar), manifest);
        jarOut.putNextEntry(new JarEntry("plain.txt"));
        jarOut.write(data);
        jarOut.closeEntry();
        jarOut.putNextEntry(new JarEntry("meta/"));
        jarOut.closeEntry();
        jarOut.putNextEntry(new JarEntry("meta/data.txt"));
        jarOut.write(text("nested"));
        jarOut.closeEntry();
        jarOut.putNextEntry(new JarEntry("META-INF/versions/9/patched.txt"));
        jarOut.write(text("java nine"));
        jarOut.closeEntry();
        jarOut.putNextEntry(new JarEntry("META-INF/versions/21/patched.txt"));
        jarOut.write(text("java twenty one"));
        jarOut.closeEntry();
        jarOut.finish();
        jarOut.close();
        l("jar.fileSize", Files.size(jar));
        try (JarFile in = new JarFile(jar.toFile())) {
            Manifest read = in.getManifest();
            s("jar.manifestVersion", read.getMainAttributes().getValue(Attributes.Name.MANIFEST_VERSION));
            s("jar.mainClass", read.getMainAttributes().getValue(Attributes.Name.MAIN_CLASS));
            s("jar.multiRelease", read.getMainAttributes().getValue("Multi-Release"));
            i("jar.entryCount", in.size());
            List<String> names = new ArrayList<>();
            in.stream().map(JarEntry::getName).sorted().forEach(names::add);
            s("jar.names", String.join(";", names));
            b("jar.isMultiRelease", in.isMultiRelease());
            JarEntry plainEntry = in.getJarEntry("plain.txt");
            l("jar.plainSize", plainEntry.getSize());
            l("jar.plainCrc", plainEntry.getCrc());
            b("jar.plainDirectory", plainEntry.isDirectory());
            s("jar.directoryEntry", in.getJarEntry("meta/"));
            b("jar.metaDirectoryIsDir", in.getJarEntry("meta/").isDirectory());
            s("jar.missingEntry", in.getJarEntry("nope.txt"));
            try (InputStream plainIn = in.getInputStream(plainEntry)) {
                byte[] got = plainIn.readNBytes(data.length + 1);
                l("jar.plainRead", got.length);
                l("jar.plainReadCrc", crc(got, got.length));
            }
            JarEntry versionNine = in.getJarEntry("META-INF/versions/9/patched.txt");
            try (InputStream versionIn = in.getInputStream(versionNine)) {
                s("jar.versionNine", new String(versionIn.readNBytes(32), StandardCharsets.UTF_8));
            }
            s("jar.versionedEntryNames", String.valueOf(in.getEntry("META-INF/versions/21/patched.txt") == null));
            Attributes attributes = read.getAttributes("Lib2Jar");
            s("jar.attributesTitle", attributes == null ? "none" : attributes.getValue("Specification-Title"));
            s("jar.attributesMissing", read.getAttributes("Other"));
            s("jar.attributeKeys", read.getAttributes("Lib2Jar").keySet().toString());
            s("jar.attributeNames", read.getMainAttributes().keySet().toString());
        }
        try (JarInputStream in = new JarInputStream(Files.newInputStream(jar))) {
            Manifest streamedManifest = in.getManifest();
            s("jar.streamManifestVersion", streamedManifest.getMainAttributes().getValue(Attributes.Name.MANIFEST_VERSION));
            JarEntry entry;
            int total = 0;
            while ((entry = in.getNextJarEntry()) != null) {
                total++;
                s("jar.stream." + entry.getName(), in.readNBytes(data.length + 1).length);
            }
            l("jar.streamEntries", total);
        }
        Path emptyJar = dir.resolve("empty.jar");
        try (JarOutputStream emptyOut = new JarOutputStream(Files.newOutputStream(emptyJar), new Manifest())) {
            emptyOut.finish();
        }
        try (JarFile emptyIn = new JarFile(emptyJar.toFile())) {
            l("jar.emptySize", emptyIn.size());
            s("jar.emptyMainClass", emptyIn.getManifest().getMainAttributes().getValue(Attributes.Name.MAIN_CLASS));
        }
        run("jar.noManifest", () -> {
            Path without = dir.resolve("nomani.jar");
            try (JarOutputStream bare = new JarOutputStream(Files.newOutputStream(without))) {
                bare.putNextEntry(new JarEntry("a.txt"));
                bare.write(data);
                bare.closeEntry();
                bare.finish();
            }
            try (JarFile bareIn = new JarFile(without.toFile())) {
                s("jar.noManifest.value", bareIn.getManifest());
                l("jar.noManifestEntries", bareIn.size());
            }
        });
        run("jar.fromZipWithJar", () -> {
            Path copied = dir.resolve("copy.zip");
            try (ZipFile source = new ZipFile(jar.toFile()); ZipOutputStream target = new ZipOutputStream(Files.newOutputStream(copied))) {
                source.stream().forEach(entry -> {
                    try {
                        target.putNextEntry(new ZipEntry(entry.getName()));
                        try (InputStream entryIn = source.getInputStream(entry)) {
                            target.write(entryIn.readNBytes(data.length + 1));
                        }
                        target.closeEntry();
                    } catch (IOException failure) {
                        throw new java.io.UncheckedIOException(failure);
                    }
                });
                target.finish();
            }
            try (JarFile asJar = new JarFile(copied.toFile())) {
                l("jar.copiedEntries", asJar.size());
                s("jar.copiedMainClass", asJar.getManifest().getMainAttributes().getValue(Attributes.Name.MAIN_CLASS));
            }
        });
    }

    static void cleanup() throws IOException {
        String[] names = new String[] {"archive.zip", "nested.zip", "plain.txt", "empty.zip", "stream.gz", "lib.jar", "empty.jar", "nomani.jar", "copy.zip"};
        int deleted = 0;
        for (String name : names) {
            Path path = dir.resolve(name);
            if (Files.deleteIfExists(path)) {
                deleted++;
            }
        }
        i("cleanup.deleted", deleted);
        long remaining = 0;
        try (java.util.stream.Stream<Path> walk = Files.list(dir)) {
            remaining = walk.count();
        }
        l("cleanup.remaining", remaining);
        b("cleanup.directoryRemoved", Files.deleteIfExists(dir));
        b("cleanup.gone", !Files.exists(dir));
    }
}