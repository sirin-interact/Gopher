package gopher.live.world.state;

import gopher.value.Values;
import gopher.value.data.Locations;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.text.Texts;
import java.util.ArrayList;
import java.util.EnumMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import net.kyori.adventure.text.Component;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.block.DecoratedPot;
import org.bukkit.block.data.BlockData;
import org.bukkit.block.data.Directional;
import org.bukkit.block.data.Lightable;
import org.bukkit.block.structure.Mirror;
import org.bukkit.block.structure.StructureRotation;
import org.bukkit.block.structure.UsageMode;
import org.bukkit.entity.LivingEntity;
import org.bukkit.inventory.meta.BookMeta;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.util.BlockVector;
import org.bukkit.util.Vector;

/** What beacons, hives, pots and other special blocks remember. */
public final class StationTraits {
    private StationTraits() {}

    public static final class OfLectern {
        private static final String PAGE = "Page";

        private OfLectern() {}

        /** The numbers of pages begin at 0. */
        private static int last(HostBlockState self) {
            Compound book = (Compound) self.field("Book");
            return !book.isEmpty() && Stacks.fromForeign(book).view().getItemMeta() instanceof BookMeta pages ? Math.max(pages.getPageCount(), 1) - 1 : 0;
        }

        public static int getPage(HostBlockState self) {
            return self.integer(PAGE, 0);
        }

        public static void setPage(HostBlockState self, int page) {
            int nearest = Math.clamp(page, 0, last(self));
            boolean turns = nearest != getPage(self);
            self.field(PAGE, nearest);
            if (turns && !self.isSnapshot() && self.hasPlace()) {
                signal(self.getBlock());
            }
        }

        /** Whoever reads there turns a page, or a plugin writes the block. */
        static void signal(Block block) {
            RareStates.order(block, "page", Compound.EMPTY);
        }
    }

    public static final class OfBeacon {
        private static final String RANGE = "Paper.Range";
        private static final int TICKS_PER_SECOND = 20;

        private OfBeacon() {}

        public static int getTier(HostBlockState self) {
            return self.integer("Levels", 0);
        }

        /** As the game gives it, which lasts longer and gets stronger with the pyramid. */
        private static PotionEffect effect(HostBlockState self, String field, boolean strong) {
            PotionEffectType type = self.field(field) instanceof String name
                    ? Registry.EFFECT.get(NamespacedKey.fromString(name)) : null;
            int tier = getTier(self);
            return type == null || tier == 0 ? null
                    : new PotionEffect(type, (9 + tier * 2) * TICKS_PER_SECOND, strong ? 1 : 0, true, true);
        }

        public static PotionEffect getPrimaryEffect(HostBlockState self) {
            return effect(self, "primary_effect", self.field("primary_effect").equals(self.field("secondary_effect")));
        }

        public static PotionEffect getSecondaryEffect(HostBlockState self) {
            return self.field("primary_effect").equals(self.field("secondary_effect")) ? null
                    : effect(self, "secondary_effect", false);
        }

        private static void effect(HostBlockState self, String field, PotionEffectType type) {
            self.field(field, type == null ? Compound.EMPTY : type.getKey().toString());
        }

        public static void setPrimaryEffect(HostBlockState self, PotionEffectType type) {
            effect(self, "primary_effect", type);
        }

        public static void setSecondaryEffect(HostBlockState self, PotionEffectType type) {
            effect(self, "secondary_effect", type);
        }

        public static double getEffectRange(HostBlockState self) {
            return self.field(RANGE) instanceof Number own ? own.doubleValue() : getTier(self) * 10 + 10;
        }

        public static List<LivingEntity> getEntitiesInRange(HostBlockState self) {
            double range = getEffectRange(self);
            Location at = self.getLocation().add(0.5, 0.5, 0.5);
            return new ArrayList<>(self.getWorld().getNearbyEntitiesByType(LivingEntity.class, at, range,
                    self.getWorld().getMaxHeight(), range, being -> true));
        }
    }

    public static final class OfHive {
        private static final String BEES = "bees";
        private static final String FLOWER = "flower_pos";
        private static final int SMOKE = 5;

        private OfHive() {}

        public static int getEntityCount(HostBlockState self) {
            return Nbt.list(self.field(BEES)).size();
        }

        public static void clearEntities(HostBlockState self) {
            self.field(BEES, Compound.EMPTY);
        }

