package surveyor;

import java.lang.reflect.InvocationTargetException;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.block.CreakingHeart;
import org.bukkit.entity.Creaking;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.block.BlockSpreadEvent;

/** A creaking heart with creakings that somebody has given to it. */
final class Hearts extends Part implements Listener {
    private boolean sticky;

    /** These methods came after the oldest version of the API that this plugin can use. */
    private static Object call(CreakingHeart heart, String name, Object... value) {
        try {
            return value.length == 0 ? CreakingHeart.class.getMethod(name).invoke(heart)
                    : CreakingHeart.class.getMethod(name, Creaking.class).invoke(heart, value[0]);
        } catch (NoSuchMethodException e) {
            return "missing";
        } catch (InvocationTargetException e) {
            return e.getCause().getClass().getSimpleName();
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    private static CreakingHeart heartOf(Block block) {
        return (CreakingHeart) block.getState();
    }

    @Override
    void survey(int x, int y, int z) {
        plugin.getServer().getPluginManager().registerEvents(this, plugin);
        world.setTime(18000);
        put(x, y, z, "pale_oak_log[axis=y]");
        put(x, y + 2, z, "pale_oak_log[axis=y]");
        Block block = put(x, y + 1, z, "creaking_heart[axis=y,creaking_heart_state=awake,natural=false]");
        CreakingHeart copy = heartOf(block);
        Object before = call(copy, "getCreaking");
        if ("missing".equals(before)) {
            say("heart", before);
            return;
        }
        Creaking first = (Creaking) call(copy, "spawnCreaking");
        say("heart", before, first.getType(), block.getLocation().equals(first.getHome()), first.equals(call(copy, "getCreaking")),
                first.equals(call(heartOf(block), "getCreaking")), call(copy, "spawnCreaking"));
        sticky = true;
        Object refused = call(copy, "spreadResin");
        sticky = false;
        Location resin = (Location) call(copy, "spreadResin");
        say("resin", refused, resin.getBlock().getType(), resin.distance(block.getLocation()) < 3);
        say("nowhere", call((CreakingHeart) plugin.getServer().createBlockData(Material.CREAKING_HEART).createBlockState(), "spawnCreaking"));
        Creaking second = world.spawn(block.getLocation().add(3, -1, 0), Creaking.class);
        call(copy, "setCreaking", second);
        say("another", second.equals(call(copy, "getCreaking")), second.equals(call(heartOf(block), "getCreaking")), block.getLocation().equals(second.getHome()));
        when(() -> !first.isValid(), () -> {
            say("the first one", first.isValid(), second.isValid());
            plugin.getServer().getScheduler().runTaskLater(plugin, () -> {
                say("the second one", second.isValid(), second.equals(call(heartOf(block), "getCreaking")));
                call(heartOf(block), "setCreaking", (Object) null);
                when(() -> !second.isValid(), () -> {
                    say("without a heart", second.isValid());
                    block.setType(Material.AIR);
                });
            }, 50);
        });
    }

    @EventHandler
    public void onSpread(BlockSpreadEvent event) {
        if (event.getNewState().getType() == Material.RESIN_CLUMP) {
            say("spreads", event.getSource().getType(), event.getNewState().getType());
            event.setCancelled(sticky);
        }
    }
}
