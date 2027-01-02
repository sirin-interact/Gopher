package gopher.live.terrain;

import gopher.gen.Loc;
import gopher.gen.NewWorld;
import gopher.gen.WorldInfo;
import gopher.live.Live;
import gopher.live.world.HostWorld;
import gopher.plugin.PluginHost;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import java.util.HashMap;
import java.util.Locale;
import java.util.Map;
import java.util.Random;
import java.util.function.BiFunction;
import java.util.logging.Level;
import java.util.stream.Stream;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.World;
import org.bukkit.WorldCreator;
import org.bukkit.event.world.WorldInitEvent;
import org.bukkit.generator.BiomeProvider;
import org.bukkit.generator.ChunkGenerator;
import org.bukkit.plugin.Plugin;

/** Brings worlds and those who make their chunks together. Server thread only. */
public final class Terrains {
    private static final String BY_PLUGIN = "plugin";

    /** By the key of a world that the core has not announced yet. */
    private static final Map<String, Terrain> COMING = new HashMap<>();
    /** Only newer versions let it choose. */
    private static final boolean CHOOSES = Stream.of(WorldCreator.class.getMethods())
            .anyMatch(method -> method.getName().equals("forcedSpawnPosition"));

    private Terrains() {}

    public static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(HostChunkData.CLASS).extending(HostChunkData.class.getName()));
        synthesizer.register(ClassSpec.named(HostBiomeGrid.CLASS).extending(HostBiomeGrid.class.getName()));
        synthesizer.register(ClassSpec.named(HostRegion.CLASS).extending(HostRegion.class.getName()));
    }

    /** Null when neither the blocks nor the biomes come from a plugin. */
    private static Terrain of(WorldCreator creator) {
        return creator.generator() == null && creator.biomeProvider() == null ? null
                : new Terrain(creator.generator(), creator.biomeProvider());
    }

    /** What the core puts underneath, empty for nothing. */
    private static String under(ChunkGenerator generator, String usual) {
        return generator == null || generator.shouldGenerateNoise() ? usual : "";
    }

    /** The core announces the new world before it answers. */
    public static World create(WorldCreator creator) {
        String kind = creator.type() == null ? "normal" : creator.type().name().toLowerCase(Locale.ROOT);
        String settings = creator.generatorSettings();
        if (settings != null && !settings.isEmpty()) {
            kind += ';' + settings;
        }
        String key = creator.key().toString();
        Terrain terrain = of(creator);
        if (terrain != null) {
            terrain.list(new PlannedWorld(creator)); // as on Paper there is no world when that fails
            COMING.put(key, terrain);
        }
        if (creator.generator() != null) {
            String under = under(creator.generator(), kind);
            kind = under.isEmpty() ? BY_PLUGIN : BY_PLUGIN + ';' + under;
        }
        Loc spawn = CHOOSES ? NewerCreators.spawn(creator) : null;
        try {
            WorldInfo info = Live.core().worldCreate(new NewWorld(key, creator.name(),
                    creator.environment().ordinal(), creator.seed(), kind, creator.generateStructures(), creator.bonusChest(),
                    creator.hardcore(), spawn));
            return info == null ? null : Live.worlds().byId(info.w());
        } finally {
            COMING.remove(key);
        }
    }

    /** A world outlives the plugins when they start anew. Then it waits for its generator or provider. */
    public static void resume(HostWorld world, WorldCreator creator) {
        Terrain terrain = of(creator);
        Terrain now = world.terrain();
        if (terrain != null && (now == null || terrain.generator() == null && now.generator() == null && now.biomes() == null)) {
            begin(world, terrain);
        }
    }

    private static void begin(HostWorld world, Terrain terrain) {
        terrain.settle(world);
        world.terrain(terrain);
        if (terrain.generator() != null) {
            world.getPopulators().addAll(terrain.generator().getDefaultPopulators(world));
        }
        PluginHost.current().subscriptions().refresh();
    }

    /** Whether the core has to ask for new chunks. Plugins may bring populators at any time. */
    public static boolean makeLand() {
        return worlds().anyMatch(world -> world.terrain() != null && world.terrain().hasWork());
    }

    /** Whether the core has to tell about new chunks although no plugin listens. */
    public static boolean populate() {
        return worlds().anyMatch(world -> !world.getPopulators().isEmpty());
    }

    private static Stream<HostWorld> worlds() {
        return Live.worlds().all().stream().map(HostWorld.class::cast);
    }

    public static void added(HostWorld world) {
        Terrain terrain = COMING.remove(world.getKey().toString());
        boolean begins = terrain != null && terrain.generator() != null
                && world.field("begun") instanceof Number begun && begun.intValue() == 0;
        BiomeProvider provider = terrain != null && terrain.biomes() != null ? null : provider(world);
        if (terrain == null && world.field("natural") instanceof Number natural && natural.intValue() != 0) {
            terrain = new Terrain(null, provider);
        } else if (terrain != null && provider != null) {
            terrain = new Terrain(terrain.generator(), provider);
        }
        if (terrain != null) {
            begin(world, terrain);
        }
        Bukkit.getPluginManager().callEvent(new WorldInitEvent(world));
        if (begins) {
            Location spawn = terrain.generator().getFixedSpawnLocation(world, new Random(world.getSeed()));
            if (spawn != null) {
                world.setSpawnLocation(spawn);
            }
        }
        PluginHost.current().subscriptions().refresh();
    }

    /** The generator that the settings of the server name, as Plugin or Plugin:id. Answers what belongs underneath, or null. */
    public static String wanted(String key, String name, String wanted) {
        ChunkGenerator generator = ask("generator", name, wanted, (plugin, id) -> plugin.getDefaultWorldGenerator(name, id));
        if (generator == null) {
            return null;
        }
        Terrain coming = COMING.get(key);
        COMING.put(key, coming == null ? new Terrain(generator, null) : coming.with(generator));
        return under(generator, "normal");
    }

    /** Who chooses the biomes of a world because the settings of the server say so, or null. */
    private static BiomeProvider provider(HostWorld world) {
        if (!(world.field("biomeProvider") instanceof String wanted) || wanted.isEmpty()) {
            return null;
        }
        try {
            return ask("biome provider", world.getName(), wanted, (plugin, id) -> plugin.getDefaultBiomeProvider(world.getName(), id));
        } catch (RuntimeException | LinkageError e) {
            Live.logger().log(Level.SEVERE, "The world " + world.getName() + " keeps its usual biomes, because " + wanted + " failed", e);
            return null;
        }
    }

    private static <T> T ask(String what, String world, String wanted, BiFunction<Plugin, String, T> question) {
        String[] parts = wanted.split(":", 2);
        Plugin plugin = Bukkit.getPluginManager().getPlugin(parts[0]);
        String problem;
        if (plugin == null) {
            problem = "is not there";
        } else if (!plugin.isEnabled()) {
            problem = "is not enabled yet. It has to be loaded at STARTUP";
        } else {
            T answer = question.apply(plugin, parts.length > 1 ? parts[1] : null);
            if (answer != null) {
                return answer;
            }
            problem = "has no " + what + " for it";
        }
        Live.logger().severe("The " + what + " " + wanted + " of the world " + world + " cannot be used: the plugin " + problem);
        return null;
    }
}
