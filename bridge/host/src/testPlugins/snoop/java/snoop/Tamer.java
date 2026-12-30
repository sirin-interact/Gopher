package snoop;

import com.destroystokyo.paper.entity.ai.MobGoals;
import java.util.EnumSet;
import java.util.List;
import java.util.Set;
import java.util.function.BooleanSupplier;
import java.util.function.Predicate;
import java.util.logging.Logger;
import net.minecraft.world.entity.ai.goal.Goal;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.entity.ArmorStand;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;

/** Makes a pet of a cow in the way of plugins that work with the goals of the game. */
final class Tamer {
    private static final int PATIENCE = 400;
    private static final double BESIDE = 2.5;
    private static final double AFAR = 5;
    private static final double PACE = 1.3;

    private final Plugin plugin;
    private final Logger log;
    private final Player player;
    private final Cow cow;
    private final Object handle;

    Tamer(Plugin plugin, Player player) throws ReflectiveOperationException {
        this.plugin = plugin;
        this.player = player;
        log = plugin.getLogger();
        Location near = player.getLocation().add(8, 0, 0);
        near.setY(near.getWorld().getHighestBlockYAt(near) + 1);
        cow = near.getWorld().spawn(near, Cow.class);
        handle = Rummage.invoke(cow, "getHandle");
    }

    private final class Follow extends Goal {
        Follow() {
            setFlags(EnumSet.of(Flag.MOVE));
        }

        @Override
        public boolean canUse() {
            return away() > BESIDE - 1;
        }

        @Override
        public void tick() {
            try {
                Location to = player.getLocation();
                Object control = Rummage.invoke(handle, "getMoveControl");
                Rummage.invoke(control, "setWantedPosition", to.getX(), to.getY(), to.getZ(), PACE);
                expect("Where the cow wants to go", to.getX(), Rummage.invoke(control, "getWantedX"));
                Rummage.invoke(navigation(), "moveTo", to.getX(), to.getY(), to.getZ(), PACE);
                Rummage.invoke(navigation(), "tick"); // some libraries do that, too
            } catch (ReflectiveOperationException e) {
                throw new IllegalStateException(e);
            }
        }
    }

    private double away() {
        return cow.getLocation().distance(player.getLocation());
    }

    private Object navigation() throws ReflectiveOperationException {
        return Rummage.invoke(handle, "getNavigation");
    }

    private Object selector(String name) throws ReflectiveOperationException {
        return SnoopPlugin.field(handle, name);
    }

    private void expect(String what, Object wanted, Object found) {
        if (!wanted.equals(found)) {
            log.warning(what + ": " + found + ", not " + wanted);
        }
    }

    @SuppressWarnings("unchecked")
    void run() throws ReflectiveOperationException {
        MobGoals goals = Bukkit.getMobGoals();
        expect("A new cow has goals", true, goals.getAllGoals(cow).size() > 5);
        Set<Object> official = (Set<Object>) Rummage.invoke(selector("goalSelector"), "getAvailableGoals");
        expect("So does the official one", true, official.size() > 5);
        Object only = Rummage.make("net.minecraft.world.entity.ai.goal.WrappedGoal", 1, new Follow());
        Bukkit.getScheduler().runTaskLaterAsynchronously(plugin, () -> {
            official.removeAll(List.copyOf(official));
            official.add(only);
        }, 5);
        soon("The cow has one goal left", () -> goals.getAllGoals(cow).size() == 1, () -> tame(goals));
    }

    private void tame(MobGoals goals) throws ReflectiveOperationException {
        Predicate<Object> all = goal -> true;
        Rummage.invoke(selector("goalSelector"), "removeAllGoals", all);
        expect("Goals that are left", 0, goals.getAllGoals(cow).size());
        Goal follow = new Follow();
        Rummage.invoke(selector("goalSelector"), "addGoal", 1, follow);
        expect("Goals of a pet", 1, goals.getAllGoals(cow).size());
        soon("The cow has come", () -> away() < BESIDE, () -> {
            Rummage.invoke(selector("goalSelector"), "removeGoal", follow);
            Rummage.invoke(navigation(), "stop");
            expect("The cow stands", true, Rummage.invoke(navigation(), "isDone"));
            expect("Goals of a cow that is left alone", 0, goals.getAllGoals(cow).size());
            ArmorStand scarecrow = cow.getWorld().spawn(cow.getLocation().add(1, 0, 0), ArmorStand.class);
            Object fears = Rummage.make("net.minecraft.world.entity.ai.goal.AvoidEntityGoal", handle,
                    Class.forName("net.minecraft.world.entity.decoration.ArmorStand"), 8f, PACE, PACE);
            Rummage.invoke(selector("goalSelector"), "addGoal", 1, fears);
            soon("The cow has fled", () -> scarecrow.getLocation().distance(cow.getLocation()) > AFAR, () -> {
                expect("The cow walks", false, Rummage.invoke(navigation(), "isDone"));
                expect("There is a way", true, Rummage.invoke(navigation(), "getPath") != null);
                Rummage.invoke(selector("goalSelector"), "removeGoal", fears);
                Rummage.invoke(handle, "setNoAi", true);
                expect("The cow has a will", false, cow.hasAI());
                cow.remove();
                scarecrow.remove();
                log.info("The cow was a pet");
            });
        });
    }

    private interface Step {
        void run() throws ReflectiveOperationException;
    }

    private void soon(String what, BooleanSupplier so, Step next) {
        int end = Bukkit.getCurrentTick() + PATIENCE;
        Bukkit.getScheduler().runTaskTimer(plugin, task -> {
            if (!so.getAsBoolean()) {
                if (Bukkit.getCurrentTick() > end) {
                    task.cancel();
                    log.warning(what + " not, it is " + away() + " blocks away");
                }
                return;
            }
            task.cancel();
            log.info(what);
            try {
                next.run();
            } catch (ReflectiveOperationException e) {
                throw new IllegalStateException(e);
            }
        }, 1, 1);
    }
}
