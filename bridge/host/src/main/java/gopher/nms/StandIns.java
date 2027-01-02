package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.callStatic;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import gopher.live.Live;
import gopher.live.LiveServer;
import gopher.live.player.HostPlayer;
import gopher.live.player.RarePlayer;
import gopher.value.Values;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import java.io.File;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Map;
import java.util.Optional;
import java.util.UUID;
import java.util.WeakHashMap;
import org.bukkit.Bukkit;
import org.bukkit.World;

/** Players who are away, for whom plugins make an official player and its counterpart in the API to look at their files. */
public final class StandIns {
    private static final int PLAYERS_APART = 775;
    private static final String STATISTICS = "stats";
    private static final String RECIPES = "recipeBook";
    /** What an official player held right after its file was read. */
    private static final Map<Object, Compound> LOADED = new WeakHashMap<>();

    private StandIns() {}

    public static void fill(Object player, Object server, Object official) {
        HostPlayer host = (HostPlayer) player;
        set(host, "server", server);
        set(host, "entity", official);
        Object profile = call(official, "getGameProfile");
        Live.players().describeAbsent(host, (int) call(official, "getId"), (UUID) call(profile, "id"), (String) call(profile, "name"));
        host.official(official);
        EntityAccess.set(official, "bukkitEntity", host);
    }

    static Object storage() {
        Object storage = Official.allocate(type("world.level.storage.PlayerDataStorage"));
        set(storage, "fixerUpper", callStatic(type("util.datafix.DataFixers"), "getDataFixer"));
        return storage;
    }

    /** Where the files of a world are. Plugins that read them know it by the key of its dimension. */
    public static Path worldFolder(Object access, Object dimension) {
        World world = Bukkit.getWorld(Bridges.fromOfficialKey(call(dimension, "identifier")));
        if (world == null) {
            return null;
        }
        Path folder = world.getWorldFolder().toPath();
        Path below = folder.resolve(world.getEnvironment() == World.Environment.NETHER ? "DIM-1" : "DIM1");
        return world.getEnvironment() != World.Environment.NORMAL && Files.isDirectory(below) ? below : folder;
    }

    /** Since 26.1 it is not in the folder of a world any more. It is there before the first player has come, as plugins list what is in it. */
    public static File folder(Object storage) {
        String below = Values.current().protocol() < PLAYERS_APART ? "playerdata" : "players/data";
        File folder = ((LiveServer) Bukkit.getServer()).getLevelDirectory().resolve(below).toFile();
        folder.mkdirs();
        return folder;
    }

    private static Compound file(UUID id) {
        byte[] file = Live.core().serverOffline(id);
        return file == null || !(NbtReader.network(file) instanceof Compound data) ? null : data.without(STATISTICS);
    }

    public static Optional<Object> load(Object storage, Object who) {
        return Optional.ofNullable(file((UUID) call(who, "id"))).map(Bridges::toTag);
    }

    public static void save(Object storage, Object player) {
        saveData(EntityAccess.get(player, "bukkitEntity"));
    }

    public static void loadData(Object player) {
        HostPlayer host = (HostPlayer) player;
        Compound data = host.official() == null || Bukkit.getPlayer(host.getUniqueId()) != null ? null : file(host.getUniqueId());
        if (data == null) {
            return;
        }
        Object input = callStatic(type("world.level.storage.TagValueInput"), "create", constant(type("util.ProblemReporter"), "DISCARDING"),
                Internals.hollow().data().access, Bridges.toTag(data.without(RECIPES))); // the hollow server knows no recipes
        call(host.official(), "load", input);
        synchronized (LOADED) {
            LOADED.put(host.official(), Newcomers.saved(host.official()));
        }
    }

    /** Only what has changed goes into the file of somebody who is away. An official player does not know everything that is there. */
    public static void saveData(Object player) {
        HostPlayer host = (HostPlayer) player;
        if (Bukkit.getPlayer(host.getUniqueId()) == host) {
            RarePlayer.saveData(host);
            return;
        }
        Compound before;
        synchronized (LOADED) {
            before = LOADED.get(host.official());
        }
        Compound data = before == null || Bukkit.getPlayer(host.getUniqueId()) != null ? null : file(host.getUniqueId());
        if (data == null) {
            return;
        }
        Compound now = Newcomers.saved(host.official());
        Compound result = data;
        for (String key : now.entries().keySet()) {
            if (!now.get(key).equals(before.get(key))) {
                result = result.with(key, now.get(key));
            }
        }
        for (String key : before.entries().keySet()) {
            if (now.get(key) == null) {
                result = result.without(key);
            }
        }
        if (!Live.core().serverKeep(host.getUniqueId(), NbtWriter.network(result))) {
            throw new IllegalStateException(host.getName() + " is not away any more");
        }
    }

    public static void extra(Object player, Object output) {}
}
