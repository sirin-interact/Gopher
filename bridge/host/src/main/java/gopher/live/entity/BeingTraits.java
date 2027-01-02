package gopher.live.entity;

import gopher.gen.Num;
import gopher.live.Live;
import gopher.value.data.Forms;
import gopher.value.data.Locations;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import io.papermc.paper.entity.LookAnchor;
import java.util.Collection;
import java.util.Set;
import java.util.UUID;
import net.kyori.adventure.util.TriState;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.Sound;
import org.bukkit.SoundCategory;
import org.bukkit.block.PistonMoveReaction;
import org.bukkit.damage.DamageSource;
import org.bukkit.entity.Enemy;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Item;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Mannequin;
import org.bukkit.entity.Player;
import org.bukkit.entity.Pose;
import org.bukkit.entity.memory.MemoryKey;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.scoreboard.Team;
import org.bukkit.util.Vector;

/** Rarer methods of entities, also of players. */
public final class BeingTraits {
    private BeingTraits() {}

    public static final class OfAll {
        private static final String STANCE = "stance";
        private static final String LOCKED = "Paper.FreezeLock";
        private static final String FRICTION = "friction";
        private static final int FROM_FEET = 0;

        private OfAll() {}

        public static boolean isInvulnerableTo(HostEntity self, DamageSource source) {
            Entity by = source.getCausingEntity();
            return self.did("spares", Compound.builder().put("type", source.getDamageType().getKey().toString())
                    .put("by", by == null ? Entities.NOBODY : by.getEntityId()).build());
        }

        public static ItemStack getPickItemStack(HostEntity self) {
            return self.order("pick", Compound.EMPTY) instanceof Compound item && !item.isEmpty()
                    ? Stacks.fromForeign(item) : Stacks.empty();
        }

        public static void lookAt(HostEntity self, double x, double y, double z, LookAnchor from) {
            Location at = self.getLocation();
            double height = from.ordinal() == FROM_FEET ? 0 : self.number(Num.EYEHEIGHT);
            at.setDirection(new Vector(x - at.getX(), y - at.getY() - height, z - at.getZ()));
            self.setRotation(at.getYaw(), at.getPitch());
        }

        public static TriState getVisualFire(HostEntity self) {
            return self.isVisualFire() ? TriState.TRUE : TriState.NOT_SET;
        }

        public static void setVisualFire(HostEntity self, TriState fire) {
            self.setVisualFire(fire == TriState.TRUE);
        }

        /** Nothing protects from it. Things without health just vanish. */
        public static void kill(HostEntity self, DamageSource source) {
            if (!(self instanceof LivingEntity living)) {
                self.remove();
                return;
            }
            living.damage(Float.MAX_VALUE, source);
            if (!living.isDead()) {
                living.setHealth(0);
            }
        }

        private static Sound splash(HostEntity self, String how) {
            return Registry.SOUND_EVENT.get(NamespacedKey.minecraft(
                    (self instanceof Player ? "entity.player." : "entity.generic.") + how));
        }

        public static Sound getSwimSound(HostEntity self) {
            return splash(self, "swim");
        }

        public static Sound getSwimSplashSound(HostEntity self) {
            return splash(self, "splash");
        }

        public static Sound getSwimHighSpeedSplashSound(HostEntity self) {
            return self instanceof Player ? splash(self, "splash.high_speed") : splash(self, "splash");
        }

        public static SoundCategory getSoundCategory(HostEntity self) {
            return self instanceof Player ? SoundCategory.PLAYERS : self instanceof Enemy ? SoundCategory.HOSTILE
                    : SoundCategory.NEUTRAL;
        }

        public static net.kyori.adventure.sound.Sound.Source soundSource(HostEntity self) {
            return self.getSoundCategory().soundSource();
        }

        /** What a piston does to it here. Without a word of the core it moves. */
        public static PistonMoveReaction getPistonMoveReaction(HostEntity self) {
            return self.field("pushed") instanceof String how ? PistonMoveReaction.valueOf(how) : PistonMoveReaction.MOVE;
        }

        public static void setPose(HostEntity self, Pose pose, boolean fixed) {
            if (pose == null) {
                throw new IllegalArgumentException("no pose");
            }
            if (self instanceof Mannequin && !Mannequin.validPoses().contains(pose)) {
                throw new IllegalArgumentException("a mannequin has no pose " + pose);
            }
            self.field(STANCE, Compound.of("pose", pose.ordinal()).with("fixed", Nbt.flag(fixed)));
        }

