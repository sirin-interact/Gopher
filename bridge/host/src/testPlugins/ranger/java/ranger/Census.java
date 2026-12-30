package ranger;

import java.util.ArrayList;
import java.util.List;
import java.util.Objects;
import java.util.UUID;
import java.util.function.BiConsumer;
import java.util.function.Function;
import org.bukkit.Bukkit;
import org.bukkit.DyeColor;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.entity.*;
import org.bukkit.plugin.Plugin;

/** Gives living mobs something the way plugins do, and looks whether they still have it some ticks later. */
final class Census {
    private static final int WAIT = 10;
    private static final UUID OWNER = new UUID(7, 7);

    private final Plugin plugin;
    private final World world = Bukkit.getWorlds().getFirst();
    private final Location start = Bukkit.getOnlinePlayers().iterator().next().getLocation().add(-20, 0, 16);
    private final List<Runnable> looks = new ArrayList<>();
    private final List<String> wrong = new ArrayList<>();
    private int count;

    Census(Plugin plugin) {
        this.plugin = plugin;
    }

    private <T extends Entity, V> void keeps(Class<T> type, String name, V value, BiConsumer<T, V> give, Function<T, V> ask) {
        T being = world.spawn(start.clone().add(count % 14 * 3, 0, count / 14 * 3), type);
        count++;
        String what = type.getSimpleName() + '.' + name;
        try {
            give.accept(being, value);
            V now = ask.apply(being);
            if (!Objects.equals(now, value)) {
                wrong.add(what + " is " + now + " at once, not " + value);
                being.remove();
                return;
            }
        } catch (Throwable e) {
            wrong.add(what + " fails: " + e);
            being.remove();
            return;
        }
        looks.add(() -> {
            try {
                V now = being.isValid() ? ask.apply(being) : null;
                if (!Objects.equals(now, value)) {
                    wrong.add(what + " is " + now + (being.isValid() ? "" : " as it is gone") + ", not " + value);
                }
            } catch (Throwable e) {
                wrong.add(what + " fails later: " + e);
            }
            being.remove();
        });
    }

