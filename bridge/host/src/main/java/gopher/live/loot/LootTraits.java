package gopher.live.loot;

import gopher.boot.HostContext;
import gopher.gen.Loc;
import gopher.gen.Refills;
import gopher.live.Fields;
import gopher.live.Live;
import gopher.live.entity.Entities;
import gopher.live.entity.HostEntity;
import gopher.live.world.HostWorld;
import gopher.live.world.Places;
import gopher.synth.HostObject;
import gopher.value.data.Forms;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Collection;
import java.util.List;
import java.util.Random;
import java.util.UUID;
import org.bukkit.NamespacedKey;
import org.bukkit.World;
import org.bukkit.block.BlockState;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.event.world.LootGenerateEvent;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.loot.LootContext;
import org.bukkit.loot.LootTable;

/** A loot table of the data packs. The core rolls it. */
public final class LootTraits {
    private static final int NOBODY = -1;

    private LootTraits() {}

    /** The table with this name, or null. */
    public static LootTable of(NamespacedKey key) {
        return Live.core().lootKnown(key.toString()) ? named(key) : null;
    }

    /** Whether or not the core has it. */
    public static LootTable named(NamespacedKey key) {
        return HostContext.current().synthesizer().create(LootTable.class.getName(), key,
                NewerLoot.class.getName(), LootTraits.class.getName());
    }

    public static NamespacedKey getKey(Object self) {
        return HostObject.stateOf(self);
    }

    public static Collection<ItemStack> populateLoot(Object self, Random random, LootContext context) {
        Loc at = Places.toWire(context.getLocation());
        Entity killer = context.getKiller();
        long seed = random == null ? 0 : random.nextLong();
        List<ItemStack> loot = new ArrayList<>();
        Live.core().lootRoll(getKey(self).toString(), at, seed, idOf(context.getLootedEntity()), idOf(killer), context.getLuck())
                .forEach(item -> loot.add(Stacks.fromWire(item)));
        return loot;
    }

    private static int idOf(Entity entity) {
        return entity == null || entity.isDead() ? NOBODY : Entities.idOf(entity);
    }

    /** Everything goes to a random place that is empty. What finds no place is left out. */
    public static void fillInventory(Object self, Inventory inventory, Random random, LootContext context) {
        Random dice = random == null ? new Random() : random;
        List<Integer> free = new ArrayList<>();
        for (int i = 0; i < inventory.getSize(); i++) {
            ItemStack item = inventory.getItem(i);
            if (item == null || item.isEmpty()) {
                free.add(i);
            }
        }
        Collection<ItemStack> loot = populateLoot(self, dice, context);
        if (LootGenerateEvent.getHandlerList().getRegisteredListeners().length > 0) {
            LootGenerateEvent event = new LootGenerateEvent(context.getLocation().getWorld(), context.getLootedEntity(),
                    inventory.getHolder(), (LootTable) self, context, new ArrayList<>(loot), true);
            if (!event.callEvent()) {
                return;
            }
            loot = event.getLoot();
        }
        for (ItemStack item : loot) {
            if (free.isEmpty()) {
                return;
            }
            if (item == null || item.isEmpty()) {
                continue;
            }
            inventory.setItem(free.remove(dice.nextInt(free.size())), item);
        }
    }

    public static boolean equals(Object self, Object other) {
        return other instanceof LootTable table && table.getKey().equals(getKey(self));
    }

    public static int hashCode(Object self) {
        return getKey(self).hashCode();
    }

    public static String toString(Object self) {
        return getKey(self).toString();
    }

    /** What will be in a container that nobody has opened, or what a creature will leave. */
    public static final class Hidden {
        private static final String TABLE = "LootTable";
        private static final String SEED = "LootTableSeed";
        private static final String LEFT = "Death";

        private Hidden() {}

        private static String name(Fields self, String field) {
            return self instanceof LivingEntity ? LEFT + field : field;
        }

        public static LootTable getLootTable(Fields self) {
            if (self.field(name(self, TABLE)) instanceof String own) {
                return named(NamespacedKey.fromString(own));
            }
            return self instanceof LivingEntity creature
                    ? of(NamespacedKey.fromString("entities/" + creature.getType().getKey().getKey())) : null;
        }

