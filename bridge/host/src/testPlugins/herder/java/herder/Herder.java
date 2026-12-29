package herder;

import com.destroystokyo.paper.entity.villager.Reputation;
import com.destroystokyo.paper.entity.villager.ReputationType;
import io.papermc.paper.datacomponent.item.ResolvableProfile;
import io.papermc.paper.text.PaperComponents;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.function.Consumer;
import java.util.function.Function;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.DyeColor;
import org.bukkit.GameRule;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Particle;
import org.bukkit.World;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.block.Beacon;
import org.bukkit.block.Beehive;
import org.bukkit.block.Bell;
import org.bukkit.block.Biome;
import org.bukkit.block.Campfire;
import org.bukkit.block.Dispenser;
import org.bukkit.block.Furnace;
import org.bukkit.block.Jukebox;
import org.bukkit.block.TrialSpawner;
import org.bukkit.block.Vault;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Allay;
import org.bukkit.entity.AreaEffectCloud;
import org.bukkit.entity.Axolotl;
import org.bukkit.entity.Bee;
import org.bukkit.entity.Cat;
import org.bukkit.entity.Chicken;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Creeper;
import org.bukkit.entity.Donkey;
import org.bukkit.entity.Enderman;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Fox;
import org.bukkit.entity.Horse;
import org.bukkit.entity.Interaction;
import org.bukkit.entity.Item;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Llama;
import org.bukkit.entity.MagmaCube;
import org.bukkit.entity.Mannequin;
import org.bukkit.entity.Minecart;
import org.bukkit.entity.Mob;
import org.bukkit.entity.Panda;
import org.bukkit.entity.Parrot;
import org.bukkit.entity.Piglin;
import org.bukkit.entity.Pillager;
import org.bukkit.entity.Player;
import org.bukkit.entity.Rabbit;
import org.bukkit.entity.Sheep;
import org.bukkit.entity.Shulker;
import org.bukkit.entity.Skeleton;
import org.bukkit.entity.Slime;
import org.bukkit.entity.SpawnCategory;
import org.bukkit.entity.TropicalFish;
import org.bukkit.entity.Villager;
import org.bukkit.entity.Wolf;
import org.bukkit.entity.ZombieVillager;
import org.bukkit.entity.memory.MemoryKey;
import org.bukkit.entity.minecart.SpawnerMinecart;
import org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason;
import org.bukkit.generator.structure.Structure;
import org.bukkit.generator.structure.StructureType;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.HorseInventory;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.LlamaInventory;
import org.bukkit.inventory.MainHand;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.util.Vector;

/** Makes beings the way plugins do and looks whether they stay like that. */
public final class Herder extends JavaPlugin {
    private static final NamespacedKey KIND = new NamespacedKey("herder", "kind");

    private final List<String> wrong = new ArrayList<>();

    private void same(Object want, Object got, String what) {
        if (!Objects.equals(want, got)) {
            wrong.add(what + " is " + got + ", not " + want);
        }
    }

    private void check(boolean right, String what) {
        if (!right) {
            wrong.add(what);
        }
    }

    private World world() {
        return getServer().getWorlds().getFirst();
    }

    private Location field(double x) {
        return new Location(world(), x, -60, 8.5);
    }

    /** A look: how a plugin gives it to an entity, and how it asks for it. */
    private record Look<T extends Entity>(Class<T> type, String name, Object value, Consumer<T> give, Function<T, Object> ask) {
        void put(Entity entity) {
            give.accept(type.cast(entity));
        }

        Object of(Entity entity) {
            return ask.apply(type.cast(entity));
        }
    }

    private static <T extends Entity, V> Look<T> look(Class<T> type, String name, V value,
            java.util.function.BiConsumer<T, V> give, Function<T, Object> ask) {
        return new Look<>(type, name, value, entity -> give.accept(entity, value), ask);
    }

