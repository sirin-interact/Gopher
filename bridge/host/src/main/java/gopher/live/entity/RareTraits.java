package gopher.live.entity;

import com.destroystokyo.paper.SkinParts;
import com.destroystokyo.paper.entity.villager.Reputation;
import com.destroystokyo.paper.entity.villager.ReputationType;
import gopher.gen.Num;
import gopher.live.FieldTable;
import gopher.live.Live;
import gopher.live.world.Places;
import gopher.live.world.state.BlockStates;
import gopher.value.HostSkinParts;
import gopher.value.block.BlockForms;
import gopher.value.data.Forms;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import io.papermc.paper.datacomponent.DataComponentTypes;
import io.papermc.paper.datacomponent.item.ResolvableProfile;
import io.papermc.paper.potion.SuspiciousEffectEntry;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import net.kyori.adventure.sound.Sound.Source;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.OfflinePlayer;
import org.bukkit.Registry;
import org.bukkit.Sound;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.block.BlockState;
import org.bukkit.block.data.BlockData;
import org.bukkit.entity.AbstractArrow;
import org.bukkit.entity.Ageable;
import org.bukkit.entity.Allay;
import org.bukkit.entity.Boat;
import org.bukkit.entity.Entity;
import org.bukkit.entity.FallingBlock;
import org.bukkit.entity.Firework;
import org.bukkit.entity.Interaction;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Llama;
import org.bukkit.entity.Mannequin;
import org.bukkit.entity.Sheep;
import org.bukkit.entity.Warden;
import org.bukkit.entity.Witch;
import org.bukkit.entity.Wither;
import org.bukkit.entity.ZombieVillager;
import org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.MainHand;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.projectiles.ProjectileSource;
import org.bukkit.util.Vector;

/** Methods that only one kind of entity has. */
public final class RareTraits {
    private RareTraits() {}

    public static final class OfBoat {
        private OfBoat() {}

        public static Boat.Status getStatus(HostEntity self) {
            return self.field("afloat") instanceof String status ? Boat.Status.valueOf(status) : Boat.Status.NOT_IN_WORLD;
        }
    }

    public static final class OfLlama {
        private static final String JOIN = "joinCaravan";

        private OfLlama() {}

        private static Llama neighbor(HostEntity self, String side) {
            return self.field("caravan") instanceof Compound caravan
                    && Live.entities().byId(caravan.integer(side, Entities.NOBODY)) instanceof Llama llama ? llama : null;
        }

        public static Llama getCaravanHead(HostEntity self) {
            return neighbor(self, "ahead");
        }

        public static Llama getCaravanTail(HostEntity self) {
            return neighbor(self, "behind");
        }

        public static void joinCaravan(HostEntity self, Llama head) {
            self.order(JOIN, head.getEntityId());
        }

        public static void leaveCaravan(HostEntity self) {
            self.order(JOIN, Entities.NOBODY);
        }

        public static boolean inCaravan(HostEntity self) {
            return getCaravanHead(self) != null;
        }

        public static boolean hasCaravanTail(HostEntity self) {
            return getCaravanTail(self) != null;
        }
    }

    public static final class OfWitch {
        private static final String SIPS = "sips";

        private OfWitch() {}

        /** She has it in her hand meanwhile. */
        public static ItemStack getDrinkingPotion(HostEntity self) {
            Witch witch = (Witch) self;
            return witch.isDrinkingPotion() ? witch.getEquipment().getItemInMainHand() : ItemStack.empty();
        }

        /** Without one she stops. */
        public static void setDrinkingPotion(HostEntity self, ItemStack potion) {
            self.order("drink", FieldTable.stored(potion));
        }

        public static int getPotionUseTimeLeft(HostEntity self) {
            return self.integer(SIPS, 0);
        }

        public static void setPotionUseTimeLeft(HostEntity self, int ticks) {
            self.field(SIPS, ticks);
        }
    }

    public static final class OfAllay {
        private static final String DANCES = "DATA_DANCING";
        private static final String COOLDOWN = "DuplicationCooldown";
        private static final long PAUSE = 6000;

