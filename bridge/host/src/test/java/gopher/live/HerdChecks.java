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
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.entity.Armadillo;
import org.bukkit.entity.Bat;
import org.bukkit.entity.Cod;
import org.bukkit.entity.Creaking;
import org.bukkit.entity.Dolphin;
import org.bukkit.entity.Evoker;
import org.bukkit.entity.Frog;
import org.bukkit.entity.Llama;
import org.bukkit.entity.MagmaCube;
import org.bukkit.entity.Pig;
import org.bukkit.entity.Player;
import org.bukkit.entity.Salmon;
import org.bukkit.entity.Sheep;
import org.bukkit.entity.Slime;
import org.bukkit.entity.Sniffer;
import org.bukkit.entity.WanderingTrader;
import org.bukkit.entity.Warden;
import org.bukkit.entity.Witch;
import org.bukkit.entity.ZombieVillager;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;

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

    public static void mobsUseWhatIsInAHand() {
        Cod cod = world().spawn(place(), Cod.class);
        for (EquipmentSlot hand : List.of(EquipmentSlot.HAND, EquipmentSlot.OFF_HAND)) {
            core.extras().orders.remove("use");
            cod.startUsingItem(hand);
            holds(core.extras().orders.containsKey("use"), "the core hears of it");
        }
        fails(IllegalArgumentException.class, () -> cod.startUsingItem(EquipmentSlot.HEAD));
        fails(IllegalArgumentException.class, () -> cod.setActiveItemRemainingTime(-1));
        fails(IllegalArgumentException.class, () -> cod.setActiveItemRemainingTime(1));
        cod.setActiveItemRemainingTime(0);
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

    private static List<Double> turned(Runnable look) {
        core.extras().orders.remove("gaze");
        look.run();
        Compound way = (Compound) core.extras().orders.get("gaze");
        return way == null ? null : List.of(way.decimal("turn", -1), way.decimal("lift", -1));
    }

    /** Without numbers a head moves as its kind does. */
    public static void headsTurnAtTheSpeedOfPlugins() {
        Location there = new Location(world(), 3, 70, -4);
        Cod cod = world().spawn(place(), Cod.class);
        Frog frog = world().spawn(place(), Frog.class);
        for (Runnable look : List.<Runnable>of(() -> cod.lookAt(there, 7, 15), () -> cod.lookAt(frog, 7, 15), () -> cod.lookAt(3, 70, -4, 7, 15))) {
            same(List.of(7.0, 15.0), turned(look));
        }
        for (Runnable look : List.<Runnable>of(() -> cod.lookAt(there), () -> cod.lookAt(frog), () -> cod.lookAt(3, 70, -4))) {
            same(List.of(10.0, 40.0), turned(look));
        }
        same(List.of(35.0, 40.0), turned(() -> frog.lookAt(there)));
        Dolphin dolphin = world().spawn(place(), Dolphin.class);
        Slime slime = world().spawn(place(), Slime.class);
        same(List.of(1, 0, 40), List.of(dolphin.getMaxHeadPitch(), slime.getMaxHeadPitch(), frog.getMaxHeadPitch()));
    }

    public static void monstersGetOrders() {
        Creaking creaking = world().spawn(place(), Creaking.class);
        Warden warden = world().spawn(place(), Warden.class);
        Witch witch = world().spawn(place(), Witch.class);
        Sniffer sniffer = world().spawn(place(), Sniffer.class);
        Player alice = player("Alice");
        for (Runnable order : List.<Runnable>of(() -> creaking.activate(alice), creaking::deactivate, () -> warden.setDisturbanceLocation(place()),
                () -> witch.setDrinkingPotion(new ItemStack(Material.POTION)), () -> witch.setDrinkingPotion(null),
                () -> sniffer.addExploredLocation(place()), () -> sniffer.removeExploredLocation(place()))) {
            List<Integer> calls = core.record();
            order.run();
            holds(calls.contains(ENTITY_ORDER), "the core hears of it");
        }
        List<Integer> calls = core.record();
        sniffer.addExploredLocation(new Location(Bukkit.getWorld("world_nether"), 0, 64, 0));
        holds(!calls.contains(ENTITY_ORDER), "a place in another world");
        holds(!sniffer.canDig() && sniffer.findPossibleDigLocation() == null, "nobody digs here");
        same(0, witch.getPotionUseTimeLeft());
        witch.setPotionUseTimeLeft(20);
        same(20, witch.getPotionUseTimeLeft());
    }

    public static void mobsTellWhatTheyAreAfter() {
        Location there = new Location(world(), 3, 70, -4);
        Dolphin dolphin = world().spawn(place(), Dolphin.class);
        same(null, dolphin.getTreasureLocation());
        dolphin.setTreasureLocation(there);
        same(there, dolphin.getTreasureLocation());
        dolphin.setTreasureLocation(null);
        same(null, dolphin.getTreasureLocation());

        Sniffer sniffer = world().spawn(place(), Sniffer.class);
        holds(sniffer.getExploredLocations().isEmpty(), "it has dug nowhere");
        ((HostEntity) sniffer).field("explored", List.of(Compound.builder().put("dimension", "minecraft:overworld").put("pos", new int[] {3, 70, -4}).build()));
        same(List.of(there), List.copyOf(sniffer.getExploredLocations()));

        Sheep sheep = world().spawn(place(), Sheep.class);
        Evoker evoker = world().spawn(place(), Evoker.class);
        same(null, evoker.getWololoTarget());
        evoker.setWololoTarget(sheep);
        same(sheep, evoker.getWololoTarget());
        evoker.setWololoTarget(null);
        same(null, evoker.getWololoTarget());
        Frog frog = world().spawn(place(), Frog.class);
        same(null, frog.getTongueTarget());
        frog.setTongueTarget(sheep);
        same(sheep, frog.getTongueTarget());
        frog.setTongueTarget(null);
        same(null, frog.getTongueTarget());
    }

    public static void cubesStayWhereTheyAre() {
        Slime slime = world().spawn(place(), Slime.class);
        holds(slime.canWander(), "it hops around");
        slime.setWander(false);
        holds(!slime.canWander(), "it stays");
        slime.setWander(true);
        holds(slime.canWander(), "it hops around again");
        MagmaCube magma = world().spawn(place(), MagmaCube.class);
        magma.setWander(false);
        holds(!magma.canWander(), "so does this one");
    }

    public static void villagersHealInTheirTime() {
        ZombieVillager zombie = world().spawn(place(), ZombieVillager.class);
        zombie.setConversionTime(600, false);
        same(600, zombie.getConversionTime());
        zombie.setConversionTime(30, true);
        same(30, zombie.getConversionTime());
    }
}
