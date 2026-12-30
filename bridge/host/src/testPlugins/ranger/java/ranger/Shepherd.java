package ranger;

import com.destroystokyo.paper.entity.Pathfinder;
import com.destroystokyo.paper.entity.ai.Goal;
import com.destroystokyo.paper.entity.ai.GoalKey;
import com.destroystokyo.paper.entity.ai.GoalType;
import java.util.EnumSet;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.World;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Mob;
import org.bukkit.entity.Pig;
import org.bukkit.entity.Sheep;
import org.bukkit.plugin.Plugin;

/** Sends animals somewhere: once by hand, and once with a goal of its own. */
final class Shepherd {
    private static final int CLOSE = 2;

    private final Plugin plugin;
    private final World world = Bukkit.getWorlds().getFirst();
    private final Location start = Bukkit.getOnlinePlayers().iterator().next().getLocation();

    Shepherd(Plugin plugin) {
        this.plugin = plugin;
    }

    private void say(String line) {
        plugin.getLogger().info(line);
    }

    /** Walks to a place until it is there. */
    private final class Errand implements Goal<Cow> {
        private final Cow cow;
        private final Location to;
        private int ticks;

        Errand(Cow cow, Location to) {
            this.cow = cow;
            this.to = to;
        }

        @Override
        public boolean shouldActivate() {
            return cow.getLocation().distance(to) > CLOSE;
        }

        @Override
        public void start() {
            say("The errand of a " + cow.getType() + " begins, runs " + Bukkit.getMobGoals().getRunningGoals(cow).size());
        }

        @Override
        public void tick() {
            if (ticks++ % 20 == 0) {
                cow.getPathfinder().moveTo(to, 1.5);
            }
        }

        @Override
        public void stop() {
            say("The errand of a " + cow.getType() + " ends " + (cow.getLocation().distance(to) <= CLOSE));
            Bukkit.getMobGoals().removeGoal(cow, this);
            say("It has " + Bukkit.getMobGoals().getAllGoals(cow).size() + " goals");
        }

        @Override
        public GoalKey<Cow> getKey() {
            return GoalKey.of(Cow.class, new NamespacedKey(plugin, "errand"));
        }

        @Override
        public EnumSet<GoalType> getTypes() {
            return EnumSet.of(GoalType.MOVE, GoalType.LOOK);
        }
    }

    /** Sends it again and again, because it may want something else on its way. */
    private void arrives(Mob mob, Location to, String line) {
        Bukkit.getScheduler().runTaskTimer(plugin, task -> {
            if (!mob.isValid()) {
                task.cancel();
            } else if (mob.getLocation().distance(to) <= CLOSE) {
                task.cancel();
                say(line);
            } else if (!mob.getPathfinder().hasPath()) {
                mob.getPathfinder().moveTo(to, 1.2);
            }
        }, 1, 1);
    }

    void walk() {
        Pig pig = world.spawn(start.clone().add(4, 0, 4), Pig.class);
        Location to = start.clone().add(12, 0, 4);
        Bukkit.getScheduler().runTaskLater(plugin, () -> {
            Pathfinder feet = pig.getPathfinder();
            Pathfinder.PathResult found = feet.findPath(to);
            boolean walks = feet.hasPath();
            boolean goes = feet.moveTo(to, 1.2);
            say("A pig finds " + (found.getPoints().size() > 5) + ' ' + found.canReachFinalPoint() + ' ' + (feet.getEntity() == pig)
                    + ", goes " + goes + ' ' + feet.hasPath() + ' ' + walks + ' '
                    + (feet.getCurrentPath().getFinalPoint().distance(to) < 1));
            arrives(pig, to, "The pig is there");
        }, 5);

        Cow cow = world.spawn(start.clone().add(4, 0, 8), Cow.class);
        Bukkit.getMobGoals().addGoal(cow, 1, new Errand(cow, start.clone().add(12, 0, 8)));

        Sheep sheep = world.spawn(start.clone().add(4, 0, 12), Sheep.class);
        Bukkit.getMobGoals().removeAllGoals(sheep);
        Bukkit.getScheduler().runTaskLater(plugin, () -> sheep.setLoveModeTicks(100), 1);
        sheep.damage(1);
        Location stays = sheep.getLocation();
        Bukkit.getScheduler().runTaskLater(plugin, () -> say("The sheep runs " + (sheep.getLocation().distance(stays) > 1.5)), 60);
    }
}
