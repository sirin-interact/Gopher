package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.elsewhere;
import static gopher.live.LiveChecks.player;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.same;
import static org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason.NATURAL;
import static org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason.SPAWNER;

import gopher.boot.HostContext;
import gopher.gen.Loc;
import gopher.gen.Num;
import gopher.link.TestRegion;
import gopher.live.entity.EntityKinds;
import gopher.live.entity.HostEntity;
import gopher.live.world.HostWorld;
import gopher.value.nbt.Compound;
import io.papermc.paper.entity.Frictional;
import io.papermc.paper.math.Angle;
import java.lang.ref.WeakReference;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.Random;
import java.util.Set;
import java.util.UUID;
import java.util.WeakHashMap;
import net.kyori.adventure.sound.Sound;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.util.TriState;
import org.bukkit.Bukkit;
import org.bukkit.Color;
import org.bukkit.DyeColor;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.World;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeInstance;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.block.BlockFace;
import org.bukkit.block.PistonMoveReaction;
import org.bukkit.entity.Allay;
import org.bukkit.entity.Armadillo;
import org.bukkit.entity.ArmorStand;
import org.bukkit.entity.Arrow;
import org.bukkit.entity.Bee;
import org.bukkit.entity.BlockDisplay;
import org.bukkit.entity.Boat;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Display;
import org.bukkit.entity.Enderman;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Evoker;
import org.bukkit.entity.EvokerFangs;
import org.bukkit.entity.ExperienceOrb;
import org.bukkit.entity.FallingBlock;
import org.bukkit.entity.Guardian;
import org.bukkit.entity.Horse;
import org.bukkit.entity.Item;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Llama;
import org.bukkit.entity.Mannequin;
import org.bukkit.entity.Minecart;
import org.bukkit.entity.Mule;
import org.bukkit.entity.Pig;
import org.bukkit.entity.Player;
import org.bukkit.entity.Pose;
import org.bukkit.entity.Rabbit;
import org.bukkit.entity.Sheep;
import org.bukkit.entity.ShulkerBullet;
import org.bukkit.entity.Skeleton;
import org.bukkit.entity.Spellcaster;
import org.bukkit.entity.SplashPotion;
import org.bukkit.entity.Stray;
import org.bukkit.entity.Strider;
import org.bukkit.entity.Tameable;
import org.bukkit.entity.TextDisplay;
import org.bukkit.entity.Trident;
import org.bukkit.entity.Vindicator;
import org.bukkit.entity.WindCharge;
import org.bukkit.entity.Witch;
import org.bukkit.entity.Wolf;
import org.bukkit.entity.Zombie;
import org.bukkit.entity.minecart.RideableMinecart;
import org.bukkit.event.EventHandler;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.ArrowBodyCountChangeEvent;
import org.bukkit.event.entity.EntityDismountEvent;
import org.bukkit.event.entity.EntitySpawnEvent;
import org.bukkit.event.vehicle.VehicleCreateEvent;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.EquipmentSlotGroup;
import org.bukkit.inventory.ItemStack;
import org.bukkit.material.MaterialData;
import org.bukkit.metadata.FixedMetadataValue;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.potion.PotionData;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.potion.PotionType;
import org.bukkit.util.Transformation;
import org.bukkit.util.Vector;
import org.joml.Matrix4f;
import org.joml.Quaternionf;
import org.joml.Vector3f;

/** Entities and what becomes of them. */
@SuppressWarnings("deprecation")
final class EntityChecks {
    private static final int DEAD = 100_000;
    private static final int ENTITY_ORDER = 841;

    private EntityChecks() {}

    private static Location place() {
        return new Location(world(), 10, 64, 10);
    }

    public static void otherThreadsSeeTheCurrentPing() throws InterruptedException {
        Player alice = player("Alice");
        int id = alice.getEntityId();
        try {
            List<Integer> calls = core.record();
            elsewhere(() -> {
                TestRegion.latency(Live.region(), id, 83);
                same(83, alice.getPing());
                TestRegion.latency(Live.region(), id, 0);
                same(0, alice.getPing());
            });
            holds(!calls.contains(236), "both reads used the reported ping");
        } finally {
            TestRegion.latency(Live.region(), id, -1);
        }
        elsewhere(() -> same(25, alice.getPing()));
    }

    public static void aNewLoginDoesNotMakeTheOldPingCurrent() throws InterruptedException {
        Player old = player("FirstLogin");
        int previous = old.getEntityId();
        int current = core.join("FirstLogin");
        try {
            TestRegion.latency(Live.region(), previous, 999);
            TestRegion.latency(Live.region(), current, 60);
            same(25, old.getPing());
            elsewhere(() -> same(25, old.getPing()));
            same(60, Bukkit.getPlayerExact("FirstLogin").getPing());
        } finally {
            TestRegion.latency(Live.region(), previous, -1);
            TestRegion.latency(Live.region(), current, -1);
            core.quit(previous);
            core.quit(current);
        }
    }

    public static void aPingCanChangeDuringAHandler() {
        Player alice = player("Alice");
        int id = alice.getEntityId();
        try {
            TestRegion.latency(Live.region(), id, 0);
            List<Integer> calls = core.record();
            same(0, alice.getPing());
            TestRegion.latency(Live.region(), id, 81);
            same(81, alice.getPing());
            same(List.of(), calls);
        } finally {
            TestRegion.latency(Live.region(), id, -1);
        }
        same(25, alice.getPing());
    }

    public static void theWorldOfAPlayerCanChangeDuringAHandler() {
        Player alice = player("Alice");
        int id = alice.getEntityId();
        HostWorld home = (HostWorld) world();
        HostWorld nether = (HostWorld) Bukkit.getWorld("world_nether");
        try {
            TestRegion.playerWorld(Live.region(), id, nether.id());
            List<Integer> calls = core.record();
            same(nether, alice.getWorld());
            TestRegion.playerWorld(Live.region(), id, home.id());
            same(home, alice.getWorld());
            same(List.of(), calls);
            TestRegion.playerWorld(Live.region(), id, Integer.MAX_VALUE);
            same(home, alice.getWorld());
        } finally {
            TestRegion.playerWorld(Live.region(), id, -1);
        }
        same(home, alice.getWorld());
    }

    public static void otherThreadsFollowWorldTransfers() throws InterruptedException {
        Player alice = player("Alice");
        int id = alice.getEntityId();
        HostWorld home = (HostWorld) world();
        HostWorld nether = (HostWorld) Bukkit.getWorld("world_nether");
        try {
            List<Integer> calls = core.record();
            elsewhere(() -> {
                TestRegion.playerWorld(Live.region(), id, nether.id());
                same(nether, alice.getWorld());
                TestRegion.playerWorld(Live.region(), id, home.id());
                same(home, alice.getWorld());
            });
            holds(!calls.contains(120), "both world reads used the reported player id");
            TestRegion.playerWorld(Live.region(), id, Integer.MAX_VALUE);
            elsewhere(() -> same(home, alice.getWorld()));
        } finally {
            TestRegion.playerWorld(Live.region(), id, -1);
        }
        elsewhere(() -> same(home, alice.getWorld()));
    }

