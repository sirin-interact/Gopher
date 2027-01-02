package zookeeper;

import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import org.bukkit.GameMode;
import org.bukkit.Material;
import org.bukkit.entity.Piglin;
import org.bukkit.event.EventHandler;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.PiglinBarterEvent;
import org.bukkit.inventory.ItemStack;

final class Piglins extends Part implements Listener {
    private final List<Material> paid = new ArrayList<>();

    @EventHandler
    public void onBarter(PiglinBarterEvent event) {
        paid.add(event.getInput().getType());
    }

    @Override
    void look() {
        zoo.getServer().getPluginManager().registerEvents(this, zoo);
        alice().setGameMode(GameMode.SPECTATOR); // or it hunts her, and she takes what lies there
        Piglin piglin = put(2.5, Piglin.class);
        piglin.setImmuneToZombification(true);
        piglin.setAdult();
        piglin.getEquipment().setItemInMainHand(new ItemStack(Material.GOLDEN_SWORD)); // an empty hand would hold what it finds
        same(List.of(Set.of(), Set.of()), List.of(piglin.getBarterList(), piglin.getInterestList()), "what it likes at first");
        check(piglin.addBarterMaterial(Material.DIAMOND) && piglin.addMaterialOfInterest(Material.EMERALD), "it does not learn");
        check(!piglin.addBarterMaterial(Material.DIAMOND), "it learns the same once more");
        check(!piglin.removeBarterMaterial(Material.GOLD_INGOT), "it forgets gold");
        check(piglin.addBarterMaterial(Material.COAL) && piglin.removeBarterMaterial(Material.COAL), "it does not forget coal");
        same(List.of(Set.of(Material.DIAMOND), Set.of(Material.EMERALD)), List.of(piglin.getBarterList(), piglin.getInterestList()), "what it likes");
        piglin.setDancing(true);
        check(piglin.isDancing(), "it does not dance");
        piglin.setDancing(false);
        check(!piglin.isDancing(), "it does not stop");
        piglin.setDancing(30L);
        check(piglin.isDancing(), "it does not dance for a while");
        when(() -> !piglin.isDancing(), "the end of the dance", () -> {
            piglin.getWorld().dropItem(piglin.getLocation(), new ItemStack(Material.EMERALD)).setPickupDelay(0);
            when(() -> piglin.getInventory().contains(Material.EMERALD), "an emerald in its bag", () -> {
                piglin.getWorld().dropItem(piglin.getLocation(), new ItemStack(Material.DIAMOND)).setPickupDelay(0);
                when(() -> paid.contains(Material.DIAMOND), "a barter for a diamond", () -> {
                    piglin.remove();
                    alice().setGameMode(GameMode.SURVIVAL);
                    HandlerList.unregisterAll(this);
                    done();
                });
            });
        });
    }
}
