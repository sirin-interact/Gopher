package gopher.extractor;

import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;

final class PackSample {
    public static void main(String[] arguments) throws Exception {
        Pack pack = new Pack();
        Pack.Table t = pack.table("sample");
        t.string("name", "first").uint("small", 1).uints("many", List.of(1, 70_000)).float64("real", 0.5).string("text", "Größe 한국어").end();
        t.string("name", "second").uint("small", 300).int64("late", -1).end();
        pack.table("empty");
        Files.write(Path.of(arguments[0]), PackEncoder.encode(pack));
    }
}
