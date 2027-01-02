package surveyor;

import io.papermc.paper.math.Position;
import java.util.function.Consumer;
import org.bukkit.GameEvent;
import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.block.SculkCatalyst;
import org.bukkit.block.SculkSensor;
import org.bukkit.block.SculkShrieker;
import org.bukkit.block.data.BlockData;

/** A shrieker, a catalyst and sensors. */
final class Sculk extends Part {
    private static boolean shrieks(Block block) {
        return ((org.bukkit.block.data.type.SculkShrieker) block.getBlockData()).isShrieking();
    }

    @Override
    void survey(int x, int y, int z) {
        Block shrieker = put(x, y, z, "sculk_shrieker[can_summon=false]");
        ((SculkShrieker) shrieker.getState()).tryShriek(null);
        boolean before = shrieks(shrieker);
        ((SculkShrieker) shrieker.getState()).tryShriek(player);
        say("shrieker", before, shrieks(shrieker));
        shrieker.setType(Material.AIR);

        Block catalyst = put(x, y, z, "sculk_catalyst");
        BlockData asleep = catalyst.getBlockData();
        ((SculkCatalyst) catalyst.getState()).bloom(world.getBlockAt(x + 3, y, z), 20);
        say("catalyst", !catalyst.getBlockData().equals(asleep));
        when(() -> grows(x + 3, y - 1, z), () -> {
            say("sculk of a block", grows(x + 3, y - 1, z));
            ((SculkCatalyst) catalyst.getState(false)).bloom(Position.fine(x - 2.5, y, z + 0.5), 20);
            when(() -> grows(x - 3, y - 1, z), () -> {
                say("sculk of a place", grows(x - 3, y - 1, z));
                catalyst.setType(Material.AIR);
                sensor(x, y + 20, z);
            });
        });
    }

    private boolean grows(int x, int y, int z) {
        return world.getBlockAt(x, y, z).getType() == Material.SCULK || world.getBlockAt(x, y + 1, z).getType() == Material.SCULK_VEIN;
    }

    private void sensor(int x, int y, int z) {
        Block calibrated = put(x, y, z, "calibrated_sculk_sensor");
        int far = ((SculkSensor) calibrated.getState()).getListenerRange();
        Block block = put(x, y, z, "sculk_sensor");
        SculkSensor sensor = (SculkSensor) block.getState();
        int usual = sensor.getListenerRange();
        String wrong = "taken";
        try {
            sensor.setListenerRange(0);
        } catch (IllegalArgumentException e) {
            wrong = "refused";
        }
        sensor.setListenerRange(12);
        sensor.update();
        say("range", usual, far, wrong, ((SculkSensor) block.getState()).getListenerRange());
        hears(block, 11, heard -> {
            say("from 11 blocks", heard);
            ((SculkSensor) block.getState(false)).setListenerRange(4);
            hears(block, 6, again -> {
                say("from 6 blocks", again);
                block.setType(Material.AIR);
            });
        });
    }

    private void hears(Block block, int far, Consumer<Boolean> next) {
        world.sendGameEvent(null, GameEvent.BLOCK_PLACE, block.getLocation().add(far + 0.5, 0.5, 0.5).toVector());
        boolean[] heard = {false};
        int[] waited = {0};
        when(() -> {
            heard[0] |= ((org.bukkit.block.data.type.SculkSensor) block.getBlockData()).getPower() > 0;
            return ++waited[0] > 80; // then it listens again
        }, () -> next.accept(heard[0]));
    }
}
