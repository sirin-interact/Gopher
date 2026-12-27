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

    private VillagerTraits() {}

    private static Compound data(HostEntity self, String field) {
        Compound data = (Compound) self.field(field);
        return data.isEmpty() ? NEWCOMER : data;
    }

    private static void change(HostEntity self, String field, String key, Object value) {
        self.field(field, data(self, field).with(key, value));
    }

    private static <T extends Keyed> T entry(HostEntity self, String field, String key, Registry<T> registry) {
        return registry.get(NamespacedKey.fromString(data(self, field).string(key)));
    }

    public static final class OfVillager {
        private static final String DATA = "Villager.DATA_VILLAGER_DATA";
        private static final int BEST = 5;

        private OfVillager() {}

        public static Villager.Profession getProfession(HostEntity self) {
            return entry(self, DATA, "profession", Registry.VILLAGER_PROFESSION);
        }

        public static void setProfession(HostEntity self, Villager.Profession profession) {
            change(self, DATA, "profession", profession.getKey().toString());
        }

        public static Villager.Type getVillagerType(HostEntity self) {
            return entry(self, DATA, "type", Registry.VILLAGER_TYPE);
        }

        public static void setVillagerType(HostEntity self, Villager.Type type) {
            change(self, DATA, "type", type.getKey().toString());
        }

        public static int getVillagerLevel(HostEntity self) {
            return data(self, DATA).integer("level", 1);
        }

        public static void setVillagerLevel(HostEntity self, int level) {
            if (level < 1 || level > BEST) {
                throw new IllegalArgumentException("a villager cannot have the level " + level);
            }
            change(self, DATA, "level", level);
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
        private static final String DATA = "ZombieVillager.DATA_VILLAGER_DATA";

        private OfZombie() {}

        public static Villager.Profession getVillagerProfession(HostEntity self) {
            return entry(self, DATA, "profession", Registry.VILLAGER_PROFESSION);
        }

        public static void setVillagerProfession(HostEntity self, Villager.Profession profession) {
            change(self, DATA, "profession", profession.getKey().toString());
        }

        public static Villager.Type getVillagerType(HostEntity self) {
            return entry(self, DATA, "type", Registry.VILLAGER_TYPE);
        }

        public static void setVillagerType(HostEntity self, Villager.Type type) {
            change(self, DATA, "type", type.getKey().toString());
        }

        public static boolean isConverting(HostEntity self) {
            return self.field("ZombieVillager.DATA_CONVERTING_ID") instanceof Number on && on.intValue() != 0;
        }
    }
}
