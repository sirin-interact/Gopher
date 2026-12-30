package gopher.live.boss;

import gopher.boot.HostContext;
import gopher.live.Live;
import gopher.live.world.HostWorld;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import io.papermc.paper.math.Position;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import org.bukkit.Location;
import org.bukkit.World;
import org.bukkit.boss.BossBar;
import org.bukkit.boss.DragonBattle;
import org.bukkit.entity.EnderCrystal;
import org.bukkit.entity.EnderDragon;

/** The fight against the dragon that guards a world. */
public abstract class HostDragonBattle implements DragonBattle {
    static final String CLASS = "org.bukkit.craftbukkit.boss.CraftDragonBattle";
    private static final String FIELD = "dragonFight";
    private static final Map<World, HostDragonBattle> KNOWN = new HashMap<>();

    private HostWorld world;
    private BossBar bar;

    /** Null for a world without such a fight. */
    public static synchronized HostDragonBattle of(HostWorld world) {
        if (read(world).isEmpty()) {
            return null;
        }
        return KNOWN.computeIfAbsent(world, ignored -> {
            HostDragonBattle battle = HostContext.current().synthesizer().create(CLASS);
            battle.world = world;
            battle.bar = FightBar.of(() -> world, "dragon");
            return battle;
        });
    }

    /** The world is closed. */
    public static synchronized void forget(World world) {
        KNOWN.remove(world);
    }

    private static Compound read(HostWorld world) {
        return NbtReader.network(Live.core().worldGet(world.id(), FIELD)) instanceof Compound fight ? fight : Compound.EMPTY;
    }

    private Compound now() {
        return read(world);
    }

    private void tell(String name, Object value) {
        Live.core().worldSet(world.id(), FIELD, NbtWriter.network(Compound.of(name, value)));
    }

    private <T> List<T> all(String name, Class<T> type) {
        List<T> found = new ArrayList<>();
        if (now().get(name) instanceof int[] ids) {
            for (int id : ids) {
                if (type.isInstance(Live.entities().byId(id))) {
                    found.add(type.cast(Live.entities().byId(id)));
                }
            }
        }
        return found;
    }

    @Override
    public EnderDragon getEnderDragon() {
        return Live.entities().byId(now().integer("dragon", -1)) instanceof EnderDragon dragon ? dragon : null;
    }

    @Override
    public BossBar getBossBar() {
        return bar;
    }

    @Override
    public Location getEndPortalLocation() {
        return now().get("portal") instanceof int[] at ? new Location(world, at[0], at[1], at[2]) : null;
    }

    @Override
    public boolean generateEndPortal(boolean withPortals) {
        boolean missing = getEndPortalLocation() == null;
        if (missing) {
            tell("podium", (byte) (withPortals ? 1 : 0));
        }
        return missing;
    }

    @Override
    public boolean hasBeenPreviouslyKilled() {
        return now().flag("before", false);
    }

    public void setPreviouslyKilled(boolean killed) {
        tell("before", (byte) (killed ? 1 : 0));
    }

    @Override
    public void initiateRespawn() {
        initiateRespawn(null);
    }

    public boolean initiateRespawn(Collection<EnderCrystal> crystals) {
        boolean rests = getRespawnPhase() == RespawnPhase.NONE;
        if (rests) {
            tell("call", crystals == null ? new int[0] : crystals.stream().mapToInt(EnderCrystal::getEntityId).toArray());
        }
        return rests && getRespawnPhase() != RespawnPhase.NONE;
    }

    @Override
    public RespawnPhase getRespawnPhase() {
        String stage = now().string("stage");
        return stage == null || stage.isEmpty() ? RespawnPhase.NONE : RespawnPhase.valueOf(stage.toUpperCase(Locale.ROOT));
    }

    @Override
    public boolean setRespawnPhase(RespawnPhase phase) {
        if (getRespawnPhase() == RespawnPhase.NONE) {
            return false;
        }
        tell("stage", phase == RespawnPhase.NONE ? "" : phase.name().toLowerCase(Locale.ROOT));
        return true;
    }

    @Override
    public void resetCrystals() {
        tell("dim", (byte) 1);
    }

    public int getGatewayCount() {
        return now().integer("gateways", 0);
    }

    public boolean spawnNewGateway() {
        int before = getGatewayCount();
        tell("gateway", Compound.EMPTY);
        return getGatewayCount() > before;
    }

    public void spawnNewGateway(Position at) {
        tell("gateway", new int[] {at.blockX(), at.blockY(), at.blockZ()});
    }

    public List<EnderCrystal> getRespawnCrystals() {
        return all("calling", EnderCrystal.class);
    }

    public List<EnderCrystal> getHealingCrystals() {
        return all("healing", EnderCrystal.class);
    }
}