        public static Location getFlower(HostBlockState self) {
            return Locations.in(self.hasPlace() ? self.getWorld() : null, self.field(FLOWER));
        }

        public static void setFlower(HostBlockState self, Location flower) {
            self.field(FLOWER, Locations.position(flower));
        }

        /** The smoke of a campfire below calms the bees, as far as nothing is in its way. */
        public static boolean isSedated(HostBlockState self) {
            Block below = self.getBlock();
            for (int i = 0; i < SMOKE; i++) {
                below = below.getRelative(BlockFace.DOWN);
                BlockData data = below.getBlockData();
                if (data.getMaterial().name().endsWith("CAMPFIRE")) {
                    return data instanceof Lightable fire && fire.isLit();
                }
                if (data.getMaterial().isOccluding()) {
                    return false;
                }
            }
            return false;
        }
    }

    public static final class OfPot {
        private static final String SHERDS = "sherds";
        /** In the order in which pots are saved. */
        private static final List<DecoratedPot.Side> SIDES =
                List.of(DecoratedPot.Side.BACK, DecoratedPot.Side.LEFT, DecoratedPot.Side.RIGHT, DecoratedPot.Side.FRONT);

        /** Since 26.3 a pot has a stack for each side. */
        private static final int STACKS = 777;

        private OfPot() {}

        private static String nameOf(DecoratedPot.Side side) {
            return side.name().toLowerCase(Locale.ROOT);
        }

        public static Map<DecoratedPot.Side, Material> getSherds(HostBlockState self) {
            List<Object> saved = Nbt.list(self.field(SHERDS));
            Map<DecoratedPot.Side, Material> sherds = new EnumMap<>(DecoratedPot.Side.class);
            for (int i = 0; i < SIDES.size(); i++) {
                Object side = self.field(SHERDS) instanceof Compound sides ? sides.get(nameOf(SIDES.get(i)))
                        : i < saved.size() ? saved.get(i) : null;
                Object name = side instanceof Compound stack ? stack.string("id") : side;
                Material material = name == null ? null : Material.matchMaterial((String) name);
                sherds.put(SIDES.get(i), material == null ? Material.BRICK : material);
            }
            return sherds;
        }

        public static Material getSherd(HostBlockState self, DecoratedPot.Side side) {
            return getSherds(self).get(side);
        }

        public static void setSherd(HostBlockState self, DecoratedPot.Side side, Material sherd) {
            Map<DecoratedPot.Side, Material> sherds = getSherds(self);
            Material now = sherd == null ? Material.BRICK : sherd;
            if (now != Material.BRICK && !now.name().endsWith("_POTTERY_SHERD")) {
                throw new IllegalArgumentException(sherd + " is no sherd of a pot");
            }
            sherds.put(side, now);
            if (Values.current().protocol() < STACKS) {
                self.field(SHERDS, SIDES.stream().<Object>map(each -> sherds.get(each).getKey().toString()).toList());
                return;
            }
            Compound.Builder sides = Compound.builder();
            sherds.forEach((each, material) -> sides.put(nameOf(each), Compound.of("id", material.getKey().toString())));
            self.field(SHERDS, sides.build());
        }

        public static List<Material> getShards(HostBlockState self) {
            Map<DecoratedPot.Side, Material> sherds = getSherds(self);
            return SIDES.stream().map(sherds::get).toList();
        }
    }

    public static final class OfCrafter {
        private static final String DISABLED = "disabled_slots";
        private static final int SLOTS = 9;

        private OfCrafter() {}

        private static int check(int slot) {
            if (slot < 0 || slot >= SLOTS) {
                throw new IllegalArgumentException("a crafter has no slot " + slot);
            }
            return slot;
        }

        public static boolean isSlotDisabled(HostBlockState self, int slot) {
            check(slot);
            return Nbt.list(self.field(DISABLED)).stream().anyMatch(each -> ((Number) each).intValue() == slot);
        }

        public static void setSlotDisabled(HostBlockState self, int slot, boolean disabled) {
            check(slot);
            List<Integer> now = new ArrayList<>();
            for (int i = 0; i < SLOTS; i++) {
                if (i == slot ? disabled : isSlotDisabled(self, i)) {
                    now.add(i);
                }
            }
            self.field(DISABLED, now.stream().mapToInt(Integer::intValue).toArray());
        }
    }