    private static List<Look<?>> looks() {
        return List.of(
                look(Sheep.class, "color", DyeColor.LIME, Sheep::setColor, Sheep::getColor),
                look(Sheep.class, "sheared", true, Sheep::setSheared, Sheep::isSheared),
                look(Slime.class, "size", 4, Slime::setSize, Slime::getSize),
                look(MagmaCube.class, "size", 3, (cube, size) -> cube.setSize(size), cube -> cube.getSize()),
                look(Creeper.class, "powered", true, Creeper::setPowered, Creeper::isPowered),
                look(Villager.class, "profession", Villager.Profession.LIBRARIAN, Villager::setProfession, Villager::getProfession),
                look(Villager.class, "type", Villager.Type.SNOW, Villager::setVillagerType, Villager::getVillagerType),
                look(Villager.class, "level", 3, Villager::setVillagerLevel, Villager::getVillagerLevel),
                look(ZombieVillager.class, "profession", Villager.Profession.MASON, ZombieVillager::setVillagerProfession,
                        ZombieVillager::getVillagerProfession),
                look(Cat.class, "type", Cat.Type.ALL_BLACK, Cat::setCatType, Cat::getCatType),
                look(Cat.class, "collar", DyeColor.BLUE, Cat::setCollarColor, Cat::getCollarColor),
                look(Wolf.class, "variant", Wolf.Variant.ASHEN, Wolf::setVariant, Wolf::getVariant),
                look(Horse.class, "color", Horse.Color.BLACK, Horse::setColor, Horse::getColor),
                look(Horse.class, "style", Horse.Style.WHITE_DOTS, Horse::setStyle, Horse::getStyle),
                look(Horse.class, "tamed", true, Horse::setTamed, Horse::isTamed),
                look(Cow.class, "variant", Cow.Variant.COLD, Cow::setVariant, Cow::getVariant),
                look(Chicken.class, "variant", Chicken.Variant.WARM, Chicken::setVariant, Chicken::getVariant),
                look(Parrot.class, "variant", Parrot.Variant.GRAY, Parrot::setVariant, Parrot::getVariant),
                look(Rabbit.class, "type", Rabbit.Type.GOLD, Rabbit::setRabbitType, Rabbit::getRabbitType),
                look(Fox.class, "type", Fox.Type.SNOW, Fox::setFoxType, Fox::getFoxType),
                look(Axolotl.class, "variant", Axolotl.Variant.BLUE, Axolotl::setVariant, Axolotl::getVariant),
                look(Llama.class, "color", Llama.Color.GRAY, Llama::setColor, Llama::getColor),
                look(Llama.class, "strength", 2, Llama::setStrength, Llama::getStrength),
                look(Panda.class, "gene", Panda.Gene.BROWN, Panda::setMainGene, Panda::getMainGene),
                look(Shulker.class, "color", DyeColor.RED, Shulker::setColor, Shulker::getColor),
                look(TropicalFish.class, "pattern", TropicalFish.Pattern.BETTY, TropicalFish::setPattern, TropicalFish::getPattern),
                look(TropicalFish.class, "body", DyeColor.PINK, TropicalFish::setBodyColor, TropicalFish::getBodyColor),
                look(Enderman.class, "block", Material.DIRT, (enderman, block) -> enderman.setCarriedBlock(block.createBlockData()),
                        enderman -> enderman.getCarriedBlock() == null ? null : enderman.getCarriedBlock().getMaterial()),
                look(Minecart.class, "block", Material.TNT, (cart, block) -> cart.setDisplayBlockData(block.createBlockData()),
                        cart -> cart.getDisplayBlockData().getMaterial()));
    }

    /** Gives one entity of each kind every look, then changes something else about it. */
    private void paint() {
        Set<Class<?>> made = new HashSet<>();
        for (Look<?> look : looks()) {
            if (!made.add(look.type())) {
                continue;
            }
            world().spawn(field(2.5), look.type(), entity -> {
                entity.setPersistent(true);
                entity.setGravity(false);
                if (entity instanceof LivingEntity living) {
                    living.setAI(false);
                    living.setRemoveWhenFarAway(false);
                    living.setInvulnerable(true);
                }
                entity.getPersistentDataContainer().set(KIND, org.bukkit.persistence.PersistentDataType.STRING, look.type().getName());
                looks().stream().filter(other -> other.type() == look.type()).forEach(other -> other.put(entity));
            });
        }
        examine();
        for (Entity entity : world().getEntities()) {
            if (entity.getPersistentDataContainer().has(KIND)) {
                entity.setPortalCooldown(7);
                if (entity instanceof org.bukkit.entity.Tameable pet) {
                    pet.setOwner(Bukkit.getOfflinePlayer(new java.util.UUID(1, 2)));
                }
            }
        }
        examine();
        Slime slime = world().getEntitiesByClass(Slime.class).stream().filter(cube -> !(cube instanceof MagmaCube)
                && cube.getPersistentDataContainer().has(KIND)).findFirst().orElseThrow();
        same(16.0, slime.getHealth(), "the health of a large slime");
        check(slime.getBoundingBox().getWidthX() > 1.9, "a large slime is " + slime.getBoundingBox().getWidthX() + " wide");
    }

