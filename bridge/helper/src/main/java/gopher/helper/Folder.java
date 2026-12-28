package gopher.helper;

import static gopher.helper.Reflect.call;
import static gopher.helper.Reflect.callStatic;
import static gopher.helper.Reflect.construct;
import static gopher.helper.Reflect.game;
import static gopher.helper.Reflect.getStatic;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardCopyOption;
import java.nio.file.attribute.BasicFileAttributes;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.function.BiPredicate;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.stream.Stream;

/** Upgrades what a level folder holds besides chunks and players: where its files are, level.dat and the saved data. */
final class Folder {
    /** The files below a data folder, in the names of both layouts. Those of plugins and of Paper have no upgrade. */
    private static final Map<Pattern, String> SAVED = Map.ofEntries(
        saved("command_storage(_.*)?", "COMMAND_STORAGE"),
        saved("(maps/last_id|idcounts)", "MAP_INDEX"),
        saved("(maps/\\d+|map_\\d+)", "MAP_DATA"),
        saved("(chunk_tickets|chunks)", "FORCED_CHUNKS"),
        saved("raids(_end)?", "RAIDS"),
        saved("(custom_boss_events|ender_dragon_fight|game_rules|random_sequences|scheduled_events|scoreboard|stopwatches|wandering_trader"
            + "|weather|world_border|world_clocks|world_gen_settings)", ""));

    private final Fixers fixers;
    private final Path root;
    private final List<String> broken = new ArrayList<>();

    private Folder(Fixers fixers, Path root) {
        this.fixers = fixers;
        this.root = root;
    }

    private static Map.Entry<Pattern, String> saved(String name, String type) {
        return Map.entry(Pattern.compile("(?:[a-z0-9_.-]+/)?(" + name + ")\\.dat"), type);
    }

    /** Returns the files that are broken and stay as they are, each with the reason. */
    static List<String> upgrade(Fixers fixers, Path root) throws IOException {
        Bootstrap.run();
        Folder folder = new Folder(fixers, root.toRealPath());
        folder.level();
        for (Path data : folder.dataFolders()) {
            folder.savedData(data);
        }
        return folder.broken;
    }

    private void level() throws IOException {
        Object source = callStatic(game("world.level.storage.LevelStorageSource"), "createDefault", root.getParent());
        Object access = call(source, "createAccess", root.getFileName().toString());
        Object upgraded;
        try {
            if (Reflect.hasGame("util.filefix.FileFixerUpper")) {
                Object files = callStatic(game("util.datafix.DataFixers"), "getFileFixer");
                Object progress = construct(game("util.worldupdate.UpgradeProgress"));
                upgraded = call(files, "fix", access, call(access, "getUnfixedDataTagWithFallback"), progress);
            } else {
                upgraded = call(access, "getDataTag");
            }
        } finally {
            call(access, "close");
        }
        Object data = call(call(upgraded, "convert", getStatic(game("nbt.NbtOps"), "INSTANCE")), "getValue");
        fixers.sign(data);
        Object level = construct(game("nbt.CompoundTag"));
        call(level, "put", "Data", data);
        write(level, root.resolve("level.dat"));
    }

    private List<Path> dataFolders() throws IOException {
        BiPredicate<Path, BasicFileAttributes> isData = (path, about) -> about.isDirectory() && path.endsWith("data") && !path.endsWith("players/data");
        try (Stream<Path> all = Files.find(root, 5, isData)) {
            return all.toList();
        }
    }

    private void savedData(Path folder) throws IOException {
        List<Path> files;
        try (Stream<Path> all = Files.find(folder, 3, (path, about) -> about.isRegularFile())) {
            files = all.toList();
        }
        for (Path file : files) {
            String type = typeOf(folder.relativize(file).toString().replace('\\', '/'));
            if (type == null || !Reflect.hasField(game("util.datafix.DataFixTypes"), type)) {
                continue;
            }
            Object upgraded = null;
            try {
                Object tag = callStatic(game("nbt.NbtIo"), "readCompressed", file, callStatic(game("nbt.NbtAccounter"), "unlimitedHeap"));
                int version = (Integer) call(tag, "getIntOr", "DataVersion", 1343);
                upgraded = version < fixers.current() ? fixers.upgrade(type, tag, version) : null;
            } catch (Exception e) {
                broken.add(file + ": " + e);
            }
            if (upgraded != null) {
                write(upgraded, file);
            }
        }
    }

    private static String typeOf(String name) {
        for (Map.Entry<Pattern, String> saved : SAVED.entrySet()) {
            Matcher matcher = saved.getKey().matcher(name);
            if (matcher.matches()) {
                return "SAVED_DATA_" + (saved.getValue().isEmpty() ? matcher.group(1).toUpperCase(Locale.ROOT) : saved.getValue());
            }
        }
        return null;
    }

    private static void write(Object tag, Path file) throws IOException {
        Path fresh = file.resolveSibling(file.getFileName() + ".new");
        callStatic(game("nbt.NbtIo"), "writeCompressed", tag, fresh);
        Files.move(fresh, file, StandardCopyOption.REPLACE_EXISTING, StandardCopyOption.ATOMIC_MOVE);
    }
}
