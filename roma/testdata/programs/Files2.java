// java.nio.file.Files and java.io.File inside a temporary directory.
import java.io.File;
import java.io.IOException;
import java.nio.file.DirectoryStream;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardCopyOption;
import java.nio.file.StandardOpenOption;
import java.nio.file.attribute.BasicFileAttributeView;
import java.nio.file.attribute.BasicFileAttributes;
import java.nio.file.attribute.FileTime;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.stream.Stream;

public class Files2 {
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

    static String rel(Path p) {
        return dir.relativize(p).toString().replace(File.separatorChar, '/');
    }

    static void err(String label, Path context, Throwable t) {
        String message = String.valueOf(t.getMessage());
        message = message.replace(dir.toString(), "<t>").replace(File.separatorChar, '/');
        System.out.println(label + ": " + t.getClass().getSimpleName() + " " + message);
    }

    interface Files2Job {
        void run() throws Exception;
    }

    static void run(String label, Path context, Files2Job body) {
        try {
            body.run();
        } catch (Throwable t) {
            err(label, context == null ? dir : context, t);
        }
    }

    static void attrs(String label, Path p) throws IOException {
        BasicFileAttributes a = Files.readAttributes(p, BasicFileAttributes.class);
        b(label + ".exists", Files.exists(p));
        b(label + ".isDir", a.isDirectory());
        b(label + ".isReg", a.isRegularFile());
        b(label + ".isLink", a.isSymbolicLink());
        l(label + ".size", a.size());
    }

    public static void main(String[] args) throws Exception {
        dir = Files.createTempDirectory("files2");
        createTree();
        readTree();
        walkSorted();
        copying();
        moving();
        deleting();
        oldFileApi();
        cleanup();
        System.out.println("files2.done: 1");
    }

    static void createTree() throws IOException {
        Path sub = dir.resolve("sub");
        Files.createDirectories(sub.resolve("deep"));
        Path a = dir.resolve("a.txt");
        Files.writeString(a, "alpha");
        Path b = dir.resolve("b.txt");
        Files.writeString(b, "beta-beta");
        Path empty = dir.resolve("empty.txt");
        Files.createFile(empty);
        Files.writeString(sub.resolve("c.txt"), "gamma");
        Files.writeString(sub.resolve("deep").resolve("d.txt"), "delta");
        b("cre.exists", Files.exists(a));
        b("cre.notExists", Files.exists(dir.resolve("missing.txt")));
        l("cre.size", Files.size(a));
        s("cre.type", Files.probeContentType(a));
        i("cre.isDir", Files.isDirectory(sub) ? 1 : 0);
        run("cre.dupFile", dir, () -> Files.createFile(a));
        run("cre.dupDirUnderFile", dir, () -> Files.createDirectories(dir.resolve("a.txt").resolve("x")));
        run("cre.dupCreateNew", dir, () -> Files.writeString(dir.resolve("b.txt"), "again", StandardOpenOption.CREATE_NEW));
        run("cre.readMissing", dir, () -> Files.readAllBytes(dir.resolve("gone.txt")));
    }

    static void readTree() throws IOException {
        Path a = dir.resolve("a.txt");
        s("rea.content", Files.readString(a));
        Path lines = dir.resolve("lines.txt");
        Files.writeString(lines, "one\ntwo\nthree");
        s("rea.lines", Files.readAllLines(lines).toString());
        l("rea.bytes", Files.readAllBytes(lines).length);
        try (Stream<String> st = Files.lines(lines)) {
            i("rea.longest", st.mapToInt(String::length).max().orElse(-1));
        }
        Files.setLastModifiedTime(lines, FileTime.fromMillis(1000000L));
        s("rea.lastMod", Files.getAttribute(lines, "lastModifiedTime"));
        l("rea.sizeAfterSet", Files.size(lines));
        i("rea.readAttr", Files.getAttribute(lines, "size") instanceof Long ? 1 : 0);
        BasicFileAttributeView view = Files.getFileAttributeView(lines, BasicFileAttributeView.class);
        s("rea.viewName", view.name());
        attrs("rea.b.txt", dir.resolve("b.txt"));
        attrs("rea.empty", dir.resolve("empty.txt"));
        attrs("rea.sub", dir.resolve("sub"));
        l("rea.countRegular", Files.walk(dir).filter(Files::isRegularFile).count());
    }

    static void walkSorted() throws IOException {
        List<String> names = new ArrayList<>();
        try (Stream<Path> walk = Files.walk(dir)) {
            walk.forEach(p -> names.add(rel(p)));
        }
        names.sort(Comparator.naturalOrder());
        for (String name : names) {
            s("walk." + name, name);
        }
        i("walk.count", names.size());
        List<String> shallow = new ArrayList<>();
        try (Stream<Path> walk = Files.walk(dir, 1)) {
            walk.forEach(p -> shallow.add(rel(p)));
        }
        shallow.sort(Comparator.naturalOrder());
        s("walk.depth1", shallow.toString());
        List<String> found = new ArrayList<>();
        try (Stream<Path> walk = Files.find(dir, 5, (p, f) -> f.isRegularFile() && p.getFileName().toString().endsWith(".txt"))) {
            walk.forEach(p -> found.add(rel(p)));
        }
        found.sort(Comparator.naturalOrder());
        s("walk.txtFiles", found.toString());
        List<String> listed = new ArrayList<>();
        try (DirectoryStream<Path> ds = Files.newDirectoryStream(dir, "*.txt")) {
            for (Path p : ds) {
                listed.add(p.getFileName().toString());
            }
        }
        listed.sort(Comparator.naturalOrder());
        s("walk.glob", listed.toString());
    }