    public static void fillingLocationsKeepsTheCallersObject() {
        Player alice = player("Alice");
        Location target = new Location(null, 0, -20, 0, 40, 60);
        holds(alice.getLocation(target) == target, "same object");
        same(alice.getLocation(), target);
        target.setY(-20);
        same(alice.getLocation(), alice.getLocation(target));
        target.setWorld(Bukkit.getWorld("world_nether"));
        same(alice.getLocation(), alice.getLocation(target));

        class Target extends Location {
            private int assigned;

            Target() {
                super(alice.getWorld(), 0, 0, 0);
            }

            @Override
            public void setWorld(World world) {
                assigned++;
                super.setWorld(world);
            }
        }
        Target custom = new Target();
        int before = custom.assigned;
        holds(alice.getLocation(custom) == custom, "plugin location");
        same(before + 1, custom.assigned);
    }

    public static void experienceOrbsRememberTheirSource() {
        ExperienceOrb orb = world().spawn(place(), ExperienceOrb.class, fresh -> {
            same(ExperienceOrb.SpawnReason.CUSTOM, fresh.getSpawnReason());
            same(false, fresh.isFromBottle());
        });
        try {
            same(ExperienceOrb.SpawnReason.CUSTOM, orb.getSpawnReason());
            same(null, orb.getSourceEntityId());
            same(null, orb.getTriggerEntityId());
            UUID bottle = UUID.randomUUID();
            UUID player = UUID.randomUUID();
            HostEntity entity = (HostEntity) orb;
            entity.field("Paper.ExpData", Compound.builder().put("reason", "EXP_BOTTLE")
                    .put("source", FieldTable.stored(bottle)).put("trigger", FieldTable.stored(player)).build());
            same(ExperienceOrb.SpawnReason.EXP_BOTTLE, orb.getSpawnReason());
            same(true, orb.isFromBottle());
            same(bottle, orb.getSourceEntityId());
            same(player, orb.getTriggerEntityId());
            entity.field("Paper.ExpData", Compound.of("reason", "UNRECOGNIZED"));
            same(ExperienceOrb.SpawnReason.UNKNOWN, orb.getSpawnReason());
            same(false, orb.isFromBottle());
            same(null, orb.getSourceEntityId());
            entity.field("Paper.ExpData", Compound.EMPTY);
            same(ExperienceOrb.SpawnReason.UNKNOWN, orb.getSpawnReason());
        } finally {
            orb.remove();
        }
    }

    public static void oneObjectStandsForOneEntity() {
        Cow cow = world().spawn(place(), Cow.class);
        same(true, Bukkit.getEntity(cow.getUniqueId()) == cow);
        same(true, world().getEntitiesByClass(Cow.class).contains(cow));
        same(true, world().getNearbyEntities(place(), 1, 1, 1).stream().anyMatch(entity -> entity == cow));
        same(EntityType.COW, cow.getType());
        holds(cow.isValid() && !cow.isDead() && cow.getWorld() == world(), "alive");
    }

    /** The API promises an entity, whatever other plugins say to it. */
    public static void refusedEntitiesAreGone() {
        Player alice = player("Alice");
        Listener listener = new Listener() {
            @EventHandler
            void on(EntitySpawnEvent event) {
                event.setCancelled(true);
            }
        };
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        ticks(1);
        ItemStack stone = new ItemStack(Material.STONE, 2);
        List<Entity> refused;
        try {
            refused = List.of(world().spawn(place(), Cow.class), world().spawn(place(), Cow.class, cow -> { }),
                    world().dropItem(place(), stone), world().dropItemNaturally(place(), stone, item -> { }),
                    alice.launchProjectile(Arrow.class), alice.launchProjectile(Arrow.class, null, arrow -> { }),
                    world().spawnFallingBlock(place(), Material.STONE.createBlockData()));
        } finally {
            HandlerList.unregisterAll(listener);
        }
        for (Entity entity : refused) {
            holds(!entity.isValid() && entity.isDead() && entity.getWorld() == world(), entity + " is in no world");
            entity.setVelocity(new Vector(0, 1, 0));
            same(null, Bukkit.getEntity(entity.getUniqueId()));
        }
        ticks(1);
    }

    /** As on Paper, vehicles and shots have an event of their own and no other one. */
    public static void whateverAppearsHasOneEvent() {
        List<String> seen = new ArrayList<>();
        Listener listener = new Listener() {
            @EventHandler
            void on(EntitySpawnEvent event) {
                seen.add(event.getEntityType() + " " + event.getEventName());
            }

            @EventHandler
            void on(VehicleCreateEvent event) {
                seen.add(event.getVehicle().getType() + " " + event.getEventName());
            }
        };
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        ticks(1);
        try {
            for (Class<? extends Entity> type : List.of(Cow.class, Minecart.class, Arrow.class, ExperienceOrb.class)) {
                world().spawn(place(), type).remove();
            }
        } finally {
            HandlerList.unregisterAll(listener);
        }
        same(List.of("COW CreatureSpawnEvent", "MINECART VehicleCreateEvent", "ARROW ProjectileLaunchEvent",
                "EXPERIENCE_ORB EntitySpawnEvent"), seen);
        ticks(1);
    }

    /** With a function or without, things fall in the same way. */
    public static void dropsAreScattered() {
        ItemStack stone = new ItemStack(Material.STONE);
        List<Location> places = new ArrayList<>();
        for (int i = 0; i < 20; i++) {
            Item item = world().dropItemNaturally(place(), stone, fresh -> {
                same(10, fresh.getPickupDelay());
                holds(fresh.getVelocity().getY() > 0.1, "it jumps");
            });
            places.add(item.getLocation());
            holds(item.getLocation().distance(place()) < 0.5, "near");
        }
        holds(places.stream().distinct().count() > 10, "scattered");
        same(place(), world().dropItem(place(), stone, fresh -> { }).getLocation());
    }

    public static void aSpawnReasonDoesNotMakeASpawner() {
        Cow cow = world().spawn(place(), Cow.class, fresh -> {
            same(null, fresh.getEntitySpawnReason());
            same(false, fresh.fromMobSpawner());
        }, SPAWNER);
        try {
            same(SPAWNER, cow.getEntitySpawnReason());
            same(false, cow.fromMobSpawner());
            ((gopher.live.entity.HostEntity) cow).field("Paper.FromMobSpawner", (byte) 1);
            same(true, cow.fromMobSpawner());
        } finally {
            cow.remove();
        }
        Sheep sheep = world().createEntity(place(), Sheep.class);
        try {
            same(null, sheep.getEntitySpawnReason());
            holds(sheep.spawnAt(place(), NATURAL), "added to the world");
            same(NATURAL, sheep.getEntitySpawnReason());
            same(false, sheep.fromMobSpawner());
        } finally {
            sheep.remove();
        }
    }

