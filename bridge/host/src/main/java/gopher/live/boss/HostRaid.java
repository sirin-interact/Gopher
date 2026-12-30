package gopher.live.boss;

import gopher.boot.HostContext;
import gopher.live.Live;
import gopher.live.world.HostWorld;
import gopher.synth.ClassSpec;
import gopher.value.data.Forms;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.persistent.DataContainer;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.Location;
import org.bukkit.Raid;
import org.bukkit.World;
import org.bukkit.boss.BossBar;
import org.bukkit.entity.Raider;
import org.bukkit.persistence.PersistentDataContainer;

/** A raid over a village. Once it is over it stays as it was seen last. */
public abstract class HostRaid implements Raid {
    private static final String CLASS = "org.bukkit.craftbukkit.CraftRaid";
    private static final int WORST_OMEN = 5;
    /** Plugins keep raids as keys, so each is only made once. */
    private static final Map<World, Map<Integer, HostRaid>> KNOWN = new HashMap<>();

    private HostWorld world;
    private int id;
    private volatile Compound state;
    private BossBar bar;
    private DataContainer data;

    public static void install(HostContext context) {
        context.synthesizer().register(ClassSpec.named(CLASS).extending(HostRaid.class.getName()));
        context.synthesizer().register(ClassSpec.named(FightBar.FIGHT).extending(FightBar.class.getName()));
        context.synthesizer().register(ClassSpec.named(HostDragonBattle.CLASS).extending(HostDragonBattle.class.getName()));
    }

    /** The raid that the core describes. */
    public static synchronized HostRaid of(HostWorld world, Compound state) {
        HostRaid raid = KNOWN.computeIfAbsent(world, ignored -> new ConcurrentHashMap<>()).computeIfAbsent(state.integer("id", 0), id -> {
            HostRaid fresh = HostContext.current().synthesizer().create(CLASS);
            fresh.world = world;
            fresh.id = id;
            return fresh;
        });
        raid.state = state;
        return raid;
    }

    public static synchronized void forget(HostRaid raid) {
        KNOWN.getOrDefault(raid.world, new ConcurrentHashMap<>()).remove(raid.id);
    }

    /** The world is closed. */
    public static synchronized void forget(World world) {
        KNOWN.remove(world);
    }

    public static List<Raid> in(HostWorld world) {
        List<Raid> raids = new ArrayList<>();
        List<Object> all = Nbt.elements(NbtReader.network(Live.core().worldGet(world.id(), "raids")));
        for (Object each : all == null ? List.of() : all) {
            raids.add(of(world, (Compound) each));
        }
        return raids;
    }

    private Compound now() {
        if (Live.onServerThread()) {
            in(world);
        }
        return state;
    }

    private void tell(String name, Object value) {
        Live.core().worldSet(world.id(), "raid:" + id, NbtWriter.network(Compound.of(name, value)));
    }

    @Override
    public boolean isStarted() {
        return now().flag("started", false);
    }

    @Override
    public long getActiveTicks() {
        return now().longInteger("ticks", 0);
    }

    @Override
    public int getBadOmenLevel() {
        return now().integer("omen", 0);
    }

    @Override
    public void setBadOmenLevel(int level) {
        if (level < 0 || level > WORST_OMEN) {
            throw new IllegalArgumentException("the level of an omen is between 0 and " + WORST_OMEN + ", not " + level);
        }
        tell("omen", level);
    }

    @Override
    public Location getLocation() {
        int[] at = (int[]) state.get("center");
        return new Location(world, at[0], at[1], at[2]);
    }

    @Override
    public RaidStatus getStatus() {
        return RaidStatus.valueOf(now().string("status").toUpperCase(Locale.ROOT));
    }

    @Override
    public int getSpawnedGroups() {
        return now().integer("spawned", 0);
    }

    @Override
    public int getTotalGroups() {
        return now().integer("groups", 0);
    }

    @Override
    public int getTotalWaves() {
        return now().integer("waves", 0);
    }

    public void setTotalWaves(int waves) {
        if (waves < 1) {
            throw new IllegalArgumentException("a raid has at least one wave, not " + waves);
        }
        tell("groups", waves);
    }

    @Override
    public float getTotalHealth() {
        return (float) now().decimal("health", 0);
    }

    @Override
    public Set<UUID> getHeroes() {
        Set<UUID> heroes = new HashSet<>();
        for (Object each : now().list("heroes")) {
            heroes.add(Forms.uuid((int[]) each));
        }
        return Set.copyOf(heroes);
    }

    @Override
    public List<Raider> getRaiders() {
        List<Raider> raiders = new ArrayList<>();
        if (now().get("raiders") instanceof int[] ids) {
            for (int each : ids) {
                if (Live.entities().byId(each) instanceof Raider raider) {
                    raiders.add(raider);
                }
            }
        }
        return List.copyOf(raiders);
    }

    public int getId() {
        return id;
    }

    public synchronized BossBar getBossBar() {
        if (bar == null) {
            bar = FightBar.of(() -> world, "raid:" + id);
        }
        return bar;
    }

    public synchronized PersistentDataContainer getPersistentDataContainer() {
        if (data == null) {
            data = DataContainer.of(state.get("data") instanceof Compound stored ? stored : Compound.EMPTY)
                    .onChange(changed -> tell("data", changed));
        }
        return data;
    }

    @Override
    public String toString() {
        return "CraftRaid{id=" + id + ", world=" + world.getName() + '}';
    }
}
