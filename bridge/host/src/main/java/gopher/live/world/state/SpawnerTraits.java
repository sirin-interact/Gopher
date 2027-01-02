package gopher.live.world.state;

import gopher.live.Fields;
import gopher.live.entity.Snapshots;
import gopher.live.loot.LootTraits;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.util.ArrayList;
import java.util.Collection;
import java.util.EnumMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.concurrent.ThreadLocalRandom;
import org.bukkit.GameMode;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.block.spawner.SpawnRule;
import org.bukkit.block.spawner.SpawnerEntry;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntitySnapshot;
import org.bukkit.entity.EntityType;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.spawner.Spawner;

/** What a spawner brings out and when. */
public final class SpawnerTraits {
    private static final String NEXT = "SpawnData";
    private static final String CHOICE = "SpawnPotentials";
    private static final String ENTITY = "entity";
    private static final String RULES = "custom_spawn_rules";
    private static final String GEAR = "equipment";
    private static final int BRIGHTEST = 15;

    private SpawnerTraits() {}

    private static Compound entity(Fields self) {
        Compound entity = ((Compound) self.field(NEXT)).compound(ENTITY);
        return entity == null ? Compound.EMPTY : entity;
    }

    public static EntityType getSpawnedType(Fields self) {
        String id = entity(self).string("id");
        return id == null ? null : Registry.ENTITY_TYPE.get(NamespacedKey.fromString(id));
    }

    public static void setSpawnedType(Fields self, EntityType type) {
        spawn(self, type == null ? Compound.EMPTY : Compound.of("id", type.getKey().toString()));
    }

    private static void spawn(Fields self, Compound entity) {
        self.field(CHOICE, Compound.EMPTY);
        self.field(NEXT, Compound.of(ENTITY, entity));
    }

    public static EntitySnapshot getSpawnedEntity(Fields self) {
        Compound entity = entity(self);
        return entity.isEmpty() ? null : new Snapshots().toJava(entity);
    }

    public static void setSpawnedEntity(Fields self, EntitySnapshot entity) {
        spawn(self, entity == null ? Compound.EMPTY : new Snapshots().stored(entity));
    }

    // ---- when it works ----

    private static Location middle(Fields self) {
        if (self instanceof Entity cart) {
            return cart.getLocation();
        }
        return self instanceof HostBlockState block && block.hasPlace() ? block.getLocation().toCenterLocation() : null;
    }

    /** As the core looks: with a range below 0 anybody in the world will do, with 0 nobody. */
    public static boolean isActivated(Fields self) {
        Location middle = middle(self);
        double range = ((Spawner) self).getRequiredPlayerRange();
        return middle != null && middle.getWorld().getPlayers().stream().anyMatch(player -> player.getGameMode() != GameMode.SPECTATOR
                && (range < 0 || player.getLocation().distanceSquared(middle) < range * range));
    }

    /** At once in the world, and for a copy of a block there as well. */
    public static void resetTimer(Fields self) {
        Spawner spawner = (Spawner) self;
        int least = spawner.getMinSpawnDelay();
        int delay = least + ThreadLocalRandom.current().nextInt(Math.max(spawner.getMaxSpawnDelay() - least, 1));
        if (self instanceof HostBlockState copy && BlockStates.inWorld(copy) instanceof Spawner real) {
            real.setDelay(delay);
        }
        spawner.setDelay(delay);
    }

    // ---- what it chooses from ----

    private static SpawnerEntry entry(Compound data, int weight) {
        Compound entity = data.compound(ENTITY);
        Compound rules = data.compound(RULES);
        Compound gear = data.compound(GEAR);
        return new SpawnerEntry(new Snapshots().toJava(entity == null ? Compound.EMPTY : entity), weight,
                rules == null ? null : rule(rules), gear == null ? null : equipment(gear));
    }

    private static int[] range(Compound rules, String name) {
        Object stored = rules.get(name);
        if (stored instanceof Number one) {
            return new int[] {one.intValue(), one.intValue()};
        }
        List<Object> ends = Nbt.elements(stored);
        if (ends != null && ends.size() == 2) {
            return new int[] {((Number) ends.get(0)).intValue(), ((Number) ends.get(1)).intValue()};
        }
        return stored instanceof Compound span
                ? new int[] {span.integer("min_inclusive", 0), span.integer("max_inclusive", BRIGHTEST)} : new int[] {0, BRIGHTEST};
    }

