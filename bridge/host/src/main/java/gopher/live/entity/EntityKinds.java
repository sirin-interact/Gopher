package gopher.live.entity;

import gopher.boot.HostContext;
import gopher.gen.EntityInfo;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.loot.LootTraits;
import gopher.live.trade.Merchants;
import gopher.live.world.state.SpawnerTraits;
import gopher.relink.Relinker;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import gopher.value.meta.Metas;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Supplier;
import org.bukkit.entity.Creature;
import org.bukkit.entity.EnderDragon;
import org.bukkit.entity.EnderDragonPart;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Mob;
import org.bukkit.inventory.InventoryHolder;

/** The classes behind the kinds of entities. Each is generated when somebody asks for it or the first entity of its kind shows up. */
public final class EntityKinds {
    private static final String PREFIX = "org.bukkit.craftbukkit.entity.Craft";
    /** What an interface needs beyond the table of properties. The first one that has a method wins. */
    private static final Map<String, Class<?>> TRAITS = new LinkedHashMap<>();

    static {
        TRAITS.put("Fox", WildTraits.OfFox.class);
        TRAITS.put("entity.Panda", WildTraits.OfPanda.class);
        TRAITS.put("Camel", WildTraits.OfCamel.class);
        TRAITS.put("Turtle", WildTraits.OfTurtle.class);
        TRAITS.put("Vex", WildTraits.OfVex.class);
        TRAITS.put("entity.Guardian", WildTraits.OfGuardian.class);
        TRAITS.put("entity.Phantom", WildTraits.OfPhantom.class);
        TRAITS.put("Creaking", WildTraits.OfCreaking.class);
        TRAITS.put("Dolphin", WildTraits.OfDolphin.class);
        TRAITS.put("Sniffer", WildTraits.OfSniffer.class);
        TRAITS.put("Frog", WildTraits.OfFrog.class);
        TRAITS.put("Evoker", WildTraits.OfEvoker.class);
        TRAITS.put("AbstractCubeMob", WildTraits.OfCube.class);
        TRAITS.put("Slime", WildTraits.OfCube.class);
        TRAITS.put("Armadillo", WildTraits.OfArmadillo.class);
        TRAITS.put("SchoolableFish", WildTraits.OfSchool.class);
        TRAITS.put("Bat", WildTraits.OfBat.class);
        TRAITS.put("WanderingTrader", WildTraits.OfWanderer.class);
        TRAITS.put("Raider", WildTraits.OfRaider.class);
        TRAITS.put("entity.ZombieVillager", WildTraits.OfDeadVillager.class);
        TRAITS.put("bukkit.entity.PiglinAbstract", WildTraits.OfPiglin.class);
        TRAITS.put("CopperGolem", WildTraits.OfCopperGolem.class);
        TRAITS.put("EnderDragon", WildTraits.OfDragon.class);
        TRAITS.put("SulfurCube", WildTraits.OfSulfurCube.class);
        TRAITS.put("bukkit.entity.Villager", RareTraits.OfVillager.class);
        TRAITS.put("bukkit.entity.AbstractVillager", RareTraits.OfTrader.class);
        TRAITS.put("bukkit.entity.Allay", RareTraits.OfAllay.class);
        TRAITS.put("bukkit.entity.Enderman", RareTraits.OfEnderman.class);
        TRAITS.put("bukkit.entity.Interaction", RareTraits.OfInteraction.class);
        TRAITS.put("bukkit.entity.Minecart", RareTraits.OfMinecart.class);
        TRAITS.put("bukkit.entity.minecart.ExplosiveMinecart", RareTraits.OfBomb.class);
        TRAITS.put("bukkit.entity.minecart.CommandMinecart", RareTraits.OfCommandMinecart.class);
        TRAITS.put("bukkit.entity.AbstractArrow", RareTraits.OfAnyArrow.class);
        TRAITS.put("bukkit.entity.Firework", RareTraits.OfRocket.class);
        TRAITS.put("bukkit.entity.FallingBlock", RareTraits.OfFallingBlock.class);
        TRAITS.put("bukkit.entity.MushroomCow", RareTraits.OfMooshroom.class);
        TRAITS.put("bukkit.entity.Panda", RareTraits.OfPanda.class);
        TRAITS.put("bukkit.entity.Warden", RareTraits.OfWarden.class);
        TRAITS.put("bukkit.entity.Wither", RareTraits.OfWither.class);
        TRAITS.put("bukkit.entity.Hoglin", RareTraits.OfHoglin.class);
        TRAITS.put("bukkit.entity.Shulker", RareTraits.OfShulker.class);
        TRAITS.put("bukkit.entity.Mannequin", RareTraits.OfMannequin.class);
        TRAITS.put("bukkit.entity.Piglin", PiglinTraits.class);
        TRAITS.put("bukkit.entity.FishHook", HookTraits.class);
        TRAITS.put("paper.entity.Shearable", RareTraits.Wool.class);
        TRAITS.put("paper.entity.Bucketable", RareTraits.Bucketed.class);
        TRAITS.put("bukkit.entity.Zombie", RareTraits.Sunburnt.class);
        TRAITS.put("bukkit.entity.AbstractSkeleton", RareTraits.Sunburnt.class);
        TRAITS.put("bukkit.entity.Phantom", RareTraits.Sunburnt.class);
        TRAITS.put("Villager", VillagerTraits.OfVillager.class);
        TRAITS.put("AbstractVillager", Merchants.OfTrader.class);
        TRAITS.put("ZombieVillager", VillagerTraits.OfZombie.class);
        TRAITS.put("Horse", HorseTraits.OfHorse.class);
        TRAITS.put("AbstractHorse", HorseTraits.class);
        TRAITS.put("Wolf", AnimalTraits.OfWolf.class);
        TRAITS.put("Bee", AnimalTraits.OfBee.class);
        TRAITS.put("PigZombie", MonsterTraits.OfPigZombie.class);
        TRAITS.put("entity.minecart.SpawnerMinecart", SpawnerCart.class);
        TRAITS.put("entity.Parrot", AnimalTraits.OfParrot.class);
        TRAITS.put("entity.Skeleton", MonsterTraits.OfSkeleton.class);
        TRAITS.put("minecart.SpawnerMinecart", SpawnerTraits.class);
        TRAITS.put("Rabbit", AnimalTraits.OfRabbit.class);
        TRAITS.put("Creeper", MonsterTraits.OfCreeper.class);
        TRAITS.put("Zombie", MonsterTraits.Young.class);
        TRAITS.put("PiglinAbstract", MonsterTraits.Young.class);
        TRAITS.put("Zoglin", MonsterTraits.Young.class);
        TRAITS.put("TropicalFish", AnimalTraits.OfTropicalFish.class);
        TRAITS.put("Tameable", AnimalTraits.Taming.class);
        TRAITS.put("Sittable", AnimalTraits.Sitting.class);
        TRAITS.put("Colorable", AnimalTraits.Dyeing.class);
        TRAITS.put("Steerable", AnimalTraits.Saddling.class);
        TRAITS.put("Animals", AnimalTraits.Love.class);
        TRAITS.put("Ageable", AnimalTraits.Aging.class);
        TRAITS.put("Item", ThingTraits.OfItem.class);
        TRAITS.put("ExperienceOrb", ThingTraits.OfExperienceOrb.class);
        TRAITS.put("ItemFrame", ThingTraits.OfItemFrame.class);
        TRAITS.put("Painting", ThingTraits.OfPainting.class);
        TRAITS.put("Hanging", ThingTraits.Hanging.class);
        TRAITS.put("ArmorStand", ThingTraits.OfArmorStand.class);
        TRAITS.put("LightningStrike", ThingTraits.OfLightning.class);
        TRAITS.put("TNTPrimed", ThingTraits.OfTnt.class);
        TRAITS.put("EnderCrystal", ThingTraits.OfCrystal.class);
        TRAITS.put("EnderSignal", ThingTraits.OfEye.class);
        TRAITS.put("Boat", ThingTraits.OfBoat.class);
        TRAITS.put("Minecart", ThingTraits.OfMinecart.class);
        TRAITS.put("FallingBlock", ThingTraits.OfFallingBlock.class);
        TRAITS.put("TextDisplay", DisplayTraits.OfText.class);
        TRAITS.put("Display", DisplayTraits.class);
        TRAITS.put("Firework", ProjectileTraits.OfFirework.class);
        TRAITS.put("ThrownPotion", ProjectileTraits.OfPotion.class);
        TRAITS.put("Arrow", ProjectileTraits.OfArrow.class);
        TRAITS.put("AreaEffectCloud", ProjectileTraits.OfCloud.class);
        TRAITS.put("Fireball", ProjectileTraits.OfFireball.class);
        TRAITS.put("AbstractWindCharge", ProjectileTraits.OfWindCharge.class);
        TRAITS.put("Projectile", ProjectileTraits.class);
        TRAITS.put("Boss", MonsterTraits.Boss.class);
        TRAITS.put("RangedEntity", MonsterTraits.Shooting.class);
        TRAITS.put("ShulkerBullet", MonsterTraits.OfBullet.class);
        TRAITS.put("Goat", MonsterTraits.OfGoat.class);
        TRAITS.put("Phantom", MonsterTraits.OfPhantom.class);
        TRAITS.put("entity.Wither", MonsterTraits.OfWither.class);
        TRAITS.put("Enderman", FormerTraits.OfEnderman.class);
        TRAITS.put("entity.Arrow", FormerTraits.OfArrow.class);
        TRAITS.put("entity.AreaEffectCloud", FormerTraits.OfCloud.class);
        TRAITS.put("entity.Zombie", FormerTraits.OfZombie.class);
        TRAITS.put("Ocelot", FormerTraits.OfOcelot.class);
        TRAITS.put("entity.Boat", FormerTraits.OfBoat.class);
        TRAITS.put("bukkit.entity.Guardian", FormerTraits.OfGuardian.class);
        TRAITS.put("EvokerFangs", FormerTraits.OfFangs.class);
        TRAITS.put("entity.AbstractHorse", FormerTraits.OfHorse.class);
        TRAITS.put("entity.AbstractSkeleton", FormerTraits.OfSkeleton.class);
        TRAITS.put("entity.Evoker", FormerTraits.OfEvoker.class);
        TRAITS.put("entity.Minecart", FormerTraits.OfMinecart.class);
        TRAITS.put("bukkit.entity.Boat", RareTraits.OfBoat.class);
        TRAITS.put("bukkit.entity.Llama", RareTraits.OfLlama.class);
        TRAITS.put("bukkit.entity.Witch", RareTraits.OfWitch.class);
        TRAITS.put("bukkit.entity.AreaEffectCloud", CloudTraits.class);
        TRAITS.put("bukkit.entity.Mob", BeingTraits.OfMobs.class);
        TRAITS.put("bukkit.entity.LivingEntity", BeingTraits.OfLiving.class);
        TRAITS.put("bukkit.entity.Entity", BeingTraits.OfAll.class);
        TRAITS.put("entity.Entity", NewerBeing.class);
        TRAITS.put("Lootable", LootTraits.Hidden.class);
        TRAITS.put("LootableInventory", LootTraits.Refilled.class);
    }

