package ranger;

import io.papermc.paper.event.entity.WardenAngerChangeEvent;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import org.bukkit.Material;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.AnimalTamer;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.entity.Tameable;
import org.bukkit.event.Cancellable;
import org.bukkit.event.Event;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.BatToggleSleepEvent;
import org.bukkit.event.entity.EntityBreedEvent;
import org.bukkit.event.entity.EntityEnterBlockEvent;
import org.bukkit.event.entity.EntitySpellCastEvent;
import org.bukkit.event.entity.EntityTameEvent;
import org.bukkit.event.entity.EntityTransformEvent;
import org.bukkit.event.entity.HorseJumpEvent;
import org.bukkit.event.entity.PigZombieAngerEvent;
import org.bukkit.event.entity.PiglinBarterEvent;
import org.bukkit.event.entity.StriderTemperatureChangeEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.java.JavaPlugin;

/** Says what it hears of the ways of mobs, refuses some on demand and changes others. */
public final class RangerPlugin extends JavaPlugin implements Listener {
    private static final List<Class<? extends Event>> EVENTS = List.of(EntityTameEvent.class, PiglinBarterEvent.class,
            HorseJumpEvent.class, EntityEnterBlockEvent.class, EntitySpellCastEvent.class, PigZombieAngerEvent.class,
            WardenAngerChangeEvent.class, BatToggleSleepEvent.class, StriderTemperatureChangeEvent.class,
            EntityTransformEvent.class, EntityBreedEvent.class);

    private final Set<String> said = new HashSet<>();
    private final Set<String> refused = new HashSet<>();

    @Override
    public void onEnable() {
        for (Class<? extends Event> event : EVENTS) {
            getServer().getPluginManager().registerEvent(event, this, EventPriority.NORMAL, (listener, heard) -> {
                if (event.isInstance(heard)) {
                    hear(heard);
                }
            }, this);
        }
    }

    private void hear(Event event) {
        boolean no = event instanceof Cancellable && refused.contains(event.getEventName());
        if (no) {
            ((Cancellable) event).setCancelled(true);
        }
        say((no ? "Refused " : "Heard ") + event.getEventName() + ' ' + describe(event));
    }

    private void say(String line) {
        if (said.add(line)) {
            getLogger().info(line);
        }
    }

    private static String name(Object who) {
        return who == null ? "nobody" : who instanceof Player player ? player.getName()
                : who instanceof Entity entity ? entity.getType().name() : ((AnimalTamer) who).getName();
    }

    private static String describe(Event event) {
        return switch (event) {
            case EntityTameEvent e -> name(e.getEntity()) + " by " + name(e.getOwner()) + ' ' + ((Tameable) e.getEntity()).isTamed();
            case PiglinBarterEvent e -> {
                boolean some = !e.getOutcome().isEmpty();
                e.getOutcome().clear();
                e.getOutcome().add(new ItemStack(Material.DIAMOND, 7));
                yield name(e.getEntity()) + " for " + e.getInput().getType() + ' ' + e.getInput().getAmount() + ' ' + some;
            }
            case HorseJumpEvent e -> name(e.getEntity()) + ' ' + e.getPower();
            case EntityEnterBlockEvent e -> name(e.getEntity()) + ' ' + e.getBlock().getType();
            case EntitySpellCastEvent e -> name(e.getEntity()) + (e.getSpell().ordinal() > 0 ? " casts" : " does nothing");
            case PigZombieAngerEvent e -> {
                boolean long_ = e.getNewAnger() > 300;
                e.setNewAnger(40);
                yield name(e.getEntity()) + " at " + name(e.getTarget()) + ' ' + long_;
            }
            case WardenAngerChangeEvent e -> {
                String text = name(e.getEntity()) + " at " + name(e.getTarget()) + " from " + e.getOldAnger() + " to " + e.getNewAnger();
                e.setNewAnger(42);
                yield text;
            }
            case BatToggleSleepEvent e -> name(e.getEntity()) + ' ' + e.isAwake();
            case StriderTemperatureChangeEvent e -> name(e.getEntity()) + ' ' + e.isShivering();
            case EntityTransformEvent e -> name(e.getEntity()) + ' ' + e.getTransformReason() + " into " + name(e.getTransformedEntity());
            case EntityBreedEvent e -> name(e.getEntity()) + " of " + name(e.getMother()) + " by " + name(e.getBreeder());
            default -> "";
        };
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        switch (arguments[0]) {
            case "refuse" -> refused.add(arguments[1]);
            case "allow" -> refused.remove(arguments[1]);
            default -> {
                new Census(this).take(arguments[0]);
                return true;
            }
        }
        getLogger().info("Now to " + arguments[0] + ' ' + arguments[1]);
        return true;
    }
}
