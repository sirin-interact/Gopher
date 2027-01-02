package zookeeper;

import java.util.List;
import org.bukkit.Location;
import org.bukkit.entity.ArmorStand;
import org.bukkit.entity.Cow;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.entity.Zombie;

final class Answers extends Part {
    @Override
    void look() {
        Player alice = alice();
        ArmorStand stand = put(12.5, ArmorStand.class);
        Cow cow = put(12.5, Cow.class);
        cow.setAdult();
        for (LivingEntity one : List.of(alice, stand, cow)) {
            one.setNoActionTicks(77);
            same(77, one.getNoActionTicks(), "what " + one.getName() + " has not done");
            one.setHurtDirection(30);
            same(30f, one.getHurtDirection(), "where " + one.getName() + " is hurt");
        }
        Location from = alice.getLocation();
        Zombie zombie = put(from.getX(), Zombie.class);
        zombie.setAI(false);
        zombie.setAdult();
        zombie.getEquipment().clear();
        same(5, zombie.getPossibleExperienceReward(), "what a zombie is worth");
        int points = cow.getPossibleExperienceReward();
        check(points >= 1 && points <= 3, "a cow is worth " + points);
        zombie.teleport(from.clone().add(0, 0, 2));
        alice.damage(1, zombie);
        check(Math.abs(Math.IEEEremainder(alice.getHurtDirection() - (90 - from.getYaw()), 360)) < 1, "a zombie hurts from " + alice.getHurtDirection());
        zombie.remove();
        same(List.of(0f, 0f, 0f), way(stand), "where a stand goes");
        when(() -> cow.isOnGround() && cow.getPathfinder().moveTo(pen(20.5)), "a way for a cow", () ->
            when(() -> way(cow).equals(List.of(1f, 0f, 0f)), "a cow that goes ahead", () -> {
                cow.remove();
                stand.remove();
                done();
            }));
    }

    private static List<Float> way(LivingEntity one) {
        return List.of(one.getForwardsMovement(), one.getSidewaysMovement(), one.getUpwardsMovement());
    }
}