    /** Looks at what paint has made. */
    private void examine() {
        Set<String> seen = new HashSet<>();
        for (Entity entity : world().getEntities()) {
            String kind = entity.getPersistentDataContainer().get(KIND, org.bukkit.persistence.PersistentDataType.STRING);
            if (kind == null) {
                continue;
            }
            seen.add(kind);
            for (Look<?> look : looks()) {
                if (look.type().getName().equals(kind)) {
                    same(look.value(), look.of(entity), look.name() + " of " + entity.getType());
                }
            }
        }
        looks().forEach(look -> check(seen.contains(look.type().getName()), "no " + look.type().getSimpleName()));
    }

    /** What World.spawn makes looks like what appears by itself, unless a plugin does not want that. */
    private void variety() {
        Set<Object> colors = new HashSet<>();
        Set<Object> sizes = new HashSet<>();
        for (int i = 0; i < 300; i++) {
            Sheep sheep = world().spawn(field(20.5), Sheep.class);
            Slime slime = (Slime) world().spawnEntity(field(20.5), EntityType.SLIME);
            colors.add(sheep.getColor());
            sizes.add(slime.getSize());
            sheep.remove();
            slime.remove();
        }
        check(colors.size() > 1 && sizes.size() > 1, "all are the same: " + colors + ", " + sizes);
        Skeleton skeleton = world().spawn(field(20.5), Skeleton.class, SpawnReason.CUSTOM);
        same(Material.BOW, skeleton.getEquipment().getItemInMainHand().getType(), "what a skeleton holds");
        same(SpawnReason.CUSTOM, skeleton.getEntitySpawnReason(), "why the skeleton came");
        skeleton.remove();
        Skeleton plain = (Skeleton) world().spawnEntity(field(20.5), EntityType.SKELETON, false);
        same(Material.AIR, plain.getEquipment().getItemInMainHand().getType(), "what a plain skeleton holds");
        plain.remove();
        world().spawn(field(20.5), Skeleton.class, bare -> {
            same(Material.BOW, bare.getEquipment().getItemInMainHand().getType(), "what a function sees");
            bare.getEquipment().setItemInMainHand(new ItemStack(Material.STICK));
            bare.getEquipment().setItemInMainHandDropChance(1.5f);
            same(1.5f, bare.getEquipment().getItemInMainHandDropChance(), "the chance of a drop");
            same(0.085f, bare.getEquipment().getBootsDropChance(), "the usual chance of a drop");
        }).remove();
    }

    /** Inventories of beings, and what they leave. */
    private void bags() {
        Horse horse = world().spawn(field(30.5), Horse.class, one -> one.setAI(false));
        HorseInventory tack = horse.getInventory();
        same(2, tack.getSize(), "the inventory of a horse");
        tack.setSaddle(new ItemStack(Material.SADDLE));
        tack.setArmor(new ItemStack(Material.GOLDEN_HORSE_ARMOR));
        same(Material.SADDLE, horse.getInventory().getSaddle().getType(), "the saddle");
        same(Material.GOLDEN_HORSE_ARMOR, horse.getEquipment().getItem(EquipmentSlot.BODY).getType(), "the armor");
        same(horse, tack.getHolder(), "the owner of the saddle");
        List<Material> left = remains(horse);
        check(left.contains(Material.SADDLE) && left.contains(Material.GOLDEN_HORSE_ARMOR), "a horse leaves " + left);
        Donkey donkey = world().spawn(field(30.5), Donkey.class, one -> one.setAI(false));
        same(2, donkey.getInventory().getSize(), "the inventory of a donkey without a chest");
        donkey.setCarryingChest(true);
        same(17, donkey.getInventory().getSize(), "the inventory of a donkey");
        donkey.getInventory().setItem(16, new ItemStack(Material.DIAMOND, 5));
        donkey.setJumpStrength(0.5);
        donkey.setPortalCooldown(3);
        donkey.setOwner(Bukkit.getOfflinePlayer(new java.util.UUID(1, 2)));
        same(new ItemStack(Material.DIAMOND, 5), donkey.getInventory().getItem(16), "the last slot");
        left = remains(donkey);
        check(left.contains(Material.DIAMOND), "a donkey leaves " + left);
        Llama llama = world().spawn(field(30.5), Llama.class, one -> one.setAI(false));
        llama.setStrength(4);
        llama.setCarryingChest(true);
        LlamaInventory pack = llama.getInventory();
        same(14, pack.getSize(), "the inventory of a llama");
        pack.setDecor(new ItemStack(Material.RED_CARPET));
        same(Material.RED_CARPET, pack.getDecor().getType(), "the carpet");
        llama.remove();
        for (Class<? extends Mob> type : List.of(Villager.class, Allay.class, Piglin.class, Pillager.class)) {
            Mob mob = world().spawn(field(30.5), type, one -> one.setAI(false));
            Inventory inventory = ((InventoryHolder) mob).getInventory();
            same(Map.of("Villager", 8, "Allay", 1, "Piglin", 8, "Pillager", 5).get(type.getSimpleName()), inventory.getSize(), "slots of " + type);
            inventory.addItem(new ItemStack(Material.WHEAT, 9));
            same(9, inventory.getItem(0).getAmount(), "wheat of " + type);
            mob.remove();
        }
    }