    static void copying() throws IOException {
        Path a = dir.resolve("a.txt");
        Path copy = dir.resolve("a-copy.txt");
        Files.copy(a, copy);
        attrs("cop.a-copy", copy);
        s("cop.content", Files.readString(copy));
        Files.copy(a, copy, StandardCopyOption.REPLACE_EXISTING);
        l("cop.sizeAfter", Files.size(copy));
        Path sub = dir.resolve("sub");
        run("cop.intoDir", sub, () -> Files.copy(a, sub));
        Files.copy(a, sub.resolve("moved.txt"));
        s("cop.intoSub", Files.readString(sub.resolve("moved.txt")));
        run("cop.missingSource", dir, () -> Files.copy(dir.resolve("nope.txt"), dir.resolve("x.txt")));
        run("cop.dirToDir", dir, () -> Files.copy(sub, dir.resolve("sub2")));
    }

    static void moving() throws IOException {
        Path b = dir.resolve("b.txt");
        Path target = dir.resolve("sub").resolve("b.txt");
        Files.move(b, target);
        b("mov.gone", Files.exists(b));
        s("mov.new", Files.readString(target));
        run("mov.ontoSelf", target, () -> Files.move(target, target));
        Files.writeString(dir.resolve("src.txt"), "s");
        Files.writeString(dir.resolve("dst.txt"), "d");
        run("mov.exists", dir, () -> Files.move(dir.resolve("src.txt"), dir.resolve("dst.txt")));
        Files.move(dir.resolve("src.txt"), dir.resolve("dst.txt"), StandardCopyOption.REPLACE_EXISTING);
        s("mov.afterReplace", Files.readString(dir.resolve("dst.txt")));
        run("mov.missingDir", dir, () -> Files.move(dir.resolve("dst.txt"), dir.resolve("gone").resolve("x.txt")));
    }

    static void deleting() throws IOException {
        Path copy = dir.resolve("a-copy.txt");
        Files.delete(copy);
        b("del.gone", Files.notExists(copy));
        Files.deleteIfExists(dir.resolve("empty.txt"));
        b("del.empty", Files.exists(dir.resolve("empty.txt")));
        b("del.notExists", Files.deleteIfExists(dir.resolve("never.txt")));
        Path sub = dir.resolve("sub");
        run("del.nonEmptyDir", sub, () -> Files.delete(sub));
        run("del.deleteIfExistsDir", sub, () -> b("del.deleteIfExistsDir", Files.deleteIfExists(sub)));
        Path a = dir.resolve("a.txt");
        long before = Files.size(a);
        Files.write(a, new byte[0], StandardOpenOption.TRUNCATE_EXISTING);
        l("del.truncated", before + Files.size(a));
        try (Stream<Path> walk = Files.walk(dir)) {
            l("del.remaining", walk.count());
        }
    }

    static void oldFileApi() throws IOException {
        File base = new File(dir.toFile(), "old");
        b("file.mkdirsBefore", base.isDirectory());
        b("file.mkdirs", base.mkdirs());
        File inner = new File(base, "in");
        b("file.mkdir", inner.mkdir());
        File txt = new File(base, "f.txt");
        b("file.createNew", txt.createNewFile());
        b("file.exists", txt.exists());
        b("file.isFile", txt.isFile());
        b("file.isDir", txt.isDirectory());
        b("file.write", txt.setLastModified(1000000L));
        l("file.length", txt.length());
        Files.writeString(txt.toPath(), "old data");
        l("file.length2", txt.length());
        s("file.name", txt.getName());
        Path parent = new File(base, "g.txt").toPath().getParent();
        s("file.parent", dir.relativize(parent).toString().replace(File.separatorChar, '/'));
        s("file.canWrite", txt.canWrite());
        s("file.list", new File(dir.toFile(), "a.txt").list());
        File oldDir = new File(dir.toFile(), "old");
        String[] listed = oldDir.list();
        List<String> sorted = new ArrayList<>(List.of(listed));
        sorted.sort(Comparator.naturalOrder());
        s("file.list.sorted", sorted.toString());
        File dup = new File(base, "f.txt");
        b("file.rename", dup.renameTo(new File(base, "g.txt")));
        b("file.renameGone", new File(base, "f.txt").exists());
        File missing = new File(dir.toFile(), "absent");
        b("file.missingExists", missing.exists());
        b("file.deleteMissing", missing.delete());
        Path roundTrip = new File(base, "g.txt").toPath();
        s("file.roundTrip", dir.relativize(roundTrip).toString().replace(File.separatorChar, '/'));
        run("file.deleteNonEmpty", oldDir.toPath(), () -> b("file.deleteNonEmpty", oldDir.delete()));
    }

    static void cleanup() throws IOException {
        List<Path> doomed = new ArrayList<>();
        try (Stream<Path> walk = Files.walk(dir)) {
            walk.sorted(Comparator.reverseOrder()).forEach(doomed::add);
        }
        doomed.remove(doomed.size() - 1);
        for (Path p : doomed) {
            Files.deleteIfExists(p);
        }
        try (Stream<Path> left = Files.list(dir)) {
            b("end.empty", left.findAny().isEmpty());
        }
        Files.deleteIfExists(dir);
    }
}