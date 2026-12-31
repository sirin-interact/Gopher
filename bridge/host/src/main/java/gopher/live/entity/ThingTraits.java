package gopher.live.entity;

import gopher.gen.Item;
import gopher.gen.Num;
import gopher.live.Enums;
import gopher.live.FieldTable;
import gopher.live.Live;
import gopher.live.inventory.Mirrors;
import gopher.live.world.Places;
import gopher.value.data.Locations;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import io.papermc.paper.math.Rotations;
import java.util.EnumSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import org.bukkit.Art;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.TreeSpecies;
import org.bukkit.block.BlockFace;
import org.bukkit.block.data.BlockData;
import org.bukkit.entity.ArmorStand;
import org.bukkit.entity.Entity;
import org.bukkit.entity.ExperienceOrb.SpawnReason;
import org.bukkit.entity.FallingBlock;
import org.bukkit.entity.LightningStrike;
import org.bukkit.entity.Player;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.util.EulerAngle;

/** Entities that are not alive. */
public final class ThingTraits {
    private ThingTraits() {}

    public static final class Holder {
        private Holder() {}

        public static Inventory getInventory(HostEntity self) {
            return Live.inventories().of(self, 0);
        }
    }

    public static final class OfExperienceOrb {
        private OfExperienceOrb() {}

        private static Compound origin(HostEntity self) {
            return self.field("Paper.ExpData") instanceof Compound data ? data : Compound.EMPTY;
        }

        public static SpawnReason getSpawnReason(HostEntity self) {
            return origin(self).get("reason") instanceof String name
                    ? Enums.named(SpawnReason.class, name, SpawnReason.UNKNOWN) : SpawnReason.UNKNOWN;
        }

        public static boolean isFromBottle(HostEntity self) {
            return getSpawnReason(self) == SpawnReason.EXP_BOTTLE;
        }

        public static UUID getSourceEntityId(HostEntity self) {
            return FieldTable.uuid(origin(self).get("source"));
        }

        public static UUID getTriggerEntityId(HostEntity self) {
            return FieldTable.uuid(origin(self).get("trigger"));
        }
    }

    public static final class OfItem {
        private OfItem() {}

        /** Changes of the stack reach the entity, as plugins expect. */
        public static ItemStack getItemStack(HostEntity self) {
            return Mirrors.of(stack(self), () -> stack(self), stack -> setItemStack(self, stack));
        }

        private static HostStack stack(HostEntity self) {
            Item stored = self.ask(Live.core()::entityItem);
            return stored == null ? Stacks.empty() : Stacks.fromWire(stored);
        }

        public static void setItemStack(HostEntity self, ItemStack stack) {
            self.field("DATA_ITEM", FieldTable.stored(stack));
        }

        public static UUID getOwner(HostEntity self) {
            return FieldTable.uuid(self.field("Owner"));
        }

        public static void setOwner(HostEntity self, UUID owner) {
            self.field("Owner", FieldTable.stored(owner));
        }

        private static final String AGE = "Age";
        private static final int AGELESS = -32768;
        private static final int NEVER_PICKED = 32767;
        private static final String FOR_MOBS = "Paper.CanMobPickup";

        /** One that does not grow older stays for ever. */
        public static boolean willAge(HostEntity self) {
            return !(self.field(AGE) instanceof Number age) || age.intValue() != AGELESS;
        }

        public static void setWillAge(HostEntity self, boolean ages) {
            self.field(AGE, (short) (ages ? 0 : AGELESS));
        }

        public static boolean isUnlimitedLifetime(HostEntity self) {
            return !willAge(self);
        }

        public static void setUnlimitedLifetime(HostEntity self, boolean unlimited) {
            self.field(AGE, (short) (unlimited ? AGELESS : Math.min(self.getTicksLived(), Short.MAX_VALUE)));
        }

        public static boolean canPlayerPickup(HostEntity self) {
            return self.integer(Num.PICKUPDELAY) != NEVER_PICKED;
        }

        public static void setCanPlayerPickup(HostEntity self, boolean may) {
            self.number(Num.PICKUPDELAY, may ? 0 : NEVER_PICKED);
        }

