package gopher.value.registry;

import gopher.boot.HostContext;
import gopher.boot.launch.ApiLoader;
import gopher.boot.pack.PackTables;
import gopher.boot.registry.Element;
import gopher.value.ApiSignatures;
import gopher.value.Values;
import gopher.value.block.BlockForms;
import gopher.value.component.ComponentShapes;
import gopher.value.data.Elements;
import gopher.value.data.EnumForms;
import io.papermc.paper.world.WorldClock;
import java.util.OptionalInt;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import org.bukkit.Sound;
import org.bukkit.attribute.Attribute;
import org.bukkit.block.data.BlockData;
import org.bukkit.damage.DamageEffect;
import org.bukkit.damage.DamageScaling;
import org.bukkit.damage.DeathMessageType;
import org.bukkit.generator.structure.StructureType;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.MenuType;

/** Everything else that plugins ask entries of registries for. */
public final class ElementKinds {
    private ElementKinds() {}

    public static void install(HostContext context) {
        context.elementTraits("enchantment", EnchantmentTraits.class.getName());
        context.elementTraits("mob_effect", EffectTraits.class.getName());
        context.elementTraits("attribute", Attributes.class.getName());
        context.elementTraits("painting_variant", Paintings.class.getName());
        context.elementTraits("instrument", Instruments.class.getName());
        context.elementTraits("jukebox_song", Songs.class.getName());
        context.elementTraits("damage_type", DamageTypes.class.getName());
        context.elementTraits("banner_pattern", BannerPatterns.class.getName());
        context.elementTraits("trim_material", Trims.class.getName());
        context.elementTraits("trim_pattern", Trims.class.getName());
        context.elementTraits("game_event", GameEvents.class.getName());
        context.elementTraits("game_rule", GameRules.class.getName());
        context.elementTraits("sound_event", Sounds.class.getName());
        context.elementTraits("worldgen/structure", Structures.class.getName());
        context.elementTraits("data_component_type", ComponentTypes.class.getName());
        context.elementTraits("map_decoration_type", MapMarkers.class.getName());
        context.elementTraits("point_of_interest_type", PlacesOfInterest.class.getName());
        context.elementTraits("timeline", Timelines.class.getName());
        context.elementTraits("menu", MenuTypes.class.getName());
    }

    public static final class Attributes {
        private static final PackTables.Table TABLE = Definitions.table("attribute");

        private Attributes() {}

        public static double getDefaultValue(Object self) {
            int row = Definitions.row(TABLE, self);
            return row < 0 ? 0 : TABLE.doubles("default")[row];
        }

        public static Attribute.Sentiment getSentiment(Object self) {
            int row = Definitions.row(TABLE, self);
            return row < 0 ? Attribute.Sentiment.NEUTRAL
                    : EnumForms.find(Attribute.Sentiment.class, TABLE.strings("sentiment")[row]);
        }

        public static String translationKey(Object self) {
            return "attribute.name." + Element.of(self).key().getKey();
        }

        public static String getTranslationKey(Object self) {
            return translationKey(self);
        }
    }

    public static final class Paintings {
        private Paintings() {}

        public static int getBlockWidth(Object self) {
            return Definitions.integer(self, "width", 1);
        }

        public static int getBlockHeight(Object self) {
            return Definitions.integer(self, "height", 1);
        }

        public static Component title(Object self) {
            return Definitions.text(self, "title");
        }

        public static Component author(Object self) {
            return Definitions.text(self, "author");
        }

        public static Key assetId(Object self) {
            return Key.key(Definitions.string(self, "asset_id", "minecraft:kebab"));
        }
    }

    public static final class Instruments {
        private Instruments() {}

        public static float getDuration(Object self) {
            return Definitions.decimal(self, "use_duration");
        }

        public static float getRange(Object self) {
            return Definitions.decimal(self, "range");
        }

        public static Component description(Object self) {
            return Definitions.text(self, "description");
        }

        public static Sound getSound(Object self) {
            return Definitions.sound(self, "sound_event");
        }

        public static String translationKey(Object self) {
            return Definitions.translation(self, "description");
        }
    }

    public static final class Songs {
        private Songs() {}

        public static String getTranslationKey(Object self) {
            return Definitions.translation(self, "description");
        }

        public static Sound getSound(Object self) {
            return Definitions.sound(self, "sound_event");
        }

        public static Component getDescription(Object self) {
            return Definitions.text(self, "description");
        }

        public static float getLengthInSeconds(Object self) {
            return Definitions.decimal(self, "length_in_seconds");
        }

        public static int getComparatorOutput(Object self) {
            return Definitions.integer(self, "comparator_output", 0);
        }
    }

    public static final class DamageTypes {
        private DamageTypes() {}

        public static String getTranslationKey(Object self) {
            return Definitions.string(self, "message_id", "generic");
        }

        public static DamageScaling getDamageScaling(Object self) {
            String scaling = Definitions.string(self, "scaling", "when_caused_by_living_non_player");
            return EnumForms.find(DamageScaling.class, scaling);
        }

        public static DamageEffect getDamageEffect(Object self) {
            return switch (Definitions.string(self, "effects", "hurt")) {
                case "thorns" -> DamageEffect.THORNS;
                case "drowning" -> DamageEffect.DROWNING;
                case "burning" -> DamageEffect.BURNING;
                case "poking" -> DamageEffect.POKING;
                case "freezing" -> DamageEffect.FREEZING;
                default -> DamageEffect.HURT;
            };
        }

