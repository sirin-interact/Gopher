package wrecker;

import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.Random;
import java.util.TreeMap;
import org.bukkit.Bukkit;
import org.bukkit.DyeColor;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.WorldCreator;
import org.bukkit.WorldType;
import org.bukkit.block.BlockFace;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Mob;
import org.bukkit.entity.Player;
import org.bukkit.event.Cancellable;
import org.bukkit.event.Event;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.util.Vector;

/** Removes, kills, moves and changes beings in the middle of whatever they do. */
public final class WreckerPlugin extends JavaPlugin implements Listener {
    private static final String BUKKIT = "org.bukkit.event.";
    private static final String PAPER = "io.papermc.paper.event.entity.";
    private static final String OLD_PAPER = "com.destroystokyo.paper.event.entity.";
    private static final List<String> EVENTS = List.of(
            BUKKIT + "entity.AreaEffectCloudApplyEvent", BUKKIT + "entity.BatToggleSleepEvent", BUKKIT + "entity.CreatureSpawnEvent", BUKKIT + "entity.CreeperPowerEvent",
            BUKKIT + "entity.EnderDragonChangePhaseEvent", BUKKIT + "entity.EntityBreedEvent", BUKKIT + "entity.EntityChangeBlockEvent", BUKKIT + "entity.EntityCombustEvent",
            BUKKIT + "entity.EntityDamageEvent", BUKKIT + "entity.EntityDeathEvent", BUKKIT + "entity.EntityDismountEvent", BUKKIT + "entity.EntityDropItemEvent",
            BUKKIT + "entity.EntityEnterBlockEvent", BUKKIT + "entity.EntityEnterLoveModeEvent", BUKKIT + "entity.EntityExplodeEvent", BUKKIT + "entity.EntityMountEvent",
            BUKKIT + "entity.EntityPickupItemEvent", BUKKIT + "entity.EntityPortalEvent", BUKKIT + "entity.EntityPoseChangeEvent", BUKKIT + "entity.EntityPotionEffectEvent",
            BUKKIT + "entity.EntityRegainHealthEvent", BUKKIT + "entity.EntityRemoveEvent", BUKKIT + "entity.EntityResurrectEvent", BUKKIT + "entity.EntityShootBowEvent",
            BUKKIT + "entity.EntitySpellCastEvent", BUKKIT + "entity.EntityTameEvent", BUKKIT + "entity.EntityTargetEvent", BUKKIT + "entity.EntityTeleportEvent",
            BUKKIT + "entity.EntityTransformEvent", BUKKIT + "entity.EntityUnleashEvent", BUKKIT + "entity.ExplosionPrimeEvent", BUKKIT + "entity.HorseJumpEvent",
            BUKKIT + "entity.ItemSpawnEvent", BUKKIT + "entity.PiglinBarterEvent", BUKKIT + "entity.PotionSplashEvent", BUKKIT + "entity.ProjectileHitEvent",
            BUKKIT + "entity.ProjectileLaunchEvent", BUKKIT + "entity.SheepRegrowWoolEvent", BUKKIT + "entity.SlimeSplitEvent", BUKKIT + "entity.VillagerAcquireTradeEvent",
            BUKKIT + "entity.VillagerCareerChangeEvent", BUKKIT + "entity.VillagerReplenishTradeEvent", BUKKIT + "player.PlayerInteractEntityEvent", BUKKIT + "entity.PlayerLeashEntityEvent",
            BUKKIT + "player.PlayerShearEntityEvent", BUKKIT + "player.PlayerBucketEntityEvent", BUKKIT + "player.PlayerVelocityEvent", BUKKIT + "vehicle.VehicleEnterEvent",
            BUKKIT + "entity.EntityAirChangeEvent", BUKKIT + "entity.ArrowBodyCountChangeEvent", PAPER + "EntityMoveEvent", BUKKIT + "player.PlayerMoveEvent",
            BUKKIT + "vehicle.VehicleBlockCollisionEvent", BUKKIT + "vehicle.VehicleEntityCollisionEvent",
            BUKKIT + "vehicle.VehicleExitEvent", BUKKIT + "vehicle.VehicleDamageEvent", BUKKIT + "raid.RaidSpawnWaveEvent", BUKKIT + "raid.RaidTriggerEvent", BUKKIT + "raid.RaidFinishEvent",
            PAPER + "EntityKnockbackEvent", PAPER + "EntityDamageItemEvent", PAPER + "EntityToggleSitEvent", PAPER + "ShulkerDuplicateEvent", PAPER + "WardenAngerChangeEvent",
            PAPER + "EntityLoadCrossbowEvent", PAPER + "EntityEquipmentChangedEvent", PAPER + "EntityPushedByEntityAttackEvent",
            OLD_PAPER + "EntityAddToWorldEvent", OLD_PAPER + "EntityRemoveFromWorldEvent", OLD_PAPER + "EndermanEscapeEvent", OLD_PAPER + "EntityZapEvent",
            OLD_PAPER + "WitchConsumePotionEvent", OLD_PAPER + "WitchThrowPotionEvent", OLD_PAPER + "SlimeSwimEvent", OLD_PAPER + "SlimeChangeDirectionEvent",
            OLD_PAPER + "PhantomPreSpawnEvent", OLD_PAPER + "EndermanAttackPlayerEvent", OLD_PAPER + "EntityJumpEvent", OLD_PAPER + "EntityPathfindEvent");

