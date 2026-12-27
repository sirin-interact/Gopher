package gopher.extractor;

import static gopher.extractor.Reflect.call;
import static gopher.extractor.Reflect.callStatic;
import static gopher.extractor.Reflect.game;
import static gopher.extractor.Reflect.get;
import static gopher.extractor.Reflect.getStatic;
import static gopher.extractor.Reflect.hasMethod;

import java.io.ByteArrayOutputStream;
import java.io.DataOutputStream;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;

/** Version, registry contents and the registry data sent during configuration. */
final class RegistryTables {
    private final Game game;
    private final Pack pack;

    RegistryTables(Game game, Pack pack) {
        this.game = game;
        this.pack = pack;
    }

    void version(String extractor) {
        Object version = callStatic(game("SharedConstants"), "getCurrentVersion");
        Object data = call(version, "dataVersion");
        Map<String, Object> entries = new LinkedHashMap<>();
        entries.put("extractor", extractor);
        entries.put("id", call(version, "id"));
        entries.put("name", call(version, "name"));
        entries.put("protocol", call(version, "protocolVersion"));
        entries.put("data_version", call(data, "version"));
        entries.put("series", call(data, "series"));
        entries.put("stable", call(version, "stable"));
        entries.put("data_pack_format", call(version, "packVersion", getStatic(game("server.packs.PackType"), "SERVER_DATA")));
        Pack.Table t = pack.table("meta");
        entries.forEach((key, value) -> t.string("key", key).string("value", value.toString()).end());
    }

    void registries() {
        List<String> synced = game.syncedRegistries.stream().map(Game::registryName).toList();
        Pack.Table t = pack.table("registry");
        game.registries.forEach((name, registry) -> {
            Object defaultKey = hasMethod(registry.getClass(), "getDefaultKey", 0) ? call(registry, "getDefaultKey") : "";
            t.string("name", name)
                .bool("builtin", game.isBuiltIn(name))
                .uint("sync_order", synced.indexOf(name) + 1)
                .string("default", Game.shortName(defaultKey.toString()))
                .strings("entries", Game.values(registry).stream().map(v -> Game.name(registry, v)).toList())
                .end();
        });
    }

    void syncedEntries() {
        Object operations = call(game.access, "createSerializationContext", getStatic(game("nbt.NbtOps"), "INSTANCE"));
        Pack.Table t = pack.table("registry_data");
        for (Object data : game.syncedRegistries) {
            String name = Game.registryName(data);
            Object registry = game.registry(name);
            Object codec = call(data, "elementCodec");
            for (Object value : Game.values(registry)) {
                Object tag = Json.result(call(codec, "encodeStart", operations, value));
                t.string("registry", name).string("entry", Game.name(registry, value)).bytes("nbt", networkForm(tag)).end();
            }
        }
    }

    private static byte[] networkForm(Object tag) {
        sortKeys(tag);
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        callStatic(game("nbt.NbtIo"), "writeAnyTag", tag, new DataOutputStream(out));
        return out.toByteArray();
    }

    /** Compounds iterate in identity order, which would make every run different. */
    @SuppressWarnings("unchecked")
    private static void sortKeys(Object tag) {
        if (game("nbt.CompoundTag").isInstance(tag)) {
            TreeMap<String, Object> sorted = new TreeMap<>((Map<String, Object>) get(tag, "tags"));
            Reflect.set(tag, "tags", sorted);
            sorted.values().forEach(RegistryTables::sortKeys);
        } else if (game("nbt.ListTag").isInstance(tag)) {
            ((Iterable<?>) tag).forEach(RegistryTables::sortKeys);
        }
    }
}
