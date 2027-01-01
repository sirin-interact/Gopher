package gopher.plugin;

import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import gopher.boot.FeatureFlags;
import gopher.gen.FoundPack;
import gopher.gen.PackInfo;
import gopher.value.nbt.NbtJson;
import gopher.value.text.Texts;
import io.papermc.paper.datapack.Datapack;
import io.papermc.paper.datapack.DatapackRegistrar;
import io.papermc.paper.datapack.DatapackSource;
import io.papermc.paper.datapack.DiscoveredDatapack;
import io.papermc.paper.plugin.configuration.PluginMeta;
import java.io.IOException;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.nio.file.FileSystem;
import java.nio.file.FileSystems;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Collections;
import java.util.HashSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.NoSuchElementException;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Consumer;
import java.util.logging.Logger;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import org.bukkit.FeatureFlag;

/** All datapacks that there are while plugins bring their own. */
public final class DatapackShelf {
    private static final Map<String, Component> TITLES = new ConcurrentHashMap<>();
    private static final String META = "pack.mcmeta";
    private static final String JAR = "jar:";
    private static final String INSIDE = "!/";

    private final Map<String, DiscoveredDatapack> packs = new LinkedHashMap<>();
    private final Map<String, FoundPack> added = new LinkedHashMap<>();
    private final List<String> gone = new ArrayList<>();
    private final Logger logger;

    DatapackShelf(List<PackInfo> known, Logger logger) {
        this.logger = logger;
        for (PackInfo pack : known) {
            packs.put(pack.name(), new Entry(pack.name(), Component.text(pack.name()), Texts.fromBytes(pack.about()),
                    pack.own(), source(pack.source()), FeatureFlags.named(pack.features())));
        }
    }

    public static Component title(String pack) {
        return TITLES.getOrDefault(pack, Component.text(pack));
    }

    /** What the numbers of the core mean. */
    public static DatapackSource source(int number) {
        return switch (number) {
            case 0 -> DatapackSource.BUILT_IN;
            case 1 -> DatapackSource.FEATURE;
            case 2 -> DatapackSource.WORLD;
            default -> DatapackSource.PLUGIN;
        };
    }

    List<FoundPack> added() {
        return List.copyOf(added.values());
    }

    List<String> gone() {
        return gone;
    }

    public record Entry(String getName, Component getTitle, Component getDescription, boolean isRequired,
            DatapackSource getSource, Set<FeatureFlag> getRequiredFeatures) implements DiscoveredDatapack {
        @Override
        public Datapack.Compatibility getCompatibility() {
            return Datapack.Compatibility.COMPATIBLE;
        }
    }

    public static final class Wishes implements DatapackRegistrar.Configurer {
        private Component title;
        private boolean always;
        private boolean bottom;
        private boolean fixed;

        @Override
        public DatapackRegistrar.Configurer title(Component title) {
            this.title = title;
            return this;
        }

        @Override
        public DatapackRegistrar.Configurer autoEnableOnServerStart(boolean always) {
            this.always = always;
            return this;
        }

        @Override
        public DatapackRegistrar.Configurer position(boolean fixed, Datapack.Position position) {
            this.fixed = fixed;
            bottom = position == Datapack.Position.BOTTOM;
            return this;
        }
    }

    /** What one plugin gets to see. */
    DatapackRegistrar of(PluginMeta plugin) {
        return new Registrar(plugin);
    }

    public final class Registrar implements DatapackRegistrar {
        private final PluginMeta plugin;

        Registrar(PluginMeta plugin) {
            this.plugin = plugin;
        }

        @Override
        public boolean hasPackDiscovered(String name) {
            return packs.containsKey(name);
        }

        @Override
        public DiscoveredDatapack getDiscoveredPack(String name) {
            DiscoveredDatapack pack = packs.get(name);
            if (pack == null) {
                throw new NoSuchElementException("No pack with the name " + name + " was discovered");
            }
            return pack;
        }

        @Override
        public boolean removeDiscoveredPack(String name) {
            if (packs.remove(name) == null) {
                return false;
            }
            if (added.remove(name) == null) {
                gone.add(name);
            }
            return true;
        }

        @Override
        public Map<String, DiscoveredDatapack> getDiscoveredPacks() {
            return Collections.unmodifiableMap(packs);
        }

        @Override
        public DiscoveredDatapack discoverPack(URI uri, String id, Consumer<Configurer> wishes) throws IOException {
            return discoverPack(plugin, uri, id, wishes);
        }

        @Override
        public DiscoveredDatapack discoverPack(Path path, String id, Consumer<Configurer> wishes) throws IOException {
            return discoverPack(plugin, path, id, wishes);
        }

        @Override
        public DiscoveredDatapack discoverPack(PluginMeta owner, Path path, String id, Consumer<Configurer> wishes)
                throws IOException {
            return discoverPack(owner, path.toUri(), id, wishes);
        }

        @Override
        public DiscoveredDatapack discoverPack(PluginMeta owner, URI uri, String id, Consumer<Configurer> wishes)
                throws IOException {
            String place = uri.toString();
            int cut = place.indexOf(INSIDE);
            boolean jar = place.startsWith(JAR) && cut > 0;
            Path file = Path.of(jar ? URI.create(place.substring(JAR.length(), cut)) : uri).toAbsolutePath();
            String inside = jar ? trimmed(URI.create("file:/" + place.substring(cut + INSIDE.length())).getPath()) : "";
            Wishes own = new Wishes();
            wishes.accept(own);
            return add(owner.getName() + '/' + id, new Place(file, inside), own, id);
        }
    }

    /** A folder or an archive, and the folder in there. */
    private record Place(Path file, String inside) {
        String meta() throws IOException {
            if (Files.isDirectory(file)) {
                return Files.readString(file.resolve(inside).resolve(META));
            }
            try (FileSystem archive = FileSystems.newFileSystem(file)) {
                return new String(Files.readAllBytes(archive.getPath("/" + inside).resolve(META)), StandardCharsets.UTF_8);
            }
        }
    }

    private static String trimmed(String path) {
        String result = path.startsWith("/") ? path.substring(1) : path;
        return result.endsWith("/") ? result.substring(0, result.length() - 1) : result;
    }

    private DiscoveredDatapack add(String name, Place place, Wishes wishes, String id) {
        Component description;
        Set<FeatureFlag> features;
        try {
            JsonObject meta = JsonParser.parseString(place.meta()).getAsJsonObject();
            description = description(meta);
            features = features(meta);
        } catch (IOException | RuntimeException e) {
            logger.warning("The datapack " + name + " stays out, because its " + META + " cannot be read: " + e);
            return null;
        }
        Component title = wishes.title == null ? Component.text(id) : wishes.title;
        DiscoveredDatapack pack = new Entry(name, title, description, false, DatapackSource.PLUGIN, features);
        TITLES.put(name, title);
        packs.put(name, pack);
        added.put(name, new FoundPack(name, place.file.toString(), place.inside, wishes.always, wishes.bottom, wishes.fixed));
        return pack;
    }

    private static Component description(JsonObject meta) {
        JsonElement description = meta.getAsJsonObject("pack").get("description");
        return description == null ? Component.empty() : Texts.fromNbt(NbtJson.fromJson(description));
    }

    private static Set<FeatureFlag> features(JsonObject meta) {
        Set<String> names = new HashSet<>();
        if (meta.get("features") instanceof JsonObject features && features.get("enabled") instanceof JsonArray enabled) {
            enabled.forEach(name -> names.add(Key.key(name.getAsString()).asString()));
        }
        return FeatureFlags.named(names);
    }
}