        private OfAllay() {}

        public static void startDancing(HostEntity self) {
            self.field(DANCES, Nbt.flag(true));
        }

        public static void startDancing(HostEntity self, Location jukebox) {
            startDancing(self);
        }

        public static void stopDancing(HostEntity self) {
            self.field(DANCES, Nbt.flag(false));
        }

        public static Location getJukebox(HostEntity self) {
            return self.field("jukebox") instanceof int[] at ? BeingTraits.block(self, at) : null;
        }

        public static void resetDuplicationCooldown(HostEntity self) {
            self.field(COOLDOWN, PAUSE);
        }

        /** Both of them have to wait before they can do it again. */
        public static Allay duplicateAllay(HostEntity self) {
            resetDuplicationCooldown(self);
            return self.getWorld().spawn(self.getLocation(), Allay.class, SpawnReason.DUPLICATION, false, twin -> {
                twin.setRemoveWhenFarAway(false);
                twin.resetDuplicationCooldown();
            });
        }
    }

    public static final class OfEnderman {
        private OfEnderman() {}

        public static boolean teleport(HostEntity self) {
            return self.did("flit", Entities.NOBODY);
        }

        public static boolean teleportRandomly(HostEntity self) {
            return teleport(self);
        }

        public static boolean teleportTowards(HostEntity self, Entity target) {
            return self.did("flit", target.getEntityId());
        }
    }

    public static final class OfInteraction {
        public record Click(OfflinePlayer getPlayer, long getTimestamp) implements Interaction.PreviousInteraction {}

        private OfInteraction() {}

        private static Interaction.PreviousInteraction click(HostEntity self, String how) {
            return self.field(how) instanceof Compound click && FieldTable.uuid(click.get("player")) instanceof UUID player
                    ? new Click(Live.players().offline(player), click.longInteger("timestamp", 0)) : null;
        }

        public static Interaction.PreviousInteraction getLastInteraction(HostEntity self) {
            return click(self, "interaction");
        }

        public static Interaction.PreviousInteraction getLastAttack(HostEntity self) {
            return click(self, "attack");
        }
    }

    /** The core reads how a minecart moves from its saved form. */
    public static final class OfCommandMinecart {
        private OfCommandMinecart() {}

        /** Another command has not worked yet. */
        public static void setCommand(HostEntity self, String command) {
            self.field("DATA_ID_COMMAND_NAME", command == null ? "" : command);
            self.field("SuccessCount", 0);
        }

        public static void setName(HostEntity self, String name) {
            self.setCustomName(name);
        }
    }

    public static final class OfMinecart {
        private static final String DERAILED = "derailedVelocity";
        private static final String FLYING = "flyingVelocity";
        private static final String PACE = "maxSpeed";
        private static final double USUAL_PACE = 0.4;
        private static final double ON_GROUND = 0.5;
        private static final double IN_AIR = 0.95;

        private OfMinecart() {}

        private static Vector share(HostEntity self, String field, double usual) {
            List<Object> share = Nbt.elements(self.field(field));
            return share == null || share.size() < 3 ? new Vector(usual, usual, usual)
                    : new Vector(((Number) share.get(0)).doubleValue(), ((Number) share.get(1)).doubleValue(),
                            ((Number) share.get(2)).doubleValue());
        }

        private static void share(HostEntity self, String field, Vector share) {
            self.field(field, List.of(share.getX(), share.getY(), share.getZ()));
        }

        public static Vector getDerailedVelocityMod(HostEntity self) {
            return share(self, DERAILED, ON_GROUND);
        }

        public static void setDerailedVelocityMod(HostEntity self, Vector share) {
            share(self, DERAILED, share);
        }

        public static Vector getFlyingVelocityMod(HostEntity self) {
            return share(self, FLYING, IN_AIR);
        }

        public static void setFlyingVelocityMod(HostEntity self, Vector share) {
            share(self, FLYING, share);
        }

        public static double getMaxSpeed(HostEntity self) {
            return self.decimal(PACE, USUAL_PACE);
        }

