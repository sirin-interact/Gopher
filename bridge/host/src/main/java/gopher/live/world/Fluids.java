package gopher.live.world;

import gopher.boot.HostContext;
import gopher.value.block.FluidStates;
import gopher.value.nbt.Compound;
import io.papermc.paper.block.fluid.FluidData;
import io.papermc.paper.block.fluid.type.FallingFluidData;
import io.papermc.paper.block.fluid.type.FlowingFluidData;
import java.util.List;
import org.bukkit.Fluid;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.util.Vector;

/** Fluids in blocks. The core has a number for each state of each of them, which means the same everywhere. */
public final class Fluids {
    private Fluids() {}

    private static volatile FluidStates states;

    public static FluidData getFluidData(HostWorld self, int x, int y, int z) {
        return of(look(self, x, y, z, ""));
    }

    /** The one in a block that is not in a world yet. */
    public static FluidData of(int state) {
        FluidStates known = states;
        if (known == null) {
            known = new FluidStates(HostContext.current().pack());
            states = known;
        }
        return of(known.in(state));
    }

    private static FluidData of(Compound about) {
        return about.flag("source", false) ? new Falling(about)
                : about.integer("level", 0) > 0 ? new Flowing(about) : new State(about);
    }

    private static Compound look(HostWorld world, int x, int y, int z, String instead) {
        if (!world.isChunkLoaded(x >> 4, z >> 4)) {
            world.ask(() -> world.stateAt(x, y, z), 0); // brings the chunk, also for other threads than that of the server
        }
        return world.field("fluid:" + x + ',' + y + ',' + z + instead) instanceof Compound known ? known : Compound.EMPTY;
    }

    public static class State implements FluidData {
        private final Compound about;

        State(Compound about) {
            this.about = about;
        }

        private int number() {
            return about.integer("id", 0);
        }

        final boolean is(String what) {
            return about.flag(what, false);
        }

        /** The same fluid in another block. */
        private Compound in(Location place) {
            return look((HostWorld) place.getWorld(), place.getBlockX(), place.getBlockY(), place.getBlockZ(), "," + number());
        }

        @Override
        public Fluid getFluidType() {
            return about.string("type") instanceof String type ? Registry.FLUID.get(NamespacedKey.fromString(type)) : Fluid.EMPTY;
        }

        @Override
        public int getLevel() {
            return about.integer("level", 0);
        }

        @Override
        public boolean isSource() {
            return is("source");
        }

        @Override
        public float computeHeight(Location place) {
            return (float) in(place).decimal("height", 0);
        }

        @Override
        public Vector computeFlowDirection(Location place) {
            List<Object> flow = in(place).list("flow");
            return flow.size() < 3 ? new Vector() : new Vector((Double) flow.get(0), (Double) flow.get(1), (Double) flow.get(2));
        }

        /** Nothing can change it. */
        @Override
        public FluidData clone() {
            return this;
        }

        @Override
        public boolean equals(Object other) {
            return other instanceof State state && state.number() == number();
        }

        @Override
        public int hashCode() {
            return number();
        }

        @Override
        public String toString() {
            return about.string("type") + " " + getLevel();
        }
    }

    public static class Falling extends State implements FallingFluidData {
        Falling(Compound about) {
            super(about);
        }

        @Override
        public boolean isFalling() {
            return is("falling");
        }
    }

    public static final class Flowing extends Falling implements FlowingFluidData {
        Flowing(Compound about) {
            super(about);
        }
    }
}
