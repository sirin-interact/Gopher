package gopher.live.world.state;

import com.destroystokyo.paper.profile.PlayerProfile;
import gopher.value.data.Locations;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import gopher.value.meta.Metas;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.text.Texts;
import io.papermc.paper.datacomponent.DataComponentTypes;
import io.papermc.paper.datacomponent.item.ResolvableProfile;
import java.lang.reflect.Field;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.UUID;
import java.util.function.Consumer;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.DyeColor;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.OfflinePlayer;
import org.bukkit.SkullType;
import org.bukkit.block.BlockFace;
import org.bukkit.block.Sign;
import org.bukkit.block.banner.Pattern;
import org.bukkit.block.data.BlockData;
import org.bukkit.block.data.Directional;
import org.bukkit.block.data.Rotatable;
import org.bukkit.block.sign.Side;
import org.bukkit.block.sign.SignSide;
import org.bukkit.entity.Player;
import org.bukkit.inventory.meta.BannerMeta;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.SkullMeta;
import org.bukkit.util.Vector;

/** Signs, heads, banners and other blocks that carry something. */
public final class TileTraits {
    private TileTraits() {}

    /** The same block in another kind that is written in its name, such as a colour. */
    private static void rename(HostBlockState self, Material to) {
        BlockData fresh = to.createBlockData();
        self.getBlockData().copyTo(fresh);
        self.setBlockData(fresh);
    }

    private static Material named(String name) {
        Material material = Material.getMaterial(name);
        if (material == null) {
            throw new IllegalArgumentException("there is no block " + name);
        }
        return material;
    }

    private static DyeColor colorOf(Material material) {
        for (DyeColor color : DyeColor.values()) {
            if (material.name().startsWith(color.name() + "_")) {
                return color;
            }
        }
        return null;
    }

    private static void color(HostBlockState self, DyeColor color) {
        DyeColor now = colorOf(self.getType());
        String name = self.getType().name();
        rename(self, named(color.name() + "_" + (now == null ? name : name.substring(now.name().length() + 1))));
    }

    public static final class Colored {
        private Colored() {}

        public static DyeColor getColor(HostBlockState self) {
            return colorOf(self.getType());
        }

        public static void setColor(HostBlockState self, DyeColor color) {
            color(self, color);
        }
    }

    public static final class Named {
        private static final String NAME = "CustomName";

        private Named() {}

        public static Component customName(HostBlockState self) {
            Object name = self.field(NAME);
            return name instanceof Compound none && none.isEmpty() ? null : Texts.fromNbt(name);
        }

        public static void customName(HostBlockState self, Component name) {
            self.field(NAME, name == null ? Compound.EMPTY : Texts.toNbt(name));
        }

        public static String getCustomName(HostBlockState self) {
            Component name = customName(self);
            return name == null ? null : Texts.toLegacy(name);
        }

        public static void setCustomName(HostBlockState self, String name) {
            customName(self, name == null ? null : Texts.fromLegacy(name));
        }
    }

    public static final class OfSign {
        private static final String EDITOR = "allowed_editor";

        private OfSign() {}

        public static SignSide getSide(HostBlockState self, Side side) {
            return new Text(self, side == Side.FRONT ? "front_text" : "back_text");
        }

        public static Side getInteractableSideFor(HostBlockState self, double x, double z) {
            Location at = self.getLocation();
            BlockData data = self.getBlockData();
            BlockFace facing = data instanceof Rotatable turned ? turned.getRotation()
                    : data instanceof Directional wall ? wall.getFacing() : BlockFace.SOUTH;
            Vector towards = new Vector(x - at.getX() - 0.5, 0, z - at.getZ() - 0.5);
            return towards.dot(facing.getDirection()) >= 0 ? Side.FRONT : Side.BACK;
        }

        public static SignSide getTargetSide(HostBlockState self, Player player) {
            Location at = player.getLocation();
            return getSide(self, getInteractableSideFor(self, at.getX(), at.getZ()));
        }

        public static UUID getAllowedEditorUniqueId(HostBlockState self) {
            return self.field(EDITOR) instanceof String id ? UUID.fromString(id) : null;
        }

