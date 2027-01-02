package zookeeper;

import com.destroystokyo.paper.event.entity.CreeperIgniteEvent;
import java.util.List;
import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.block.Jukebox;
import org.bukkit.entity.Boat;
import org.bukkit.entity.Creeper;
import org.bukkit.entity.ElderGuardian;
import org.bukkit.entity.Guardian;
import org.bukkit.entity.Parrot;
import org.bukkit.entity.Skeleton;
import org.bukkit.entity.boat.OakBoat;
import org.bukkit.event.EventHandler;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.inventory.ItemStack;

@SuppressWarnings("deprecation")
final class Singles extends Part implements Listener {
    private boolean refuses = true;

    @EventHandler
    public void onLight(CreeperIgniteEvent event) {
        event.setCancelled(refuses);
    }

    @Override
    void look() {
        Guardian young = put(12.5, Guardian.class);
        Guardian elder = put(12.5, ElderGuardian.class);
        same(List.of(false, true), List.of(young.isElder(), elder.isElder()), "who is an elder guardian");
        young.remove();
        elder.remove();
        Boat boat = put(12.5, OakBoat.class);
        same(List.of(0.4, 0.2, -1.0, false), List.of(boat.getMaxSpeed(), boat.getOccupiedDeceleration(), boat.getUnoccupiedDeceleration(), boat.getWorkOnLand()), "a boat");
        boat.setMaxSpeed(2);
        boat.setWorkOnLand(true);
        same(List.of(2.0, 0.2, true), List.of(boat.getMaxSpeed(), boat.getOccupiedDeceleration(), boat.getWorkOnLand()), "a changed boat");
        boat.remove();
        creeper();
        snowAndMusic();
    }

    private void creeper() {
        zoo.getServer().getPluginManager().registerEvents(this, zoo);
        Creeper creeper = put(12.5, Creeper.class);
        creeper.setMaxFuseTicks(1000);
        creeper.ignite(alice());
        check(!creeper.isIgnited() && creeper.getIgniter() == null, "a creeper is lit although a plugin refuses");
        refuses = false;
        creeper.ignite(alice());
        check(creeper.isIgnited(), "a creeper is not lit");
        same(alice(), creeper.getIgniter(), "who has lit a creeper");
        creeper.setIgnited(false);
        creeper.setIgnited(true);
        same(null, creeper.getIgniter(), "who has lit it once more");
        creeper.remove();
        HandlerList.unregisterAll(this);
    }

    private void snowAndMusic() {
        Parrot parrot = put(12.5, Parrot.class);
        Block box = pen(13.5).getBlock();
        Block snow = pen(26.5).getBlock();
        box.setType(Material.JUKEBOX);
        check(!parrot.isDancing(), "a parrot dances without music");
        Skeleton skeleton = put(26.5, Skeleton.class);
        skeleton.setAware(false);
        skeleton.getEquipment().clear();
        skeleton.getEquipment().setHelmet(new ItemStack(Material.IRON_HELMET)); // or the sun sets it on fire, which melts the snow
        snow.setType(Material.POWDER_SNOW);
        Jukebox jukebox = (Jukebox) box.getState();
        jukebox.setRecord(new ItemStack(Material.MUSIC_DISC_13));
        jukebox.update();
        check(parrot.isDancing(), "a parrot does not dance");
        when(() -> skeleton.inPowderedSnowTime() >= 20, "a skeleton that freezes", () -> {
            box.setType(Material.AIR);
            snow.setType(Material.AIR);
            check(!parrot.isDancing(), "a parrot dances on");
            parrot.remove();
            skeleton.remove();
            done();
        });
    }
}
