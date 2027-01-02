package gopher.live.entity;

import com.destroystokyo.paper.entity.Pathfinder;
import gopher.boot.HostContext;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.util.ArrayList;
import java.util.List;
import org.bukkit.Location;
import org.bukkit.World;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Mob;

/** Lets plugins send a mob somewhere. Its own goals may take it elsewhere later. */
public abstract class HostPathfinder implements Pathfinder {
    static final String CLASS = "com.destroystokyo.paper.entity.PaperPathfinder";

    /** Blocks to an entity that are close enough. */
    private static final int BESIDE = 1;
    private static final double MIDDLE = 0.5;
    /** Where the ways of a mob may lead: through closed and open doors, and along the surface of water. */
    private static final String PASSAGE = "passage";
    private static final String CLOSED = "closed";
    private static final String OPEN = "open";
    private static final String FLOATS = "floats";

    private HostMob mob;

    public static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(CLASS).extending(HostPathfinder.class.getName()));
    }

    static Pathfinder of(HostMob mob) {
        HostPathfinder finder = HostContext.current().synthesizer().create(CLASS);
        finder.mob = mob;
        return finder;
    }

    /** A way as it was when somebody asked. */
    public record Path(List<Location> getPoints, int getNextPointIndex, boolean canReachFinalPoint) implements PathResult {
        @Override
        public Location getNextPoint() {
            return getNextPointIndex < getPoints.size() ? getPoints.get(getNextPointIndex) : null;
        }

        @Override
        public Location getFinalPoint() {
            return getPoints.isEmpty() ? null : getPoints.getLast();
        }
    }

    private PathResult path(Object stored) {
        if (!(stored instanceof Compound way) || !(way.get("places") instanceof int[] places)) {
            return null;
        }
        World world = mob.getWorld();
        List<Location> points = new ArrayList<>();
        for (int i = 0; i + 2 < places.length; i += 3) {
            points.add(new Location(world, places[i], places[i + 1], places[i + 2]));
        }
        return new Path(List.copyOf(points), way.integer("next", 0), way.flag("reaches", false));
    }

    @Override
    public Mob getEntity() {
        return mob;
    }

    @Override
    public void stopPathfinding() {
        mob.order("halt", Compound.EMPTY);
    }

    @Override
    public boolean hasPath() {
        return getCurrentPath() != null;
    }

    @Override
    public PathResult getCurrentPath() {
        return path(mob.field("way"));
    }

    private Compound to(Location at, int reach) {
        if (!mob.getWorld().equals(at.getWorld())) {
            throw new IllegalArgumentException("the mob is in another world");
        }
        return Compound.of("to", List.of(at.getX(), at.getY(), at.getZ())).with("reach", reach);
    }

    @Override
    public PathResult findPath(Location at) {
        return findPath(at, 0);
    }

    public PathResult findPath(Entity target) {
        return findPath(target, BESIDE);
    }

    /** Newer versions also ask how close is close enough. */
    public PathResult findPath(Location at, int reach) {
        return path(mob.order("findWay", to(at, reach)));
    }

    public PathResult findPath(Entity target, int reach) {
        return findPath(target.getLocation(), reach);
    }

    @Override
    public boolean moveTo(Location at, double speed) {
        return mob.did("walk", to(at, 0).with("pace", speed));
    }

    @Override
    public boolean moveTo(LivingEntity target, double speed) {
        return moveTo((Entity) target, speed);
    }

    @Override
    public boolean moveTo(Entity target, double speed) {
        return mob.did("walk", to(target.getLocation(), BESIDE).with("pace", speed));
    }

    private boolean may(String where, boolean usually) {
        return mob.field(PASSAGE) instanceof Compound passage ? passage.flag(where, usually) : usually;
    }

    private void let(String where, boolean may) {
        mob.field(PASSAGE, Compound.of(where, Nbt.flag(may)));
    }

    public boolean canOpenDoors() {
        return may(CLOSED, false);
    }

    public void setCanOpenDoors(boolean may) {
        let(CLOSED, may);
    }

    public boolean canPassDoors() {
        return may(OPEN, true);
    }

    public void setCanPassDoors(boolean may) {
        let(OPEN, may);
    }

    public boolean canFloat() {
        return may(FLOATS, true);
    }

    public void setCanFloat(boolean may) {
        let(FLOATS, may);
    }

    @Override
    public boolean moveTo(PathResult path, double speed) {
        if (path == null || path.getFinalPoint() == null) {
            return false;
        }
        return moveTo(path.getFinalPoint().clone().add(MIDDLE, 0, MIDDLE), speed);
    }
}