    /** Lets a being die and gathers what falls. */
    private List<Material> remains(LivingEntity being) {
        Location at = being.getLocation();
        world().getNearbyEntities(at, 3, 3, 3, Item.class::isInstance).forEach(Entity::remove);
        being.setHealth(0);
        List<Material> left = new ArrayList<>();
        for (Entity item : world().getNearbyEntities(at, 3, 3, 3, Item.class::isInstance)) {
            left.add(((Item) item).getItemStack().getType());
            item.remove();
        }
        return left;
    }

    /** Items that stay, and those that nobody may take. */
    private void items(Location where) {
        Item item = world().dropItem(where, new ItemStack(Material.EMERALD));
        check(item.canPlayerPickup() && item.canMobPickup() && item.willAge() && !item.isUnlimitedLifetime(), "a new item is not like others");
        item.setCanPlayerPickup(false);
        item.setCanMobPickup(false);
        item.setUnlimitedLifetime(true);
        check(!item.canPlayerPickup() && !item.canMobPickup() && item.isUnlimitedLifetime() && !item.willAge(), "the flags of an item do not change");
        item.setTicksLived(5999);
        check(item.isUnlimitedLifetime(), "an item that stays for ever grows old");
        Item old = world().dropItem(where.clone().add(0, 0, 20), new ItemStack(Material.STICK));
        old.setTicksLived(5999);
        getServer().getScheduler().runTaskLater(this, () -> {
            check(!old.isValid(), "an old item is still there");
            check(item.isValid(), "somebody has taken the emerald");
            tell("the items lay there");
        }, 60);
    }

    /** What a modifier that passes leaves behind. */
    private void modifiers(boolean before) {
        NamespacedKey stays = new NamespacedKey("herder", "stays");
        NamespacedKey passes = new NamespacedKey("herder", "passes");
        LivingEntity cow = world().getEntitiesByClass(Cow.class).stream().filter(one -> one.getPersistentDataContainer().has(KIND)).findFirst().orElseThrow();
        var health = cow.getAttribute(Attribute.MAX_HEALTH);
        if (before) {
            health.addModifier(new AttributeModifier(stays, 1, AttributeModifier.Operation.ADD_NUMBER));
            health.addTransientModifier(new AttributeModifier(passes, 2, AttributeModifier.Operation.ADD_NUMBER));
            same(3, health.getModifiers().size() + 1, "modifiers");
        }
        check(health.getModifier(stays) != null && before == (health.getModifier(passes) != null), "the modifiers are " + health.getModifiers());
    }

    /** What a plugin decides about one world. */
    private void worlds() throws ReflectiveOperationException {
        World world = world();
        World other = getServer().getWorlds().get(1);
        for (SpawnCategory category : SpawnCategory.values()) {
            if (category == SpawnCategory.MISC) {
                continue;
            }
            int limit = world.getSpawnLimit(category);
            long pace = world.getTicksPerSpawns(category);
            check(limit > 0 && pace > 0, category + " has the limit " + limit + " and comes every " + pace + " ticks");
            world.setSpawnLimit(category, 3);
            world.setTicksPerSpawns(category, 50);
            same(3, world.getSpawnLimit(category), "the limit of " + category);
            same(50L, world.getTicksPerSpawns(category), "the pace of " + category);
            same(limit, other.getSpawnLimit(category), "the limit of the other world for " + category);
            world.setSpawnLimit(category, -1);
            world.setTicksPerSpawns(category, -1);
            same(limit, world.getSpawnLimit(category), "the usual limit of " + category);
            same(pace, world.getTicksPerSpawns(category), "the usual pace of " + category);
        }
        world.setSpawnFlags(false, false);
        check(!world.getAllowAnimals() && !world.getAllowMonsters() && other.getAllowAnimals() && other.getAllowMonsters(), "the flags of worlds");
        world.setSpawnFlags(true, true);
        check(world.getAllowAnimals() && world.getAllowMonsters(), "nothing may appear any more");
        int view = other.getViewDistance();
        int alive = other.getSimulationDistance();
        world.setViewDistance(view + 1);
        world.setSimulationDistance(alive + 1);
        world.setAutoSave(false);
        same(List.of(view + 1, alive + 1, false), List.of(world.getViewDistance(), world.getSimulationDistance(), world.isAutoSave()), "the first world");
        same(List.of(view, alive, true), List.of(other.getViewDistance(), other.getSimulationDistance(), other.isAutoSave()), "the other world");
        world.setAutoSave(true);
        float hurt = world.getVoidDamageAmount();
        double depth = world.getVoidDamageMinBuildHeightOffset();
        world.setVoidDamageAmount(hurt + 1);
        world.setVoidDamageMinBuildHeightOffset(depth - 1);
        world.setVoidDamageEnabled(false);
        same(List.of(hurt + 1, depth - 1, false), List.of(world.getVoidDamageAmount(), world.getVoidDamageMinBuildHeightOffset(), world.isVoidDamageEnabled()), "the void");
        world.setVoidDamageEnabled(true);
        Cow cow = world.spawn(field(40.5), Cow.class, one -> one.setAI(false));
        world.createExplosion(cow, cow.getLocation(), 1, false, false, true);
        same(10.0, cow.getHealth(), "the health of a cow that explodes");
        world.createExplosion(cow, cow.getLocation(), 1, false, false, false);
        check(cow.getHealth() < 10, "a cow does not hurt itself");
        cow.remove();
        try {
            Object usual = World.class.getMethod("getGameRuleDefault", GameRule.class).invoke(world, GameRule.KEEP_INVENTORY);
            same(false, usual, "whether inventories are kept");
        } catch (NoSuchMethodException gone) {
            // The API of newer versions does without it.
        }
    }

