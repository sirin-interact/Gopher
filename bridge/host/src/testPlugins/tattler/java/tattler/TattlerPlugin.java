package tattler;

import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.util.Arrays;
import java.util.Collection;
import java.util.Comparator;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.stream.Collectors;
import java.util.stream.Stream;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.damage.DamageSource;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.Creeper;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.event.Cancellable;
import org.bukkit.event.Event;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.enchantment.PrepareItemEnchantEvent;
import org.bukkit.generator.structure.Structure;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.MerchantRecipe;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.potion.PotionEffectType;

/** Says all that single events have to say, refuses some on demand, and calls the setters of others. */
public final class TattlerPlugin extends JavaPlugin implements Listener {
    private static final List<String> EVENTS = List.of(
            "org.bukkit.event.player.PlayerKickEvent",
            "org.bukkit.event.player.PlayerQuitEvent",
            "com.destroystokyo.paper.event.entity.EnderDragonFireballHitEvent",
            "com.destroystokyo.paper.event.entity.EnderDragonFlameEvent",
            "com.destroystokyo.paper.event.entity.EnderDragonShootFireballEvent",
            "com.destroystokyo.paper.event.entity.EndermanEscapeEvent",
            "com.destroystokyo.paper.event.entity.TurtleGoHomeEvent",
            "com.destroystokyo.paper.event.entity.TurtleLayEggEvent",
            "com.destroystokyo.paper.event.entity.TurtleStartDiggingEvent",
            "com.destroystokyo.paper.event.entity.WitchConsumePotionEvent",
            "com.destroystokyo.paper.event.entity.WitchReadyPotionEvent",
            "com.destroystokyo.paper.event.entity.WitchThrowPotionEvent",
            "io.papermc.paper.event.entity.PufferFishStateChangeEvent",
            "io.papermc.paper.event.block.BellRevealRaiderEvent",
            "io.papermc.paper.event.block.DragonEggFormEvent",
            "io.papermc.paper.event.entity.ElderGuardianAppearanceEvent",
            "io.papermc.paper.event.entity.EntityBreakByEntityEvent",
            "org.bukkit.event.enchantment.EnchantItemEvent",
            "org.bukkit.event.enchantment.PrepareItemEnchantEvent",
            "org.bukkit.event.entity.CreeperPowerEvent",
            "org.bukkit.event.hanging.HangingBreakByEntityEvent",
            "org.bukkit.event.player.PlayerExpCooldownChangeEvent",
            "org.bukkit.event.vehicle.VehicleDamageEvent",
            "org.bukkit.event.vehicle.VehicleDestroyEvent",
            "io.papermc.paper.event.entity.EntityConstructEvent",
            "io.papermc.paper.event.entity.EntityFertilizeEggEvent",
            "io.papermc.paper.event.entity.EntityToggleSitEvent",
            "io.papermc.paper.event.entity.FishHookStateChangeEvent",
            "io.papermc.paper.event.entity.ItemTransportingEntitySortEvent",
            "io.papermc.paper.event.entity.ShulkerDuplicateEvent",
            "io.papermc.paper.event.entity.SulfurCubeSwallowItemEvent",
            "io.papermc.paper.event.entity.TameableDeathMessageEvent",
            "io.papermc.paper.event.entity.EntityDamageItemEvent",
            "io.papermc.paper.event.entity.EntityEffectTickEvent",
            "io.papermc.paper.event.entity.WaterBottleSplashEvent",
            "io.papermc.paper.event.entity.EntityLandEvent",
            "io.papermc.paper.event.entity.EntityCollideWithEntityEvent",
            "io.papermc.paper.event.inventory.TradeResultUpdateEvent",
            "io.papermc.paper.event.connection.configuration.PlayerCodeOfConductSendEvent",
            "io.papermc.paper.event.entity.EntityPotentSulfurLaunchEvent",
            "io.papermc.paper.event.world.StructuresLocateEvent",
            "org.bukkit.event.block.BellResonateEvent",
            "org.bukkit.event.block.BrewingStartEvent",
            "org.bukkit.event.player.PlayerAttemptPickupItemEvent",
            "org.bukkit.event.player.PlayerGameModeChangeEvent",
            "org.bukkit.event.player.PlayerPickupArrowEvent",
            "org.bukkit.event.vehicle.VehicleEntityCollisionEvent");
    /** What every event has. */
    private static final Set<String> USUAL = Set.of("getHandlers", "getHandlerList", "getEventName", "getEntityType", "isCancelled",
            "isAsynchronous", "callEvent");

    private final Set<String> said = new HashSet<>();
    private final Set<String> refused = new HashSet<>();
    private final Map<String, String[]> changes = new HashMap<>();

    @Override
    public void onEnable() {
        for (String name : EVENTS) {
            Class<? extends Event> event;
            try {
                event = Class.forName(name).asSubclass(Event.class);
            } catch (ClassNotFoundException e) {
                continue; // it is too new for this version
            }
            getServer().getPluginManager().registerEvent(event, this, EventPriority.NORMAL, (listener, heard) -> {
                if (event.isInstance(heard)) {
                    hear(heard);
                }
            }, this);
        }
    }