    public static final class OfBookshelf {
        private static final int COLUMNS = 3;
        private static final double FIRST = 0.375;
        private static final double SECOND = 0.6875;

        private OfBookshelf() {}

        /** The slot at a place of the block, measured from its corner, or -1 for one that is not at the front. */
        public static int getSlot(HostBlockState self, Vector at) {
            BlockFace front = self.getBlockData() instanceof Directional turned ? turned.getFacing() : BlockFace.NORTH;
            double across = switch (front) {
                case NORTH -> 1 - at.getX();
                case SOUTH -> at.getX();
                case WEST -> at.getZ();
                case EAST -> 1 - at.getZ();
                default -> -1;
            };
            if (across < 0 || across > 1 || at.getY() < 0 || at.getY() > 1) {
                return -1;
            }
            int column = across < FIRST ? 0 : across < SECOND ? 1 : 2;
            return at.getY() >= 0.5 ? column : column + COLUMNS;
        }
    }

    public static final class OfCommands {
        private static final String NAME = "CustomName";
        private static final Component USUAL = Component.text("@");

        private OfCommands() {}

        /** Another command has not worked yet. */
        public static void setCommand(HostBlockState self, String command) {
            self.field("Command", command == null ? "" : command);
            self.field("SuccessCount", 0);
        }

        public static Component name(HostBlockState self) {
            return TileTraits.textOf(self, NAME, USUAL);
        }

        public static void name(HostBlockState self, Component name) {
            TileTraits.text(self, NAME, name);
        }

        public static String getName(HostBlockState self) {
            return Texts.toLegacy(name(self));
        }

        public static void setName(HostBlockState self, String name) {
            name(self, name == null ? null : Texts.fromLegacy(name));
        }
    }

    public static final class OfStructure {
        private OfStructure() {}

        private static <E extends Enum<E>> E named(HostBlockState self, String field, Class<E> type, E usual) {
            return self.field(field) instanceof String name ? Enum.valueOf(type, name.toUpperCase(Locale.ROOT)) : usual;
        }

        public static Mirror getMirror(HostBlockState self) {
            return named(self, "mirror", Mirror.class, Mirror.NONE);
        }

        public static void setMirror(HostBlockState self, Mirror mirror) {
            self.field("mirror", mirror.name());
        }

        public static StructureRotation getRotation(HostBlockState self) {
            return named(self, "rotation", StructureRotation.class, StructureRotation.NONE);
        }

        public static void setRotation(HostBlockState self, StructureRotation rotation) {
            self.field("rotation", rotation.name());
        }

        public static UsageMode getUsageMode(HostBlockState self) {
            return named(self, "mode", UsageMode.class, UsageMode.LOAD);
        }

        public static void setUsageMode(HostBlockState self, UsageMode mode) {
            self.field("mode", mode.name());
        }

        public static void setAuthor(HostBlockState self, LivingEntity author) {
            self.field("author", author.getName());
        }

        private static BlockVector vector(HostBlockState self, String field) {
            return new BlockVector(self.integer(field + 'X', 0), self.integer(field + 'Y', 0), self.integer(field + 'Z', 0));
        }

        private static void vector(HostBlockState self, String field, BlockVector to) {
            self.field(field + 'X', to.getBlockX());
            self.field(field + 'Y', to.getBlockY());
            self.field(field + 'Z', to.getBlockZ());
        }

        public static BlockVector getRelativePosition(HostBlockState self) {
            return vector(self, "pos");
        }

        public static void setRelativePosition(HostBlockState self, BlockVector to) {
            vector(self, "pos", to);
        }

        public static BlockVector getStructureSize(HostBlockState self) {
            return vector(self, "size");
        }

        public static void setStructureSize(HostBlockState self, BlockVector to) {
            vector(self, "size", to);
        }
    }

    public static final class OfTrial {
        private OfTrial() {}

        private static org.bukkit.block.data.type.TrialSpawner data(HostBlockState self) {
            return (org.bukkit.block.data.type.TrialSpawner) self.getBlockData();
        }

        public static boolean isOminous(HostBlockState self) {
            return data(self).isOminous();
        }

        public static void setOminous(HostBlockState self, boolean ominous) {
            org.bukkit.block.data.type.TrialSpawner data = data(self);
            data.setOminous(ominous);
            self.setBlockData(data);
        }
    }
}