    /** Rarer methods of beings. */
    private void beings() {
        Player alice = getServer().getPlayer("Alice");
        Villager villager = world().spawn(field(50.5), Villager.class, one -> one.setAI(false));
        villager.setMemory(MemoryKey.HOME, new Location(world(), 7, 8, 9));
        villager.setMemory(MemoryKey.LAST_SLEPT, 77L);
        same(new Location(world(), 7, 8, 9), villager.getMemory(MemoryKey.HOME), "the home of a villager");
        same(77L, villager.getMemory(MemoryKey.LAST_SLEPT), "when it slept");
        villager.setMemory(MemoryKey.HOME, null);
        same(null, villager.getMemory(MemoryKey.HOME), "the home that is gone");
        Reputation good = new Reputation(java.util.Map.of(ReputationType.MAJOR_POSITIVE, 20));
        villager.setReputation(alice.getUniqueId(), good);
        same(20, villager.getReputation(alice.getUniqueId()).getReputation(ReputationType.MAJOR_POSITIVE), "what it thinks of Alice");
        check(villager.sleep(villager.getLocation()) && villager.isSleeping(), "the villager does not sleep");
        villager.wakeup();
        check(!villager.isSleeping(), "the villager does not wake up");
        villager.setProfession(Villager.Profession.LIBRARIAN);
        int offers = villager.getRecipeCount();
        check(offers > 0 && villager.addTrades(1) && villager.getRecipeCount() == offers + 1, "a librarian has " + offers + " offers");
        ZombieVillager zombie = villager.zombify();
        check(zombie != null && !villager.isValid() && zombie.getVillagerProfession() == Villager.Profession.LIBRARIAN, "the zombie is " + zombie);
        if (zombie != null) {
            check(zombie.shouldBurnInDay(), "a zombie does not burn");
            zombie.setShouldBurnInDay(false);
            check(!zombie.shouldBurnInDay(), "a zombie still burns");
            zombie.remove();
        }
        same(Material.COW_SPAWN_EGG, world().spawn(field(50.5), Cow.class, one -> getServer().getScheduler().runTask(this, one::remove))
                .getPickItemStack().getType(), "what stands for a cow");
        Sheep sheep = world().spawn(field(50.5), Sheep.class);
        check(sheep.readyToBeSheared(), "a sheep has no wool");
        sheep.shear();
        check(sheep.isSheared() && !sheep.readyToBeSheared(), "a shorn sheep has wool");
        sheep.remove();
        Minecart cart = world().spawn(field(50.5), Minecart.class);
        same(List.of(0.4, true, new Vector(0.95, 0.95, 0.95)), List.of(cart.getMaxSpeed(), cart.isSlowWhenEmpty(), cart.getFlyingVelocityMod()), "a minecart");
        cart.setMaxSpeed(1.2);
        cart.setSlowWhenEmpty(false);
        cart.setDerailedVelocityMod(new Vector(0.9, 0.9, 0.9));
        same(List.of(1.2, false, new Vector(0.9, 0.9, 0.9)), List.of(cart.getMaxSpeed(), cart.isSlowWhenEmpty(), cart.getDerailedVelocityMod()), "a fast minecart");
        cart.remove();
        AreaEffectCloud cloud = world().spawn(field(50.5), AreaEffectCloud.class);
        same(600, cloud.getDuration(), "how long a cloud lasts");
        cloud.setRadius(5);
        cloud.setParticle(Particle.HEART);
        same(List.of(5f, Particle.HEART), List.of(cloud.getRadius(), cloud.getParticle()), "a cloud");
        cloud.remove();
        SpawnerMinecart spawner = world().spawn(field(50.5), SpawnerMinecart.class);
        same(List.of(200, 800, 4), List.of(spawner.getMinSpawnDelay(), spawner.getMaxSpawnDelay(), spawner.getSpawnCount()), "a spawner on wheels");
        spawner.setMaxSpawnDelay(77);
        spawner.setSpawnedType(EntityType.COW);
        same(List.of(77, EntityType.COW), List.of(spawner.getMaxSpawnDelay(), spawner.getSpawnedType()), "a fast spawner on wheels");
        spawner.remove();
        Mannequin twinOfAlice = world().spawn(field(50.5), Mannequin.class);
        twinOfAlice.setProfile(ResolvableProfile.resolvableProfile().name("Alice").build());
        twinOfAlice.setMainHand(MainHand.LEFT);
        same(List.of("Alice", MainHand.LEFT), List.of(twinOfAlice.getProfile().name(), twinOfAlice.getMainHand()), "a mannequin");
        twinOfAlice.remove();
        Interaction box = world().spawn(field(50.5), Interaction.class);
        same(null, box.getLastInteraction(), "who has clicked");
        box.remove();
        Allay allay = world().spawn(field(50.5), Allay.class, one -> one.setAI(false));
        allay.startDancing();
        Allay twin = allay.duplicateAllay();
        check(allay.isDancing() && twin.isValid() && twin.getDuplicationCooldown() > 0, "the allay has no twin");
        twin.remove();
        allay.remove();
        Enderman enderman = world().spawn(field(50.5), Enderman.class);
        boolean jumped = false;
        for (int i = 0; i < 50 && !jumped; i++) {
            jumped = enderman.teleport();
        }
        check(jumped, "an enderman does not jump");
        enderman.remove();
        alice.setExpCooldown(9);
        alice.setWardenWarningLevel(3);
        alice.setSaturatedRegenRate(30);
        alice.setLastDeathLocation(new Location(world(), 1, 2, 3));
        same(List.of(9, 3, 30, 80, new Location(world(), 1, 2, 3)), List.of(alice.getExpCooldown(), alice.getWardenWarningLevel(), alice.getSaturatedRegenRate(),
                alice.getStarvationRate(), alice.getLastDeathLocation()), "the numbers of Alice");
        check(!alice.getSentChunkKeys().isEmpty() && alice.getSentChunks().size() == alice.getSentChunkKeys().size(), "Alice has no chunks");
        check(alice.getIdleDuration().toMillis() >= 0 && !alice.getCurrentInput().isJump() && alice.getResourcePackStatus() == null, "what Alice does");
        same(true, alice.getClientOption(com.destroystokyo.paper.ClientOption.ALLOW_SERVER_LISTINGS), "whether Alice is listed");
        alice.clearActiveItem();
        alice.playHurtAnimation(90);
        alice.addCustomChatCompletions(List.of("moo", "baa"));
        alice.broadcastSlotBreak(EquipmentSlot.HAND);
        var links = getServer().getServerLinks().copy();
        links.addLink(org.bukkit.ServerLinks.Type.WEBSITE, java.net.URI.create("https://example.org"));
        links.addLink(net.kyori.adventure.text.Component.text("Farm"), java.net.URI.create("https://example.org/farm"));
        alice.sendLinks(links);
        Player bob = getServer().getPlayer("Bob");
        check(alice.isListed(bob) && alice.unlistPlayer(bob) && !alice.isListed(bob) && alice.canSee(bob) && !alice.unlistPlayer(bob), "Alice still lists Bob");
        check(alice.listPlayer(bob) && alice.isListed(bob), "Alice does not list Bob again");
    }