    private final Random random = new Random(1);
    private final List<Entity> known = new ArrayList<>();
    private final Map<String, String> faults = new TreeMap<>();
    private int depth;
    private int odds;
    private int done;
    private int gone;

    @Override
    public void onEnable() {
        for (String name : EVENTS) {
            Class<? extends Event> type;
            try {
                type = Class.forName(name).asSubclass(Event.class);
            } catch (ClassNotFoundException missing) {
                gone++; // the versions differ
                continue;
            }
            Bukkit.getPluginManager().registerEvent(type, this, EventPriority.NORMAL, (listener, event) -> hear(event), this);
        }
        new WorldCreator("wreck").type(WorldType.FLAT).generateStructures(false).createWorld();
        Bukkit.getScheduler().runTaskTimer(this, () -> {
            for (int i = 0; odds > 0 && i < 3; i++) {
                wreck();
            }
        }, 1, 1);
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        if (arguments.length > 0) {
            odds = Integer.parseInt(arguments[0]);
            sender.sendMessage("The wrecker works with odds of " + odds);
            return true;
        }
        faults.forEach((what, how) -> getLogger().severe(what + ": " + how));
        getLogger().info("The wrecker did " + done + " things and found " + faults.size() + " faults, " + gone + " events are not known");
        return true;
    }

    private void remember(Object found) {
        if (found instanceof Entity entity) {
            if (known.size() >= 40) {
                known.remove(0);
            }
            known.add(entity);
        }
    }

    private void hear(Event event) {
        if (odds <= 0) {
            return;
        }
        for (String getter : List.of("getEntity", "getTarget", "getMount", "getVehicle", "getMother", "getFather", "getProjectile", "getTransformedEntity", "getRightClicked")) {
            try {
                remember(event.getClass().getMethod(getter).invoke(event));
            } catch (NoSuchMethodException other) {
                continue;
            } catch (ReflectiveOperationException | RuntimeException e) {
                fault(event.getClass().getSimpleName() + '.' + getter, e);
            }
        }
        if (depth < 2 && random.nextInt(odds) == 0) {
            depth++;
            wreck();
            depth--;
        }
        if (event instanceof Cancellable cancellable && random.nextInt(odds) == 0) {
            cancellable.setCancelled(true);
        }
    }

    private void fault(String where, Throwable e) {
        Throwable cause = e instanceof InvocationTargetException && e.getCause() != null ? e.getCause() : e;
        if (cause instanceof IllegalArgumentException || cause instanceof IllegalStateException || cause instanceof UnsupportedOperationException) {
            return; // it has refused
        }
        StackTraceElement[] trace = cause.getStackTrace();
        faults.putIfAbsent(where, cause + (trace.length > 0 ? " at " + trace[0] : "") + (trace.length > 1 ? " at " + trace[1] : ""));
    }

    private Entity somebody() {
        return known.isEmpty() ? null : known.get(random.nextInt(known.size()));
    }

    private Location somewhere() {
        List<World> worlds = Bukkit.getWorlds().stream().filter(world -> world.getEnvironment() == World.Environment.NORMAL).toList();
        World world = worlds.get(random.nextInt(worlds.size()));
        return new Location(world, random.nextInt(60) - 30, world.getHighestBlockYAt(0, 0) + 1 + random.nextInt(3), random.nextInt(60) - 30, random.nextInt(360), 0);
    }

    private void wreck() {
        Entity entity = somebody();
        if (entity == null) {
            return;
        }
        done++;
        int what = random.nextInt(18);
        try {
            act(what, entity, somebody());
        } catch (Throwable e) {
            fault("act " + what + " on " + entity.getType(), e);
        }
    }