    /** What plugins extend for beings of their own. */
    private static final Map<Class<? extends Entity>, Class<? extends HostEntity>> PARENTS = Map.of(Entity.class, HostEntity.class,
            LivingEntity.class, HostLiving.class, Mob.class, HostMob.class, Creature.class, HostCreature.class);

    private static final Map<EntityType, Supplier<HostEntity>> FACTORIES = new ConcurrentHashMap<>();

    private EntityKinds() {}

    public static void prepare() {
        Synthesizer synthesizer = HostContext.current().synthesizer();
        Arrays.stream(EntityType.values()).filter(type -> type != EntityType.PLAYER).forEach(type -> register(synthesizer, type));
        if (Metas.hasInternals()) {
            PARENTS.forEach((api, base) -> synthesizer.register(ClassSpec.named(Relinker.wholeView(PREFIX + api.getSimpleName()))
                    .extending(base.getName()).implementing(api.getName()).traits(traitsOf(api)).genericBody(Properties.class.getName()).open()));
        }
        for (EntityType type : List.of(EntityType.ITEM, EntityType.FALLING_BLOCK)) {
            FACTORIES.computeIfAbsent(type, EntityKinds::factory);
        }
    }

    /** Null for a player who has just left. */
    static HostEntity create(EntityInfo info) {
        EntityType known = Registries.ENTITIES.get(info.type());
        EntityType type = known == null ? EntityType.UNKNOWN : known;
        if (type == EntityType.PLAYER) {
            return Live.players().late(info);
        }
        HostEntity entity = FACTORIES.computeIfAbsent(type, EntityKinds::factory).get();
        entity.describe(info, type);
        return entity;
    }

