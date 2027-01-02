package surveyor;

import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.block.Conduit;
import org.bukkit.entity.Zombie;
import org.bukkit.util.Vector;

/** A conduit with a whole frame, then with a hole, then gone. */
final class Conduits extends Part {
    private static boolean frames(int x, int y, int z) {
        return x == 0 && Math.max(Math.abs(y), Math.abs(z)) == 2 || y == 0 && Math.max(Math.abs(x), Math.abs(z)) == 2
                || z == 0 && Math.max(Math.abs(x), Math.abs(y)) == 2;
    }

    private static String about(Conduit conduit) {
        boolean whole = conduit.getFrameBlocks().stream().allMatch(block -> block.getType() == Material.PRISMARINE);
        return conduit.isActive() + " " + conduit.isHunting() + ' ' + conduit.getFrameBlocks().size() + ' ' + conduit.getFrameBlockCount()
                + ' ' + conduit.getRange() + ' ' + whole;
    }

    @Override
    void survey(int x, int y, int z) {
        for (int dx = -2; dx <= 2; dx++) {
            for (int dy = -2; dy <= 2; dy++) {
                for (int dz = -2; dz <= 2; dz++) {
                    boolean inside = Math.max(Math.max(Math.abs(dx), Math.abs(dy)), Math.abs(dz)) < 2;
                    put(x + dx, y + dy, z + dz, inside ? "water" : frames(dx, dy, dz) ? "prismarine" : "glass");
                }
            }
        }
        Block block = put(x, y, z, "conduit[waterlogged=true]");
        Conduit copy = (Conduit) block.getState();
        say("conduit asleep", about(copy));
        when(copy::isActive, () -> {
            say("conduit", about(copy), copy.getHuntingArea().getMin().subtract(new Vector(x, y, z)), copy.getHuntingArea().getMax().subtract(new Vector(x, y, z)));
            Zombie zombie = world.spawn(block.getLocation().add(0.5, 4, 0.5), Zombie.class, one -> one.setAI(false));
            String before = copy.hasTarget() + " " + copy.getTarget();
            boolean changed = copy.setTarget(zombie);
            Conduit live = (Conduit) block.getState(false);
            say("target", before, changed, copy.setTarget(zombie), zombie.equals(copy.getTarget()), zombie.equals(live.getTarget()), live.hasTarget());
            say("no target", live.setTarget(null), live.setTarget(null), live.hasTarget());
            zombie.remove();
            world.getBlockAt(x, y + 2, z).setType(Material.GLASS, false);
            say("just a hole", about(copy));
            when(() -> !copy.isHunting(), () -> gone(block, copy, live));
        });
    }

    private void gone(Block block, Conduit copy, Conduit live) {
        say("conduit with a hole", about(copy));
        block.setType(Material.GLASS, false);
        say("conduit gone", about(copy), about(live));
    }
}