        public static void setAllowedEditorUniqueId(HostBlockState self, UUID editor) {
            self.field(EDITOR, editor == null ? Compound.EMPTY : editor.toString());
        }

        public static Player getAllowedEditor(HostBlockState self) {
            UUID editor = getAllowedEditorUniqueId(self);
            return editor == null ? null : Bukkit.getPlayer(editor);
        }

        public static boolean isEditable(HostBlockState self) {
            return !((Sign) self).isWaxed();
        }

        public static void setEditable(HostBlockState self, boolean editable) {
            ((Sign) self).setWaxed(!editable);
        }

        // Up to 26.2 the front has methods of its own.

        public static List<Component> lines(HostBlockState self) {
            return getSide(self, Side.FRONT).lines();
        }

        public static Component line(HostBlockState self, int index) {
            return getSide(self, Side.FRONT).line(index);
        }

        public static void line(HostBlockState self, int index, Component line) {
            getSide(self, Side.FRONT).line(index, line);
        }

        @SuppressWarnings("deprecation")
        public static String[] getLines(HostBlockState self) {
            return getSide(self, Side.FRONT).getLines();
        }

        @SuppressWarnings("deprecation")
        public static String getLine(HostBlockState self, int index) {
            return getSide(self, Side.FRONT).getLine(index);
        }

        @SuppressWarnings("deprecation")
        public static void setLine(HostBlockState self, int index, String line) {
            getSide(self, Side.FRONT).setLine(index, line);
        }

        public static boolean isGlowingText(HostBlockState self) {
            return getSide(self, Side.FRONT).isGlowingText();
        }

        public static void setGlowingText(HostBlockState self, boolean glowing) {
            getSide(self, Side.FRONT).setGlowingText(glowing);
        }

        @SuppressWarnings("deprecation")
        public static DyeColor getColor(HostBlockState self) {
            return getSide(self, Side.FRONT).getColor();
        }

        @SuppressWarnings("deprecation")
        public static void setColor(HostBlockState self, DyeColor color) {
            getSide(self, Side.FRONT).setColor(color);
        }
    }

    /** One side of a sign. */
    public record Text(HostBlockState sign, String key) implements SignSide {
        private static final int LINES = 4;
        private static final String MESSAGES = "messages";

        private Compound stored() {
            return (Compound) sign.field(key);
        }

        @Override
        public List<Component> lines() {
            List<Component> lines = new ArrayList<>(LINES);
            List<Object> stored = stored().list(MESSAGES);
            for (int i = 0; i < LINES; i++) {
                lines.add(i < stored.size() ? Texts.fromNbt(stored.get(i)) : Component.empty());
            }
            return lines;
        }

        @Override
        public Component line(int index) {
            return lines().get(index);
        }

        @Override
        public void line(int index, Component line) {
            List<Component> lines = lines();
            lines.set(index, line == null ? Component.empty() : line);
            sign.field(key, stored().with(MESSAGES, lines.stream().map(Texts::toNbt).toList()));
        }

        @Override
        public String[] getLines() {
            return lines().stream().map(Texts::toLegacy).toArray(String[]::new);
        }

        @Override
        public String getLine(int index) {
            return Texts.toLegacy(line(index));
        }

        @Override
        public void setLine(int index, String line) {
            line(index, line == null ? null : Texts.fromPlainLegacy(line));
        }

        @Override
        public boolean isGlowingText() {
            return stored().flag("has_glowing_text", false);
        }

        @Override
        public void setGlowingText(boolean glowing) {
            sign.field(key, stored().with("has_glowing_text", Nbt.flag(glowing)));
        }

        @Override
        public DyeColor getColor() {
            String color = stored().string("color");
            return color == null ? DyeColor.BLACK : DyeColor.valueOf(color.toUpperCase(Locale.ROOT));
        }

        @Override
        public void setColor(DyeColor color) {
            sign.field(key, stored().with("color", color.name().toLowerCase(Locale.ROOT)));
        }
    }