        /** The API leaves out what makes no sense. */
        public static void setMaxSpeed(HostEntity self, double pace) {
            if (pace >= 0) {
                self.field(PACE, pace);
            }
        }

        public static boolean isSlowWhenEmpty(HostEntity self) {
            return self.flag("slowWhenEmpty", true);
        }

        public static void setSlowWhenEmpty(HostEntity self, boolean slow) {
            self.field("slowWhenEmpty", Nbt.flag(slow));
        }
    }

    public static final class OfBomb {
        private static final String FUSE = "fuse";
        private static final String FACTOR = "explosion_speed_factor";
        private static final int USUAL_FUSE = 80;

        private OfBomb() {}

        public static boolean isIgnited(HostEntity self) {
            return self.integer(FUSE, -1) >= 0;
        }

        public static void ignite(HostEntity self) {
            self.order("light", USUAL_FUSE);
        }

        public static void explode(HostEntity self) {
            self.did("detonate", 0.0);
        }

        public static void explode(HostEntity self, double power) {
            if (power < 0 || power > 5) {
                throw new IllegalArgumentException("the power is between 0 and 5, not " + power);
            }
            self.did("detonate", power);
        }

        public static float getExplosionSpeedFactor(HostEntity self) {
            return (float) self.decimal(FACTOR, 1);
        }

        public static void setExplosionSpeedFactor(HostEntity self, float factor) {
            self.field(FACTOR, factor);
        }
    }

    public static final class OfAnyArrow {
        private static final String WEAPON = "weapon";
        private static final String SOUND = "SoundEvent";

        private OfAnyArrow() {}

        public static List<Block> getAttachedBlocks(HostEntity self) {
            return self.field("stuckIn") instanceof int[] at ? List.of(BeingTraits.block(self, at).getBlock()) : List.of();
        }

        public static Block getAttachedBlock(HostEntity self) {
            List<Block> blocks = getAttachedBlocks(self);
            return blocks.isEmpty() ? null : blocks.getFirst();
        }

        public static ItemStack getWeapon(HostEntity self) {
            return self.field(WEAPON) instanceof Compound weapon && !weapon.isEmpty() ? Stacks.fromForeign(weapon) : null;
        }

        public static void setWeapon(HostEntity self, ItemStack weapon) {
            self.field(WEAPON, FieldTable.stored(weapon));
        }

        public static boolean isShotFromCrossbow(HostEntity self) {
            ItemStack weapon = getWeapon(self);
            return weapon != null && weapon.getType() == Material.CROSSBOW;
        }

        public static void setShotFromCrossbow(HostEntity self, boolean crossbow) {
            if (crossbow != isShotFromCrossbow(self)) {
                setWeapon(self, crossbow ? new ItemStack(Material.CROSSBOW) : null);
            }
        }

        public static void setShooter(HostEntity self, ProjectileSource shooter, boolean resetPickup) {
            ProjectileTraits.setShooter(self, shooter);
        }

        public static ItemStack getItem(HostEntity self) {
            return ((AbstractArrow) self).getItemStack();
        }

        public static void setItem(HostEntity self, ItemStack item) {
            ((AbstractArrow) self).setItemStack(item);
        }

        public static Sound getHitSound(HostEntity self) {
            NamespacedKey name = self.field(SOUND) instanceof String text ? NamespacedKey.fromString(text) : null;
            Sound sound = name == null ? null : Registry.SOUND_EVENT.get(name);
            return sound == null ? Sound.ENTITY_ARROW_HIT : sound;
        }

        public static void setHitSound(HostEntity self, Sound sound) {
            self.field(SOUND, Registry.SOUND_EVENT.getKeyOrThrow(sound).toString());
        }
    }

    /** Older names of values that have others now. */
    public static final class OfRocket {
        private OfRocket() {}

        private static Firework rocket(HostEntity self) {
            return (Firework) self;
        }

        public static int getLife(HostEntity self) {
            return rocket(self).getTicksFlown();
        }

