package gopher.value.registry;

import gopher.boot.registry.Element;
import gopher.value.Values;
import gopher.value.block.BlockForms;
import gopher.value.block.BlockKind;
import gopher.value.block.StateTable;
import gopher.value.block.StateTable.Flag;
import gopher.value.data.Elements;
import gopher.value.data.EnumForms;
import java.util.Collection;
import java.util.List;
import java.util.Set;
import java.util.function.Consumer;
import org.bukkit.Instrument;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.block.BlockType;
import org.bukkit.block.data.BlockData;
import org.bukkit.inventory.ItemType;

/** Block types, whose answers Material hands on. */
@SuppressWarnings({"deprecation", "removal"})
public final class BlockTypeTraits {
    private static final Set<String> AIR = Set.of("minecraft:air", "minecraft:cave_air", "minecraft:void_air");
    /** Solid to the touch, but nothing stops at them. */
    private static final Set<String> PASSABLE = Set.of("minecraft:cobweb", "minecraft:bamboo_sapling");

    private BlockTypeTraits() {}

    private static BlockKind kind(Object self) {
        return Values.current().blocks().byId(Element.of(self).id());
    }

    private static StateTable states() {
        return Values.current().blocks().states();
    }

    private static boolean has(Object self, Flag flag) {
        return states().has(kind(self).defaultState(), flag);
    }

    public static BlockType.Typed<?> typed(Object self) {
        return (BlockType.Typed<?>) self;
    }

    public static BlockType.Typed<?> typed(Object self, Class<? extends BlockData> type) {
        if (!type.isAssignableFrom(getBlockDataClass(self))) {
            throw new IllegalArgumentException(kind(self) + " has " + getBlockDataClass(self).getSimpleName()
                    + " and not " + type.getSimpleName());
        }
        return (BlockType.Typed<?>) self;
    }

    public static boolean hasItemType(Object self) {
        return kind(self).traits().item() != null || kind(self).name().equals("minecraft:air");
    }

    public static ItemType getItemType(Object self) {
        String item = kind(self).name().equals("minecraft:air") ? "minecraft:air" : kind(self).traits().item();
        if (item == null) {
            throw new IllegalStateException(kind(self) + " has no item");
        }
        return Elements.require(ItemType.class, item);
    }

    public static Class<? extends BlockData> getBlockDataClass(Object self) {
        return kind(self).dataType();
    }

    public static BlockData createBlockData(Object self) {
        return BlockForms.of(kind(self).defaultState());
    }

    public static BlockData createBlockData(Object self, Consumer<BlockData> change) {
        BlockData data = createBlockData(self);
        if (change != null) {
            change.accept(data);
        }
        return data;
    }

    public static BlockData createBlockData(Object self, String properties) {
        return properties == null || properties.isEmpty() ? createBlockData(self)
                : BlockForms.parse(kind(self).name() + properties);
    }

    public static Collection<BlockData> createBlockDataStates(Object self) {
        return List.copyOf(BlockForms.all(kind(self)));
    }

    public static boolean isSolid(Object self) {
        return has(self, Flag.SOLID) && !PASSABLE.contains(kind(self).name());
    }

    public static boolean isFlammable(Object self) {
        return has(self, Flag.IGNITED_BY_LAVA);
    }

    public static boolean isBurnable(Object self) {
        return kind(self).traits().burnable();
    }

    public static boolean isOccluding(Object self) {
        return has(self, Flag.REDSTONE_CONDUCTOR);
    }

    public static boolean hasGravity(Object self) {
        return kind(self).traits().falls();
    }

    public static boolean isInteractable(Object self) {
        return kind(self).traits().isInteractive();
    }

    public static float getHardness(Object self) {
        return states().hardness(kind(self).defaultState());
    }

    public static float getBlastResistance(Object self) {
        return (float) kind(self).traits().blastResistance();
    }

    public static float getSlipperiness(Object self) {
        return (float) kind(self).traits().slipperiness();
    }

    public static boolean isAir(Object self) {
        return AIR.contains(kind(self).name());
    }

    public static boolean isEnabledByFeature(Object self, World world) {
        return true;
    }

    public static Material asMaterial(Object self) {
        return kind(self).material();
    }

    public static String getTranslationKey(Object self) {
        return kind(self).traits().translationKey();
    }

    public static String translationKey(Object self) {
        return kind(self).traits().translationKey();
    }

    public static boolean hasCollision(Object self) {
        return kind(self).traits().collides();
    }

    /** The instrument of a note block on top of this block. */
    public static Instrument getInstrument(Object self) {
        int instrument = states().instrument(kind(self).defaultState());
        List<String> names = Values.current().constants("NoteBlockInstrument");
        return names.isEmpty() ? Instrument.PIANO : EnumForms.find(Instrument.class, names.get(instrument));
    }
}
