package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.player;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.same;

import gopher.live.entity.HostEntity;
import gopher.value.nbt.Compound;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import org.bukkit.Location;
import org.bukkit.entity.Armadillo;
import org.bukkit.entity.Bat;
import org.bukkit.entity.Cod;
import org.bukkit.entity.Llama;
import org.bukkit.entity.Pig;
import org.bukkit.entity.Salmon;
import org.bukkit.entity.WanderingTrader;
import org.bukkit.entity.ZombieVillager;

/** What plugins tell single kinds of mobs to do. */
final class HerdChecks {
    private static final int ENTITY_ORDER = 841;

    private HerdChecks() {}

    private static Location place() {
        return new Location(world(), 10, 64, 10);
    }

    /** The fake core carries no orders out, but has to hear of them. */
    public static void animalsGetOrders() {
        Llama llama = world().spawn(place(), Llama.class);
        Llama other = world().spawn(place(), Llama.class);
        Armadillo armadillo = world().spawn(place(), Armadillo.class);
        Cod cod = world().spawn(place(), Cod.class);
        Salmon salmon = world().spawn(place(), Salmon.class);
        for (Runnable order : List.<Runnable>of(() -> llama.joinCaravan(other), llama::leaveCaravan, armadillo::rollUp, armadillo::rollOut,
                () -> cod.startFollowing(salmon), cod::stopFollowing)) {
            List<Integer> calls = core.record();
            order.run();
            holds(calls.contains(ENTITY_ORDER), "the core hears of it");
        }
    }

    public static void fishKnowTheirSchool() {
        Cod cod = world().spawn(place(), Cod.class);
        Salmon salmon = world().spawn(place(), Salmon.class);
        same(null, cod.getSchoolLeader());
        ((HostEntity) cod).field("school", Compound.builder().put("leader", salmon.getEntityId()).put("mates", 3).put("most", 8).build());
        same(List.of(salmon, 3, 8), List.of(cod.getSchoolLeader(), cod.getSchoolSize(), cod.getMaxSchoolSize()));
    }

    /** The core answers with both numbers, whichever a plugin sets. */
    public static void pigsAreHurried() {
        Pig pig = world().spawn(place(), Pig.class);
        same(List.of(0, 0), List.of(pig.getBoostTicks(), pig.getCurrentBoostTicks()));
        pig.setBoostTicks(200);
        same(List.of(200, 0), List.of(pig.getBoostTicks(), pig.getCurrentBoostTicks()));
        fails(IllegalArgumentException.class, () -> pig.setCurrentBoostTicks(201));
        fails(IllegalArgumentException.class, () -> pig.setCurrentBoostTicks(-1));
        pig.setCurrentBoostTicks(50);
        same(50, pig.getCurrentBoostTicks());
    }

    public static void mobsAreSentSomewhere() {
        Location there = new Location(world(), 3, 70, -4);
        Bat bat = world().spawn(place(), Bat.class);
        same(null, bat.getTargetLocation());
        bat.setTargetLocation(there);
        same(there, bat.getTargetLocation());
        bat.setTargetLocation(null);
        same(null, bat.getTargetLocation());
        WanderingTrader trader = world().spawn(place(), WanderingTrader.class);
        same(null, trader.getWanderingTowards());
        trader.setWanderingTowards(there);
        same(there, trader.getWanderingTowards());
        holds(trader.canDrinkMilk() && trader.canDrinkPotion(), "it drinks everything");
        trader.setCanDrinkMilk(false);
        holds(!trader.canDrinkMilk() && trader.canDrinkPotion(), "no milk");
        trader.setCanDrinkPotion(false);
        holds(!trader.canDrinkPotion(), "no potions");
    }

    /** The set is never a copy, so that changes reach the core. */
    public static void beingsExemptOthersFromCollisions() {
        UUID alice = player("Alice").getUniqueId();
        Pig pig = world().spawn(place(), Pig.class);
        Set<UUID> exempt = pig.getCollidableExemptions();
        holds(exempt.isEmpty() && !exempt.contains(alice), "nobody");
        for (Runnable order : List.<Runnable>of(() -> exempt.add(alice), () -> exempt.remove(alice))) {
            List<Integer> calls = core.record();
            order.run();
            holds(calls.contains(ENTITY_ORDER), "the core hears of it");
        }
        ((HostEntity) pig).field("exempt", new int[] {1, 2, 3, 4, 0, 0, 0, 5});
        same(Set.of(new UUID(0x1_0000_0002L, 0x3_0000_0004L), new UUID(0, 5)), exempt);
        holds(exempt.contains(new UUID(0, 5)), "the second one");
        List<Integer> calls = core.record();
        exempt.clear();
        same(2L, calls.stream().filter(op -> op == ENTITY_ORDER).count());
        holds(player("Alice").getCollidableExemptions().isEmpty(), "players have them, too");
    }

    public static void villagersHealInTheirTime() {
        ZombieVillager zombie = world().spawn(place(), ZombieVillager.class);
        zombie.setConversionTime(600, false);
        same(600, zombie.getConversionTime());
        zombie.setConversionTime(30, true);
        same(30, zombie.getConversionTime());
    }
}