        public static boolean hasFixedPose(HostEntity self) {
            return self.field(STANCE) instanceof Compound stance && stance.flag("fixed", false);
        }

        public static void unsetFixedPose(HostEntity self) {
            self.field(STANCE, Compound.EMPTY);
        }

        public static boolean isFreezeTickingLocked(HostEntity self) {
            return self.flag(LOCKED, false);
        }

        public static void lockFreezeTicks(HostEntity self, boolean locked) {
            self.field(LOCKED, Nbt.flag(locked));
        }

        public static boolean isAlliedTo(HostEntity self, Entity other) {
            Team team = Bukkit.getScoreboardManager().getMainScoreboard().getEntityTeam(self);
            return team != null && team.equals(Bukkit.getScoreboardManager().getMainScoreboard().getEntityTeam(other));
        }

        public static ItemStack getWeapon(HostEntity self) {
            return self instanceof LivingEntity living && living.getEquipment() != null
                    ? living.getEquipment().getItemInMainHand() : null;
        }

        /** The core keeps both in the order of TriState. */
        public static TriState getFrictionState(HostEntity self) {
            return TriState.values()[self.integer(FRICTION, 0)];
        }

        public static void setFrictionState(HostEntity self, TriState state) {
            self.field(FRICTION, state.ordinal());
        }

        public static double getDefaultGravity(HostEntity self) {
            return self.decimal("weight", 0);
        }

        public static double getGravity(HostEntity self) {
            return self.hasGravity() ? getDefaultGravity(self) : 0;
        }

        public static void broadcastHurtAnimation(HostEntity self, Collection<Player> players) {
            players.forEach(player -> self.order("tilt", Compound.of("to", player.getEntityId())));
        }
    }

    public static final class OfLiving {
        private static final String LIVING_FLAGS = "DATA_LIVING_ENTITY_FLAGS";
        private static final int SPINS = 4;
        private static final double DEEP_FALL = 4;
        /** The events that show how a piece breaks, in the order of the bridge. */
        private static final int[] BREAKS = {47, 48, 52, 51, 50, 49, 65, 68};
        private static final String BRAIN = "Brain";
        private static final String MEMORIES = "memories";

        private OfLiving() {}

        public static void clearActiveItem(HostEntity self) {
            self.order("stopUsing", Compound.EMPTY);
        }

        public static void completeUsingActiveItem(HostEntity self) {
            self.order("finishUsing", Compound.EMPTY);
        }

        public static void startUsingItem(HostEntity self, EquipmentSlot hand) {
            if (!hand.isHand()) {
                throw new IllegalArgumentException("EquipmentSlot." + hand + " is not a hand");
            }
            self.order("use", hand == EquipmentSlot.OFF_HAND ? 1 : 0);
        }

        public static boolean isRiptiding(HostEntity self) {
            return (self.integer(LIVING_FLAGS, 0) & SPINS) != 0;
        }

        public static void setRiptiding(HostEntity self, boolean spins) {
            int others = self.integer(LIVING_FLAGS, 0) & ~SPINS;
            self.field(LIVING_FLAGS, (byte) (spins ? others | SPINS : others));
        }

        public static Set<UUID> getCollidableExemptions(HostEntity self) {
            return new Exemptions(self);
        }

        public static boolean canBreatheUnderwater(HostEntity self) {
            return self.flag("gills", false);
        }

        public static boolean isJumping(HostEntity self) {
            return self.number(Num.JUMPING) != 0;
        }

        public static void setJumping(HostEntity self, boolean jumps) {
            self.number(Num.JUMPING, jumps ? 1 : 0);
        }

        public static boolean canUseEquipmentSlot(HostEntity self, EquipmentSlot slot) {
            return switch (slot.name()) {
                case "BODY" -> self instanceof org.bukkit.entity.AbstractHorse || self instanceof org.bukkit.entity.Wolf
                        || self.getType().name().contains("GHAST") || self.getType().name().contains("NAUTILUS");
                case "SADDLE" -> self instanceof org.bukkit.entity.AbstractHorse || self instanceof org.bukkit.entity.Steerable
                        || self.getType().name().contains("NAUTILUS");
                default -> true;
            };
        }

        public static Sound getEatingSound(HostEntity self, ItemStack item) {
            return Sound.ENTITY_GENERIC_EAT;
        }

        public static Sound getDrinkingSound(HostEntity self, ItemStack item) {
            return Sound.ENTITY_GENERIC_DRINK;
        }