    /** The function sees the entity before anybody else does. */
    public static void spawningCallsTheFunctionFirst() {
        List<String> order = new ArrayList<>();
        Sheep sheep = world().spawn(place(), Sheep.class, fresh -> {
            order.add("function " + fresh.isValid());
            fresh.setColor(DyeColor.RED);
            fresh.customName(Component.text("Dolly"));
        });
        same(List.of("function false"), order);
        same(DyeColor.RED, sheep.getColor());
        same("Dolly", sheep.getCustomName());
        holds(sheep.isValid(), "in the world");
    }

    /** Plugins may have it for long, so it stays the one, although another thread has seen its new number earlier. */
    public static void anEntityIsOneObjectInEveryWorld() {
        Cow cow = world().spawn(place(), Cow.class);
        int old = cow.getEntityId();
        Runnable note = core.renumberSilently(old);
        holds(Bukkit.getEntity(cow.getUniqueId()).getEntityId() != old, "a new number");
        note.run();
        holds(Bukkit.getEntity(cow.getUniqueId()) == cow && cow.getEntityId() != old && cow.isValid(), "the same one");
        cow.remove();
    }

    public static void entitiesAreChanged() {
        Zombie zombie = world().spawn(place(), Zombie.class);
        zombie.setVelocity(new Vector(0, 1, 0));
        same(new Vector(0, 1, 0), zombie.getVelocity());
        zombie.setGlowing(true);
        zombie.setSilent(true);
        zombie.setGravity(false);
        zombie.setFireTicks(40);
        zombie.setBaby();
        holds(zombie.isGlowing() && zombie.isSilent() && !zombie.hasGravity() && !zombie.isAdult(), "flags");
        same(40, zombie.getFireTicks());
        zombie.addScoreboardTag("guard");
        same(Set.of("guard"), zombie.getScoreboardTags());
        holds(zombie.teleport(place().add(5, 0, 0)), "moved");
        same(15.0, zombie.getLocation().getX());
        zombie.getEquipment().setHelmet(new ItemStack(Material.IRON_HELMET));
        same(Material.IRON_HELMET, zombie.getEquipment().getHelmet().getType());
        zombie.setMetadata("mark", new FixedMetadataValue(Anybody.PLUGIN, 5));
        same(5, zombie.getMetadata("mark").getFirst().asInt());
        NamespacedKey key = new NamespacedKey("rules", "rank");
        zombie.getPersistentDataContainer().set(key, PersistentDataType.INTEGER, 3);
        same(3, Bukkit.getEntity(zombie.getUniqueId()).getPersistentDataContainer()
                .get(key, PersistentDataType.INTEGER));
        Rabbit rabbit = world().spawn(place(), Rabbit.class);
        rabbit.setRabbitType(Rabbit.Type.THE_KILLER_BUNNY);
        same(Rabbit.Type.THE_KILLER_BUNNY, rabbit.getRabbitType());
    }

    /** What it holds counts as in a hit of its own. */
    public static void mobsHitForPlugins() {
        Zombie zombie = world().spawn(place(), Zombie.class);
        Cow cow = world().spawn(place(), Cow.class);
        zombie.attack(cow);
        holds(core.sent().contains(zombie.getEntityId() + " hits " + cow.getEntityId()), "a hit");
    }

