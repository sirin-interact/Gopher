package gopher.value.meta;

import gopher.value.data.EnumForms;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import org.bukkit.DyeColor;
import org.bukkit.entity.EntitySnapshot;
import org.bukkit.entity.EntityType;

/** Items that make a creature when they are used. */
@SuppressWarnings("deprecation")
public final class CreatureMetas {
    private CreatureMetas() {}

    private static <E extends Enum<E>> E find(Class<E> type, HostMeta meta, String component, E absent) {
        return meta.has(component) ? EnumForms.find(type, meta.get(component)) : absent;
    }

    private static void write(HostMeta meta, String component, Enum<?> value) {
        meta.set(component, value == null ? null : EnumForms.stored(value));
    }

    public static final class Axolotl {
        private static final String VARIANT = "axolotl/variant";

        private Axolotl() {}

        public static boolean hasVariant(HostMeta self) {
            return self.has(VARIANT);
        }

        public static org.bukkit.entity.Axolotl.Variant getVariant(HostMeta self) {
            return find(org.bukkit.entity.Axolotl.Variant.class, self, VARIANT, org.bukkit.entity.Axolotl.Variant.LUCY);
        }

        public static void setVariant(HostMeta self, org.bukkit.entity.Axolotl.Variant variant) {
            write(self, VARIANT, variant);
        }
    }

    public static final class TropicalFish {
        private static final String PATTERN = "tropical_fish/pattern";
        private static final String BODY = "tropical_fish/base_color";
        private static final String MARKING = "tropical_fish/pattern_color";

        private TropicalFish() {}

        public static DyeColor getPatternColor(HostMeta self) {
            return find(DyeColor.class, self, MARKING, DyeColor.WHITE);
        }

        public static void setPatternColor(HostMeta self, DyeColor color) {
            write(self, MARKING, color);
        }

        public static DyeColor getBodyColor(HostMeta self) {
            return find(DyeColor.class, self, BODY, DyeColor.WHITE);
        }

        public static void setBodyColor(HostMeta self, DyeColor color) {
            write(self, BODY, color);
        }

        public static org.bukkit.entity.TropicalFish.Pattern getPattern(HostMeta self) {
            return find(org.bukkit.entity.TropicalFish.Pattern.class, self, PATTERN,
                    org.bukkit.entity.TropicalFish.Pattern.KOB);
        }

        public static void setPattern(HostMeta self, org.bukkit.entity.TropicalFish.Pattern pattern) {
            write(self, PATTERN, pattern);
        }

        public static boolean hasPattern(HostMeta self) {
            return self.has(PATTERN);
        }

        public static boolean hasBodyColor(HostMeta self) {
            return self.has(BODY);
        }

        public static boolean hasPatternColor(HostMeta self) {
            return self.has(MARKING);
        }

        public static boolean hasVariant(HostMeta self) {
            return hasPattern(self) || hasBodyColor(self) || hasPatternColor(self);
        }
    }

    public static final class SpawnEgg {
        private static final String DATA = "entity_data";

        private SpawnEgg() {}

        /** What the egg says about its entity, else the entity of this type of egg. */
        public static EntityType getSpawnedType(HostMeta self) {
            EntityType custom = getCustomSpawnedType(self);
            return custom != null || self.kind().entity() == null ? custom
                    : HostMeta.element(EntityType.class, self.kind().entity());
        }

        public static void setSpawnedType(HostMeta self, EntityType type) {
            setCustomSpawnedType(self, type);
        }

        public static EntityType getCustomSpawnedType(HostMeta self) {
            return HostMeta.element(EntityType.class, self.base(DATA).get("id"));
        }

        public static void setCustomSpawnedType(HostMeta self, EntityType type) {
            self.set(DATA, type == null ? null : self.base(DATA).with("id", type.getKey().toString()));
        }

        public static EntitySnapshot getSpawnedEntity(HostMeta self) {
            return self.has(DATA) ? EntitySnapshots.current().toJava(self.base(DATA)) : null;
        }

        public static void setSpawnedEntity(HostMeta self, EntitySnapshot snapshot) {
            Compound data = EntitySnapshots.current().stored(snapshot);
            self.set(DATA, data);
        }
    }

    public static final class ArmorStand {
        private static final String DATA = "entity_data";

        private ArmorStand() {}

        private static boolean flag(HostMeta meta, String name) {
            return meta.base(DATA).flag(name, false);
        }

        private static void flag(HostMeta meta, String name, boolean value) {
            Compound entity = meta.base(DATA).with("id", "minecraft:armor_stand");
            Compound changed = value ? entity.with(name, Nbt.flag(true)) : entity.without(name);
            meta.set(DATA, changed.size() == 1 ? null : changed);
        }

        public static boolean hasNoBasePlate(HostMeta self) {
            return flag(self, "NoBasePlate");
        }

        public static void setNoBasePlate(HostMeta self, boolean missing) {
            flag(self, "NoBasePlate", missing);
        }

        public static boolean isInvisible(HostMeta self) {
            return flag(self, "Invisible");
        }

        public static void setInvisible(HostMeta self, boolean invisible) {
            flag(self, "Invisible", invisible);
        }

        public static boolean isMarker(HostMeta self) {
            return flag(self, "Marker");
        }

        public static void setMarker(HostMeta self, boolean marker) {
            flag(self, "Marker", marker);
        }

        public static boolean isSmall(HostMeta self) {
            return flag(self, "Small");
        }

        public static void setSmall(HostMeta self, boolean small) {
            flag(self, "Small", small);
        }

        public static boolean shouldShowArms(HostMeta self) {
            return flag(self, "ShowArms");
        }

        public static void setShowArms(HostMeta self, boolean shown) {
            flag(self, "ShowArms", shown);
        }
    }
}