    private void hear(Event event) {
        String name = event.getEventName();
        if (!getServer().isPrimaryThread()) {
            getLogger().severe(name + " comes on a wrong thread");
        }
        boolean no = event instanceof Cancellable && refused.contains(name);
        say((no ? "Refused " : "Heard ") + name + describe(event));
        if (no) {
            ((Cancellable) event).setCancelled(true);
        }
        if (event instanceof PrepareItemEnchantEvent table && table.getOffers()[0] != null) { // what no table offers
            table.getOffers()[0].setEnchantment(Enchantment.MENDING);
        }
        String[] change = changes.get(name);
        if (change != null) {
            for (int i = 0; i < change.length; i += 2) {
                change(event, change[i], change[i + 1]);
            }
            say("Changed " + name + describe(event));
        }
    }

    private void say(String line) {
        if (said.add(line)) {
            getLogger().info(line);
        }
    }

    private static List<Method> getters(Class<?> type) {
        return Arrays.stream(type.getMethods())
                .filter(method -> method.getParameterCount() == 0 && !Modifier.isStatic(method.getModifiers()) && !method.isBridge())
                .filter(method -> method.getReturnType() != void.class && !USUAL.contains(method.getName()))
                .filter(method -> method.getDeclaringClass() != Object.class && !method.isAnnotationPresent(Deprecated.class))
                .sorted(Comparator.comparing(Method::getName))
                .toList();
    }

    private static String describe(Event event) {
        return getters(event.getClass()).stream()
                .map(method -> {
                    try {
                        return ' ' + method.getName().replaceFirst("^(get|is|should)", "").toLowerCase(Locale.ROOT)
                                + '=' + word(method.invoke(event));
                    } catch (ReflectiveOperationException e) {
                        throw new IllegalStateException(e);
                    }
                }).collect(Collectors.joining());
    }

    private static String word(Object value) {
        return switch (value) {
            case null -> "nothing";
            case Player player -> player.getName();
            case Entity entity -> entity.getType().name();
            case Location at -> at.getBlock().getType().name();
            case Block block -> block.getType().name();
            case BlockState state -> state.getType().name();
            case ItemStack stack -> stack.getType().name() + 'x' + stack.getAmount();
            case Inventory inventory -> inventory.getType().name();
            case PotionEffectType effect -> effect.getKey().getKey();
            case MerchantRecipe offer -> "an offer of " + word(offer.getResult());
            case InventoryView view -> view.getType().name();
            case Component text -> PlainTextComponentSerializer.plainText().serialize(text);
            case Collection<?> list -> list.stream().map(TattlerPlugin::word).sorted().toList().toString();
            case Enchantment magic -> magic.getKey().getKey();
            case DamageSource hurt -> hurt.getDamageType().getKey().getKey() + " of " + word(hurt.getCausingEntity()) + " by " + word(hurt.getDirectEntity());
            case Enum<?> name -> name.name();
            case Number number -> number.toString();
            case Boolean yes -> yes.toString();
            case String text -> text;
            default -> value.getClass().getInterfaces().length > 0 ? value.getClass().getInterfaces()[0].getSimpleName() : "something";
        };
    }

    private static void change(Event event, String setter, String value) {
        for (Method method : event.getClass().getMethods()) {
            if (!method.getName().equals(setter) || method.getParameterCount() != 1) {
                continue;
            }
            Class<?> type = method.getParameterTypes()[0];
            Object argument = type == int.class ? Integer.valueOf(value) : type == double.class ? Double.valueOf(value)
                    : type == byte.class ? Byte.valueOf(value) : type == boolean.class ? Boolean.valueOf(value)
                    : type == ItemStack.class ? new ItemStack(Material.valueOf(value)) : type == Component.class ? Component.text(value)
                    : type == Event.Result.class ? Event.Result.valueOf(value) : value;
            try {
                method.invoke(event, argument);
            } catch (ReflectiveOperationException e) {
                throw new IllegalStateException(e);
            }
            return;
        }
        throw new IllegalArgumentException("no " + setter);
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        switch (arguments[0]) {
            case "refuse" -> refused.add(arguments[1]);
            case "allow" -> {
                refused.remove(arguments[1]);
                changes.remove(arguments[1]);
            }
            case "change" -> changes.merge(arguments[1], new String[] {arguments[2], arguments[3]},
                    (old, more) -> Stream.of(old, more).flatMap(Stream::of).toArray(String[]::new));
            case "locate" -> {
                Location at = getServer().getOnlinePlayers().iterator().next().getLocation();
                var found = at.getWorld().locateNearestStructure(at, Structure.IGLOO, 7, true);
                getLogger().info("Found " + (found == null ? "nothing" : "something"));
                return true;
            }
            case "power" -> {
                for (Creeper creeper : getServer().getWorlds().getFirst().getEntitiesByClass(Creeper.class)) {
                    creeper.setPowered(Boolean.parseBoolean(arguments[1]));
                    getLogger().info("A creeper after power " + arguments[1] + ": " + creeper.isPowered());
                }
                return true;
            }
            case "pause" -> {
                Player player = getServer().getPlayerExact("Alice");
                player.setExpCooldown(Integer.parseInt(arguments[1]));
                getLogger().info("A pause of " + arguments[1] + " lasts " + player.getExpCooldown());
                return true;
            }
            default -> {
                return false;
            }
        }
        getLogger().info("Now to " + arguments[0] + ' ' + arguments[1]);
        return true;
    }
}
