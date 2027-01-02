package zookeeper;

import org.bukkit.Location;
import org.bukkit.entity.ComplexEntityPart;
import org.bukkit.entity.EnderDragon;
import org.bukkit.entity.EnderDragonPart;
import org.bukkit.util.Vector;

final class Dragons extends Part {
    @Override
    void look() {
        EnderDragon dragon = pen(12.5).getWorld().spawn(pen(12.5), EnderDragon.class, newborn -> newborn.setPodium(pen(30.5)));
        dragon.setAI(false);
        same(pen(30.5), dragon.getPodium(), "where a newborn dragon lands");
        dragon.setPodium(pen(40.5));
        same(pen(40.5), dragon.getPodium(), "where a dragon lands");
        dragon.setPodium(null);
        check(!pen(40.5).equals(dragon.getPodium()), "a dragon does not forget where it lands");

        same(8, dragon.getParts().size(), "the number of parts");
        same(dragon.getParts(), dragon.getParts(), "the same parts");
        double widest = 0;
        for (ComplexEntityPart part : dragon.getParts()) {
            same(dragon, part.getParent(), "the dragon of a part");
            check(part.isValid() && part.getBoundingBox().contains(part.getLocation().toVector().add(new Vector(0, 0.5, 0))), "a part is not where its box is");
            check(part.getLocation().distance(dragon.getLocation()) < 10, "a part is at " + part.getLocation());
            widest = Math.max(widest, part.getWidth());
        }
        same(5.0, widest, "how wide the body is");
        EnderDragonPart part = (EnderDragonPart) dragon.getParts().iterator().next();
        part.damage(10, alice()); // what nobody does hurts no dragon
        check(dragon.getHealth() < 200, "a hit on a part does not hurt the dragon");
        same(dragon.getHealth(), part.getHealth(), "the health of that part");
        check(part.getPassengers().isEmpty() && part.getScoreboardTags().isEmpty() && part.getFireTicks() <= 0, "a part has more than it should");
        dragon.remove();
        check(!part.isValid(), "a part stays");
        done();
    }
}