    public static void arrowsAndStingersHaveSeparateCooldowns() {
        Cow cow = world().spawn(place(), Cow.class);
        for (LivingEntity who : List.<LivingEntity>of(player("Alice"), cow)) {
            who.setArrowsInBody(2, false);
            who.setBeeStingersInBody(3);
            who.setArrowCooldown(4);
            who.setBeeStingerCooldown(6);
            fails(IllegalArgumentException.class, () -> who.setBeeStingersInBody(-1));
            fails(IllegalArgumentException.class, () -> who.setArrowCooldown(-1));
            fails(IllegalArgumentException.class, () -> who.setBeeStingerCooldown(-1));
            same(2, who.getArrowsInBody());
            same(3, who.getBeeStingersInBody());
            who.setArrowsInBody(0, false);
            who.setBeeStingersInBody(0);
            same(4, who.getArrowCooldown());
            same(6, who.getBeeStingerCooldown());
            who.setArrowCooldown(0);
            who.setBeeStingerCooldown(0);
        }
        cow.remove();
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

    public static void jumpingIsIndependentOfInput() {
        Player alice = player("Alice");
        var keys = alice.getCurrentInput();
        Cow cow = world().spawn(place(), Cow.class);
        for (LivingEntity who : List.<LivingEntity>of(alice, cow)) {
            var before = who.getVelocity();
            who.setJumping(true);
            holds(who.isJumping(), "jumping");
            same(before, who.getVelocity());
            who.setJumping(false);
            holds(!who.isJumping(), "stopped jumping");
        }
        same(keys, alice.getCurrentInput());
        cow.remove();
    }

    public static void onlyRequestedArrowChangesFireEvents() {
        Cow cow = world().spawn(place(), Cow.class);
        List<ArrowBodyCountChangeEvent> heard = new ArrayList<>();
        Listener listener = new Listener() {
            @EventHandler
            void on(ArrowBodyCountChangeEvent event) {
                if (event.getEntity() != cow) {
                    return;
                }
                heard.add(event);
                switch (event.getNewAmount()) {
                    case 4 -> event.setCancelled(true);
                    case 9 -> {
                        cow.setArrowsInBody(2, true);
                        event.setCancelled(true);
                    }
                    case 5 -> event.setNewAmount(8);
                    case 6 -> {
                        cow.setArrowsInBody(7, false);
                        event.setCancelled(true);
                    }
                }
            }
        };
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        try {
            cow.setArrowsInBody(2);
            cow.setArrowsInBody(3, false);
            same(0, heard.size());
            cow.setArrowsInBody(3, true);
            same(1, heard.size());
            same(3, heard.getFirst().getOldAmount());
            same(3, heard.getFirst().getNewAmount());
            holds(!heard.getFirst().isReset(), "a plugin changed the count");
            cow.setArrowsInBody(4, true);
            same(3, cow.getArrowsInBody());
            cow.setArrowsInBody(5, true);
            same(8, cow.getArrowsInBody());
            cow.setArrowsInBody(6, true);
            same(7, cow.getArrowsInBody());
            fails(IllegalArgumentException.class, () -> cow.setArrowsInBody(-1, true));
            fails(IllegalArgumentException.class, () -> cow.setArrowsInBody(-1, false));
            same(4, heard.size());
            cow.setArrowsInBody(9, true);
            same(2, cow.getArrowsInBody());
            same(6, heard.size());
            same(7, heard.getLast().getOldAmount());
        } finally {
            HandlerList.unregisterAll(listener);
            cow.remove();
        }
    }

    public static void retainedAttributesSeeEachOther() {
        LivingEntity cow = world().spawn(place(), Cow.class);
        Attribute type = Attribute.MOVEMENT_SPEED;
        AttributeInstance first = cow.getAttribute(type);
        AttributeInstance second = cow.getAttribute(type);
        NamespacedKey name = new NamespacedKey("checks", "guard");
        AttributeModifier bonus = new AttributeModifier(name, 0.125,
                AttributeModifier.Operation.ADD_NUMBER, EquipmentSlotGroup.ANY);
        List<Integer> calls = core.record();
        first.setBaseValue(0.5);
        same(0.5, second.getBaseValue());
        first.addTransientModifier(bonus);
        same(0.625, second.getValue());
        same(bonus, second.getModifier(name));
        fails(IllegalArgumentException.class, () -> second.addModifier(bonus));
        second.setBaseValue(0.25);
        same(0.375, first.getValue());
        same(0.375, cow.getAttribute(type).getValue());
        first.removeModifier(name);
        same(0.25, second.getValue());
        holds(second.getModifiers().isEmpty(), "modifier removed");
        same(List.of(244, 329, 244, 329), calls.stream().filter(op -> op == 244 || op == 329).toList());
        cow.remove();
    }

    public static void effectsAndAttributesCount() {
        LivingEntity cow = world().spawn(place(), Cow.class);
        cow.addPotionEffect(new PotionEffect(PotionEffectType.SPEED, 200, 1, true, false));
        PotionEffect effect = cow.getPotionEffect(PotionEffectType.SPEED);
        same(200, effect.getDuration());
        same(1, effect.getAmplifier());
        holds(effect.isAmbient() && !effect.hasParticles(), "how it looks");
        cow.removePotionEffect(PotionEffectType.SPEED);
        same(0, cow.getActivePotionEffects().size());
        AttributeInstance speed = cow.getAttribute(Attribute.MOVEMENT_SPEED);
        speed.setBaseValue(0.5);
        AttributeModifier faster = new AttributeModifier(new NamespacedKey("rules", "faster"), 0.1,
                AttributeModifier.Operation.ADD_NUMBER, EquipmentSlotGroup.ANY);
        speed.addModifier(faster);
        same(0.5, speed.getBaseValue());
        same(List.of(faster), List.copyOf(speed.getModifiers()));
        fails(IllegalArgumentException.class, () -> speed.addModifier(faster));
        speed.removeModifier(faster);
        same(0, speed.getModifiers().size());
    }

    public static void vehiclesCarry() {
        Cow cow = world().spawn(place(), Cow.class);
        Zombie rider = world().spawn(place(), Zombie.class);
        holds(cow.addPassenger(rider), "mounted");
        same(List.of(rider), cow.getPassengers());
        same(cow, rider.getVehicle());
        fails(IllegalArgumentException.class, () -> cow.addPassenger(cow));
        Listener keeper = new Listener() {
            @EventHandler
            void on(EntityDismountEvent event) {
                event.setCancelled(event.getEntity() == rider);
            }
        };
        Bukkit.getPluginManager().registerEvents(keeper, Anybody.PLUGIN);
        try {
            holds(rider.leaveVehicle() && !cow.isEmpty(), "kept, which Paper does not tell either");
        } finally {
            HandlerList.unregisterAll(keeper);
        }
        holds(rider.leaveVehicle() && cow.isEmpty(), "dismounted");
        holds(!rider.leaveVehicle(), "rides on nothing");
    }

    /** In another world the core gives an entity another number. Plugins that hold it need not know. */
    public static void entitiesLiveOnInOtherWorlds() {
        Player alice = player("Alice");
        Cow cow = world().spawn(place(), Cow.class);
        int before = cow.getEntityId();
        int[] ran = {0};
        List<String> retired = new ArrayList<>();
        cow.getScheduler().runAtFixedRate(Anybody.PLUGIN, task -> ran[0]++, () -> retired.add("retired"), 1, 1);
        alice.hideEntity(Anybody.PLUGIN, cow);
        cow.setVisibleByDefault(false);
        alice.showEntity(Anybody.PLUGIN, cow);
        World nether = Bukkit.getWorld("world_nether");
        holds(cow.teleport(new Location(nether, 1, 70, 1)), "gone");
        holds(cow.isValid() && cow.getEntityId() != before, "alive under another number");
        same(nether, cow.getWorld());
        same(70.0, cow.getLocation().getY());
        same(true, Bukkit.getEntity(cow.getUniqueId()) == cow);
        holds(!cow.isVisibleByDefault() && alice.canSee(cow), "seen as before");
        cow.setGlowing(true);
        holds(cow.isGlowing(), "changed as before");
        ticks(3);
        same(3, ran[0]);
        same(List.of(), retired);
        core.kill(cow.getEntityId());
        holds(cow.isDead() && alice.canSee(cow), "dead, and nobody has an opinion on it");
        same(List.of("retired"), retired);
        same(70.0, cow.getLocation().getY());
    }

    /** Another thread may ask for an entity before the server thread hears of its end. */
    public static void otherThreadsMeetTheDead() throws InterruptedException {
        Cow cow = world().spawn(place(), Cow.class);
        Cow seen = world().spawn(place(), Cow.class);
        elsewhere(() -> holds(seen.isValid(), "alive"), 0);
        Runnable late = core.killSilently(seen.getEntityId());
        elsewhere(() -> holds(seen.getAttribute(Attribute.MAX_HEALTH) != null && seen.isDead(), "dead"), 0);
        late.run();
        Runnable news = core.killSilently(cow.getEntityId());
        elsewhere(() -> {
            same(place(), cow.getLocation());
            holds(cow.isDead() && !cow.isValid(), "dead");
            same(0.0, cow.getHealth());
            same(null, Bukkit.getEntity(cow.getUniqueId()));
        });
        news.run();
        holds(cow.isDead(), "still dead");
        same(place(), cow.getLocation());
    }

    /** Plugins prepare mobs and players on threads of their own. */
    public static void otherThreadsDescribeEntities() throws InterruptedException {
        Cow cow = world().spawn(place(), Cow.class);
        Player alice = player("Alice");
        NamespacedKey key = new NamespacedKey("test", "level");
        elsewhere(() -> {
            cow.getPersistentDataContainer().set(key, PersistentDataType.INTEGER, 7);
            cow.customName(Component.text("Level 7"));
            cow.setGlowing(true);
            cow.setVelocity(new Vector(0, 1, 0));
            cow.getAttribute(Attribute.MAX_HEALTH).setBaseValue(30);
            cow.setHealth(5);
            cow.getEquipment().setHelmet(new ItemStack(Material.IRON_HELMET));
            alice.setLevel(7);
            alice.getInventory().setItem(3, new ItemStack(Material.STONE, 5));
            same("Level 7", cow.getCustomName());
        });
        same(7, cow.getPersistentDataContainer().get(key, PersistentDataType.INTEGER));
        same(5.0, cow.getHealth());
        same(30.0, cow.getAttribute(Attribute.MAX_HEALTH).getBaseValue());
        holds(cow.isGlowing() && cow.getVelocity().getY() == 1, "the core has heard of it");
        same(Material.IRON_HELMET, cow.getEquipment().getHelmet().getType());
        same(7, alice.getLevel());
        same(new ItemStack(Material.STONE, 5), alice.getInventory().getItem(3));
    }

    /** Plugins read hundreds of values of each mob beside the server. */
    public static void otherThreadsAskOnceInATick() throws InterruptedException {
        Cow cow = world().spawn(place(), Cow.class);
        List<Integer> ops = core.record();
        elsewhere(() -> {
            for (int i = 0; i < 1000; i++) {
                holds(cow.isValid() && cow.isAdult() && !cow.isInsideVehicle(), "it lives");
                same(world(), cow.getWorld());
                same(20.0, cow.getHealth());
                same(10.0, cow.getLocation().getX());
            }
            holds(ops.size() < 2000, ops.size() + " questions about one cow"); // without a memory there are 7000
            cow.setHealth(4);
            same(4.0, cow.getHealth());
            cow.setGlowing(true);
            holds(cow.isGlowing(), "it sees what it has done");
        }, 0);
    }

    /** Some plugins look at all mobs around each player, every second. Whatever may change something ends what is remembered. */
    public static void theServerAsksOnceUntilSomethingChanges() {
        Cow cow = world().spawn(place(), Cow.class);
        Cow calf = world().spawn(place(), Cow.class);
        cow.setHealth(20);
        List<Integer> ops = core.record();
        for (int i = 0; i < 100; i++) {
            holds(cow.isValid() && cow.isAdult() && !cow.isInsideVehicle(), "it lives");
            same(20.0, cow.getHealth());
            same(10.0, cow.getLocation().getX());
            same(world(), cow.getWorld());
            cow.getAttribute(Attribute.MAX_HEALTH);
        }
        holds(ops.size() < 10, ops.size() + " questions about one cow");
        holds(Num.values().length <= Long.SIZE, "a glance has one bit for each kind of number");
        cow.damage(5);
        same(15.0, cow.getHealth());
        cow.getAttribute(Attribute.MAX_HEALTH).setBaseValue(30);
        same(30.0, cow.getAttribute(Attribute.MAX_HEALTH).getValue());
        same(null, calf.getVehicle());
        cow.addPassenger(calf);
        same(cow, calf.getVehicle());
        cow.teleport(place().add(0, 5, 0));
        same(place().getY() + 5, cow.getLocation().getY());
        core.kill(cow.getEntityId());
        holds(cow.isDead(), "dead");
    }

    /** The core hears of changed blocks before anything is said about entities, whether that is remembered or not. */
    public static void looksAtEntitiesHoldNothingBack() {
        Cow cow = world().spawn(place(), Cow.class);
        cow.setHealth(20);
        world().getBlockAt(12, 100, 12).setType(Material.STONE, false);
        world().getBlockAt(12, 101, 12).setType(Material.STONE, false);
        cow.getHealth();
        same(20.0, cow.getHealth());
        List<Integer> ops = core.record();
        world().getBlockAt(12, 100, 12).setType(Material.GOLD_BLOCK, false);
        holds(ops.isEmpty(), "only the first changes of a tick do not wait");
        same(20.0, cow.getHealth());
        holds(!ops.isEmpty(), "the block still waits");
    }

    /** What leaves with its chunk was healthy. */
    public static void whoIsUnloadedKeepsItsHealth() {
        Cow cow = world().spawn(place(), Cow.class);
        cow.setHealth(7);
        core.unload(cow.getEntityId());
        holds(!cow.isValid(), "gone");
        same(7.0, cow.getHealth());
        same(20.0, cow.getMaxHealth());
        Cow killed = world().spawn(place(), Cow.class);
        core.kill(killed.getEntityId());
        same(0.0, killed.getHealth());
        same(20.0, killed.getMaxHealth());
        same(20.0, killed.getAttribute(Attribute.MAX_HEALTH).getValue());
        killed.getAttribute(Attribute.MAX_HEALTH).setBaseValue(4); // does nothing
    }

    /** What has died shows its last state, and nothing can be done to it. */
    public static void theDeadStayAsTheyWere() {
        Cow cow = world().spawn(place(), Cow.class);
        cow.customName(Component.text("Berta"));
        UUID uuid = cow.getUniqueId();
        cow.damage(5);
        same(15.0, cow.getHealth());
        cow.damage(50);
        holds(cow.isDead() && !cow.isValid(), "dead");
        same("Berta", cow.getCustomName());
        same(10.0, cow.getLocation().getX());
        same(null, Bukkit.getEntity(uuid));
        same(1.5, cow.getBoundingBox().getHeight());
        cow.remove();
        cow.customName(Component.text("Resi"));
        cow.setVelocity(new Vector(1, 1, 1));
        holds(!cow.teleport(place()) && !cow.addPassenger(world().spawn(place(), Cow.class)), "nothing happens");
        same("Berta", cow.getCustomName());
        if (EntityType.COW.hasDefaultAttributes()) { // only with the packs of the game
            cow.getAttribute(Attribute.MOVEMENT_SPEED).setBaseValue(3);
            same(EntityType.COW.getDefaultAttributes().getAttribute(Attribute.MOVEMENT_SPEED).getValue(),
                    cow.getAttribute(Attribute.MOVEMENT_SPEED).getValue());
        }
        same(null, cow.getAttribute(Attribute.ATTACK_DAMAGE));
    }

    public static void textsNeedNoBackground() {
        TextDisplay text = world().spawn(place(), TextDisplay.class);
        text.setBackgroundColor(Color.fromARGB(1, 2, 3, 4));
        same(Color.fromARGB(1, 2, 3, 4), text.getBackgroundColor());
        text.setBackgroundColor(null);
        same(null, text.getBackgroundColor());
        text.remove();
    }

    /** Any matrix comes out of its parts again, also one that mirrors, shears or makes something flat. */
    public static void displaysTakeMatrices() {
        BlockDisplay display = world().spawn(place(), BlockDisplay.class);
        Random random = new Random(4);
        for (int i = 0; i < 500; i++) {
            Matrix4f wanted = new Matrix4f();
            for (int column = 0; column < 4; column++) {
                for (int row = 0; row < 3; row++) {
                    wanted.set(column, row, i % 5 == 0 && column == 1 ? 0 : random.nextFloat() * 4 - 2);
                }
            }
            sameMatrix(wanted, display);
        }
        Quaternionf turn = new Quaternionf().rotateXYZ(1, 2, 3);
        sameMatrix(new Matrix4f().translation(1, 2, 3).rotate(turn).scale(2, 3, 4), display);
        holds(display.getTransformation().getRightRotation().equals(new Quaternionf(), 1e-4f), "one rotation is enough");
        holds(display.getTransformation().getScale().equals(new Vector3f(2, 3, 4), 1e-4f), "the scale stays in order");
        sameMatrix(new Matrix4f(), display);
        sameMatrix(new Matrix4f().zero().setTranslation(1, 1, 1), display);
    }

    private static void sameMatrix(Matrix4f wanted, Display display) {
        display.setTransformationMatrix(wanted);
        Transformation parts = display.getTransformation();
        Matrix4f got = new Matrix4f().translation(parts.getTranslation()).rotate(parts.getLeftRotation())
                .scale(parts.getScale()).rotate(parts.getRightRotation());
        holds(got.equals(new Matrix4f(wanted).m33(1), 1e-3f), wanted + " became " + got);
    }

    public static void pluginsOverruleTheGame() {
        Zombie zombie = world().spawn(place(), Zombie.class);
        same(List.of(TriState.NOT_SET, TriState.NOT_SET), List.of(zombie.getFrictionState(), zombie.getDespawnInPeacefulOverride()));
        for (TriState state : TriState.values()) {
            zombie.setDespawnInPeacefulOverride(state);
            same(state, zombie.getDespawnInPeacefulOverride());
            for (Frictional slides : List.of(zombie, world().dropItem(place(), new ItemStack(Material.STONE)), player("Alice"),
                    world().spawn(place(), RideableMinecart.class))) {
                slides.setFrictionState(state);
                same(state, slides.getFrictionState());
            }
        }
        ((HostEntity) zombie).field("leavesPeace", (byte) 1);
        holds(zombie.shouldDespawnInPeaceful(), "the core decides");
    }

    public static void pluginsFixPoses() {
        for (Entity each : List.of(world().spawn(place(), Zombie.class), world().dropItem(place(), new ItemStack(Material.STONE)),
                player("Alice"))) {
            holds(!each.hasFixedPose(), "free at first");
            each.setPose(Pose.SLEEPING, true);
            holds(each.hasFixedPose(), "fixed");
            each.setPose(Pose.STANDING);
            holds(!each.hasFixedPose(), "free again");
            fails(IllegalArgumentException.class, () -> each.setPose(null, true));
        }
        Mannequin doll = world().spawn(place(), Mannequin.class);
        doll.setPose(Pose.SNEAKING, true);
        fails(IllegalArgumentException.class, () -> doll.setPose(Pose.SITTING, true));
        same(1.62, player("Alice").getEyeHeight(true));
    }

    public static void animalsHaveOwners() {
        for (Class<? extends Tameable> kind : List.of(Wolf.class, Horse.class)) {
            Tameable animal = world().spawn(place(), kind);
            holds(!animal.isTamed() && animal.getOwner() == null, "wild");
            animal.setOwner(player("Alice"));
            holds(animal.isTamed(), kind + " is tame");
            same(player("Alice"), animal.getOwner());
            animal.setTamed(false);
            holds(!animal.isTamed() && animal.getOwner() == null, "wild again");
        }
    }

    public static void armorStandsLockTheirSlots() {
        ArmorStand stand = world().spawn(place(), ArmorStand.class);
        same(Set.of(), stand.getDisabledSlots());
        stand.setDisabledSlots(EquipmentSlot.HEAD, EquipmentSlot.HAND);
        stand.addDisabledSlots(EquipmentSlot.FEET);
        stand.removeDisabledSlots(EquipmentSlot.HAND);
        same(Set.of(EquipmentSlot.HEAD, EquipmentSlot.FEET), stand.getDisabledSlots());
        stand.setHelmet(new ItemStack(Material.STONE));
        same(Material.STONE, stand.getItem(EquipmentSlot.HEAD).getType());
        holds(stand.isSlotDisabled(EquipmentSlot.HEAD) && !stand.isSlotDisabled(EquipmentSlot.HAND), "the head only");
    }

    public static void itemsAndArrowsKnowTheirOrigin() {
        Item item = world().dropItem(place(), new ItemStack(Material.DIAMOND, 3));
        same(3, item.getItemStack().getAmount());
        item.setPickupDelay(100);
        same(100, item.getPickupDelay());
        Player alice = player("Alice");
        Arrow arrow = alice.launchProjectile(Arrow.class);
        same(alice, arrow.getShooter());
        same(EntityType.ARROW, arrow.getType());
    }

    /** Every type has a class that is what the API says, and all of its methods can be listed. */
    public static void everyTypeHasAClass() throws ReflectiveOperationException {
        for (Class<?> kind : EntityKinds.classes(HostContext.current().synthesizer())) {
            holds(kind.getMethods().length > 100 && kind.getSimpleName().startsWith("Craft"), kind.getName());
        }
        for (Object object : List.of(Bukkit.getServer(), world(), world().getChunkAt(0, 0), world().getBlockAt(0, 0, 0),
                player("Alice"), player("Alice").getInventory(), player("Alice").getOpenInventory())) {
            holds(object.getClass().getMethods().length > 10 && object.toString() != null, object.toString());
        }
        for (EntityType type : EntityType.values()) {
            if (type != EntityType.PLAYER && type != EntityType.UNKNOWN && type.isSpawnable()) {
                Entity entity = Bukkit.getEntity(uuidOf(type));
                holds(type.getEntityClass().isInstance(entity) && entity.toString() != null && entity.getName() != null,
                        type.name());
            }
        }
    }

    static UUID uuidOf(EntityType type) {
        int id = core.spawn(type.getKey().getKey(), new Loc(0, 0, 64, 0, 0, 0));
        return Live.entities().byId(id).getUniqueId();
    }

    /** Neither the core nor the table of the host grows with what a plugin refuses to forget. */
    public static void theDeadCostTheCoreNothing() {
        System.gc();
        ticks(2);
        int inCore = core.entityCount();
        int inHost = Live.entities().count();
        List<Entity> graveyard = new ArrayList<>(DEAD);
        for (int i = 0; i < DEAD; i++) {
            int id = core.spawn("cow", new Loc(0, i, 64, 0, 0, 0));
            Entity cow = Live.entities().byId(id);
            graveyard.add(cow);
            core.kill(id);
        }
        same(inCore, core.entityCount());
        holds(Live.entities().count() <= inHost, "the table has grown to " + Live.entities().count());
        same(4711.0, graveyard.get(4711).getLocation().getX());
        holds(graveyard.stream().noneMatch(Entity::isValid), "all of them are gone");
        List<Integer> ops = core.record();
        graveyard.forEach(Entity::remove);
        same(List.of(), ops);
    }

    /** Editors and many others refer to entities weakly, so that these can go when they are gone. */
    public static void weakReferencesLastAsLongAsTheEntity() throws InterruptedException {
        int id = core.spawn("pig", new Loc(0, 0, 64, 500, 0, 0));
        WeakReference<Entity> pig = new WeakReference<>(Live.entities().byId(id));
        Map<Entity, String> notes = new WeakHashMap<>(Map.of(pig.get(), "fat"));
        for (int i = 0; i < 5; i++) {
            System.gc();
            ticks(1);
        }
        holds(pig.get() != null && notes.size() == 1, "nobody holds the pig, but it is still there");
        core.kill(id);
        for (int i = 0; i < 50 && pig.get() != null; i++) {
            System.gc();
            Thread.sleep(20);
            ticks(1);
        }
        holds(pig.get() == null, "the dead pig stays for ever");
    }

    /** Methods from the time when the game had fewer kinds. */
    @SuppressWarnings("deprecation")
    public static void formerMethodsStillWork() {
        Location at = world().getSpawnLocation();
        Enderman enderman = world().spawn(at, Enderman.class);
        enderman.setCarriedMaterial(new MaterialData(Material.STONE));
        same(Material.STONE, enderman.getCarriedBlock().getMaterial());
        same(Material.LEGACY_STONE, enderman.getCarriedMaterial().getItemType());
        enderman.remove();
        Arrow arrow = world().spawn(at, Arrow.class);
        arrow.setBasePotionData(new PotionData(PotionType.SWIFTNESS, false, true));
        same(new PotionData(PotionType.SWIFTNESS, false, true), arrow.getBasePotionData());
        same(PotionType.STRONG_SWIFTNESS, arrow.getBasePotionType());
        arrow.remove();
        Zombie zombie = world().spawn(at, Zombie.class);
        zombie.setVillager(false);
        fails(UnsupportedOperationException.class, () -> zombie.setVillager(true));
        zombie.remove();
        Boat boat = (Boat) world().spawnEntity(at, EntityType.CHERRY_CHEST_BOAT);
        same(Boat.Type.CHERRY, boat.getBoatType());
        fails(UnsupportedOperationException.class, () -> boat.setBoatType(Boat.Type.OAK));
        boat.remove();
        EvokerFangs fangs = world().spawn(at, EvokerFangs.class);
        same(null, fangs.getOwner());
        fangs.setOwner(player("Alice"));
        same(player("Alice"), fangs.getOwner());
        fangs.remove();
        same(Horse.Variant.HORSE, world().spawn(at, Horse.class).getVariant());
        same(Horse.Variant.MULE, world().spawn(at, Mule.class).getVariant());
        same(Skeleton.SkeletonType.NORMAL, world().spawn(at, Skeleton.class).getSkeletonType());
        same(Skeleton.SkeletonType.STRAY, world().spawn(at, Stray.class).getSkeletonType());
        Evoker evoker = world().spawn(at, Evoker.class);
        evoker.setCurrentSpell(Evoker.Spell.FANGS);
        same(Spellcaster.Spell.FANGS, evoker.getSpell());
        same(Evoker.Spell.FANGS, evoker.getCurrentSpell());
        evoker.setCurrentSpell(null);
        same(Evoker.Spell.NONE, evoker.getCurrentSpell());
        Minecart cart = world().spawn(at, RideableMinecart.class);
        same(Material.LEGACY_AIR, cart.getDisplayBlock().getItemType());
        cart.setDisplayBlock(new MaterialData(Material.LEGACY_STONE));
        same(Material.STONE, cart.getDisplayBlockData().getMaterial());
        same(Material.LEGACY_STONE, cart.getDisplayBlock().getItemType());
    }

    /** What the core knows of its beings. */
    public static void beingsTellWhatTheyDo() {
        Wolf wolf = world().spawn(place(), Wolf.class);
        if (Arrays.stream(Entity.class.getMethods()).anyMatch(method -> method.getName().equals("getGravity"))) { // only newer versions have it
            ((HostEntity) wolf).field("weight", 0.08);
            same(List.of(0.08, 0.08), List.of(wolf.getGravity(), wolf.getDefaultGravity()));
            wolf.setGravity(false);
            same(List.of(0.0, 0.08), List.of(wolf.getGravity(), wolf.getDefaultGravity()));
        }
        holds(!wolf.canBreatheUnderwater() && !wolf.isWet(), "a dry wolf");
        ((HostEntity) wolf).field("gills", (byte) 1);
        ((HostEntity) wolf).field("wet", (byte) 1);
        holds(wolf.canBreatheUnderwater() && wolf.isWet(), "a wet one");
        wolf.setNoActionTicks(40);
        same(40, wolf.getNoActionTicks());

        Bee bee = world().spawn(place(), Bee.class);
        bee.setTimeSinceSting(30);
        same(30, bee.getTimeSinceSting());
        fails(IllegalArgumentException.class, () -> bee.setTimeSinceSting(-1));
        same(TriState.NOT_SET, bee.getRollingOverride());
        bee.setRollingOverride(TriState.TRUE);
        same(TriState.TRUE, bee.getRollingOverride());
        Allay allay = world().spawn(place(), Allay.class);
        same(null, allay.getJukebox());
        ((HostEntity) allay).field("jukebox", new int[] {1, 65, 2});
        same(new Location(world(), 1, 65, 2), allay.getJukebox());
        Vindicator raider = world().spawn(place(), Vindicator.class);
        raider.setTicksOutsideRaid(12);
        same(List.of(0, 20), List.of(raider.getMaxFireTicks(), LiveChecks.player("Alice").getMaxFireTicks()));
        same(12, raider.getTicksOutsideRaid());

        Guardian guardian = world().spawn(place(), Guardian.class);
        ((HostEntity) guardian).field("beam", Compound.builder().put("ticks", -10).put("lasts", 80).build());
        same(List.of(false, -10, 80), List.of(guardian.hasLaser(), guardian.getLaserTicks(), guardian.getLaserDuration()));
        guardian.setLaserTicks(40);
        same(-10, guardian.getLaserTicks());
        fails(IllegalArgumentException.class, () -> guardian.setLaserTicks(-11));
        ((HostEntity) guardian).field("DATA_ID_ATTACK_TARGET", wolf.getEntityId());
        guardian.setLaserTicks(40);
        same(List.of(true, 40), List.of(guardian.hasLaser(), guardian.getLaserTicks()));

        var turtle = world().spawn(place(), org.bukkit.entity.Turtle.class);
        holds(!turtle.isGoingHome(), "it stays");
        ((HostEntity) turtle).field("wishes", Compound.of("list",
                List.of(Compound.builder().put("name", "turtle_go_home").put("runs", (byte) 1).build())));
        holds(turtle.isGoingHome(), "it goes");
        var vex = world().spawn(place(), org.bukkit.entity.Vex.class);
        holds(!vex.hasLimitedLife() && vex.getSummoner() == null, "it is on its own");
        vex.setLimitedLifetime(true);
        vex.setLimitedLifetimeTicks(50);
        vex.setSummoner(raider);
        same(List.of(true, 50, raider), List.of(vex.hasLimitedLife(), vex.getLifeTicks(), vex.getSummoner()));
    }

    /** What the core says about some kinds only. */
    public static void rareQuestionsAreAnswered() {
        Pig pig = world().spawn(place(), Pig.class);
        same(Material.CARROT_ON_A_STICK, pig.getSteerMaterial());
        same(Material.WARPED_FUNGUS_ON_A_STICK, world().spawn(place(), Strider.class).getSteerMaterial());
        same(PistonMoveReaction.MOVE, pig.getPistonMoveReaction());
        ((HostEntity) pig).field("pushed", "IGNORE");
        same(PistonMoveReaction.IGNORE, pig.getPistonMoveReaction());
        Object monster = world().spawn(place(), Zombie.class);
        if (monster instanceof Sound.Source.Provider audible) { // only newer ones are
            same(Sound.Source.HOSTILE, audible.soundSource());
        }
        Boat boat = (Boat) world().spawnEntity(place(), EntityType.OAK_BOAT);
        same(Boat.Status.NOT_IN_WORLD, boat.getStatus());
        ((HostEntity) boat).field("afloat", "UNDER_FLOWING_WATER");
        same(Boat.Status.UNDER_FLOWING_WATER, boat.getStatus());
        Llama first = world().spawn(place(), Llama.class);
        Llama second = world().spawn(place(), Llama.class);
        holds(!second.inCaravan() && !second.hasCaravanTail(), "alone");
        ((HostEntity) second).field("caravan", Compound.builder().put("ahead", first.getEntityId()).put("behind", -1).build());
        holds(second.inCaravan() && second.getCaravanHead() == first && second.getCaravanTail() == null, "the last one");
        Witch witch = world().spawn(place(), Witch.class);
        holds(witch.getDrinkingPotion().isEmpty(), "she drinks nothing");
        witch.getEquipment().setItemInMainHand(new ItemStack(Material.POTION));
        ((HostEntity) witch).field("DATA_USING_ITEM", (byte) 1);
        same(Material.POTION, witch.getDrinkingPotion().getType());
        same(Armadillo.State.IDLE, world().spawn(place(), Armadillo.class).getState());
        same(org.bukkit.Sound.ENTITY_VINDICATOR_CELEBRATE, world().spawn(place(), Vindicator.class).getCelebrationSound());
    }

    /** The fake core carries nothing out, but has to hear of it. */
    public static void projectilesDoAsTheyAreTold() {
        Trident trident = world().spawn(place(), Trident.class);
        trident.setDamage(3.5);
        same(3.5, trident.getDamage());
        ShulkerBullet bullet = world().spawn(place(), ShulkerBullet.class);
        same(null, bullet.getCurrentMovementDirection());
        bullet.setCurrentMovementDirection(BlockFace.WEST);
        same(BlockFace.WEST, bullet.getCurrentMovementDirection());
        fails(IllegalArgumentException.class, () -> bullet.setCurrentMovementDirection(BlockFace.NORTH_EAST));
        bullet.setCurrentMovementDirection(null);
        same(null, bullet.getCurrentMovementDirection());
        same(new Vector(), bullet.getTargetDelta());
        bullet.setTargetDelta(new Vector(0.5, -1, 2));
        same(new Vector(0.5, -1, 2), bullet.getTargetDelta());
        Zombie zombie = world().spawn(place(), Zombie.class);
        SplashPotion potion = world().spawn(place(), SplashPotion.class);
        WindCharge charge = world().spawn(place(), WindCharge.class);
        for (Runnable order : List.<Runnable>of(() -> bullet.hitEntity(zombie), () -> bullet.hitEntity(zombie, new Vector(1, 0, 0)),
                potion::splash, charge::explode)) {
            List<Integer> calls = core.record();
            order.run();
            holds(calls.contains(ENTITY_ORDER), "the core hears of it");
        }
    }

    public static void projectilesTellWhomTheyHit() {
        Player alice = player("Alice");
        Trident trident = world().spawn(place(), Trident.class);
        trident.setShooter(alice);
        Zombie zombie = world().spawn(place(), Zombie.class);
        holds(!trident.canHitEntity(zombie), "the core says no");
        core.extras().answers.put("canHit", (byte) 1);
        try {
            holds(trident.canHitEntity(zombie), "the core says yes");
            alice.hideEntity(Anybody.PLUGIN, zombie);
            holds(!trident.canHitEntity(zombie), "a hidden one");
            alice.showEntity(Anybody.PLUGIN, zombie);
            holds(trident.canHitEntity(zombie), "one that is shown again");
        } finally {
            core.extras().answers.remove("canHit");
        }
    }

    public static void fallingBlocksLast() {
        FallingBlock sand = world().spawn(place(), FallingBlock.class);
        holds(sand.doesAutoExpire(), "as usual");
        sand.shouldAutoExpire(false);
        holds(!sand.doesAutoExpire(), "it lasts");
        sand.shouldAutoExpire(true);
        holds(sand.doesAutoExpire(), "as usual again");
    }

    public static void entitiesTurnByAngles() {
        if (Arrays.stream(Entity.class.getMethods()).filter(method -> method.getName().equals("setRotation")).count() > 1) { // only newer versions have it
            Player alice = player("Alice");
            Location before = alice.getLocation();
            turns(world().spawn(place(), Cow.class));
            turns(alice);
            alice.setRotation(before.getYaw(), before.getPitch());
        }
    }

    private static void turns(Entity who) {
        who.setRotation(Angle.absolute(90), Angle.absolute(10));
        looks(who, 90, 10);
        who.setRotation(Angle.relative(20), Angle.relative(-30));
        looks(who, 110, -20);
        who.setRotation(Angle.absolute(5), Angle.relative(-100));
        looks(who, 5, -90);
    }

    private static void looks(Entity who, float yaw, float pitch) {
        same(List.of(yaw, pitch), List.of(who.getLocation().getYaw(), who.getLocation().getPitch()));
    }

    /** Plugins look for these classes before there is any such entity. */
    public static void classesBehindEntitiesExistFromTheStart() throws ClassNotFoundException {
        Class<?> type = Class.forName("org.bukkit.craftbukkit.entity.CraftHappyGhast");
        holds(org.bukkit.entity.HappyGhast.class.isAssignableFrom(type), type + " is one");
    }
}
