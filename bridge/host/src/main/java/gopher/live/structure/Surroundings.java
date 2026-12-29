package gopher.live.structure;

import java.lang.reflect.InvocationHandler;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.util.List;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.RegionAccessor;
import org.bukkit.World;
import org.bukkit.block.BlockState;
import org.bukkit.generator.LimitedRegion;
import org.bukkit.util.BlockVector;

/** A world around the place where a structure comes, for plugins that change the structure meanwhile. */
final class Surroundings {
    private final RegionAccessor region;
    private final BlockVector at;

    private Surroundings(RegionAccessor region, BlockVector at) {
        this.region = region;
        this.at = at;
    }

    static LimitedRegion of(RegionAccessor region, BlockVector at) {
        if (region instanceof LimitedRegion limited) {
            return limited;
        }
        Surroundings surroundings = new Surroundings(region, at);
        return (LimitedRegion) Proxy.newProxyInstance(Surroundings.class.getClassLoader(), new Class<?>[] {LimitedRegion.class},
                (proxy, method, arguments) -> surroundings.answer(proxy, method, arguments));
    }

    private World world() {
        return region instanceof World world ? world : Bukkit.getWorlds().getFirst();
    }

    private boolean contains(Object[] place) {
        return place[0] instanceof Location location
                ? world().isChunkLoaded(location.getBlockX() >> 4, location.getBlockZ() >> 4)
                : world().isChunkLoaded((Integer) place[0] >> 4, (Integer) place[2] >> 4);
    }

    private Object answer(Object proxy, Method method, Object[] arguments) throws Throwable {
        if (method.getDeclaringClass() == LimitedRegion.class && !method.isDefault()) {
            return switch (method.getName()) {
                case "getBuffer" -> 0;
                case "isInRegion" -> contains(arguments);
                case "getTileEntities" -> List.of();
                case "setBlockState" -> {
                    ((BlockState) arguments[3]).copy(new Location(world(), (Integer) arguments[0], (Integer) arguments[1],
                            (Integer) arguments[2])).update(true, false);
                    yield null;
                }
                case "getWorld" -> world();
                case "getCenterChunkX" -> at.getBlockX() >> 4;
                case "getCenterChunkZ" -> at.getBlockZ() >> 4;
                default -> null; // blocks and fluids tick by themselves
            };
        }
        try {
            return method.getDeclaringClass() == LimitedRegion.class
                    ? InvocationHandler.invokeDefault(proxy, method, arguments)
                    : method.invoke(region, arguments);
        } catch (InvocationTargetException e) {
            throw e.getCause();
        }
    }
}
