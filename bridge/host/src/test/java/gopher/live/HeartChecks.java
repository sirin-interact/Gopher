package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.same;

import gopher.value.Values;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.block.CreakingHeart;
import org.bukkit.entity.Creaking;

final class HeartChecks {
    private HeartChecks() {}

    private static Block heart(int x) {
        Block block = world().getBlockAt(x, 80, -40);
        block.setType(Material.CREAKING_HEART);
        return block;
    }

    public static void heartsTakeCreakings() {
        needsPack();
        if (Values.current().protocol() < 776) {
            return; // the API of these versions does not have it
        }
        Block block = heart(7);
        CreakingHeart heart = (CreakingHeart) block.getState();
        same(null, heart.getCreaking());
        same(null, heart.spawnCreaking());
        same(null, heart.spreadResin());
        Creaking creaking = world().spawn(block.getLocation(), Creaking.class);
        heart.setCreaking(creaking);
        same(creaking, heart.getCreaking());
        same(creaking, ((CreakingHeart) block.getState()).getCreaking());
        same(null, creaking.getHome());
        heart.update(); // writes what the copy has seen
        same(null, ((CreakingHeart) block.getState()).getCreaking());
        Block other = heart(8);
        ((CreakingHeart) other.getState()).setCreaking(creaking);
        same(creaking, ((CreakingHeart) other.getState(false)).getCreaking());
        Creaking far = Bukkit.getWorld("world_nether").spawn(new Location(Bukkit.getWorld("world_nether"), 0, 64, 0), Creaking.class);
        fails(IllegalArgumentException.class, () -> heart.setCreaking(far));
        fails(IllegalStateException.class, () -> ((CreakingHeart) Material.CREAKING_HEART.createBlockData().createBlockState()).setCreaking(null));
        core.extras().answers.put("creaking", creaking.getEntityId());
        core.extras().answers.put("resin", new int[] {7, 81, -40});
        same(creaking, heart.spawnCreaking());
        same(block.getLocation().add(0, 1, 0), heart.spreadResin());
        core.extras().answers.clear();
        creaking.remove();
        far.remove();
        block.setType(Material.AIR);
        other.setType(Material.AIR);
    }
}
