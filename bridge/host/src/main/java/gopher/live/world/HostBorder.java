package gopher.live.world;

import gopher.boot.HostContext;
import gopher.gen.Border;
import gopher.live.Live;
import org.bukkit.Location;
import org.bukkit.World;
import org.bukkit.WorldBorder;
import org.bukkit.util.BoundingBox;

/** The border of a world, or one that only some players see. */
public abstract class HostBorder implements WorldBorder {
    static final String CLASS = "org.bukkit.craftbukkit.CraftWorldBorder";
    private static final double LARGEST = 5.9999968E7;
    private static final double FURTHEST = 2.9999984E7;
    private static final int TICKS_PER_SECOND = 20;
    private static final int MILLIS_PER_TICK = 50;
    private static final Border INITIAL = new Border(0, 0, LARGEST, LARGEST, 0, 0.2, 5, 5, 15);

    /** Null for a border of its own. */
    private HostWorld world;
    private Border own = INITIAL;
    private Runnable listener = () -> {};

    static HostBorder of(HostWorld world) {
        HostBorder border = HostContext.current().synthesizer().create(CLASS);
        border.attach(world);
        return border;
    }

    /** A plugin can provide its own subclass of the border of a world. */
    public final void attach(HostWorld world) {
        this.world = world;
    }

    /** A border that belongs to no world until it is given to a player. */
    public static HostBorder free() {
        return HostContext.current().synthesizer().create(CLASS);
    }

    /** Runs after every change. */
    public void onChange(Runnable listener) {
        this.listener = listener;
    }

    public Border current() {
        return world == null ? own : Live.core().worldBorder(world.id());
    }

    private void change(Border changed) {
        if (world == null) {
            own = changed;
            listener.run();
        } else {
            Live.core().worldSetBorder(world.id(), changed);
        }
    }

    @Override
    public World getWorld() {
        return world;
    }

    @Override
    public void reset() {
        change(INITIAL);
    }

    @Override
    public double getSize() {
        return current().size();
    }

    @Override
    public void setSize(double size) {
        changeSize(size, 0);
    }

    @Override
    public void changeSize(double size, long ticks) {
        if (size < 1 || size > LARGEST || ticks < 0) {
            throw new IllegalArgumentException("a border cannot get the size " + size + " in " + ticks + " ticks");
        }
        Border b = current();
        change(new Border(b.x(), b.z(), ticks == 0 ? size : b.size(), size, ticks * MILLIS_PER_TICK, b.damage(),
                b.buffer(), b.warn(), b.warnTime()));
    }

    @Override
    @SuppressWarnings("removal")
    public void setSize(double size, long seconds) {
        changeSize(size, seconds * TICKS_PER_SECOND);
    }

    @Override
    public Location getCenter() {
        Border b = current();
        return new Location(world, b.x(), 0, b.z());
    }

    @Override
    public void setCenter(double x, double z) {
        if (Math.abs(x) > FURTHEST || Math.abs(z) > FURTHEST) {
            throw new IllegalArgumentException("a border cannot be centered at " + x + ", " + z);
        }
        Border b = current();
        change(new Border(x, z, b.size(), b.target(), b.millis(), b.damage(), b.buffer(), b.warn(), b.warnTime()));
    }

    @Override
    public void setCenter(Location center) {
        setCenter(center.getX(), center.getZ());
    }

    @Override
    public double getDamageBuffer() {
        return current().buffer();
    }

    @Override
    public void setDamageBuffer(double blocks) {
        Border b = current();
        change(new Border(b.x(), b.z(), b.size(), b.target(), b.millis(), b.damage(), blocks, b.warn(), b.warnTime()));
    }

    @Override
    public double getDamageAmount() {
        return current().damage();
    }

    @Override
    public void setDamageAmount(double damage) {
        Border b = current();
        change(new Border(b.x(), b.z(), b.size(), b.target(), b.millis(), damage, b.buffer(), b.warn(), b.warnTime()));
    }

    @Override
    public int getWarningTimeTicks() {
        return current().warnTime() * TICKS_PER_SECOND;
    }

    @Override
    public void setWarningTimeTicks(int ticks) {
        Border b = current();
        change(new Border(b.x(), b.z(), b.size(), b.target(), b.millis(), b.damage(), b.buffer(), b.warn(),
                ticks / TICKS_PER_SECOND));
    }

    @Override
    @SuppressWarnings("removal")
    public int getWarningTime() {
        return current().warnTime();
    }

    @Override
    @SuppressWarnings("removal")
    public void setWarningTime(int seconds) {
        setWarningTimeTicks(seconds * TICKS_PER_SECOND);
    }

    @Override
    public int getWarningDistance() {
        return current().warn();
    }

    @Override
    public void setWarningDistance(int blocks) {
        Border b = current();
        change(new Border(b.x(), b.z(), b.size(), b.target(), b.millis(), b.damage(), b.buffer(), blocks, b.warnTime()));
    }

    @Override
    public boolean isInside(Location at) {
        Border b = current();
        double half = b.size() / 2;
        return (world == null || at.getWorld() == world) && Math.abs(at.getX() - b.x()) < half
                && Math.abs(at.getZ() - b.z()) < half;
    }

    /** Whether a part of a box is inside of a border and another one is not. */
    public static boolean crosses(Border b, BoundingBox box) {
        double half = b.size() / 2;
        BoundingBox inside = new BoundingBox(
                b.x() - half, box.getMinY() - 1, b.z() - half, b.x() + half, box.getMaxY() + 1, b.z() + half);
        return inside.overlaps(box) && !inside.contains(box);
    }

    @Override
    public double getMaxSize() {
        return LARGEST;
    }

    @Override
    public double getMaxCenterCoordinate() {
        return FURTHEST;
    }
}
