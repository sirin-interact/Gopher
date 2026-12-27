package gopher.value.block;

import java.util.HashMap;
import java.util.List;
import java.util.Map;
import org.bukkit.block.BlockFace;

/** The sixteen directions of signs, banners and heads. */
final class Rotations {
    private static final List<BlockFace> FACES = List.of(BlockFace.SOUTH, BlockFace.SOUTH_SOUTH_WEST,
            BlockFace.SOUTH_WEST, BlockFace.WEST_SOUTH_WEST, BlockFace.WEST, BlockFace.WEST_NORTH_WEST,
            BlockFace.NORTH_WEST, BlockFace.NORTH_NORTH_WEST, BlockFace.NORTH, BlockFace.NORTH_NORTH_EAST,
            BlockFace.NORTH_EAST, BlockFace.EAST_NORTH_EAST, BlockFace.EAST, BlockFace.EAST_SOUTH_EAST,
            BlockFace.SOUTH_EAST, BlockFace.SOUTH_SOUTH_EAST);

    private Rotations() {}

    static Map<String, BlockFace> byNumber() {
        Map<String, BlockFace> faces = new HashMap<>();
        FACES.forEach(face -> faces.put(Integer.toString(number(face)), face));
        return faces;
    }

    static int number(BlockFace face) {
        int number = FACES.indexOf(face);
        if (number < 0) {
            throw new IllegalArgumentException("a block cannot be turned to " + face);
        }
        return number;
    }
}