        public static boolean setLife(HostEntity self, int ticks) {
            rocket(self).setTicksFlown(ticks);
            return true;
        }

        public static int getMaxLife(HostEntity self) {
            return rocket(self).getTicksToDetonate();
        }

        public static boolean setMaxLife(HostEntity self, int ticks) {
            rocket(self).setTicksToDetonate(ticks);
            return true;
        }

        public static boolean isDetonated(HostEntity self) {
            return self.isDead();
        }
    }

    public static final class OfFallingBlock {
        private static final String BLOCK = "BlockState";
        private static final String INSIDE = "TileEntityData";
        private static final String LASTS = "Gopher.Lasts";

        private OfFallingBlock() {}

        public static boolean doesAutoExpire(HostEntity self) {
            return !self.flag(LASTS, false);
        }

        public static void shouldAutoExpire(HostEntity self, boolean expires) {
            self.field(LASTS, expires ? Compound.EMPTY : Nbt.flag(true));
        }

        public static BlockState getBlockState(HostEntity self) {
            BlockData block = ((FallingBlock) self).getBlockData();
            return BlockStates.loose(block == null ? Material.SAND.createBlockData() : block,
                    self.field(INSIDE) instanceof Compound inside && !inside.isEmpty() ? inside : null);
        }

        public static void setBlockState(HostEntity self, BlockState state) {
            self.field(BLOCK, BlockForms.stateOf(state.getBlockData()));
            Compound inside = BlockStates.tileOf(state);
            self.field(INSIDE, inside == null ? Compound.EMPTY : inside);
        }
    }

    /** What the next bowl of stew from a brown mooshroom does. */
    public static final class OfMooshroom {
        private static final String STEW = "stew_effects";

        private OfMooshroom() {}

        public static List<SuspiciousEffectEntry> getStewEffects(HostEntity self) {
            List<SuspiciousEffectEntry> effects = new ArrayList<>();
            for (Object each : Nbt.list(self.field(STEW))) {
                Compound effect = (Compound) each;
                PotionEffectType type = Registry.MOB_EFFECT.get(NamespacedKey.fromString(effect.string("id")));
                if (type != null) {
                    effects.add(SuspiciousEffectEntry.create(type, effect.integer("duration", USUAL_STEW)));
                }
            }
            return effects;
        }

        private static final int USUAL_STEW = 160;

        public static void setStewEffects(HostEntity self, List<SuspiciousEffectEntry> effects) {
            List<Object> stored = new ArrayList<>();
            for (SuspiciousEffectEntry effect : effects) {
                stored.add(Compound.builder().put("id", effect.effect().getKey().toString())
                        .put("duration", effect.duration()).build());
            }
            self.field(STEW, stored.isEmpty() ? Compound.EMPTY : stored);
        }

        public static boolean hasEffectsForNextStew(HostEntity self) {
            return !getStewEffects(self).isEmpty();
        }

        public static List<PotionEffect> getEffectsForNextStew(HostEntity self) {
            return getStewEffects(self).stream().map(each -> each.effect().createEffect(each.duration(), 0)).toList();
        }

        public static boolean addEffectToNextStew(HostEntity self, SuspiciousEffectEntry effect, boolean overwrite) {
            List<SuspiciousEffectEntry> effects = getStewEffects(self);
            for (int i = 0; i < effects.size(); i++) {
                if (effects.get(i).effect().equals(effect.effect())) {
                    if (!overwrite || effects.get(i).duration() == effect.duration()) {
                        return false;
                    }
                    effects.remove(i);
                    break;
                }
            }
            effects.add(effect);
            setStewEffects(self, effects);
            return true;
        }

        public static boolean addEffectToNextStew(HostEntity self, PotionEffect effect, boolean overwrite) {
            return addEffectToNextStew(self, SuspiciousEffectEntry.create(effect.getType(), effect.getDuration()), overwrite);
        }

        public static boolean removeEffectFromNextStew(HostEntity self, PotionEffectType type) {
            List<SuspiciousEffectEntry> effects = getStewEffects(self);
            boolean had = effects.removeIf(effect -> effect.effect().equals(type));
            setStewEffects(self, effects);
            return had;
        }