    void take(String which) {
        AnimalTamer owner = Bukkit.getOfflinePlayer(OWNER);
        Player alice = Bukkit.getOnlinePlayers().iterator().next();
        BiConsumer<Tameable, UUID> owns = (pet, id) -> pet.setOwner(Bukkit.getOfflinePlayer(id));
        Function<Tameable, UUID> owned = pet -> pet.isTamed() && pet.getOwner() != null ? pet.getOwner().getUniqueId() : null;
        for (Class<? extends Tameable> type : List.of(Wolf.class, Cat.class, Parrot.class, Horse.class, Llama.class, Donkey.class, Camel.class)) {
            keeps(type, "owner", OWNER, owns::accept, owned::apply);
            keeps(type, "tamed", true, Tameable::setTamed, Tameable::isTamed);
        }
        for (Class<? extends Sittable> type : List.of(Wolf.class, Cat.class, Parrot.class)) {
            keeps(type, "sitting without a will", true, (pet, on) -> {
                ((Mob) pet).setAware(false);
                ((Tameable) pet).setTamed(true);
                pet.setSitting(on);
                pet.setPortalCooldown(5);
            }, pet -> pet.isSitting() && ((Tameable) pet).isTamed());
            keeps(type, "sitting", true, (pet, on) -> {
                ((Tameable) pet).setOwner(owner);
                pet.setSitting(on);
            }, Sittable::isSitting);
            keeps(type, "sitting wild", true, Sittable::setSitting, Sittable::isSitting);
        }
        keeps(Panda.class, "sitting", true, Sittable::setSitting, Sittable::isSitting);
        keeps(Camel.class, "sitting", true, Sittable::setSitting, Sittable::isSitting);
        keeps(Wolf.class, "angry", true, Wolf::setAngry, Wolf::isAngry);
        keeps(Wolf.class, "collar", DyeColor.BLUE, Wolf::setCollarColor, Wolf::getCollarColor);
        keeps(Wolf.class, "variant", Wolf.Variant.ASHEN, Wolf::setVariant, Wolf::getVariant);
        keeps(Cat.class, "collar", DyeColor.BLUE, Cat::setCollarColor, Cat::getCollarColor);
        keeps(Cat.class, "type", Cat.Type.RAGDOLL, Cat::setCatType, Cat::getCatType);
        keeps(Cat.class, "lying", true, Cat::setLyingDown, Cat::isLyingDown);
        keeps(Bee.class, "nectar", true, Bee::setHasNectar, Bee::hasNectar);
        keeps(Bee.class, "stung", true, Bee::setHasStung, Bee::hasStung);
        keeps(Bee.class, "angry", true, (bee, on) -> bee.setAnger(600), bee -> bee.getAnger() > 500);
        keeps(Bee.class, "barred", true, (bee, on) -> bee.setCannotEnterHiveTicks(500), bee -> bee.getCannotEnterHiveTicks() > 400);
        keeps(Fox.class, "type", Fox.Type.SNOW, Fox::setFoxType, Fox::getFoxType);
        keeps(Fox.class, "trusted", OWNER, (fox, id) -> fox.setFirstTrustedPlayer(owner),
                fox -> fox.getFirstTrustedPlayer() == null ? null : fox.getFirstTrustedPlayer().getUniqueId());
        keeps(Fox.class, "trusted too", OWNER, (fox, id) -> {
            fox.setFirstTrustedPlayer(alice);
            fox.setSecondTrustedPlayer(owner);
        },
                fox -> fox.getSecondTrustedPlayer() == null ? null : fox.getSecondTrustedPlayer().getUniqueId());
        keeps(Allay.class, "duplicates", false, Allay::setCanDuplicate, Allay::canDuplicate);
        keeps(Allay.class, "cooldown", true, (allay, on) -> allay.setDuplicationCooldown(5000), allay -> allay.getDuplicationCooldown() > 4000);
        keeps(Strider.class, "saddle", true, Strider::setSaddle, Strider::hasSaddle);
        keeps(Pig.class, "saddle", true, Pig::setSaddle, Pig::hasSaddle);
        keeps(Piglin.class, "immune", true, Piglin::setImmuneToZombification, Piglin::isImmuneToZombification);
        keeps(Piglin.class, "baby", true, Piglin::setBaby, Piglin::isBaby);
        keeps(Piglin.class, "hunts", false, Piglin::setIsAbleToHunt, Piglin::isAbleToHunt);
        keeps(Piglin.class, "dancing", true, Piglin::setDancing, Piglin::isDancing);
        keeps(Piglin.class, "converting", true, (one, on) -> one.setConversionTime(100), Piglin::isConverting);
        keeps(Hoglin.class, "immune", true, Hoglin::setImmuneToZombification, Hoglin::isImmuneToZombification);
        keeps(Hoglin.class, "hunted", false, Hoglin::setIsAbleToBeHunted, Hoglin::isAbleToBeHunted);
        keeps(Hoglin.class, "converting", true, (one, on) -> one.setConversionTime(100), Hoglin::isConverting);
        keeps(Goat.class, "screaming", true, Goat::setScreaming, Goat::isScreaming);
        keeps(Goat.class, "left horn", false, Goat::setLeftHorn, Goat::hasLeftHorn);
        keeps(Goat.class, "right horn", false, Goat::setRightHorn, Goat::hasRightHorn);
        keeps(Panda.class, "gene", Panda.Gene.BROWN, Panda::setMainGene, Panda::getMainGene);
        keeps(Panda.class, "hidden", Panda.Gene.LAZY, Panda::setHiddenGene, Panda::getHiddenGene);
        keeps(Panda.class, "rolling", true, Panda::setRolling, Panda::isRolling);
        keeps(Panda.class, "on back", true, Panda::setOnBack, Panda::isOnBack);
        keeps(Panda.class, "sneezing", true, Panda::setSneezing, Panda::isSneezing);
        keeps(Axolotl.class, "variant", Axolotl.Variant.CYAN, Axolotl::setVariant, Axolotl::getVariant);
        keeps(Axolotl.class, "dead", true, Axolotl::setPlayingDead, Axolotl::isPlayingDead);
        keeps(Turtle.class, "egg", true, Turtle::setHasEgg, Turtle::hasEgg);
        keeps(Turtle.class, "home", start.toBlockLocation(), Turtle::setHome, Turtle::getHome);
        keeps(Dolphin.class, "moist", true, (one, on) -> one.setMoistness(900), one -> one.getMoistness() > 800);
        keeps(Dolphin.class, "fish", true, Dolphin::setHasFish, Dolphin::hasFish);
        keeps(PufferFish.class, "state", 2, PufferFish::setPuffState, PufferFish::getPuffState);
        keeps(Vex.class, "charging", true, Vex::setCharging, Vex::isCharging);
        keeps(Vex.class, "life", true, (vex, on) -> {
            vex.setLimitedLifetime(true);
            vex.setLimitedLifetimeTicks(500);
        }, vex -> vex.hasLimitedLifetime() && vex.getLimitedLifetimeTicks() > 400);
        keeps(Vex.class, "bound", start.toBlockLocation(), Vex::setBound, Vex::getBound);
        keeps(Ghast.class, "charging", true, Ghast::setCharging, Ghast::isCharging);
        keeps(Ghast.class, "power", 5, Ghast::setExplosionPower, Ghast::getExplosionPower);
        keeps(Ravager.class, "stunned", true, (one, on) -> one.setStunnedTicks(35), one -> one.getStunnedTicks() > 0);
        keeps(Phantom.class, "size", 9, Phantom::setSize, Phantom::getSize);
        keeps(Phantom.class, "burns", false, Phantom::setShouldBurnInDay, Phantom::shouldBurnInDay);
        keeps(Snowman.class, "derp", true, Snowman::setDerp, Snowman::isDerp);
        keeps(IronGolem.class, "made", true, IronGolem::setPlayerCreated, IronGolem::isPlayerCreated);
        keeps(PolarBear.class, "standing", true, PolarBear::setStanding, PolarBear::isStanding);
        keeps(Ocelot.class, "trusting", true, Ocelot::setTrusting, Ocelot::isTrusting);
        keeps(Shulker.class, "color", DyeColor.RED, Shulker::setColor, Shulker::getColor);
        keeps(Vindicator.class, "Johnny", true, Vindicator::setJohnny, Vindicator::isJohnny);
        keeps(Pillager.class, "leader", true, Raider::setPatrolLeader, Raider::isPatrolLeader);
        keeps(Pillager.class, "joins", false, Raider::setCanJoinRaid, Raider::isCanJoinRaid);
        keeps(Pillager.class, "cheers", true, Raider::setCelebrating, Raider::isCelebrating);
        keeps(Pillager.class, "patrol", start.getBlock(), Raider::setPatrolTarget, Raider::getPatrolTarget);
        keeps(Enderman.class, "block", Material.DIRT, (one, block) -> one.setCarriedBlock(block.createBlockData()),
                one -> one.getCarriedBlock() == null ? null : one.getCarriedBlock().getMaterial());
        keeps(Enderman.class, "screaming", true, Enderman::setScreaming, Enderman::isScreaming);
        keeps(PigZombie.class, "angry", true, (one, on) -> one.setAnger(600), one -> one.getAnger() > 500 && one.isAngry());
        keeps(Zombie.class, "doors", true, Zombie::setCanBreakDoors, Zombie::canBreakDoors);
        keeps(Zombie.class, "drowning", true, (one, on) -> one.startDrowning(200), one -> one.isDrowning() && one.getConversionTime() > 150);
        keeps(Zombie.class, "arms", true, Zombie::setArmsRaised, Zombie::isArmsRaised);
        keeps(Zombie.class, "burns", false, Zombie::setShouldBurnInDay, Zombie::shouldBurnInDay);
        keeps(ZombieVillager.class, "cured", true, (one, on) -> one.setConversionTime(200), one -> one.isConverting() && one.getConversionTime() > 150);
        keeps(Horse.class, "style", Horse.Style.WHITE_DOTS, Horse::setStyle, Horse::getStyle);
        keeps(Horse.class, "domestication", 40, Horse::setDomestication, Horse::getDomestication);
        keeps(Horse.class, "most domestication", 60, Horse::setMaxDomestication, Horse::getMaxDomestication);
        keeps(Horse.class, "jumps", 0.9, Horse::setJumpStrength, Horse::getJumpStrength);
        keeps(Horse.class, "eating", true, Horse::setEating, Horse::isEating);
        keeps(Donkey.class, "chest", true, ChestedHorse::setCarryingChest, ChestedHorse::isCarryingChest);
        keeps(SkeletonHorse.class, "trap", true, SkeletonHorse::setTrapped, SkeletonHorse::isTrapped);
        keeps(Llama.class, "strength", 4, Llama::setStrength, Llama::getStrength);
        keeps(Llama.class, "color", Llama.Color.GRAY, Llama::setColor, Llama::getColor);
        keeps(TraderLlama.class, "color", Llama.Color.GRAY, Llama::setColor, Llama::getColor);
        keeps(WanderingTrader.class, "stays", true, (one, on) -> one.setDespawnDelay(9000), one -> one.getDespawnDelay() > 8000);
        keeps(Frog.class, "variant", Frog.Variant.WARM, Frog::setVariant, Frog::getVariant);
        keeps(Tadpole.class, "age", true, (one, on) -> one.setAge(100), one -> one.getAge() >= 100 && one.getAge() < 200);
        keeps(Parrot.class, "variant", Parrot.Variant.GRAY, Parrot::setVariant, Parrot::getVariant);
        keeps(MushroomCow.class, "variant", MushroomCow.Variant.BROWN, MushroomCow::setVariant, MushroomCow::getVariant);
        keeps(Rabbit.class, "type", Rabbit.Type.THE_KILLER_BUNNY, Rabbit::setRabbitType, Rabbit::getRabbitType);
        keeps(Salmon.class, "size", Salmon.Variant.LARGE, Salmon::setVariant, Salmon::getVariant);
        keeps(TropicalFish.class, "pattern", TropicalFish.Pattern.BETTY, TropicalFish::setPattern, TropicalFish::getPattern);
        keeps(MagmaCube.class, "size", 3, (cube, size) -> cube.setSize(size), cube -> cube.getSize());
        keeps(Wither.class, "charges", true, (one, on) -> one.setInvulnerabilityTicks(500), one -> one.getInvulnerabilityTicks() > 400);
        keeps(Warden.class, "anger", true, (one, on) -> one.setAnger(alice, 60), one -> one.getAnger(alice) > 40 && one.getAnger(alice) <= 60);
        keeps(Cow.class, "locked", true, (one, on) -> {
            one.setBaby();
            one.setAgeLock(true);
        }, one -> one.getAgeLock() && !one.isAdult());
        keeps(CopperGolem.class, "waxed", CopperGolem.Oxidizing.waxed(), CopperGolem::setOxidizing, CopperGolem::getOxidizing);
        keeps(ZombieVillager.class, "healer", OWNER, (one, id) -> one.setConversionPlayer(Bukkit.getOfflinePlayer(id)),
                one -> one.getConversionPlayer() == null ? null : one.getConversionPlayer().getUniqueId());
        keeps(Fox.class, "baby", true, (one, on) -> one.setBaby(), one -> !one.isAdult());
        keeps(Fox.class, "love", true, (one, on) -> one.setLoveModeTicks(500), one -> one.isLoveMode() && one.getLoveModeTicks() > 400);
        keeps(Fox.class, "breeds", false, Fox::setBreed, Fox::canBreed);
        plugin.getServer().getScheduler().runTaskLater(plugin, () -> {
            looks.forEach(Runnable::run);
            wrong.forEach(line -> plugin.getLogger().info("CENSUS " + line));
            plugin.getLogger().info("Counted " + count + " and " + wrong.size() + " are wrong");
        }, WAIT);
    }
}