        public static boolean canMobPickup(HostEntity self) {
            return !(self.field(FOR_MOBS) instanceof Number may) || may.intValue() != 0;
        }

        public static void setCanMobPickup(HostEntity self, boolean may) {
            self.field(FOR_MOBS, Nbt.flag(may));
        }

        public static UUID getThrower(HostEntity self) {
            return FieldTable.uuid(self.field("Thrower"));
        }

        public static void setThrower(HostEntity self, UUID thrower) {
            self.field("Thrower", FieldTable.stored(thrower));
        }
    }

    public static final class Hanging {
        private static final String DIRECTION = "DATA_DIRECTION";

        private Hanging() {}

        public static BlockFace getFacing(HostEntity self) {
            return self.field(DIRECTION) instanceof Number face ? Places.face(face.intValue()) : BlockFace.SELF;
        }

        public static BlockFace getAttachedFace(HostEntity self) {
            return getFacing(self).getOppositeFace();
        }

        public static boolean setFacingDirection(HostEntity self, BlockFace face, boolean force) {
            return hang(self, face, "", force);
        }

        /** Whether it hangs that way now. Without force it has to find a wall there. */
        static boolean hang(HostEntity self, BlockFace face, String variant, boolean force) {
            return Boolean.TRUE.equals(self.act(id -> Live.core().entityHang(id, Places.number(face), variant, force)));
        }

        public static void setFacingDirection(HostEntity self, BlockFace face) {
            setFacingDirection(self, face, false);
        }
    }

    public static final class OfItemFrame {
        private static final String ITEM = "DATA_ITEM";

        private OfItemFrame() {}

        public static ItemStack getItem(HostEntity self) {
            Compound stored = (Compound) self.field(ITEM);
            return stored.isEmpty() ? Stacks.empty() : Stacks.fromForeign(stored);
        }

        public static void setItem(HostEntity self, ItemStack item) {
            setItem(self, item, true);
        }

        public static void setItem(HostEntity self, ItemStack item, boolean sound) {
            HostStack one = item == null ? Stacks.empty() : Stacks.unwrap(item).clone();
            if (!one.isEmpty()) {
                one.setAmount(1);
            }
            self.field(ITEM, FieldTable.stored(one));
        }

        public static boolean isVisible(HostEntity self) {
            return !self.isInvisible();
        }

        public static void setVisible(HostEntity self, boolean visible) {
            self.setInvisible(!visible);
        }
    }

    public static final class OfPainting {
        private static final String ART = "DATA_PAINTING_VARIANT_ID";

        private OfPainting() {}

        public static Art getArt(HostEntity self) {
            return self.field(ART) instanceof String name ? Registry.ART.get(NamespacedKey.fromString(name)) : null;
        }

        public static boolean setArt(HostEntity self, Art art) {
            return setArt(self, art, false);
        }

        public static boolean setArt(HostEntity self, Art art, boolean force) {
            return Hanging.hang(self, Hanging.getFacing(self), Registry.ART.getKey(art).toString(), force);
        }
    }

    public static final class OfArmorStand {
        private OfArmorStand() {}

        public static boolean isVisible(HostEntity self) {
            return !self.isInvisible();
        }

        public static void setVisible(HostEntity self, boolean visible) {
            self.setInvisible(!visible);
        }

        public static ItemStack getItem(HostLiving self, EquipmentSlot slot) {
            return self.getEquipment().getItem(slot);
        }

        public static void setItem(HostLiving self, EquipmentSlot slot, ItemStack item) {
            self.getEquipment().setItem(slot, item);
        }

        public static ItemStack getItemInHand(HostLiving self) {
            return getItem(self, EquipmentSlot.HAND);
        }

        public static void setItemInHand(HostLiving self, ItemStack item) {
            setItem(self, EquipmentSlot.HAND, item);
        }

        public static ItemStack getHelmet(HostLiving self) {
            return getItem(self, EquipmentSlot.HEAD);
        }

        public static void setHelmet(HostLiving self, ItemStack item) {
            setItem(self, EquipmentSlot.HEAD, item);
        }