        public static Sound getFallDamageSoundSmall(HostEntity self) {
            return self instanceof Player ? Sound.ENTITY_PLAYER_SMALL_FALL : self instanceof Enemy
                    ? Sound.ENTITY_HOSTILE_SMALL_FALL : Sound.ENTITY_GENERIC_SMALL_FALL;
        }

        public static Sound getFallDamageSoundBig(HostEntity self) {
            return self instanceof Player ? Sound.ENTITY_PLAYER_BIG_FALL : self instanceof Enemy
                    ? Sound.ENTITY_HOSTILE_BIG_FALL : Sound.ENTITY_GENERIC_BIG_FALL;
        }

        public static Sound getFallDamageSound(HostEntity self, int blocks) {
            return blocks > DEEP_FALL ? getFallDamageSoundBig(self) : getFallDamageSoundSmall(self);
        }

        public static Sound getHurtSound(HostLiving self, DamageSource source) {
            return self.getHurtSound();
        }

        public static float getSoundVolume(HostEntity self) {
            return 1;
        }

        public static float getSoundPitch(HostEntity self) {
            return 1;
        }

        public static void playHurtAnimation(HostEntity self, float yaw) {
            self.order("tilt", Compound.of("yaw", yaw));
        }

        public static void playPickupItemAnimation(HostEntity self, Item item, int count) {
            self.order("take", Compound.builder().put("what", item.getEntityId()).put("count", count).build());
        }

        public static void broadcastSlotBreak(HostEntity self, EquipmentSlot slot) {
            self.field("effect", BREAKS[slot.ordinal()]);
        }

        public static void broadcastSlotBreak(HostEntity self, EquipmentSlot slot, Collection<Player> players) {
            for (Player player : players) {
                Live.core().playerStatus(player.getEntityId(), self.getEntityId(), BREAKS[slot.ordinal()]);
            }
        }

        private static Compound memories(HostEntity self) {
            return self.field(BRAIN) instanceof Compound brain && brain.get(MEMORIES) instanceof Compound memories
                    ? memories : Compound.EMPTY;
        }

        /** The game keeps them under Brain, each with its value. */
        public static <T> T getMemory(HostEntity self, MemoryKey<T> key) {
            if (!(memories(self).get(key.getKey().toString()) instanceof Compound memory)) {
                return null;
            }
            Object stored = memory.get("value");
            Class<T> type = key.getMemoryClass();
            Object value = type == Boolean.class ? !(stored instanceof Number on) || on.intValue() != 0
                    : type == Integer.class && stored instanceof Number number ? (Object) number.intValue()
                    : type == Long.class && stored instanceof Number number ? (Object) number.longValue()
                    : type == UUID.class && stored instanceof int[] id ? Forms.uuid(id)
                    : type == Location.class && stored instanceof Compound place && place.has("pos") ? Locations.toJava(place)
                    : null;
            return type.cast(value);
        }

        public static <T> void setMemory(HostEntity self, MemoryKey<T> key, T value) {
            String name = key.getKey().toString();
            Compound memories = memories(self);
            Object stored = switch (value) {
                case null -> null;
                case Boolean on -> Nbt.flag(on);
                case UUID id -> Forms.stored(id);
                case Location at -> Locations.stored(at);
                default -> value;
            };
            Compound now = stored == null ? memories.without(name) : memories.with(name, Compound.of("value", stored));
            self.field(BRAIN, Compound.of(MEMORIES, now));
        }
    }

    public static final class OfMobs {
        private static final String IN_PEACE = "inPeace";
        private static final String ALONE = "alone";

        private OfMobs() {}

        public static int getNoActionTicks(HostMob self) {
            return self.integer(ALONE, 0);
        }

        public static void setNoActionTicks(HostMob self, int ticks) {
            self.field(ALONE, ticks);
        }

        public static TriState getDespawnInPeacefulOverride(HostMob self) {
            return TriState.values()[self.integer(IN_PEACE, 0)];
        }

        public static void setDespawnInPeacefulOverride(HostMob self, TriState state) {
            self.field(IN_PEACE, state.ordinal());
        }

        public static boolean shouldDespawnInPeaceful(HostMob self) {
            return self.flag("leavesPeace", false);
        }

        public static void lookAt(HostMob self, double x, double y, double z, float speed, float mostPitch) {
            self.lookAt(x, y, z);
        }
    }

    static Location block(HostEntity self, int[] at) {
        return new Location(self.getWorld(), at[0], at[1], at[2]);
    }
}