    /** What the API does behind its doors. */
    @SuppressWarnings("deprecation")
    private void doors() throws ReflectiveOperationException, java.io.IOException {
        List<String> heard = new ArrayList<>();
        CommandSender ear = getServer().createCommandSender(text -> heard.add(PlainTextComponentSerializer.plainText().serialize(text)));
        check(getServer().dispatchCommand(ear, "minecraft:time query daytime") && heard.size() == 1, "whoever asks hears " + heard);
        int first = Bukkit.getUnsafe().getClass().getMethods().length;
        for (java.lang.reflect.Method method : org.bukkit.UnsafeValues.class.getMethods()) {
            if (method.getName().equals("nextEntityId")) {
                Object[] with = method.getParameterCount() == 0 ? new Object[0] : new Object[] {world()};
                first = (int) method.invoke(Bukkit.getUnsafe(), with);
                same(first + 1, method.invoke(Bukkit.getUnsafe(), with), "the next number of an entity");
            }
        }
        Component asked = PaperComponents.resolveWithContext(Component.selector("@p"), getServer().getConsoleSender(), getServer().getPlayer("Alice"));
        same("Alice", PlainTextComponentSerializer.plainText().serialize(asked), "who is nearest to Alice");
        try {
            Object ocean = Class.forName("io.papermc.paper.registry.keys.tags.BiomeTagKeys").getField("IS_OCEAN").get(null);
            var is = Biome.class.getMethod("is", Class.forName("io.papermc.paper.registry.tag.TagKey"));
            same(List.of(true, false), List.of(is.invoke(Biome.OCEAN, ocean), is.invoke(Biome.DESERT, ocean)), "what is an ocean");
        } catch (NoSuchMethodException old) {
            // Only the newest version asks like this.
        }
    }