    /** The part of a dragon. The core only knows it by the number after that of its dragon. */
    static HostDragon.Part dragonPart() {
        Synthesizer synthesizer = HostContext.current().synthesizer();
        return synthesizer.<HostDragon.Part>factory(synthesizer.load(synthesizer.register(ClassSpec.named(PREFIX + "EnderDragonPart")
                .extending(HostDragon.Part.class.getName()).implementing(EnderDragonPart.class.getName())
                .traits(traitsOf(EnderDragonPart.class)).genericBody(Properties.class.getName())))).get();
    }

    private static Supplier<HostEntity> factory(EntityType type) {
        Synthesizer synthesizer = HostContext.current().synthesizer();
        return synthesizer.factory(synthesizer.load(register(synthesizer, type)));
    }

    /** The class for each kind of entity, for a look at what they miss. */
    public static List<Class<?>> classes(Synthesizer synthesizer) {
        List<Class<?>> classes = new ArrayList<>();
        for (EntityType type : EntityType.values()) {
            if (type != EntityType.PLAYER) {
                classes.add(synthesizer.load(register(synthesizer, type)));
            }
        }
        return classes;
    }

    /** Lightning, fireballs and others share an interface, so the class is named after the type. */
    static String register(Synthesizer synthesizer, EntityType type) {
        Class<?> api = type.getEntityClass() == null ? Entity.class : type.getEntityClass();
        StringBuilder name = new StringBuilder(PREFIX);
        for (String word : type.name().split("_")) {
            name.append(word.charAt(0)).append(word.substring(1).toLowerCase(Locale.ROOT));
        }
        Class<?> base = Creature.class.isAssignableFrom(api) ? HostCreature.class
                : EnderDragon.class.isAssignableFrom(api) ? HostDragon.class
                : Mob.class.isAssignableFrom(api) ? HostMob.class
                : LivingEntity.class.isAssignableFrom(api) ? HostLiving.class : HostEntity.class;
        return synthesizer.register(ClassSpec.named(name.toString()).extending(base.getName())
                .implementing(api.getName()).traits(traitsOf(api)).genericBody(Properties.class.getName()));
    }

    private static String[] traitsOf(Class<?> api) {
        List<String> traits = new ArrayList<>();
        TRAITS.forEach((name, trait) -> {
            if (isA(api, "." + name) && !traits.contains(trait.getName())) {
                traits.add(trait.getName());
            }
        });
        if (InventoryHolder.class.isAssignableFrom(api)) {
            traits.add(ThingTraits.Holder.class.getName());
        }
        return traits.toArray(String[]::new);
    }

    private static boolean isA(Class<?> type, String name) {
        if (type.getName().endsWith(name)) {
            return true;
        }
        for (Class<?> parent : type.getInterfaces()) {
            if (isA(parent, name)) {
                return true;
            }
        }
        return false;
    }
}
