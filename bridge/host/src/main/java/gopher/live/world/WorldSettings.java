package gopher.live.world;

import gopher.live.Live;
import gopher.live.entity.Entities;
import gopher.value.nbt.Nbt;
import java.util.Map;
import org.bukkit.Difficulty;
import org.bukkit.GameRule;
import org.bukkit.Location;
import org.bukkit.entity.Entity;
import org.bukkit.entity.SpawnCategory;

/** What plugins may decide about one world. All of it but the game rules lasts until the server stops. */
public final class WorldSettings {
    private static final Map<String, String> CATEGORIES = Map.of("MONSTER", "monster", "ANIMAL", "creature",
            "WATER_ANIMAL", "water_creature", "WATER_AMBIENT", "water_ambient",
            "WATER_UNDERGROUND_CREATURE", "underground_water_creature", "AMBIENT", "ambient", "AXOLOTL", "axolotls");
    private static final String LIMIT = "spawnLimit:";
    private static final String PACE = "spawnPace:";
    private static final String MONSTERS = "minecraft:spawn_monsters";
    private static final String ANIMALS = "animals";
    private static final String VOID = "voidEnabled";
    private static final String VOID_DAMAGE = "voidDamage";
    private static final String VOID_DEPTH = "voidDepth";

    private WorldSettings() {}

    private static String category(SpawnCategory category) {
        String name = CATEGORIES.get(category.name());
        if (name == null) {
            throw new IllegalArgumentException("nothing of the category " + category + " appears by itself");
        }
        return name;
    }

    public static int getTileEntityCount(HostWorld self) {
        return (int) self.number("blockEntities");
    }

    private static int count(int number) {
        return Math.max(number, -1);
    }

    public static int getSpawnLimit(HostWorld self, SpawnCategory category) {
        return (int) self.number(LIMIT + category(category));
    }

    /** Below 0 it is again what the server says. */
    public static void setSpawnLimit(HostWorld self, SpawnCategory category, int limit) {
        self.field(LIMIT + category(category), count(limit));
    }

    public static long getTicksPerSpawns(HostWorld self, SpawnCategory category) {
        return self.number(PACE + category(category));
    }

    public static void setTicksPerSpawns(HostWorld self, SpawnCategory category, int ticks) {
        self.field(PACE + category(category), count(ticks));
    }

    public static boolean getAllowAnimals(HostWorld self) {
        return self.number(ANIMALS) != 0;
    }

    public static boolean getAllowMonsters(HostWorld self) {
        return self.getDifficulty() != Difficulty.PEACEFUL
                && Boolean.parseBoolean(Live.core().worldRule(self.id(), MONSTERS));
    }

    public static void setAllowMonsterSpawning(HostWorld self, boolean allowed) {
        Live.core().worldSetRule(self.id(), MONSTERS, Boolean.toString(allowed));
    }

    public static void setSpawnFlags(HostWorld self, boolean monsters, boolean animals) {
        setAllowMonsterSpawning(self, monsters);
        self.field(ANIMALS, Nbt.flag(animals));
    }

    public static boolean isVoidDamageEnabled(HostWorld self) {
        return self.number(VOID) != 0;
    }

    public static void setVoidDamageEnabled(HostWorld self, boolean enabled) {
        self.field(VOID, Nbt.flag(enabled));
    }

    public static float getVoidDamageAmount(HostWorld self) {
        return self.field(VOID_DAMAGE) instanceof Number amount ? amount.floatValue() : 0;
    }

    public static void setVoidDamageAmount(HostWorld self, float amount) {
        self.field(VOID_DAMAGE, amount);
    }

    /** The core counts the blocks below the world. */
    public static double getVoidDamageMinBuildHeightOffset(HostWorld self) {
        return self.field(VOID_DEPTH) instanceof Number depth ? 0 - depth.doubleValue() : 0;
    }

    public static void setVoidDamageMinBuildHeightOffset(HostWorld self, double offset) {
        self.field(VOID_DEPTH, 0 - offset);
    }

    /** The core sends chunks as far as they are loaded for players. */
    public static void setSendViewDistance(HostWorld self, int distance) {
        self.setViewDistance(distance);
    }

    @SuppressWarnings("unchecked")
    public static <T> T getGameRuleDefault(HostWorld self, GameRule<T> rule) {
        if (!(self.field("usualRule:" + rule.getKey()) instanceof Number usual)) {
            return null;
        }
        return (T) (rule.getType() == Boolean.class ? (Object) (usual.intValue() != 0) : (Object) usual.intValue());
    }

    public static boolean createExplosion(HostWorld self, Entity source, Location at, float power, boolean fire,
            boolean breaks, boolean sparesSource) {
        return Live.core().worldBlast(Places.toWire(at), power, fire, breaks, Entities.idOf(source), !sparesSource);
    }
}