        public static ItemStack getChestplate(HostLiving self) {
            return getItem(self, EquipmentSlot.CHEST);
        }

        public static void setChestplate(HostLiving self, ItemStack item) {
            setItem(self, EquipmentSlot.CHEST, item);
        }

        public static ItemStack getLeggings(HostLiving self) {
            return getItem(self, EquipmentSlot.LEGS);
        }

        public static void setLeggings(HostLiving self, ItemStack item) {
            setItem(self, EquipmentSlot.LEGS, item);
        }

        public static ItemStack getBoots(HostLiving self) {
            return getItem(self, EquipmentSlot.FEET);
        }

        public static void setBoots(HostLiving self, ItemStack item) {
            setItem(self, EquipmentSlot.FEET, item);
        }

        /** Bits by the numbers that slots have there. Each slot can be shut for use, for taking and for putting. */
        private static final String LOCKS = "DisabledSlots";
        private static final Map<EquipmentSlot, Integer> LOCKED = Map.of(EquipmentSlot.HAND, 1, EquipmentSlot.FEET, 1 << 1,
                EquipmentSlot.LEGS, 1 << 2, EquipmentSlot.CHEST, 1 << 3, EquipmentSlot.HEAD, 1 << 4,
                EquipmentSlot.OFF_HAND, 1 << 5);
        private static final int EVERY_WAY = 0x10101;

        private static int locks(HostEntity self) {
            return self.field(LOCKS) instanceof Number bits ? bits.intValue() : 0;
        }

        private static int bits(EquipmentSlot... slots) {
            int bits = 0;
            for (EquipmentSlot slot : slots) {
                bits |= LOCKED.getOrDefault(slot, 0) * EVERY_WAY;
            }
            return bits;
        }

        public static Set<EquipmentSlot> getDisabledSlots(HostEntity self) {
            Set<EquipmentSlot> locked = EnumSet.noneOf(EquipmentSlot.class);
            int locks = locks(self);
            LOCKED.forEach((slot, bit) -> {
                if ((locks & bit) != 0) {
                    locked.add(slot);
                }
            });
            return locked;
        }

        public static void setDisabledSlots(HostEntity self, EquipmentSlot... slots) {
            self.field(LOCKS, bits(slots));
        }

        public static void addDisabledSlots(HostEntity self, EquipmentSlot... slots) {
            self.field(LOCKS, locks(self) | bits(slots));
        }

        public static void removeDisabledSlots(HostEntity self, EquipmentSlot... slots) {
            self.field(LOCKS, locks(self) & ~bits(slots));
        }

        public static boolean isSlotDisabled(HostEntity self, EquipmentSlot slot) {
            return (locks(self) & LOCKED.getOrDefault(slot, 0)) != 0;
        }

        private static int lock(EquipmentSlot slot, ArmorStand.LockType type) {
            return LOCKED.getOrDefault(slot, 0) << type.ordinal() * Byte.SIZE;
        }

        public static void addEquipmentLock(HostEntity self, EquipmentSlot slot, ArmorStand.LockType type) {
            self.field(LOCKS, locks(self) | lock(slot, type));
        }

        public static void removeEquipmentLock(HostEntity self, EquipmentSlot slot, ArmorStand.LockType type) {
            self.field(LOCKS, locks(self) & ~lock(slot, type));
        }

        public static boolean hasEquipmentLock(HostEntity self, EquipmentSlot slot, ArmorStand.LockType type) {
            return (locks(self) & lock(slot, type)) != 0;
        }

        private static final String MOVES = "Paper.CanMove";
        private static final String TICKS = "Paper.CanTickOverride";

        private static boolean may(HostEntity self, String what) {
            return !(self.field(what) instanceof Number may) || may.intValue() != 0;
        }

        public static boolean canMove(HostEntity self) {
            return may(self, MOVES);
        }

        public static void setCanMove(HostEntity self, boolean may) {
            self.field(MOVES, Nbt.flag(may));
        }

        public static boolean canTick(HostEntity self) {
            return may(self, TICKS);
        }

        public static void setCanTick(HostEntity self, boolean may) {
            self.field(TICKS, Nbt.flag(may));
        }