    /** Lets the meta of an item read or write a value that the block keeps in the same form. */
    private static <M extends ItemMeta> void edit(HostBlockState self, Material item, Class<M> type, String component,
            String field, Consumer<M> change) {
        HostStack stack = stack(self, item, component, field);
        M meta = type.cast(stack.getItemMeta());
        change.accept(meta);
        stack.setItemMeta(meta);
        Object value = stack.component(component);
        self.field(field, value == null ? Compound.EMPTY : value);
    }

    private static HostStack stack(HostBlockState self, Material item, String component, String field) {
        HostStack stack = Stacks.of(item, 1);
        Object value = self.field(field);
        if (!(value instanceof Compound none && none.isEmpty())) {
            stack.component(component, value);
        }
        return stack;
    }

    public static final class OfSkull {
        private static final String COMPONENT = "minecraft:profile";
        static final String FIELD = "profile";
        private static final String SOUND = "note_block_sound";
        private static final String NAME = "custom_name";

        private OfSkull() {}

        /** Adds what a plugin has put into the field of the class. */
        static Compound withField(HostBlockState self, Compound inside) {
            try {
                Field field = self.getClass().getDeclaredField(FIELD);
                field.setAccessible(true);
                Object left = field.get(self);
                if (left == null) {
                    return inside;
                }
                field.set(self, null);
                return inside.with(FIELD, Metas.profile(left));
            } catch (ReflectiveOperationException e) {
                throw new IllegalStateException(e);
            }
        }

        private static SkullMeta meta(HostBlockState self) {
            return (SkullMeta) stack(self, Material.PLAYER_HEAD, COMPONENT, FIELD).getItemMeta();
        }

        private static void edit(HostBlockState self, Consumer<SkullMeta> change) {
            TileTraits.edit(self, Material.PLAYER_HEAD, SkullMeta.class, COMPONENT, FIELD, change);
        }

        public static ResolvableProfile getProfile(HostBlockState self) {
            return stack(self, Material.PLAYER_HEAD, COMPONENT, FIELD).getData(DataComponentTypes.PROFILE);
        }

        public static void setProfile(HostBlockState self, ResolvableProfile profile) {
            HostStack head = Stacks.of(Material.PLAYER_HEAD, 1);
            if (profile != null) {
                head.setData(DataComponentTypes.PROFILE, profile);
            }
            Object value = head.component(COMPONENT);
            self.field(FIELD, value == null ? Compound.EMPTY : value);
        }

        public static Component customName(HostBlockState self) {
            Object name = self.field(NAME);
            return name instanceof Compound none && none.isEmpty() ? null : Texts.fromNbt(name);
        }

        public static void customName(HostBlockState self, Component name) {
            self.field(NAME, name == null ? Compound.EMPTY : Texts.toNbt(name));
        }

        public static boolean hasOwner(HostBlockState self) {
            return meta(self).hasOwner();
        }

        @SuppressWarnings("deprecation")
        public static String getOwner(HostBlockState self) {
            return meta(self).getOwner();
        }

        @SuppressWarnings("deprecation")
        public static boolean setOwner(HostBlockState self, String name) {
            edit(self, meta -> meta.setOwner(name));
            return true;
        }

        public static OfflinePlayer getOwningPlayer(HostBlockState self) {
            return meta(self).getOwningPlayer();
        }

        public static void setOwningPlayer(HostBlockState self, OfflinePlayer player) {
            edit(self, meta -> meta.setOwningPlayer(player));
        }

        public static PlayerProfile getPlayerProfile(HostBlockState self) {
            return meta(self).getPlayerProfile();
        }

        public static void setPlayerProfile(HostBlockState self, PlayerProfile profile) {
            edit(self, meta -> meta.setPlayerProfile(profile));
        }

        public static org.bukkit.profile.PlayerProfile getOwnerProfile(HostBlockState self) {
            return getPlayerProfile(self);
        }

        public static void setOwnerProfile(HostBlockState self, org.bukkit.profile.PlayerProfile profile) {
            setPlayerProfile(self, (PlayerProfile) profile);
        }

        public static NamespacedKey getNoteBlockSound(HostBlockState self) {
            return self.field(SOUND) instanceof String sound ? NamespacedKey.fromString(sound) : null;
        }