        public static void setLootTable(Fields self, LootTable table) {
            setLootTable(self, table, getSeed(self));
        }

        public static void setLootTable(Fields self, LootTable table, long seed) {
            self.field(name(self, TABLE), table == null ? Compound.EMPTY : table.getKey().toString());
            self.field(name(self, SEED), table == null || seed == 0 ? Compound.EMPTY : (Object) seed);
        }

        public static long getSeed(Fields self) {
            return self.field(name(self, SEED)) instanceof Number seed ? seed.longValue() : 0;
        }

        public static void setSeed(Fields self, long seed) {
            self.field(name(self, SEED), seed == 0 ? Compound.EMPTY : (Object) seed);
        }
    }

    /** What is saved with a container that has had its loot and may get some again. */
    public static final class Refilled {
        private static final String DATA = "Paper.LootableData";
        private static final String FILLED = "lastFill";
        private static final String NEXT = "nextRefill";
        private static final String LOOTERS = "lootedPlayers";
        private static final String WHO = "UUID";
        private static final String WHEN = "Time";
        private static final long NEVER = -1;

        private Refilled() {}

        private static Compound data(Fields self) {
            return self.field(DATA) instanceof Compound data ? data : Compound.EMPTY;
        }

        private static long time(Fields self, String name) {
            return data(self).get(name) instanceof Number at && at.longValue() != 0 ? at.longValue() : NEVER;
        }

        private static World worldOf(Fields self) {
            return self instanceof Entity entity ? entity.getWorld() : ((BlockState) self).getWorld();
        }

        private static Refills rules(Fields self) {
            return Live.core().worldRefills(((HostWorld) worldOf(self)).id());
        }

        public static boolean isRefillEnabled(Fields self) {
            return rules(self).on();
        }

        public static boolean hasBeenFilled(Fields self) {
            return getLastFilled(self) != NEVER;
        }

        public static boolean canPlayerLoot(Fields self, UUID player) {
            Long last = getLastLooted(self, player);
            Refills rules = rules(self);
            return last == null || rules.again() || rules.after() > 0 && last + rules.after() <= System.currentTimeMillis();
        }

        public static boolean hasPlayerLooted(Fields self, UUID player) {
            return getLastLooted(self, player) != null;
        }

        public static Long getLastLooted(Fields self, UUID player) {
            int[] who = Forms.stored(player);
            for (Object looter : looters(self)) {
                if (looter instanceof Compound one && one.get(WHO) instanceof int[] id && Arrays.equals(id, who)) {
                    return one.get(WHEN) instanceof Number at ? at.longValue() : 0L;
                }
            }
            return null;
        }

        private static List<?> looters(Fields self) {
            return data(self).get(LOOTERS) instanceof List<?> list ? list : List.of();
        }

        public static boolean setHasPlayerLooted(Fields self, UUID player, boolean looted) {
            boolean before = hasPlayerLooted(self, player);
            if (before != looted) {
                int[] who = Forms.stored(player);
                List<Object> list = new ArrayList<>(looters(self));
                list.removeIf(looter -> looter instanceof Compound one && one.get(WHO) instanceof int[] id && Arrays.equals(id, who));
                if (looted) {
                    list.add(Compound.EMPTY.with(WHO, who).with(WHEN, System.currentTimeMillis()));
                }
                self.field(DATA, data(self).with(LOOTERS, list));
            }
            return before;
        }

        public static boolean hasPendingRefill(Fields self) {
            long next = getNextRefill(self);
            return next != NEVER && next > getLastFilled(self);
        }

        public static long getLastFilled(Fields self) {
            return time(self, FILLED);
        }

        public static long getNextRefill(Fields self) {
            return time(self, NEXT);
        }

        public static long setNextRefill(Fields self, long at) {
            long before = getNextRefill(self);
            self.field(DATA, data(self).with(NEXT, Math.max(at, NEVER)));
            return before;
        }

        public static Entity getEntity(HostEntity self) {
            return self;
        }
    }
}