    private <T extends org.bukkit.block.BlockState> T place(Material material, Class<T> type) {
        org.bukkit.block.Block block = world().getBlockAt(60, -60, 8);
        block.setType(Material.AIR);
        block.setType(material);
        return type.cast(block.getState(false));
    }

    /** What blocks do at once, and what they remember. */
    private void blocks() {
        Bell bell = place(Material.BELL, Bell.class);
        check(!bell.isShaking() && bell.ring() && bell.isShaking() && bell.getShakingTicks() > 0, "the bell does not ring");
        Furnace furnace = place(Material.FURNACE, Furnace.class);
        furnace.setCookSpeedMultiplier(50);
        same(50.0, furnace.getCookSpeedMultiplier(), "how fast a furnace is");
        furnace.getInventory().setSmelting(new ItemStack(Material.IRON_ORE, 3));
        furnace.getInventory().setFuel(new ItemStack(Material.COAL));
        getServer().getScheduler().runTaskLater(this, () -> {
            ItemStack made = ((Furnace) world().getBlockAt(60, -60, 8).getState(false)).getInventory().getResult();
            check(made != null && made.getAmount() == 3, "the fast furnace has made " + made);
            Dispenser dispenser = place(Material.DISPENSER, Dispenser.class);
            check(!dispenser.dispense(), "an empty dispenser works");
            dispenser.getInventory().addItem(new ItemStack(Material.STICK));
            check(dispenser.dispense() && dispenser.getInventory().isEmpty(), "the dispenser keeps its stick");
            Jukebox jukebox = place(Material.JUKEBOX, Jukebox.class);
            jukebox.getInventory().setItem(0, new ItemStack(Material.MUSIC_DISC_CAT));
            jukebox = (Jukebox) world().getBlockAt(60, -60, 8).getState(false);
            check(jukebox.startPlaying() && ((Jukebox) world().getBlockAt(60, -60, 8).getState(false)).isPlaying(), "the jukebox is silent");
            jukebox.stopPlaying();
            check(!((Jukebox) world().getBlockAt(60, -60, 8).getState(false)).isPlaying(), "the jukebox plays on");
            check(((Jukebox) world().getBlockAt(60, -60, 8).getState(false)).eject(), "the disc does not come out");
            check(((Jukebox) world().getBlockAt(60, -60, 8).getState(false)).getInventory().isEmpty(), "the disc is still there");
            Beehive hive = place(Material.BEEHIVE, Beehive.class);
            hive.setMaxEntities(5);
            hive.addEntity(world().spawn(field(60.5), Bee.class));
            hive = (Beehive) world().getBlockAt(60, -60, 8).getState(false);
            same(List.of(1, 5), List.of(hive.getEntityCount(), hive.getMaxEntities()), "bees in the hive");
            List<Bee> bees = hive.releaseEntities();
            check(bees.size() == 1 && bees.getFirst().isValid() && ((Beehive) world().getBlockAt(60, -60, 8).getState(false)).getEntityCount() == 0, "the bees stay");
            bees.forEach(Entity::remove);
            Campfire fire = place(Material.CAMPFIRE, Campfire.class);
            fire.stopCooking(2);
            fire = (Campfire) world().getBlockAt(60, -60, 8).getState(false);
            check(fire.isCookingDisabled(2) && !fire.isCookingDisabled(1) && fire.startCooking(2), "the campfire goes on");
            Beacon beacon = place(Material.BEACON, Beacon.class);
            beacon.setEffectRange(77);
            same(77.0, ((Beacon) world().getBlockAt(60, -60, 8).getState(false)).getEffectRange(), "how far a beacon shines");
            TrialSpawner trial = place(Material.TRIAL_SPAWNER, TrialSpawner.class);
            trial.getNormalConfiguration().setSpawnedType(EntityType.HUSK);
            trial.getNormalConfiguration().setBaseSpawnsBeforeCooldown(9);
            var rules = ((TrialSpawner) world().getBlockAt(60, -60, 8).getState(false)).getNormalConfiguration();
            same(List.of(EntityType.HUSK, 9f, 4), List.of(rules.getSpawnedType(), rules.getBaseSpawnsBeforeCooldown(), rules.getSpawnRange()), "a trial");
            Vault vault = place(Material.VAULT, Vault.class);
            vault.setKeyItem(new ItemStack(Material.STICK));
            vault.addRewardedPlayer(new java.util.UUID(3, 4));
            vault = (Vault) world().getBlockAt(60, -60, 8).getState(false);
            check(vault.getKeyItem().getType() == Material.STICK && vault.hasRewardedPlayer(new java.util.UUID(3, 4)), "the vault opens with " + vault.getKeyItem());
            world().getBlockAt(60, -60, 8).setType(Material.DIRT);
            world().getBlockAt(60, -60, 8).randomTick();
            world().getBlockAt(60, -60, 8).setType(Material.AIR);
            tell("the blocks");
        }, 60);
    }

