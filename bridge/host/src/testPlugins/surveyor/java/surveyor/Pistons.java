package surveyor;

import io.papermc.paper.block.MovingPiston;
import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;

/** Blocks on their way with a piston. */
final class Pistons extends Part {
    private static String about(Block block) {
        return block.getState() instanceof MovingPiston moving ? moving.getMovingBlock().getMaterial() + " " + moving.getDirection()
                + (moving.isExtending() ? " out" : " back") + (moving.isPistonHead() ? " head" : " pushed") : block.getType().toString();
    }

    @Override
    void survey(int x, int y, int z) {
        put(x, y, z, "sticky_piston[facing=east]");
        Block near = put(x + 1, y, z, "stone");
        Block far = put(x + 2, y, z, "air");
        Block power = world.getBlockAt(x - 1, y, z);
        power.setType(Material.REDSTONE_BLOCK);
        when(() -> far.getType() == Material.MOVING_PISTON, () -> {
            say("pushed", about(far), about(near));
            when(() -> far.getType() == Material.STONE, () -> {
                power.setType(Material.AIR);
                when(() -> near.getType() == Material.MOVING_PISTON, () -> say("pulled", about(near), about(near.getRelative(BlockFace.WEST))));
            });
        });
    }
}