        public static EulerAngle getHeadPose(HostEntity self) {
            return pose(self, "HEAD");
        }

        public static void setHeadPose(HostEntity self, EulerAngle pose) {
            pose(self, "HEAD", pose);
        }

        public static EulerAngle getBodyPose(HostEntity self) {
            return pose(self, "BODY");
        }

        public static void setBodyPose(HostEntity self, EulerAngle pose) {
            pose(self, "BODY", pose);
        }

        public static EulerAngle getLeftArmPose(HostEntity self) {
            return pose(self, "LEFT_ARM");
        }

        public static void setLeftArmPose(HostEntity self, EulerAngle pose) {
            pose(self, "LEFT_ARM", pose);
        }

        public static EulerAngle getRightArmPose(HostEntity self) {
            return pose(self, "RIGHT_ARM");
        }

        public static void setRightArmPose(HostEntity self, EulerAngle pose) {
            pose(self, "RIGHT_ARM", pose);
        }

        public static EulerAngle getLeftLegPose(HostEntity self) {
            return pose(self, "LEFT_LEG");
        }

        public static void setLeftLegPose(HostEntity self, EulerAngle pose) {
            pose(self, "LEFT_LEG", pose);
        }

        public static EulerAngle getRightLegPose(HostEntity self) {
            return pose(self, "RIGHT_LEG");
        }

        public static void setRightLegPose(HostEntity self, EulerAngle pose) {
            pose(self, "RIGHT_LEG", pose);
        }

        public static Rotations getHeadRotations(HostEntity self) {
            return turned(self, "HEAD");
        }

        public static void setHeadRotations(HostEntity self, Rotations turned) {
            turned(self, "HEAD", turned);
        }

        public static Rotations getBodyRotations(HostEntity self) {
            return turned(self, "BODY");
        }

        public static void setBodyRotations(HostEntity self, Rotations turned) {
            turned(self, "BODY", turned);
        }

        public static Rotations getLeftArmRotations(HostEntity self) {
            return turned(self, "LEFT_ARM");
        }

        public static void setLeftArmRotations(HostEntity self, Rotations turned) {
            turned(self, "LEFT_ARM", turned);
        }

        public static Rotations getRightArmRotations(HostEntity self) {
            return turned(self, "RIGHT_ARM");
        }

        public static void setRightArmRotations(HostEntity self, Rotations turned) {
            turned(self, "RIGHT_ARM", turned);
        }

        public static Rotations getLeftLegRotations(HostEntity self) {
            return turned(self, "LEFT_LEG");
        }

        public static void setLeftLegRotations(HostEntity self, Rotations turned) {
            turned(self, "LEFT_LEG", turned);
        }

        public static Rotations getRightLegRotations(HostEntity self) {
            return turned(self, "RIGHT_LEG");
        }

        public static void setRightLegRotations(HostEntity self, Rotations turned) {
            turned(self, "RIGHT_LEG", turned);
        }

        /** The same in degrees. */
        private static Rotations turned(HostEntity self, String part) {
            EulerAngle pose = pose(self, part);
            return Rotations.ofDegrees(Math.toDegrees(pose.getX()), Math.toDegrees(pose.getY()), Math.toDegrees(pose.getZ()));
        }

        private static void turned(HostEntity self, String part, Rotations turned) {
            self.field("DATA_" + part + "_POSE", List.of((float) turned.x(), (float) turned.y(), (float) turned.z()));
        }

        /** The core counts in degrees, the API in radians. */
        private static EulerAngle pose(HostEntity self, String part) {
            var angles = Nbt.elements(self.field("DATA_" + part + "_POSE"));
            return angles == null || angles.size() < 3 ? EulerAngle.ZERO
                    : new EulerAngle(Math.toRadians(((Number) angles.get(0)).doubleValue()),
                            Math.toRadians(((Number) angles.get(1)).doubleValue()),
                            Math.toRadians(((Number) angles.get(2)).doubleValue()));
        }

        private static void pose(HostEntity self, String part, EulerAngle pose) {
            self.field("DATA_" + part + "_POSE", List.of((float) Math.toDegrees(pose.getX()),
                    (float) Math.toDegrees(pose.getY()), (float) Math.toDegrees(pose.getZ())));
        }
    }

