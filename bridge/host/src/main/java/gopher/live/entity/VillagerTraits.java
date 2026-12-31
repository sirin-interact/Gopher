package gopher.live.entity;

import gopher.value.nbt.Compound;
import org.bukkit.Keyed;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.entity.Villager;

/** Home, trade and rank of a villager are one value of the core. */
public final class VillagerTraits {
    private static final Compound NEWCOMER = Compound.builder().put("type", "minecraft:plains")
            .put("profession", "minecraft:none").put("level", 1).build();
    private static final String DATA = "DATA_VILLAGER_DATA";

    private VillagerTraits() {}

    private static Compound data(HostEntity self) {
        Compound data = (Compound) self.field(DATA);
        return data.isEmpty() ? NEWCOMER : data;
    }

    private static void change(HostEntity self, String key, Object value) {
        self.field(DATA, data(self).with(key, value));
    }

    private static <T extends Keyed> T entry(HostEntity self, String key, Registry<T> registry) {
        return registry.get(NamespacedKey.fromString(data(self).string(key)));
    }

    public static final class OfVillager {
        private static final int BEST = 5;

        private OfVillager() {}

        public static Villager.Profession getProfession(HostEntity self) {
            return entry(self, "profession", Registry.VILLAGER_PROFESSION);
        }

        public static void setProfession(HostEntity self, Villager.Profession profession) {
            change(self, "profession", profession.getKey().toString());
        }

        public static Villager.Type getVillagerType(HostEntity self) {
            return entry(self, "type", Registry.VILLAGER_TYPE);
        }

        public static void setVillagerType(HostEntity self, Villager.Type type) {
            change(self, "type", type.getKey().toString());
        }

        public static int getVillagerLevel(HostEntity self) {
            return data(self).integer("level", 1);
        }

        public static void setVillagerLevel(HostEntity self, int level) {
            if (level < 1 || level > BEST) {
                throw new IllegalArgumentException("a villager cannot have the level " + level);
            }
            change(self, "level", level);
        }

        public static boolean increaseLevel(HostEntity self, int amount) {
            int before = getVillagerLevel(self);
            int after = Math.min(BEST, before + amount);
            if (amount <= 0 || after == before) {
                return false;
            }
            setVillagerLevel(self, after);
            return true;
        }
    }

    public static final class OfZombie {
        private OfZombie() {}

        public static Villager.Profession getVillagerProfession(HostEntity self) {
            return entry(self, "profession", Registry.VILLAGER_PROFESSION);
        }

        public static void setVillagerProfession(HostEntity self, Villager.Profession profession) {
            change(self, "profession", profession.getKey().toString());
        }

        public static Villager.Type getVillagerType(HostEntity self) {
            return entry(self, "type", Registry.VILLAGER_TYPE);
        }

        public static void setVillagerType(HostEntity self, Villager.Type type) {
            change(self, "type", type.getKey().toString());
        }

        public static boolean isConverting(HostEntity self) {
            return self.flag("DATA_CONVERTING_ID", false);
        }
    }
}