    private void act(int what, Entity entity, Entity other) throws ReflectiveOperationException {
        boolean player = entity instanceof Player;
        switch (what) {
            case 0, 1 -> {
                if (!player) {
                    entity.remove();
                }
            }
            case 2, 3 -> {
                if (entity instanceof LivingEntity living) {
                    living.setHealth(0);
                }
            }
            case 4 -> {
                if (entity instanceof LivingEntity living) {
                    living.damage(3, other);
                }
            }
            case 5, 6, 7 -> entity.teleport(random.nextBoolean() ? somewhere() : other.getLocation());
            case 8 -> entity.addPassenger(other);
            case 9 -> entity.eject();
            case 10 -> entity.leaveVehicle();
            case 11 -> {
                if (entity instanceof Mob mob) {
                    mob.setTarget(other instanceof LivingEntity living && random.nextInt(3) > 0 ? living : null);
                }
            }
            case 12 -> entity.setVelocity(new Vector(random.nextDouble() * 4 - 2, random.nextDouble() * 2, random.nextDouble() * 4 - 2));
            case 13 -> {
                EntityType type = entity.getType();
                if (type.isSpawnable() && !player) {
                    remember(entity.getWorld().spawnEntity(entity.getLocation(), type));
                }
            }
            case 14 -> entity.getWorld().createExplosion(entity.getLocation(), 2, true, true, other);
            case 15 -> {
                if (entity instanceof LivingEntity living && living.getEquipment() != null) {
                    living.getEquipment().setItem(EquipmentSlot.HAND, item());
                }
            }
            default -> change(entity, other);
        }
    }

    private ItemStack item() {
        List<Material> items = List.of(Material.BOW, Material.TRIDENT, Material.CROSSBOW, Material.GOLD_INGOT, Material.STONE, Material.SADDLE, Material.POTION, Material.LEAD);
        return new ItemStack(items.get(random.nextInt(items.size())));
    }

    /** Calls one of the setters that a type has besides those of all entities, with whatever fits. */
    private void change(Entity entity, Entity other) throws ReflectiveOperationException {
        if (entity instanceof Player) {
            return;
        }
        List<Method> setters = new ArrayList<>();
        for (Class<?> type : entity.getType().getEntityClass().getInterfaces()) {
            collect(type, setters);
        }
        collect(entity.getType().getEntityClass(), setters);
        if (setters.isEmpty()) {
            return;
        }
        Method setter = setters.get(random.nextInt(setters.size()));
        Object[] values = new Object[setter.getParameterCount()];
        for (int i = 0; i < values.length; i++) {
            values[i] = value(setter.getParameterTypes()[i], other);
            if (values[i] == null && setter.getParameterTypes()[i].isPrimitive()) {
                return;
            }
        }
        try {
            setter.invoke(entity, values);
        } catch (InvocationTargetException e) {
            if (!(e.getCause() instanceof NullPointerException) || !Arrays.asList(values).contains(null)) {
                fault(entity.getType() + "." + setter.getName(), e);
            }
        }
    }

    private static void collect(Class<?> type, List<Method> setters) {
        if (type == null || type == Entity.class || !type.getName().startsWith("org.bukkit.entity.")) {
            return;
        }
        for (Method method : type.getDeclaredMethods()) {
            if (method.getName().startsWith("set") && method.getParameterCount() > 0) {
                setters.add(method);
            }
        }
    }

    private Object value(Class<?> type, Entity other) {
        if (type == boolean.class) {
            return random.nextBoolean();
        } else if (type == int.class) {
            return List.of(-1, 0, 1, 3, 20, 100, Integer.MAX_VALUE, Integer.MIN_VALUE).get(random.nextInt(8));
        } else if (type == float.class) {
            return List.of(-1f, 0f, 1f, 1e30f, Float.NaN).get(random.nextInt(5));
        } else if (type == double.class) {
            return List.of(-1d, 0d, 1d, 1e300, Double.NaN).get(random.nextInt(5));
        } else if (type == long.class) {
            return random.nextLong();
        } else if (type.isInstance(other)) {
            return other;
        } else if (type == Location.class) {
            return random.nextInt(4) == 0 ? null : somewhere();
        } else if (type == ItemStack.class) {
            return random.nextInt(4) == 0 ? null : item();
        } else if (type == DyeColor.class) {
            return DyeColor.BLUE;
        } else if (type == BlockFace.class) {
            return BlockFace.UP;
        } else if (type == Vector.class) {
            return new Vector(1, 1, 1);
        } else if (type.isEnum()) {
            return type.getEnumConstants()[random.nextInt(type.getEnumConstants().length)];
        }
        return null;
    }
}