    private static SpawnRule rule(Compound rules) {
        int[] block = range(rules, "block_light_limit");
        int[] sky = range(rules, "sky_light_limit");
        return new SpawnRule(block[0], block[1], sky[0], sky[1]);
    }

    private static SpawnerEntry.Equipment equipment(Compound gear) {
        Map<EquipmentSlot, Float> chances = new EnumMap<>(EquipmentSlot.class);
        if (gear.get("slot_drop_chances") instanceof Compound slots) {
            slots.forEach((slot, chance) -> chances.put(slot(slot), ((Number) chance).floatValue()));
        }
        return new SpawnerEntry.Equipment(LootTraits.of(NamespacedKey.fromString(gear.string("loot_table"))), chances);
    }

    private static EquipmentSlot slot(String name) {
        return switch (name) {
            case "mainhand" -> EquipmentSlot.HAND;
            case "offhand" -> EquipmentSlot.OFF_HAND;
            default -> EquipmentSlot.valueOf(name.toUpperCase(Locale.ROOT));
        };
    }

    private static String nameOf(EquipmentSlot slot) {
        return switch (slot) {
            case HAND -> "mainhand";
            case OFF_HAND -> "offhand";
            default -> slot.name().toLowerCase(Locale.ROOT);
        };
    }

    private static Compound stored(SpawnerEntry entry) {
        Compound.Builder data = Compound.builder().put(ENTITY, new Snapshots().stored(entry.getSnapshot()));
        SpawnRule rule = entry.getSpawnRule();
        if (rule != null) {
            data.put(RULES, Compound.builder()
                    .put("block_light_limit", new int[] {rule.getMinBlockLight(), rule.getMaxBlockLight()})
                    .put("sky_light_limit", new int[] {rule.getMinSkyLight(), rule.getMaxSkyLight()}).build());
        }
        SpawnerEntry.Equipment gear = entry.getEquipment();
        if (gear != null) {
            Compound.Builder chances = Compound.builder();
            gear.getDropChances().forEach((slot, chance) -> chances.put(nameOf(slot), chance));
            data.put(GEAR, Compound.of("loot_table", gear.getEquipmentLootTable().getKey().toString())
                    .with("slot_drop_chances", chances.build()));
        }
        return data.build();
    }

    public static List<SpawnerEntry> getPotentialSpawns(Fields self) {
        return readAll(self.field(CHOICE));
    }

    static List<SpawnerEntry> readAll(Object choice) {
        List<SpawnerEntry> entries = new ArrayList<>();
        for (Object each : Nbt.list(choice)) {
            Compound weighted = (Compound) each;
            entries.add(entry(weighted.compound("data"), weighted.integer("weight", 1)));
        }
        return entries;
    }

    public static void setPotentialSpawns(Fields self, Collection<SpawnerEntry> entries) {
        self.field(CHOICE, storedAll(entries));
    }

    static Object storedAll(Collection<SpawnerEntry> entries) {
        List<Object> stored = new ArrayList<>();
        entries.forEach(entry -> stored.add(Compound.of("data", stored(entry)).with("weight", entry.getSpawnWeight())));
        return stored.isEmpty() ? Compound.EMPTY : stored;
    }

    public static void addPotentialSpawn(Fields self, SpawnerEntry entry) {
        List<SpawnerEntry> entries = getPotentialSpawns(self);
        entries.add(entry);
        setPotentialSpawns(self, entries);
    }

    public static void addPotentialSpawn(Fields self, EntitySnapshot entity, int weight, SpawnRule rule) {
        addPotentialSpawn(self, new SpawnerEntry(entity, weight, rule));
    }

    public static void setSpawnedEntity(Fields self, SpawnerEntry entry) {
        self.field(CHOICE, Compound.EMPTY);
        self.field(NEXT, stored(entry));
    }

    public static void setSpawnedItem(Fields self, ItemStack item) {
        spawn(self, Compound.of("id", "minecraft:item").with("Item", Stacks.toTemplate(item)));
    }

    @SuppressWarnings("deprecation")
    public static String getCreatureTypeName(Fields self) {
        EntityType type = getSpawnedType(self);
        return type == null ? null : type.getName();
    }

    @SuppressWarnings("deprecation")
    public static void setCreatureTypeByName(Fields self, String name) {
        setSpawnedType(self, name == null ? null : EntityType.fromName(name));
    }
}