        public static void setNoteBlockSound(HostBlockState self, NamespacedKey sound) {
            self.field(SOUND, sound == null ? Compound.EMPTY : sound.toString());
        }

        public static BlockFace getRotation(HostBlockState self) {
            BlockData data = self.getBlockData();
            return data instanceof Rotatable turned ? turned.getRotation()
                    : data instanceof Directional wall ? wall.getFacing() : BlockFace.SELF;
        }

        public static void setRotation(HostBlockState self, BlockFace face) {
            BlockData data = self.getBlockData();
            switch (data) {
                case Rotatable turned -> turned.setRotation(face);
                case Directional wall -> wall.setFacing(face);
                default -> { }
            }
            self.setBlockData(data);
        }

        @SuppressWarnings("deprecation")
        public static SkullType getSkullType(HostBlockState self) {
            return switch (self.getType()) {
                case SKELETON_SKULL, SKELETON_WALL_SKULL -> SkullType.SKELETON;
                case WITHER_SKELETON_SKULL, WITHER_SKELETON_WALL_SKULL -> SkullType.WITHER;
                case ZOMBIE_HEAD, ZOMBIE_WALL_HEAD -> SkullType.ZOMBIE;
                case PIGLIN_HEAD, PIGLIN_WALL_HEAD -> SkullType.PIGLIN;
                case CREEPER_HEAD, CREEPER_WALL_HEAD -> SkullType.CREEPER;
                case DRAGON_HEAD, DRAGON_WALL_HEAD -> SkullType.DRAGON;
                default -> SkullType.PLAYER;
            };
        }

        /** Each kind of head is a block of its own today. */
        @SuppressWarnings("deprecation")
        public static void setSkullType(HostBlockState self, SkullType type) {
            throw new UnsupportedOperationException("each kind of head is a block of its own, so change the block");
        }
    }

    public static final class OfBanner {
        private static final String COMPONENT = "minecraft:banner_patterns";
        private static final String FIELD = "patterns";

        private OfBanner() {}

        private static BannerMeta meta(HostBlockState self) {
            return (BannerMeta) stack(self, Material.WHITE_BANNER, COMPONENT, FIELD).getItemMeta();
        }

        private static void edit(HostBlockState self, Consumer<BannerMeta> change) {
            TileTraits.edit(self, Material.WHITE_BANNER, BannerMeta.class, COMPONENT, FIELD, change);
        }

        public static DyeColor getBaseColor(HostBlockState self) {
            return colorOf(self.getType());
        }

        public static void setBaseColor(HostBlockState self, DyeColor color) {
            color(self, color);
        }

        public static List<Pattern> getPatterns(HostBlockState self) {
            return meta(self).getPatterns();
        }

        public static void setPatterns(HostBlockState self, List<Pattern> patterns) {
            edit(self, meta -> meta.setPatterns(patterns));
        }

        public static void addPattern(HostBlockState self, Pattern pattern) {
            edit(self, meta -> meta.addPattern(pattern));
        }

        public static Pattern getPattern(HostBlockState self, int index) {
            return meta(self).getPattern(index);
        }

        public static Pattern removePattern(HostBlockState self, int index) {
            Pattern removed = getPattern(self, index);
            edit(self, meta -> meta.removePattern(index));
            return removed;
        }

        public static void setPattern(HostBlockState self, int index, Pattern pattern) {
            edit(self, meta -> meta.setPattern(index, pattern));
        }

        public static int numberOfPatterns(HostBlockState self) {
            return getPatterns(self).size();
        }
    }

    public static final class OfGateway {
        private static final String EXIT = "exit_portal";

        private OfGateway() {}

        public static Location getExitLocation(HostBlockState self) {
            List<Object> at = Nbt.elements(self.field(EXIT));
            return at == null || at.size() < 3 ? null : new Location(self.hasPlace() ? self.getWorld() : null,
                    ((Number) at.get(0)).intValue(), ((Number) at.get(1)).intValue(), ((Number) at.get(2)).intValue());
        }

        public static void setExitLocation(HostBlockState self, Location exit) {
            self.field(EXIT, exit == null ? Compound.EMPTY : Locations.stored(exit).get("pos"));
        }
    }
}
