package gopher.live.terrain;

import gopher.value.Values;
import java.util.function.IntUnaryOperator;
import org.bukkit.HeightMap;

/** Height maps of land that is still being made. */
final class Heights {
    private Heights() {}

    /** The number that the game gives a map. */
    private static int numberOf(HeightMap map) {
        return switch (map) {
            case WORLD_SURFACE_WG -> 0;
            case WORLD_SURFACE -> 1;
            case OCEAN_FLOOR_WG -> 2;
            case OCEAN_FLOOR -> 3;
            case MOTION_BLOCKING -> 4;
            case MOTION_BLOCKING_NO_LEAVES -> 5;
        };
    }

    /** The first height above everything that counts, given the states of a column from the bottom up. */
    static int above(HeightMap map, int height, IntUnaryOperator stateAt) {
        int number = numberOf(map);
        for (int y = height - 1; y >= 0; y--) {
            if (Values.current().blocks().states().counts(stateAt.applyAsInt(y), number)) {
                return y + 1;
            }
        }
        return 0;
    }
}