        public static boolean hasEffectForNextStew(HostEntity self, PotionEffectType type) {
            return getStewEffects(self).stream().anyMatch(effect -> effect.effect().equals(type));
        }

        public static void clearEffectsForNextStew(HostEntity self) {
            setStewEffects(self, List.of());
        }
    }

    public static final class OfPanda {
        private static final String EATS = "EAT_COUNTER";

        private OfPanda() {}

        public static boolean isEating(HostEntity self) {
            return self.integer(EATS, 0) > 0;
        }

        public static void setEating(HostEntity self, boolean eats) {
            self.field(EATS, eats ? 1 : 0);
        }

        /** Worried pandas are while it thunders. */
        public static boolean isScared(HostEntity self) {
            return self.getWorld().isThundering()
                    && ((org.bukkit.entity.Panda) self).getMainGene() == org.bukkit.entity.Panda.Gene.WORRIED;
        }
    }

    public static final class OfVillager {
        private static final String GOSSIPS = "Gossips";

        private OfVillager() {}

        public static boolean addTrades(HostEntity self, int count) {
            return self.did("addTrades", count);
        }

        public static void restock(HostEntity self) {
            self.did("restock", Compound.EMPTY);
        }

        public static void updateDemand(HostEntity self) {
            self.did("restock", Compound.EMPTY);
        }

        public static void shakeHead(HostEntity self) {
            self.field("DATA_UNHAPPY_COUNTER", 40);
        }

        public static boolean sleep(HostEntity self, Location at) {
            return self.did("lie", Compound.of("pos", new int[] {at.getBlockX(), at.getBlockY(), at.getBlockZ()}));
        }

        public static void wakeup(HostEntity self) {
            if (!self.did("wake", Compound.EMPTY)) {
                throw new IllegalStateException("the villager does not sleep");
            }
        }

        public static ZombieVillager zombify(HostEntity self) {
            return self.order("zombify", Compound.EMPTY) instanceof Number id
                    && Live.entities().byId(id.intValue()) instanceof ZombieVillager zombie ? zombie : null;
        }

        /** The core has one entry for each player and kind of gossip. */
        public static Map<UUID, Reputation> getReputations(HostEntity self) {
            Map<UUID, Reputation> all = new HashMap<>();
            for (Object each : Nbt.list(self.field(GOSSIPS))) {
                Compound gossip = (Compound) each;
                UUID player = FieldTable.uuid(gossip.get("Target"));
                if (player != null) {
                    all.computeIfAbsent(player, ignored -> new Reputation()).setReputation(
                            ReputationType.valueOf(gossip.string("Type").toUpperCase(Locale.ROOT)), gossip.integer("Value", 0));
                }
            }
            return all;
        }

        public static Reputation getReputation(HostEntity self, UUID player) {
            return getReputations(self).get(player);
        }

        public static void setReputations(HostEntity self, Map<UUID, Reputation> reputations) {
            List<Object> gossips = new ArrayList<>();
            reputations.forEach((player, reputation) -> {
                for (ReputationType type : ReputationType.values()) {
                    if (reputation.hasReputationSet(type)) {
                        gossips.add(Compound.builder().put("Target", Forms.stored(player))
                                .put("Type", type.name().toLowerCase(Locale.ROOT)).put("Value", reputation.getReputation(type)).build());
                    }
                }
            });
            self.field(GOSSIPS, gossips.isEmpty() ? Compound.EMPTY : gossips);
        }

        public static void setReputation(HostEntity self, UUID player, Reputation reputation) {
            Map<UUID, Reputation> all = getReputations(self);
            all.put(player, reputation);
            setReputations(self, all);
        }

        public static void clearReputations(HostEntity self) {
            setReputations(self, Map.of());
        }
    }

    public static final class OfTrader {
        private OfTrader() {}

        public static void resetOffers(HostEntity self) {
            self.did("forgetTrades", Compound.EMPTY);
        }
    }

