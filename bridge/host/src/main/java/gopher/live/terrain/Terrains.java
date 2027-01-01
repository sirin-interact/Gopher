package gopher.live.terrain;

import gopher.gen.Loc;
import gopher.gen.NewWorld;
import gopher.gen.WorldInfo;
import gopher.live.Live;
import gopher.live.world.HostWorld;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import io.papermc.paper.math.Position;
import java.util.HashMap;
import java.util.HashSet;
import java.util.Locale;
import java.util.Map;
import java.util.Random;
import java.util.Set;
import java.util.stream.Stream;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.World;
import org.bukkit.WorldCreator;
import org.bukkit.event.world.WorldInitEvent;
import org.bukkit.generator.ChunkGenerator;
import org.bukkit.plugin.Plugin;

/** Brings worlds and those who make their chunks together. Server thread only. */
public final class Terrains {
    private static final String BY_PLUGIN = "plugin";

    /** By the key of a world that the core has not announced yet. */
    private static final Map<String, Terrain> COMING = new HashMap<>();
    /** The keys of those for which the creator has chosen the spawn. Their generator is not asked for one. */
    private static final Set<String> CHOSEN = new HashSet<>();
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

    private static Loc chosen(WorldCreator creator) {
        Position at = CHOOSES ? creator.forcedSpawnPosition() : null;
        return at == null ? null
                : new Loc(0, at.blockX(), at.blockY(), at.blockZ(), creator.forcedSpawnYaw(), creator.forcedSpawnPitch());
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
            String under = under(creator.generator(), kind);
            kind = under.isEmpty() ? BY_PLUGIN : BY_PLUGIN + ';' + under;
            COMING.put(key, terrain);
        }
        Loc spawn = chosen(creator);
        if (spawn != null) {
            CHOSEN.add(key);
        }
        try {
            WorldInfo info = Live.core().worldCreate(new NewWorld(key, creator.name(),
                    creator.environment().ordinal(), creator.seed(), kind, creator.generateStructures(), creator.bonusChest(),
                    creator.hardcore(), spawn));
            return info == null ? null : Live.worlds().byId(info.w());
        } finally {
            CHOSEN.remove(key);
            COMING.remove(key);
        }
    }

    /** A world outlives the plugins when they start anew. Then it waits for its generator. */
    public static void resume(HostWorld world, WorldCreator creator) {
        Terrain terrain = of(creator);
        if (terrain != null && world.terrain() == null) {
            begin(world, terrain);
        }
    }

    private static void begin(HostWorld world, Terrain terrain) {
        terrain.settle(world);
        world.terrain(terrain);
        if (terrain.generator() != null) {
            world.getPopulators().addAll(terrain.generator().getDefaultPopulators(world));
        }
        watch(world);
    }

    private static void watch(HostWorld world) {
        if (!world.getPopulators().isEmpty()) {
            Populating.begin();
        }
    }

    public static void added(HostWorld world) {
        Terrain terrain = COMING.remove(world.getKey().toString());
        if (terrain != null) {
            begin(world, terrain);
        }
        Bukkit.getPluginManager().callEvent(new WorldInitEvent(world));
        if (terrain != null && terrain.generator() != null && !CHOSEN.contains(world.getKey().toString())) {
            Location spawn = terrain.generator().getFixedSpawnLocation(world, new Random(world.getSeed()));
            if (spawn != null) {
                world.setSpawnLocation(spawn);
            }
        }
        watch(world);
    }

    /** The generator that the settings of the server name, as Plugin or Plugin:id. Answers what belongs underneath, or null. */
    public static String wanted(String key, String name, String wanted) {
        String[] parts = wanted.split(":", 2);
        Plugin plugin = Bukkit.getPluginManager().getPlugin(parts[0]);
        String problem = null;
        if (plugin == null) {
            problem = "is not there";
        } else if (!plugin.isEnabled()) {
            problem = "is not enabled yet. It has to be loaded at STARTUP";
        }
        ChunkGenerator generator = null;
        if (problem == null) {
            generator = plugin.getDefaultWorldGenerator(name, parts.length > 1 ? parts[1] : null);
            if (generator == null) {
                problem = "has no generator for it";
            }
        }
        if (problem != null) {
            Live.logger().severe("The generator " + wanted + " of the world " + name + " cannot be used: the plugin " + problem);
            return null;
        }
        COMING.put(key, new Terrain(generator, null));
        return under(generator, "normal");
    }
}