        public static DeathMessageType getDeathMessageType(Object self) {
            return EnumForms.find(DeathMessageType.class, Definitions.string(self, "death_message_type", "default"));
        }

        public static float getExhaustion(Object self) {
            return Definitions.decimal(self, "exhaustion");
        }
    }

    public static final class BannerPatterns {
        private BannerPatterns() {}

        public static String getIdentifier(Object self) {
            return PatternCodes.code(Element.of(self).key().getKey());
        }
    }

    public static final class Trims {
        private Trims() {}

        public static Component description(Object self) {
            return Definitions.text(self, "description");
        }

        public static String getTranslationKey(Object self) {
            return Definitions.translation(self, "description");
        }
    }

    public static final class GameEvents {
        private static final PackTables.Table TABLE = Definitions.table("game_event");

        private GameEvents() {}

        public static int getRange(Object self) {
            int row = Definitions.row(TABLE, self);
            return row < 0 ? 0 : TABLE.ints("radius")[row];
        }

        public static int getVibrationLevel(Object self) {
            int row = Definitions.row(TABLE, self);
            return row < 0 ? 0 : TABLE.ints("vibration_frequency")[row];
        }
    }

    public static final class GameRules {
        private static final PackTables.Table TABLE = Definitions.table("game_rule");

        private GameRules() {}

        public static String getName(Object self) {
            return Element.of(self).key().getKey();
        }

        private static boolean isBoolean(Object self) {
            int row = Definitions.row(TABLE, self);
            return row < 0 || TABLE.strings("type")[row].equals("boolean");
        }

        public static Class<?> getType(Object self) {
            return isBoolean(self) ? Boolean.class : Integer.class;
        }

        public static Object getDefaultValue(Object self) {
            int row = Definitions.row(TABLE, self);
            int value = row < 0 ? 0 : TABLE.ints("default")[row];
            return isBoolean(self) ? (Object) (value != 0) : (Object) value;
        }

        public static String translationKey(Object self) {
            return "gamerule." + Element.of(self).key().getNamespace() + '.' + Element.of(self).key().getKey();
        }
    }

    public static final class Sounds {
        private static final PackTables.Table TABLE = Definitions.table("sound_event");
        private static final double[] RANGES = TABLE.rows() == 0 ? new double[0] : TABLE.doubles("fixed_range");

        private Sounds() {}

        /** For a sound without a name of its own this is where the client finds it. */
        public static Key location(Object self) {
            String place = Definitions.string(self, "sound_id", null);
            return place == null ? Element.of(self).key() : Key.key(place);
        }

        public static Float getFixedRange(Object self) {
            if (Definitions.of(self).has("range")) {
                return Definitions.decimal(self, "range");
            }
            int row = Definitions.string(self, "sound_id", null) == null ? Definitions.row(TABLE, self) : -1;
            float range = row < 0 ? -1 : (float) RANGES[row];
            return range < 0 ? null : range;
        }
    }

    public static final class Structures {
        private Structures() {}

        public static StructureType getStructureType(Object self) {
            return Elements.find(StructureType.class, Definitions.string(self, "type", "minecraft:jigsaw"));
        }
    }

    public static final class MapMarkers {
        private MapMarkers() {}

        public static byte getValue(Object self) {
            return (byte) Element.of(self).id();
        }
    }

    public static final class PlacesOfInterest {
        private static final PackTables.Table TABLE = Definitions.table("poi_type");

        private PlacesOfInterest() {}

        public static boolean is(Object self, BlockData block) {
            int row = Definitions.row(TABLE, self);
            int state = BlockForms.stateOf(block);
            if (row >= 0) {
                int[] states = TABLE.ints("states");
                int[] offsets = TABLE.offsets("states");
                for (int i = offsets[row]; i < offsets[row + 1]; i++) {
                    if (states[i] == state) {
                        return true;
                    }
                }
            }
            return false;
        }

        public static boolean hasOccupants(Object self) {
            int row = Definitions.row(TABLE, self);
            return row >= 0 && TABLE.ints("max_tickets")[row] > 0;
        }
    }

    /** Declared in general types, because older versions of the API do not have these. */
    public static final class Timelines {
        private Timelines() {}

        public static Object clock(Object self) {
            return Elements.find(WorldClock.class, Definitions.string(self, "clock", "minecraft:overworld"));
        }

        public static OptionalInt periodTicks(Object self) {
            int period = Definitions.integer(self, "period_ticks", 0);
            return period == 0 ? OptionalInt.empty() : OptionalInt.of(period);
        }
    }

    public static final class MenuTypes {
        private MenuTypes() {}

        public static Class<?> getInventoryViewClass(Object self) {
            ApiLoader loader = Values.current().host().loader();
            String view = ApiSignatures.typeArguments(loader, MenuType.class.getName())
                    .getOrDefault(Element.of(self).key().getKey(), InventoryView.class.getName());
            return Values.current().host().synthesizer().load(view);
        }

        public static MenuType.Typed<?, ?> typed(Object self) {
            return (MenuType.Typed<?, ?>) self;
        }

        public static MenuType.Typed<?, ?> typed(Object self, Class<?> view) {
            if (!view.isAssignableFrom(getInventoryViewClass(self))) {
                throw new IllegalArgumentException(Element.of(self).key() + " does not open " + view.getSimpleName());
            }
            return (MenuType.Typed<?, ?>) self;
        }
    }

    public static final class ComponentTypes {
        private ComponentTypes() {}

        public static boolean isPersistent(Object self) {
            return !ComponentShapes.isTransient(Element.of(self).key().toString());
        }
    }
}
