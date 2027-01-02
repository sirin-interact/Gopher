package ranger;

import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.entity.Creeper;
import org.bukkit.entity.minecart.ExplosiveMinecart;
import org.bukkit.event.Event;
import org.bukkit.event.entity.EntityEvent;
import org.bukkit.plugin.Plugin;
import org.bukkit.scheduler.BukkitRunnable;

/** Makes fuses longer, in versions that have an event for them. */
final class Fuses {
    private static final String EVENT = "io.papermc.paper.event.entity.EntityIgniteEvent";
    private static final int LONG = 300;
    private static boolean own;

    private Fuses() {}

    static Class<? extends Event> event() {
        try {
            return Class.forName(EVENT).asSubclass(Event.class);
        } catch (ClassNotFoundException older) {
            return null;
        }
    }

    /** They burn because a plugin wants it. */
    static void light(Plugin plugin) {
        Location there = Bukkit.getOnlinePlayers().iterator().next().getLocation().add(4, 0, 4);
        Creeper creeper = there.getWorld().spawn(there, Creeper.class);
        creeper.ignite();
        boolean burns = creeper.isIgnited();
        creeper.setIgnited(false);
        plugin.getLogger().info("A creeper burns " + burns + ' ' + creeper.isIgnited());
        creeper.remove();
        shorten(plugin, there);
        ExplosiveMinecart cart = there.getWorld().spawn(there, ExplosiveMinecart.class);
        own = true;
        cart.ignite();
        own = false;
        plugin.getLogger().info("A minecart burns " + cart.isIgnited() + ' ' + cart.getFuseTicks());
        cart.remove();
    }

    /** The fuse of a creeper goes on from where a plugin puts it. */
    private static void shorten(Plugin plugin, Location there) {
        Creeper creeper = there.getWorld().spawn(there, Creeper.class);
        creeper.setExplosionRadius(0);
        creeper.setMaxFuseTicks(LONG);
        creeper.setFuseTicks(LONG - 5);
        creeper.ignite();
        plugin.getLogger().info("The fuse of a creeper has burnt for " + creeper.getFuseTicks());
        new BukkitRunnable() {
            private int ticks;

            @Override
            public void run() {
                ticks++;
                if (!creeper.isValid() || ticks == LONG / 2) {
                    plugin.getLogger().info("The rest of it burns long " + creeper.isValid());
                    creeper.remove();
                    cancel();
                }
            }
        }.runTaskTimer(plugin, 1, 1);
    }

    static String longer(Plugin plugin, Event event) {
        EntityEvent lit = (EntityEvent) event;
        Object fuse;
        try {
            fuse = event.getClass().getMethod("getFuseTime").invoke(event);
            event.getClass().getMethod("setFuseTime", int.class).invoke(event, LONG);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
        boolean burns = false;
        if (lit.getEntity() instanceof ExplosiveMinecart cart) {
            burns = cart.isIgnited();
            if (!own) {
                Bukkit.getScheduler().runTask(plugin, () -> plugin.getLogger().info("It burns long " + (cart.getFuseTicks() > LONG / 2)));
            }
        }
        return lit.getEntity().getType() + " " + fuse + " " + burns;
    }
}