    /** Looks for something in the land that the game makes. */
    @SuppressWarnings({"unchecked", "rawtypes"})
    private void land() throws ReflectiveOperationException {
        World wild = new org.bukkit.WorldCreator("wild").seed(12345).createWorld();
        Location from = new Location(wild, 0, 64, 0);
        var village = wild.locateNearestStructure(from, StructureType.JIGSAW, 100, false);
        check(village != null, "there is no village and no outpost");
        if (village != null) {
            Chunk chunk = village.getLocation().getChunk();
            var here = chunk.getStructures();
            check(here.stream().anyMatch(each -> each.getStructure() == village.getStructure()), "the chunk has only " + here);
            for (var each : here) {
                var piece = each.getPieces().iterator().next().getBoundingBox();
                check(each.getBoundingBox().contains(piece) && wild.hasStructureAt(io.papermc.paper.math.Position.block(
                        (int) piece.getMinX(), (int) piece.getMinY(), (int) piece.getMinZ()), each.getStructure()), "there is nothing of " + each.getStructure());
            }
        }
        same(null, wild.locateNearestStructure(from, Structure.FORTRESS, 5, false), "a fortress in the overworld");
        var forest = wild.locateNearestBiome(from, 2000, Biome.FOREST, Biome.PLAINS);
        check(forest != null && Set.of(Biome.FOREST, Biome.PLAINS).contains(forest.getBiome()), "there is no forest and no field");
        world().getBlockAt(3, -60, 3).setType(Material.COMPOSTER);
        try {
            Class<?> type = Class.forName("io.papermc.paper.entity.poi.PoiType");
            Object farmer = getServer().getRegistry((Class) type).get(NamespacedKey.minecraft("farmer"));
            same(new Location(world(), 3, -60, 3), World.class.getMethod("locateNearestPoi", Location.class, type, int.class)
                    .invoke(world(), new Location(world(), 0, -60, 0), farmer, 20), "the composter");
        } catch (ClassNotFoundException old) {
            // The oldest version has no such type.
        }
        world().getBlockAt(3, -60, 3).setType(Material.AIR);
    }

    private void tell(String done) {
        getLogger().info(done + (wrong.isEmpty() ? ": all is well" : ": " + String.join("; ", wrong)));
        wrong.clear();
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] words) {
        switch (words[0]) {
            case "paint" -> {
                paint();
                modifiers(true);
            }
            case "examine" -> {
                examine();
                modifiers(false);
            }
            case "worlds", "land", "doors" -> {
                try {
                    if (words[0].equals("land")) {
                        land();
                    } else if (words[0].equals("doors")) {
                        doors();
                    } else {
                        worlds();
                    }
                } catch (ReflectiveOperationException | java.io.IOException e) {
                    throw new IllegalStateException(e);
                }
            }
            case "variety" -> variety();
            case "beings" -> beings();
            case "blocks" -> {
                blocks();
                return true;
            }
            case "bags" -> bags();
            case "items" -> {
                items(getServer().getPlayer("Alice").getLocation());
                return true;
            }
            default -> { }
        }
        tell("the " + words[0]);
        return true;
    }
}
