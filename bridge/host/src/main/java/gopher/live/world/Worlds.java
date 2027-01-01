package gopher.live.world;

import gopher.boot.HostContext;
import gopher.gen.WorldInfo;
import gopher.live.boss.HostDragonBattle;
import gopher.live.boss.HostRaid;
import gopher.live.boss.WorldFights;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.UUID;
import java.util.concurrent.CopyOnWriteArrayList;
import org.bukkit.NamespacedKey;
import org.bukkit.World;

/** The loaded worlds, in the order in which the core named them. */
public final class Worlds {
    static final String CLASS = "org.bukkit.craftbukkit.CraftWorld";

    private final List<HostWorld> loaded = new CopyOnWriteArrayList<>();
    /** By their numbers, which the core never gives out twice. */
    private volatile HostWorld[] numbered = {};

    public static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(CLASS).extending(HostWorld.class.getName())
                .traits(NewerWorld.class.getName(), WorldSettings.class.getName(), WorldSearches.class.getName(),
                        NewerSearches.class.getName(), WorldFights.class.getName(), Fluids.class.getName()));
        synthesizer.register(ClassSpec.named(HostChunk.CLASS).extending(HostChunk.class.getName()));
        synthesizer.register(ClassSpec.named(HostChunkSnapshot.CLASS).extending(HostChunkSnapshot.class.getName()));
        synthesizer.register(ClassSpec.named(HostBlock.CLASS).extending(HostBlock.class.getName()).traits(OlderBlock.class.getName()));
        synthesizer.register(ClassSpec.named(HostBorder.CLASS).extending(HostBorder.class.getName()));
    }

    public HostWorld add(WorldInfo info) {
        HostWorld world = HostContext.current().synthesizer().create(CLASS);
        world.describe(info);
        HostWorld[] all = Arrays.copyOf(numbered, Math.max(numbered.length, info.w() + 1));
        all[info.w()] = world;
        numbered = all;
        loaded.add(world);
        return world;
    }

    public void remove(int id) {
        HostWorld world = byId(id);
        if (loaded.remove(world)) {
            HostWorld[] others = numbered.clone();
            others[id] = null;
            numbered = others;
            HostRaid.forget(world);
            HostDragonBattle.forget(world);
        }
    }

    public List<World> all() {
        return new ArrayList<>(loaded);
    }

    /** The world with this number of the core, or null. */
    public HostWorld byId(int id) {
        HostWorld[] all = numbered;
        return id >= 0 && id < all.length ? all[id] : null;
    }

    public World byName(String name) {
        for (HostWorld world : loaded) {
            if (world.getName().equalsIgnoreCase(name)) {
                return world;
            }
        }
        return null;
    }

    public World byUid(UUID id) {
        for (HostWorld world : loaded) {
            if (world.getUID().equals(id)) {
                return world;
            }
        }
        return null;
    }

    public World byKey(NamespacedKey key) {
        for (HostWorld world : loaded) {
            if (world.getKey().equals(key)) {
                return world;
            }
        }
        return null;
    }

    /** The number of a world, which a plugin may have implemented itself. */
    public static int idOf(World world) {
        if (world instanceof HostWorld host) {
            return host.id();
        }
        throw new IllegalArgumentException(world == null ? "the location has no world"
                : world.getName() + " is not a world of this server");
    }
}