    /** Whom a warden is angry with, as it is saved. */
    public static final class OfWarden {
        private static final int MOST = 150;
        private static final int ANGRY = 80;
        private static final int AGITATED = 40;

        private OfWarden() {}

        public static Warden.AngerLevel getAngerLevel(HostEntity self) {
            int anger = getAnger(self);
            return anger >= ANGRY ? Warden.AngerLevel.ANGRY : anger >= AGITATED ? Warden.AngerLevel.AGITATED : Warden.AngerLevel.CALM;
        }

        private static Map<UUID, Integer> angers(HostEntity self) {
            Map<UUID, Integer> angers = new HashMap<>();
            for (Object each : self.field("anger") instanceof Compound anger ? anger.list("suspects") : List.of()) {
                Compound suspect = (Compound) each;
                angers.put(FieldTable.uuid(suspect.get("uuid")), suspect.integer("anger", 0));
            }
            return angers;
        }

        private static void angers(HostEntity self, Map<UUID, Integer> angers) {
            List<Object> suspects = new ArrayList<>();
            angers.forEach((who, anger) ->
                    suspects.add(Compound.builder().put("uuid", Forms.stored(who)).put("anger", anger).build()));
            self.field("anger", Compound.of("suspects", suspects));
        }

        public static int getAnger(HostEntity self) {
            return getHighestAnger(self);
        }

        public static int getAnger(HostEntity self, Entity towards) {
            return angers(self).getOrDefault(towards.getUniqueId(), 0);
        }

        public static int getHighestAnger(HostEntity self) {
            return angers(self).values().stream().mapToInt(Integer::intValue).max().orElse(0);
        }

        public static void setAnger(HostEntity self, Entity towards, int anger) {
            if (anger > MOST) {
                throw new IllegalArgumentException("a warden cannot be angrier than " + MOST);
            }
            Map<UUID, Integer> angers = angers(self);
            angers.put(towards.getUniqueId(), Math.max(anger, 0));
            angers(self, angers);
        }

        public static void increaseAnger(HostEntity self, Entity towards, int by) {
            setAnger(self, towards, Math.min(getAnger(self, towards) + by, MOST));
        }

        public static void clearAnger(HostEntity self, Entity towards) {
            Map<UUID, Integer> angers = angers(self);
            angers.remove(towards.getUniqueId());
            angers(self, angers);
        }

        public static void setDisturbanceLocation(HostEntity self, Location at) {
            self.order("disturb", Compound.of("to", List.of(at.getX(), at.getY(), at.getZ())));
        }

        public static LivingEntity getEntityAngryAt(HostEntity self) {
            return angers(self).entrySet().stream().max(Map.Entry.comparingByValue())
                    .map(most -> Live.entities().byUuid(most.getKey()) instanceof LivingEntity being ? being : null).orElse(null);
        }
    }

    public static final class OfWither {
        private static final List<String> HEADS = List.of("DATA_TARGET_A", "DATA_TARGET_B", "DATA_TARGET_C");
        private static final int CHARGE = 220;

        private OfWither() {}

        public static LivingEntity getTarget(HostEntity self, Wither.Head head) {
            return self.field(HEADS.get(head.ordinal())) instanceof Number id && id.intValue() > 0
                    && Live.entities().byId(id.intValue()) instanceof LivingEntity target ? target : null;
        }

        public static void setTarget(HostEntity self, Wither.Head head, LivingEntity target) {
            self.order("prey", Compound.of("head", head.ordinal()).with("target", Entities.idOf(target)));
        }

        public static void enterInvulnerabilityPhase(HostEntity self) {
            ((Wither) self).setInvulnerabilityTicks(CHARGE);
        }

        /** It shows its shield when half of its health is gone. */
        public static boolean isCharged(HostLiving self) {
            return self.getHealth() <= self.number(Num.MAXHEALTH) / 2;
        }
    }

    public static final class Wool {
        private Wool() {}

