package gopher.nms;

import static gopher.nms.Official.allocate;
import static gopher.nms.Official.call;
import static gopher.nms.Official.create;
import static gopher.nms.Official.get;
import static gopher.nms.Official.set;
import static gopher.nms.Official.type;

import gopher.live.Live;
import gopher.live.world.HostWorld;
import gopher.live.world.Sections;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.function.Consumer;
import java.util.function.IntConsumer;
import org.bukkit.block.Block;

/** The light of worlds in the core for plugins that ask the official light engine. */
public final class LevelLight {
    private static final String LEVEL = "lentLevel";
    private static final int NIBBLE = 15;

    private LevelLight() {}

    static Object engine(Object level) {
        Object engine = allocate(type("server.level.ThreadedLevelLightEngine"));
        set(engine, "levelHeightAccessor", level);
        set(engine, LEVEL, level);
        return engine;
    }

    public static Object layer(Object engine, Object kind) {
        Object level = get(engine, LEVEL);
        if (level == null) {
            return call(engine, Grafts.REPLACED + "getLayerListener", kind);
        }
        boolean sky = ((Enum<?>) kind).name().equals("SKY");
        Stand.Reply section = arguments -> section((HostWorld) LevelAccess.world(level), arguments[0], sky);
        Stand.Reply value = arguments -> {
            Block block = LevelAccess.block(level, arguments[0]);
            return (int) (sky ? block.getLightFromSky() : block.getLightFromBlocks());
        };
        return Stand.in(type("world.level.lighting.LayerLightEventListener"), Map.of("getDataLayerData", section, "getLightValue", value));
    }

    /** Null outside of the world and where it is dark. */
    private static Object section(HostWorld world, Object place, boolean sky) {
        int y = (int) call(place, "y");
        if (y < world.getMinHeight() >> 4 || y >= world.getMaxHeight() >> 4) {
            return null;
        }
        byte[] light = Live.core().blockLight(world.id(), (int) call(place, "x"), y, (int) call(place, "z"));
        byte[] half = new byte[Sections.VOLUME / 2];
        boolean dark = true;
        for (int i = 0; i < Sections.VOLUME; i++) {
            int value = light[light.length == 1 ? 0 : i] >> (sky ? 4 : 0) & NIBBLE;
            half[i / 2] |= (byte) (value << (i % 2) * 4);
            dark &= value == 0;
        }
        return dark ? null : create(type("world.level.chunk.DataLayer"), (Object) half);
    }

    /** The core lights every change by itself. */
    public static int relight(Object engine, Collection<Object> chunks, Consumer<Object> lit, IntConsumer done) {
        List<Object> all = List.copyOf(chunks);
        if (lit != null) {
            all.forEach(lit);
        }
        if (done != null) {
            done.accept(all.size());
        }
        return all.size();
    }

    public static int brightness(Object engine, Object position, int darker) {
        Object level = get(engine, LEVEL);
        if (level == null) {
            return (int) call(engine, Grafts.REPLACED + "getRawBrightness", position, darker);
        }
        Block block = LevelAccess.block(level, position);
        return Math.max(block.getLightFromBlocks(), block.getLightFromSky() - darker);
    }
}
