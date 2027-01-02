package zookeeper;

import java.util.ArrayList;
import java.util.List;
import java.util.Objects;
import java.util.function.BooleanSupplier;
import org.bukkit.Location;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;

/** Looks at some beings and says at the end what is wrong. */
abstract class Part {
    private static final int PATIENCE = 400;

    ZooKeeper zoo;
    private final List<String> wrong = new ArrayList<>();

    abstract void look();

    void done() {
        zoo.getSLF4JLogger().info("{}: {}", getClass().getSimpleName(), wrong.isEmpty() ? "all is well" : wrong);
    }

    void same(Object want, Object got, String what) {
        if (!Objects.equals(want, got)) {
            wrong.add(what + " is " + got + ", not " + want);
        }
    }

    void check(boolean right, String what) {
        if (!right) {
            wrong.add(what);
        }
    }

    /** Goes on once something has happened, or has not for a long time. */
    void when(BooleanSupplier happened, String what, Runnable then) {
        int[] waited = {0};
        zoo.getServer().getScheduler().runTaskTimer(zoo, task -> {
            boolean done = happened.getAsBoolean();
            if (done || ++waited[0] > PATIENCE) {
                task.cancel();
                check(done, "never: " + what);
                then.run();
            }
        }, 1, 1);
    }

    Player alice() {
        return zoo.getServer().getPlayer("Alice");
    }

    Location pen(double x) {
        return new Location(zoo.getServer().getWorlds().getFirst(), x, -60, 8.5);
    }

    <T extends Entity> T put(double x, Class<T> type) {
        return pen(x).getWorld().spawn(pen(x), type, entity -> {
            if (entity instanceof LivingEntity living) {
                living.setRemoveWhenFarAway(false);
            }
        });
    }
}
