package herder;

import com.destroystokyo.paper.entity.villager.Reputation;
import com.destroystokyo.paper.entity.villager.ReputationType;
import io.papermc.paper.datacomponent.DataComponentType;
import io.papermc.paper.datacomponent.DataComponentTypes;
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
import org.bukkit.Sound;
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
import org.bukkit.entity.Arrow;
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
import org.bukkit.entity.Wither;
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
import org.bukkit.potion.PotionEffectType;
import org.bukkit.potion.PotionType;
import org.bukkit.inventory.LlamaInventory;
import org.bukkit.inventory.MainHand;
import org.bukkit.inventory.meta.MapMeta;
import org.bukkit.map.MapCursor;
import org.bukkit.map.MapView;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.util.Vector;

/** Makes beings the way plugins do and looks whether they stay like that. */
public final class Herder extends JavaPlugin {
    private static final NamespacedKey KIND = new NamespacedKey("herder", "kind");

    private final List<String> wrong = new ArrayList<>();

    /** The file of a player has to come soon, without a save of the worlds. */
    private void writes(Player who, Runnable save) {
        java.io.File root = new java.io.File(Bukkit.getWorldContainer(), "world");
        String name = who.getUniqueId() + ".dat";
        List<java.io.File> places = List.of(new java.io.File(root, "players/data/" + name), new java.io.File(root, "playerdata/" + name));
        places.forEach(java.io.File::delete);
        save.run();
        long end = System.nanoTime() + 20_000_000_000L;
        while (places.stream().noneMatch(java.io.File::isFile) && System.nanoTime() < end) {
            java.util.concurrent.locks.LockSupport.parkNanos(20_000_000);
        }
        check(places.stream().anyMatch(java.io.File::isFile), "the file of " + who.getName() + " is missing");
    }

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
                        cart -> cart.getDisplayBlockData().getMaterial()),
                look(Arrow.class, "sound", Sound.ENTITY_COW_AMBIENT, Arrow::setHitSound, Arrow::getHitSound),
                look(Wither.class, "travels", true, Wither::setCanTravelThroughPortals, Wither::canTravelThroughPortals));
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
        components();
    }

    /** What beings say of themselves with the components that items have. */
    private void components() {
        tells(EntityType.CAT, being -> ((Cat) being).setCatType(Cat.Type.TABBY), DataComponentTypes.CAT_VARIANT, Cat.Type.TABBY);
        tells(EntityType.CAT, being -> ((Cat) being).setCollarColor(DyeColor.LIME), DataComponentTypes.CAT_COLLAR, DyeColor.LIME);
        tells(EntityType.PARROT, being -> ((Parrot) being).setVariant(Parrot.Variant.GREEN), DataComponentTypes.PARROT_VARIANT, Parrot.Variant.GREEN);
        tells(EntityType.FOX, being -> ((Fox) being).setFoxType(Fox.Type.SNOW), DataComponentTypes.FOX_VARIANT, Fox.Type.SNOW);
        tells(EntityType.SHEEP, being -> ((Sheep) being).setColor(DyeColor.PINK), DataComponentTypes.SHEEP_COLOR, DyeColor.PINK);
        tells(EntityType.HORSE, being -> ((Horse) being).setColor(Horse.Color.BLACK), DataComponentTypes.HORSE_VARIANT, Horse.Color.BLACK);
        tells(EntityType.TRADER_LLAMA, being -> ((Llama) being).setColor(Llama.Color.GRAY), DataComponentTypes.LLAMA_VARIANT, Llama.Color.GRAY);
        tells(EntityType.ZOMBIE_VILLAGER, being -> ((ZombieVillager) being).setVillagerType(Villager.Type.SNOW), DataComponentTypes.VILLAGER_VARIANT, Villager.Type.SNOW);
        tells(EntityType.TROPICAL_FISH, being -> ((TropicalFish) being).setPattern(TropicalFish.Pattern.BETTY), DataComponentTypes.TROPICAL_FISH_PATTERN, TropicalFish.Pattern.BETTY);
        tells(EntityType.WOLF, being -> ((Wolf) being).setVariant(Wolf.Variant.ASHEN), DataComponentTypes.WOLF_VARIANT, Wolf.Variant.ASHEN);
        tells(EntityType.ARMOR_STAND, being -> being.customName(Component.text("Bob")), DataComponentTypes.CUSTOM_NAME, Component.text("Bob"));
        AreaEffectCloud cloud = world().spawn(field(20.5), AreaEffectCloud.class);
        check(cloud.hasData(DataComponentTypes.POTION_CONTENTS) && cloud.getData(DataComponentTypes.POTION_CONTENTS).potion() == null, "a cloud of nothing");
        cloud.setBasePotionType(PotionType.POISON);
        same(PotionType.POISON, cloud.getData(DataComponentTypes.POTION_CONTENTS).potion(), "what a cloud has in it");
        cloud.remove();
        Mannequin alex = world().spawn(field(20.5), Mannequin.class);
        check(alex.hasData(DataComponentTypes.PROFILE), "nobody in the place of a mannequin");
        alex.setProfile(ResolvableProfile.resolvableProfile().name("Alex").build());
        same("Alex", alex.getData(DataComponentTypes.PROFILE).name(), "whom a mannequin looks like");
        alex.remove();
        var inside = (DataComponentType.Valued<?>) org.bukkit.Registry.DATA_COMPONENT_TYPE.get(NamespacedKey.minecraft("sulfur_cube_content"));
        if (inside != null) { // since 26.2
            LivingEntity cube = (LivingEntity) world().spawnEntity(field(20.5), EntityType.valueOf("SULFUR_CUBE"));
            check(!cube.hasData(inside) && cube.getData(inside) == null, "an empty cube has something in it");
            cube.getEquipment().setItem(EquipmentSlot.BODY, new ItemStack(Material.STONE));
            try {
                Object stone = Class.forName("io.papermc.paper.datacomponent.item.SulfurCubeContent").getMethod("absorbedItem").invoke(cube.getData(inside));
                same(new ItemStack(Material.STONE), stone, "what a cube has in it");
            } catch (ReflectiveOperationException e) {
                check(false, "a cube tells nothing: " + e);
            }
            cube.remove();
        }
        Player alice = getServer().getPlayer("Alice");
        check(!alice.hasData(DataComponentTypes.CUSTOM_NAME) && !alice.hasData(DataComponentTypes.PROFILE), "components of Alice");
        Item drop = world().dropItem(field(20.5), new ItemStack(Material.DIAMOND_SWORD));
        check(!drop.hasData(DataComponentTypes.MAX_DAMAGE) && drop.getData(DataComponentTypes.MAX_DAMAGE) == null, "an item that lies there has those of its stack");
        drop.remove();
    }

    private <T> void tells(EntityType type, Consumer<Entity> change, DataComponentType.Valued<T> part, T want) {
        Entity being = world().spawnEntity(field(20.5), type);
        change.accept(being);
        same(want, being.getData(part), "the " + part.getKey() + " of a " + type);
        check(being.hasData(part) && want.equals(being.getDataOrDefault(part, null)), "a " + type + " has no " + part.getKey());
        being.remove();
        Entity cow = world().spawnEntity(field(20.5), EntityType.COW);
        check(!cow.hasData(part) && cow.getData(part) == null && cow.getDataOrDefault(part, want) == want, "a cow has " + part.getKey());
        cow.remove();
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

    /** Shows Alice what a horse wears, once her client knows the horse. */
    private void tack(Runnable done) {
        Player alice = getServer().getPlayer("Alice");
        Horse horse = world().spawn(alice.getLocation().add(2, 0, 0), Horse.class, one -> one.setAI(false));
        horse.getInventory().setSaddle(new ItemStack(Material.SADDLE));
        getServer().getScheduler().runTaskLater(this, () -> {
            var view = alice.openInventory(horse.getInventory());
            check(view != null, "nobody can look into the inventory of a horse");
            if (view != null) {
                same(horse.getInventory(), view.getTopInventory(), "the inventory that Alice sees");
                same(Material.SADDLE, Objects.requireNonNull(view.getItem(0)).getType(), "the saddle that Alice sees");
                same(List.of(alice), horse.getInventory().getViewers(), "who sees the saddle");
            }
            alice.closeInventory();
            horse.remove();
            done.run();
        }, 5);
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
        world.setSendViewDistance(view - 1);
        Player alice = Bukkit.getPlayer("Alice");
        check(world.getSendViewDistance() == view - 1 && world.getViewDistance() == view + 1, "chunks that are sent");
        same(view - 1, alice.getSendViewDistance(), "what Alice gets");
        alice.setSendViewDistance(2);
        check(alice.getSendViewDistance() == 2 && alice.getViewDistance() > 2, "fewer for Alice");
        alice.setSendViewDistance(-1);
        world.setSendViewDistance(-1);
        same(alice.getViewDistance(), alice.getSendViewDistance(), "all for Alice again");
        same(view + 1, world.getSendViewDistance(), "all chunks again");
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
        check(!villager.sleep(villager.getLocation()) && !villager.isSleeping(), "the villager sleeps without a bed");
        org.bukkit.block.Block head = villager.getLocation().getBlock().getRelative(2, 0, 0);
        org.bukkit.block.Block foot = head.getRelative(0, 0, 1);
        head.setBlockData(getServer().createBlockData("minecraft:red_bed[part=head,facing=north]"), false);
        foot.setBlockData(getServer().createBlockData("minecraft:red_bed[part=foot,facing=north]"), false);
        check(villager.sleep(head.getLocation()) && villager.isSleeping(), "the villager does not sleep");
        villager.wakeup();
        check(!villager.isSleeping(), "the villager does not wake up");
        head.setType(Material.AIR, false);
        foot.setType(Material.AIR, false);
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
        Cow measured = world().spawn(field(50.5), Cow.class, Entity::remove);
        check(measured.isDead() && measured.getBoundingBox().getHeight() > 1, "a cow that was only measured is " + measured.getBoundingBox());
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

    /** Since 26.4 tables say what they need. */
    private void loot() throws ReflectiveOperationException {
        java.lang.reflect.Method valid;
        try {
            valid = org.bukkit.loot.LootTable.class.getMethod("isValidContext", org.bukkit.loot.LootContext.class);
        } catch (NoSuchMethodException older) {
            return;
        }
        Map<String, Object> keys = new java.util.TreeMap<>();
        for (java.lang.reflect.Field field : Class.forName("io.papermc.paper.loot.LootContextKeys").getFields()) {
            keys.put(field.getName(), field.get(null));
        }
        Function<String, Set<Object>> named = names -> {
            Set<Object> all = new HashSet<>();
            for (String name : names.split(" ")) {
                all.add(keys.get(name));
            }
            return all;
        };
        var chest = org.bukkit.loot.LootTables.SIMPLE_DUNGEON.getLootTable();
        var zombie = org.bukkit.loot.LootTables.ZOMBIE.getLootTable();
        var barter = org.bukkit.loot.LootTables.PIGLIN_BARTERING.getLootTable();
        java.lang.reflect.Method required = org.bukkit.loot.LootTable.class.getMethod("requiredContextKeys");
        java.lang.reflect.Method allowed = org.bukkit.loot.LootTable.class.getMethod("allowedContextKeys");
        same(named.apply("ORIGIN"), required.invoke(chest), "what a chest needs");
        same(named.apply("ORIGIN THIS_ENTITY"), allowed.invoke(chest), "what a chest may ask for");
        same(named.apply("ORIGIN THIS_ENTITY DAMAGE_SOURCE"), required.invoke(zombie), "what a zombie needs");
        same(named.apply("ORIGIN THIS_ENTITY DAMAGE_SOURCE ATTACKING_ENTITY DIRECT_ATTACKING_ENTITY LAST_DAMAGE_PLAYER"), allowed.invoke(zombie), "what a zombie may ask for");
        var place = new org.bukkit.loot.LootContext.Builder(field(20.5)).build();
        same(List.of(true, false, false), List.of(valid.invoke(chest, place), valid.invoke(zombie, place), valid.invoke(barter, place)), "where a place is enough");
        Object builder = org.bukkit.loot.LootContext.class.getMethod("builder", World.class).invoke(null, world());
        builder = builder.getClass().getMethod("with", Class.forName("io.papermc.paper.loot.LootContextKey$Valued"), Object.class)
                .invoke(builder, keys.get("THIS_ENTITY"), getServer().getPlayer("Alice"));
        var trader = (org.bukkit.loot.LootContext) builder.getClass().getMethod("build").invoke(builder);
        same(List.of(false, true), List.of(valid.invoke(chest, trader), valid.invoke(barter, trader)), "where somebody is enough");
        Object traded = org.bukkit.loot.LootTable.class.getMethod("populateLoot", org.bukkit.loot.LootContext.class).invoke(barter, trader);
        check(!((java.util.Collection<?>) traded).isEmpty(), "a piglin gives nothing for gold");
    }

    /** Methods that few plugins call. */
    @SuppressWarnings("removal")
    private void rare() throws ReflectiveOperationException {
        loot();
        World world = world();
        Player alice = getServer().getPlayer("Alice");
        ItemStack[] full = new ItemStack[36];
        java.util.Arrays.fill(full, new ItemStack(Material.DIRT, 64));
        full[20] = null;
        alice.getInventory().setStorageContents(full);
        var given = alice.give(List.of(new ItemStack(Material.STONE, 64), new ItemStack(Material.GRAVEL, 5)), true);
        same(List.of(new ItemStack(Material.GRAVEL, 5)), List.copyOf(given.leftovers()), "what does not fit");
        same(1, given.drops().size(), "what falls to the ground");
        given.drops().forEach(Entity::remove);
        same(Material.STONE, Objects.requireNonNull(alice.getInventory().getItem(20)).getType(), "what fits");
        same(1, alice.give(List.of(new ItemStack(Material.GRAVEL)), false).leftovers().size(), "what does not fit at all");
        alice.getInventory().clear();

        Cow cow = world.spawn(alice.getLocation().add(1, 0, 0), Cow.class, one -> one.setAI(false));
        List<Float> strength = new ArrayList<>();
        var listener = new org.bukkit.event.Listener() {};
        getServer().getPluginManager().registerEvent(org.bukkit.event.entity.EntityDamageByEntityEvent.class, listener,
                org.bukkit.event.EventPriority.NORMAL, (all, event) -> strength.add(alice.getAttackCooldown()), this);
        alice.attack(cow);
        org.bukkit.event.HandlerList.unregisterAll(listener);
        same(List.of(1f), strength, "the strength of a hit while it lands");
        check(alice.getAttackCooldown() < 0.2, "the next hit has already the strength " + alice.getAttackCooldown());
        check(alice.getCooldownPeriod() == 5 && alice.getCooledAttackStrength(5) == 1, "a hand is ready after " + alice.getCooldownPeriod());
        cow.setVisualFire(net.kyori.adventure.util.TriState.TRUE);
        check(cow.isVisualFire() && cow.getFireTicks() <= 0, "the cow does not look as if it burns");
        try {
            var kill = org.bukkit.entity.Damageable.class.getMethod("kill", org.bukkit.damage.DamageSource.class);
            kill.invoke(cow, org.bukkit.damage.DamageSource.builder(org.bukkit.damage.DamageType.MAGIC).build());
            check(cow.isDead(), "the cow lives");
        } catch (NoSuchMethodException old) {
            cow.remove();
        }

        check(alice.getAffectsSpawning(), "nothing appears because of Alice");
        alice.setAffectsSpawning(false);
        check(!alice.getAffectsSpawning(), "monsters still appear because of Alice");
        alice.setAffectsSpawning(true);
        writes(alice, alice::saveData);
        writes(alice, Bukkit::savePlayers);
        alice.openVirtualSign(io.papermc.paper.math.Position.block(1, 200, 1), org.bukkit.block.sign.Side.FRONT);
        same(null, alice.getFishHook(), "the bobber of Alice");
        var pearl = alice.launchProjectile(org.bukkit.entity.EnderPearl.class);
        same(List.of(pearl), List.copyOf(alice.getEnderPearls()), "the pearls of Alice");
        pearl.remove();
        alice.setGliding(true);
        var rocket = alice.fireworkBoost(new ItemStack(Material.FIREWORK_ROCKET));
        check(rocket != null && rocket.isValid(), "there is no rocket");
        same(alice, rocket.getAttachedTo(), "whom the rocket pulls");
        rocket.remove();
        alice.setGliding(false);

        var mooshroom = world.spawn(field(44.5), org.bukkit.entity.MushroomCow.class, one -> one.setVariant(org.bukkit.entity.MushroomCow.Variant.BROWN));
        var blind = new org.bukkit.potion.PotionEffect(PotionEffectType.BLINDNESS, 100, 0);
        check(mooshroom.addEffectToNextStew(blind, false) && !mooshroom.addEffectToNextStew(blind, false), "the stew is done twice");
        check(mooshroom.hasEffectForNextStew(PotionEffectType.BLINDNESS) && mooshroom.getStewEffects().getFirst().duration() == 100, "the stew has " + mooshroom.getStewEffects());
        mooshroom.clearEffectsForNextStew();
        check(!mooshroom.hasEffectsForNextStew(), "the stew keeps its effects");
        mooshroom.remove();
        var falling = world.spawn(field(46.5).add(0, 20, 0), org.bukkit.entity.FallingBlock.class);
        falling.setBlockState(Material.CHEST.createBlockData().createBlockState());
        same(Material.CHEST, falling.getBlockState().getType(), "what falls");
        falling.remove();

        int before = world.getTileEntityCount();
        var spot = world.getBlockAt(5, -60, 5);
        spot.setType(Material.BREWING_STAND);
        same(before + 1, world.getTileEntityCount(), "the blocks with something inside");
        var stand = (org.bukkit.block.BrewingStand) spot.getState();
        same(400, stand.getRecipeBrewTime(), "the usual time of a potion");
        stand.setRecipeBrewTime(100);
        same(100, stand.getRecipeBrewTime(), "the time of a potion");
        var hit = world.rayTrace(ray -> ray.start(new Location(world, 5.5, -50, 5.5)).direction(new org.bukkit.util.Vector(0, -1, 0)).maxDistance(20)
                .targets(io.papermc.paper.raytracing.RayTraceTarget.BLOCK));
        check(hit != null && spot.equals(hit.getHitBlock()), "the ray hits " + hit);
        hit = world.rayTrace(ray -> ray.start(new Location(world, 5.5, -50, 5.5)).direction(new org.bukkit.util.Vector(0, -1, 0)).maxDistance(20)
                .blockFilter(block -> block.getType() != Material.BREWING_STAND).targets(io.papermc.paper.raytracing.RayTraceTarget.BLOCK));
        check(hit != null && spot.getRelative(0, -1, 0).equals(hit.getHitBlock()), "the ray that leaves out stands hits " + hit);
        spot.setType(Material.AIR);
        check(getServer().getServerResourcePack() == null && getServer().getResourcePack().isEmpty() && getServer().isLoggingIPs()
                && !getServer().getHideOnlinePlayers() && !getServer().isAcceptingTransfers(), "the settings of the server");
    }

    /** A world whose trees a plugin plants while its chunks are made. */
    private void orchard(Runnable then) {
        World orchard = new org.bukkit.WorldCreator("orchard").generator(new org.bukkit.generator.ChunkGenerator() {
            @Override
            public void generateSurface(org.bukkit.generator.WorldInfo info, java.util.Random random, int x, int z, ChunkData chunk) {
                chunk.setRegion(0, 0, 0, 16, 4, 16, Material.GRASS_BLOCK);
            }

            @Override
            public List<org.bukkit.generator.BlockPopulator> getDefaultPopulators(World world) {
                return List.of(new org.bukkit.generator.BlockPopulator() {
                    @Override
                    public void populate(org.bukkit.generator.WorldInfo info, java.util.Random random, int x, int z,
                            org.bukkit.generator.LimitedRegion region) {
                        Location at = new Location(null, x * 16 + 8, 4, z * 16 + 8);
                        if (!region.generateTree(at, random, org.bukkit.TreeType.TREE)) {
                            throw new IllegalStateException("no tree at " + at);
                        }
                        region.generateTree(at.add(7, 0, 7), random, org.bukkit.TreeType.BIRCH, state -> state.getType() != Material.BIRCH_LEAVES);
                        if (x == 1 && z == 0) {
                            Location spot = new Location(null, 18.5, 4, 1.5);
                            region.spawn(spot, Sheep.class, sheep -> {
                                sheep.setColor(DyeColor.LIME);
                                sheep.setAI(false);
                                sheep.setRemoveWhenFarAway(false);
                            });
                            region.spawnEntity(spot, EntityType.SKELETON);
                            if (region.getEntities().size() != 2 || region.getEntitiesByClass(Sheep.class).size() != 1) {
                                throw new IllegalStateException("the region has " + region.getEntities());
                            }
                            region.setType(24, 9, 2, Material.WATER);
                            region.scheduleFluidUpdate(24, 9, 2);
                            region.setType(30, 9, 2, Material.WATER);
                        }
                    }
                });
            }
        }).createWorld();
        for (int chunk = 0; chunk < 3; chunk++) {
            var counts = new java.util.EnumMap<Material, Integer>(Material.class);
            for (int x = chunk * 16; x < chunk * 16 + 16; x++) {
                for (int z = 0; z < 16; z++) {
                    for (int y = 4; y < 30; y++) {
                        counts.merge(orchard.getType(x, y, z), 1, Integer::sum);
                    }
                }
            }
            check(counts.getOrDefault(Material.OAK_LOG, 0) >= 3 && counts.getOrDefault(Material.OAK_LEAVES, 0) > 20
                    && counts.getOrDefault(Material.BIRCH_LOG, 0) >= 3 && !counts.containsKey(Material.BIRCH_LEAVES), "the orchard has " + counts);
        }
        orchard.addPluginChunkTicket(1, 0, this);
        getServer().getScheduler().runTaskLater(this, () -> {
            var sheep = orchard.getEntitiesByClass(Sheep.class);
            check(sheep.size() == 1 && sheep.iterator().next().getColor() == DyeColor.LIME, "the sheep of the orchard are " + sheep);
            var skeletons = orchard.getEntitiesByClass(Skeleton.class);
            check(skeletons.size() == 1 && skeletons.iterator().next().getEquipment().getItemInMainHand().getType() == Material.BOW, "the skeletons of the orchard are " + skeletons);
            same(List.of(Material.WATER, Material.AIR), List.of(orchard.getType(24, 6, 2), orchard.getType(30, 6, 2)), "what flows and what waits");
            then.run();
        }, 100);
    }

    /** What the API does behind its doors. */
    @SuppressWarnings("deprecation")
    private void doors() throws ReflectiveOperationException, java.io.IOException {
        List<String> heard = new ArrayList<>();
        CommandSender ear = getServer().createCommandSender(text -> heard.add(PlainTextComponentSerializer.plainText().serialize(text)));
        check(getServer().dispatchCommand(ear, "minecraft:difficulty") && heard.size() == 1, "whoever asks hears " + heard);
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
        check(!bell.isShaking() && bell.ring() && bell.isShaking() && bell.getShakingTicks() == 0, "the bell does not ring");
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
        explorerMaps(wild, from);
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

    /** Maps lead to what the world itself finds. Those to structures with a tag of their own also show the land. */
    @SuppressWarnings({"deprecation", "removal"})
    private void explorerMaps(World wild, Location from) throws ReflectiveOperationException {
        var ship = wild.locateNearestStructure(from, StructureType.SHIPWRECK, 100, false).getLocation();
        leads(getServer().createExplorerMap(wild, from, StructureType.SHIPWRECK, MapCursor.Type.RED_X, 100, false), ship, MapCursor.Type.RED_X);
        leads(getServer().createExplorerMap(wild, from, org.bukkit.StructureType.SHIPWRECK, 100, false), ship, MapCursor.Type.RED_X);
        var igloo = wild.locateNearestStructure(from, Structure.IGLOO, 100, false).getLocation();
        leads(getServer().createExplorerMap(wild, from, StructureType.IGLOO, MapCursor.Type.MANSION), igloo, MapCursor.Type.MANSION);
        same(null, getServer().createExplorerMap(wild, from, StructureType.FORTRESS, MapCursor.Type.RED_X, 5, false), "a map to a fortress in the overworld");
        same(Material.MAP, getServer().createExplorerMap(wild, from, org.bukkit.StructureType.END_CITY, 5, false).getType(), "the map to a city of the end");
        try {
            leads((ItemStack) org.bukkit.Server.class.getMethod("createExplorerMap", World.class, Location.class, Structure.class, MapCursor.Type.class)
                    .invoke(getServer(), wild, from, Structure.IGLOO, MapCursor.Type.RED_X), igloo, MapCursor.Type.RED_X);
        } catch (NoSuchMethodException old) {
            // Only since 26.3.
        }
    }

    private void leads(ItemStack map, Location to, MapCursor.Type icon) {
        if (map == null || !(map.getItemMeta() instanceof MapMeta about) || about.getMapView() == null) {
            check(false, "the map to " + to + " is " + map);
            return;
        }
        var view = about.getMapView();
        check(view.getWorld().equals(to.getWorld()) && view.getScale() == MapView.Scale.NORMAL && view.isUnlimitedTracking(), "the map shows " + view.getWorld());
        check(Math.abs(view.getCenterX() - to.getBlockX()) <= 256 && Math.abs(view.getCenterZ() - to.getBlockZ()) <= 256, "the map is about " + view.getCenterX());
        var marks = map.getData(io.papermc.paper.datacomponent.DataComponentTypes.MAP_DECORATIONS).decorations().values();
        check(marks.stream().anyMatch(mark -> mark.type() == icon && mark.x() == to.getBlockX() && mark.z() == to.getBlockZ()), "the map has " + marks);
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
            case "orchard" -> {
                orchard(() -> tell("the orchard"));
                return true;
            }
            case "worlds", "land", "doors", "rare" -> {
                try {
                    if (words[0].equals("land")) {
                        land();
                    } else if (words[0].equals("doors")) {
                        doors();
                    } else if (words[0].equals("rare")) {
                        rare();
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
            case "bags" -> {
                bags();
                tack(() -> tell("the bags"));
                return true;
            }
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