        public static boolean readyToBeSheared(HostEntity self) {
            if (self.isDead() || self instanceof Ageable being && !being.isAdult()) {
                return false;
            }
            return !self.flag("DATA_SHEARED", false)
                    && !(self instanceof Sheep sheep && sheep.isSheared())
                    && !(self instanceof org.bukkit.entity.Snowman snowman && snowman.isDerp());
        }

        public static void shear(HostEntity self, Source source) {
            self.did("shear", Compound.EMPTY);
        }
    }

    public static final class Bucketed {
        private Bucketed() {}

        public static ItemStack getBaseBucketItem(HostEntity self) {
            Material bucket = Material.getMaterial(self.getType().name() + "_BUCKET");
            return new ItemStack(bucket == null ? Material.WATER_BUCKET : bucket);
        }

        public static Sound getPickupSound(HostEntity self) {
            return switch (self.getType()) {
                case AXOLOTL -> Sound.ITEM_BUCKET_FILL_AXOLOTL;
                case TADPOLE -> Sound.ITEM_BUCKET_FILL_TADPOLE;
                default -> Sound.ITEM_BUCKET_FILL_FISH;
            };
        }
    }

    /** Monsters that burn unless a plugin has forbidden it. */
    public static final class Sunburnt {
        private static final String BURNS = "Paper.ShouldBurnInDay";
        /** By their names, because older versions of the API do not know all of them. */
        private static final Set<String> FIREPROOF = Set.of("HUSK", "WITHER_SKELETON", "PARCHED", "ZOMBIFIED_PIGLIN");

        private Sunburnt() {}

        public static boolean shouldBurnInDay(HostEntity self) {
            return self.flag(BURNS, !FIREPROOF.contains(self.getType().name()));
        }

        public static void setShouldBurnInDay(HostEntity self, boolean burns) {
            self.field(BURNS, Nbt.flag(burns));
        }
    }

    public static final class OfHoglin {
        private OfHoglin() {}

        public static boolean isConverting(HostEntity self) {
            return self.integer("TimeInOverworld", 0) > 0;
        }
    }

    public static final class OfShulker {
        private static final String FACE = "DATA_ATTACH_FACE_ID";

        private OfShulker() {}

        public static BlockFace getAttachedFace(HostEntity self) {
            return Places.face(self.integer(FACE, 0));
        }

        public static void setAttachedFace(HostEntity self, BlockFace face) {
            self.field(FACE, Places.number(face));
        }
    }

    public static final class OfMannequin {
        private static final String PARTS = "DATA_PLAYER_MODE_CUSTOMISATION";
        private static final String HAND = "DATA_PLAYER_MAIN_HAND";

        private static final String PROFILE = "DATA_PROFILE";
        /** Heads have the same part, so one of them reads and writes it. */
        private static final String COMPONENT = "minecraft:profile";

        private OfMannequin() {}

        public static ResolvableProfile getProfile(HostEntity self) {
            HostStack head = Stacks.of(Material.PLAYER_HEAD, 1);
            Object stored = self.field(PROFILE);
            if (stored instanceof String || stored instanceof Compound profile && !profile.isEmpty()) {
                head.component(COMPONENT, stored);
                return head.getData(DataComponentTypes.PROFILE);
            }
            return Mannequin.defaultProfile();
        }

        public static void setProfile(HostEntity self, ResolvableProfile profile) {
            HostStack head = Stacks.of(Material.PLAYER_HEAD, 1);
            head.setData(DataComponentTypes.PROFILE, profile);
            self.field(PROFILE, head.component(COMPONENT));
        }

        public static MainHand getMainHand(HostEntity self) {
            return MainHand.values()[self.integer(HAND, MainHand.RIGHT.ordinal()) & 1];
        }

        public static void setMainHand(HostEntity self, MainHand hand) {
            self.field(HAND, hand.ordinal());
        }

        public static SkinParts.Mutable getSkinParts(HostEntity self) {
            return HostSkinParts.of(self.integer(PARTS, HostSkinParts.ALL));
        }

        public static void setSkinParts(HostEntity self, SkinParts parts) {
            self.field(PARTS, (byte) parts.getRaw());
        }
    }
}