    public static final class OfLightning {
        private static final String CAUSE = "cause";

        private OfLightning() {}

        public static Entity getCausingEntity(HostEntity self) {
            UUID cause = FieldTable.uuid(self.field(CAUSE));
            return cause == null ? null : Live.entities().byUuid(cause);
        }

        public static Player getCausingPlayer(HostEntity self) {
            return getCausingEntity(self) instanceof Player player ? player : null;
        }

        public static void setCausingPlayer(HostEntity self, Player player) {
            self.field(CAUSE, FieldTable.stored(player == null ? null : player.getUniqueId()));
        }

        public static LightningStrike.Spigot spigot(HostEntity self) {
            return new LightningStrike.Spigot();
        }
    }

    public static final class OfTnt {
        private OfTnt() {}

        public static Entity getSource(HostEntity self) {
            UUID owner = FieldTable.uuid(self.field("owner"));
            return owner == null ? null : Live.entities().byUuid(owner);
        }

        public static void setSource(HostEntity self, Entity source) {
            self.field("owner", FieldTable.stored(source == null ? null : source.getUniqueId()));
        }
    }

    public static final class OfCrystal {
        private static final String BEAM = "DATA_BEAM_TARGET";

        private OfCrystal() {}

        public static Location getBeamTarget(HostEntity self) {
            var at = Nbt.elements(self.field(BEAM));
            return at == null || at.size() < 3 ? null : new Location(self.getWorld(),
                    ((Number) at.get(0)).intValue(), ((Number) at.get(1)).intValue(), ((Number) at.get(2)).intValue());
        }

        public static void setBeamTarget(HostEntity self, Location at) {
            self.field(BEAM, at == null ? Compound.EMPTY : Locations.stored(at).get("pos"));
        }
    }

    public static final class OfEye {
        private static final String TARGET = "target_location";

        private OfEye() {}

        public static Location getTargetLocation(HostEntity self) {
            var at = Nbt.elements(self.field(TARGET));
            return at == null || at.size() < 3 ? null : new Location(self.getWorld(),
                    ((Number) at.get(0)).doubleValue(), ((Number) at.get(1)).doubleValue(), ((Number) at.get(2)).doubleValue());
        }

        public static void setTargetLocation(HostEntity self, Location at) {
            setTargetLocation(self, at, true);
        }

        public static void setTargetLocation(HostEntity self, Location at, boolean fresh) {
            self.field(TARGET, Compound.builder().put("Pos", List.of(at.getX(), at.getY(), at.getZ())).put("fresh", Nbt.flag(fresh)).build());
        }
    }

    /** Each kind of wood is an entity type of its own today. */
    @SuppressWarnings("deprecation")
    public static final class OfBoat {
        private OfBoat() {}

        public static Material getBoatMaterial(HostEntity self) {
            return Material.getMaterial(self.getType().name());
        }

        public static TreeSpecies getWoodType(HostEntity self) {
            return switch (self.getType().name().split("_")[0]) {
                case "SPRUCE" -> TreeSpecies.REDWOOD;
                case "BIRCH" -> TreeSpecies.BIRCH;
                case "JUNGLE" -> TreeSpecies.JUNGLE;
                case "ACACIA" -> TreeSpecies.ACACIA;
                case "DARK" -> TreeSpecies.DARK_OAK;
                default -> TreeSpecies.GENERIC;
            };
        }

        public static void setWoodType(HostEntity self, TreeSpecies wood) {
            throw new UnsupportedOperationException("a boat cannot change its wood, spawn another one");
        }
    }

    public static final class OfFallingBlock {
        private OfFallingBlock() {}

        public static Material getMaterial(HostEntity self) {
            BlockData block = ((FallingBlock) self).getBlockData();
            return block == null ? Material.AIR : block.getMaterial();
        }
    }

    public static final class OfMinecart {
        private OfMinecart() {}

        public static Material getMinecartMaterial(HostEntity self) {
            return Material.getMaterial(self.getType().name());
        }
    }
}
