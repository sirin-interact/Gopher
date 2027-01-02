package surveyor;

import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.block.CreatureSpawner;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.minecart.SpawnerMinecart;
import org.bukkit.spawner.Spawner;

/** A spawner as a block and in a minecart. */
final class Spawners extends Part {
    private static boolean isBetween(int delay) {
        return delay >= 300 && delay < 320;
    }

    private static void slow(Spawner spawner) {
        spawner.setMaxSpawnDelay(320);
        spawner.setMinSpawnDelay(300);
    }

    @Override
    void survey(int x, int y, int z) {
        Block block = put(x, y, z, "spawner");
        Spawner copy = (Spawner) block.getState();
        slow(copy);
        boolean near = copy.isActivated();
        copy.setRequiredPlayerRange(1);
        boolean far = copy.isActivated();
        copy.setRequiredPlayerRange(-1);
        ((CreatureSpawner) copy).update();
        boolean anywhere = copy.isActivated() && ((Spawner) block.getState()).getRequiredPlayerRange() == -1;
        copy.resetTimer();
        boolean before = isBetween(((Spawner) block.getState()).getDelay());
        ((CreatureSpawner) copy).update();
        say("spawner", near, far, anywhere, isBetween(copy.getDelay()), before, isBetween(((Spawner) block.getState(false)).getDelay()));
        block.setType(Material.STONE);
        copy.resetTimer();
        say("spawner gone", block.getType(), copy.getSpawnedType());
        SpawnerMinecart cart = world.spawn(block.getLocation().add(0.5, 1, 0.5), SpawnerMinecart.class);
        slow(cart);
        cart.setSpawnedType(EntityType.PIG);
        near = cart.isActivated();
        cart.setRequiredPlayerRange(1);
        far = cart.isActivated();
        cart.setRequiredPlayerRange(-1);
        cart.resetTimer();
        say("spawner minecart", near, far, cart.isActivated(), isBetween(cart.getDelay()));
        cart.remove();
    }
}
