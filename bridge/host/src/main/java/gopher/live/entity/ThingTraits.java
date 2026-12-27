package gopher.live.entity;

import gopher.gen.OpException;
import gopher.live.FieldTable;
import gopher.live.Live;
import gopher.live.world.Places;
import gopher.value.data.Locations;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.util.List;
import java.util.UUID;
import org.bukkit.Art;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.TreeSpecies;
import org.bukkit.block.BlockFace;
import org.bukkit.entity.Entity;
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

    public static final class OfItem {
        private OfItem() {}

        /** Changes of the stack reach the entity, as plugins expect. */
        public static ItemStack getItemStack(HostEntity self) {
            try {
                return self.isGone() ? Stacks.empty() : Stacks.mirror(Live.core().entityItem(self.getEntityId()),
                        stack -> setItemStack(self, stack));
            } catch (OpException e) {
                Live.requireGone(e);
                return Stacks.empty();
            }
        }

        public static void setItemStack(HostEntity self, ItemStack stack) {
            self.field("ItemEntity.DATA_ITEM", FieldTable.stored(stack));
        }

        public static UUID getOwner(HostEntity self) {
            return FieldTable.uuid(self.field("Owner"));
        }

        public static void setOwner(HostEntity self, UUID owner) {
            self.field("Owner", FieldTable.stored(owner));
        }

        public static UUID getThrower(HostEntity self) {
            return FieldTable.uuid(self.field("Thrower"));
        }

        public static void setThrower(HostEntity self, UUID thrower) {
            self.field("Thrower", FieldTable.stored(thrower));
        }
    }

    public static final class Hanging {
        private static final String DIRECTION = "HangingEntity.DATA_DIRECTION";

        private Hanging() {}

        public static BlockFace getFacing(HostEntity self) {
            return self.field(DIRECTION) instanceof Number face ? Places.face(face.intValue()) : BlockFace.SELF;
        }

        public static BlockFace getAttachedFace(HostEntity self) {
            return getFacing(self).getOppositeFace();
        }

        public static boolean setFacingDirection(HostEntity self, BlockFace face, boolean force) {
            self.field(DIRECTION, Places.number(face));
            return true;
        }

        public static void setFacingDirection(HostEntity self, BlockFace face) {
            setFacingDirection(self, face, false);
        }
    }

    public static final class OfItemFrame {
        private static final String ITEM = "ItemFrame.DATA_ITEM";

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
        private static final String ART = "Painting.DATA_PAINTING_VARIANT_ID";

        private OfPainting() {}

        public static Art getArt(HostEntity self) {
            return self.field(ART) instanceof String name ? Registry.ART.get(NamespacedKey.fromString(name)) : null;
        }

        public static boolean setArt(HostEntity self, Art art) {
            return setArt(self, art, false);
        }

        public static boolean setArt(HostEntity self, Art art, boolean force) {
            self.field(ART, Registry.ART.getKey(art).toString());
            return true;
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

        public static boolean canMove(HostEntity self) {
            return !(self.field("Paper.CanMove") instanceof Number may) || may.intValue() != 0;
        }

        public static void setCanMove(HostEntity self, boolean may) {
            self.field("Paper.CanMove", Nbt.flag(may));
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

        /** The core counts in degrees, the API in radians. */
        private static EulerAngle pose(HostEntity self, String part) {
            var angles = Nbt.elements(self.field("ArmorStand.DATA_" + part + "_POSE"));
            return angles == null || angles.size() < 3 ? EulerAngle.ZERO
                    : new EulerAngle(Math.toRadians(((Number) angles.get(0)).doubleValue()),
                            Math.toRadians(((Number) angles.get(1)).doubleValue()),
                            Math.toRadians(((Number) angles.get(2)).doubleValue()));
        }

        private static void pose(HostEntity self, String part, EulerAngle pose) {
            self.field("ArmorStand.DATA_" + part + "_POSE", List.of((float) Math.toDegrees(pose.getX()),
                    (float) Math.toDegrees(pose.getY()), (float) Math.toDegrees(pose.getZ())));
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
        private static final String BEAM = "EndCrystal.DATA_BEAM_TARGET";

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

    public static final class OfMinecart {
        private OfMinecart() {}

        public static Material getMinecartMaterial(HostEntity self) {
            return Material.getMaterial(self.getType().name());
        }
    }
}
