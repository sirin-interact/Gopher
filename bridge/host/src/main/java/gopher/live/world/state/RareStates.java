package gopher.live.world.state;

import gopher.boot.HostContext;
import gopher.live.FieldTable;
import gopher.live.Fields;
import gopher.live.Live;
import gopher.live.entity.Entities;
import gopher.live.entity.Spawner;
import gopher.live.loot.LootTraits;
import gopher.live.world.Places;
import gopher.live.world.Worlds;
import gopher.synth.HostObject;
import gopher.value.data.Forms;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.block.DecoratedPot;
import org.bukkit.block.data.BlockData;
import org.bukkit.block.data.Directional;
import org.bukkit.block.data.Lightable;
import org.bukkit.block.spawner.SpawnRule;
import org.bukkit.block.spawner.SpawnerEntry;
import org.bukkit.entity.Bee;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntitySnapshot;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Player;
import org.bukkit.event.entity.CreatureSpawnEvent.SpawnReason;
import org.bukkit.inventory.CookingRecipe;
import org.bukkit.inventory.ItemStack;
import org.bukkit.loot.LootTable;
import org.bukkit.spawner.TrialSpawnerConfiguration;

/** What blocks do at once, and rarer values of them. */
public final class RareStates {
    private RareStates() {}

    /** Lets the block in the world do something. The answer is an empty compound for nothing. */
    private static Object order(HostBlockState self, String what, Compound value) {
        Block block = self.getBlock();
        return order(block, what, value);
    }

    public static Object order(Block block, String what, Compound value) {
        return NbtReader.network(Live.core().blockOrder(Worlds.idOf(block.getWorld()), block.getX(), block.getY(), block.getZ(), what,
                NbtWriter.network(value)));
    }

    private static boolean did(HostBlockState self, String what, Compound value) {
        return order(self, what, value) instanceof Number done && done.intValue() != 0;
    }

    private static List<Object> list(Object stored) {
        List<Object> all = Nbt.elements(stored);
        return all == null ? List.of() : all;
    }

    public static final class OfBell {
        private OfBell() {}

        public static boolean ring(HostBlockState self, Entity by, BlockFace side) {
            return did(self, "ring", Compound.builder().put("by", Entities.idOf(by))
                    .put("face", side == null ? -1 : Places.number(side)).build());
        }

        public static int getShakingTicks(HostBlockState self) {
            return order(self, "swings", Compound.EMPTY) instanceof Number ticks ? ticks.intValue() : 0;
        }

        public static boolean isShaking(HostBlockState self) {
            return getShakingTicks(self) > 0;
        }

        /** Raiders make a bell resound, and there are none. */
        public static boolean isResonating(HostBlockState self) {
            return false;
        }

        public static int getResonatingTicks(HostBlockState self) {
            return 0;
        }
    }

    public static final class OfDispensers {
        private OfDispensers() {}

        public static boolean dispense(HostBlockState self) {
            return self.getBlock().getType() == Material.DISPENSER && did(self, "dispense", Compound.EMPTY);
        }

        public static void drop(HostBlockState self) {
            if (self.getBlock().getType() == Material.DROPPER) {
                order(self, "drop", Compound.EMPTY);
            }
        }
    }

    public static final class OfPot {
        private OfPot() {}

        public static void startWobble(HostBlockState self, DecoratedPot.WobbleStyle style) {
            order(self, "wobble", Compound.of("style", style.ordinal()));
        }
    }

    public static final class OfBeacon {
        private static final String RANGE = "Paper.Range";

        private OfBeacon() {}

        public static void setEffectRange(HostBlockState self, double range) {
            self.field(RANGE, range);
        }

        public static void resetEffectRange(HostBlockState self) {
            self.field(RANGE, Compound.EMPTY);
        }
    }

    /** Paper has the factor under this name, and the core cooks by it. */
    public static final class OfFurnace {
        private static final String FACTOR = "Paper.CookSpeedMultiplier";
        private static final String NEEDED = "cooking_total_time";
        private static final String LIT = "lit_time_remaining";
        private static final String USED = "RecipesUsed";
        private static final double MOST = 200;

        private OfFurnace() {}

        /** The block of a copy shows the fire, or it would burn for ever after somebody has put it out. */
        public static void setBurnTime(HostBlockState self, short ticks) {
            self.field(LIT, ticks);
            if (self.getBlockData() instanceof Lightable fire && fire.isLit() != ticks > 0) {
                fire.setLit(ticks > 0);
                self.setBlockData(fire);
            }
        }

        public static double getCookSpeedMultiplier(HostBlockState self) {
            return self.field(FACTOR) instanceof Number factor ? factor.doubleValue() : 1;
        }

        public static void setCookSpeedMultiplier(HostBlockState self, double factor) {
            if (!(factor >= 0 && factor <= MOST)) {
                throw new IllegalArgumentException("the factor is between 0 and 200, not " + factor);
            }
            double before = getCookSpeedMultiplier(self);
            self.field(FACTOR, factor);
            if (factor > 0 && before > 0 && self.field(NEEDED) instanceof Number needed) {
                int now = (int) Math.max(1, Math.ceil(needed.intValue() * before / factor));
                self.field(NEEDED, needed instanceof Short ? (Object) (short) now : (Object) now);
            }
        }

        private static Compound used(HostBlockState self) {
            return (Compound) self.field(USED);
        }

        public static int getRecipeUsedCount(HostBlockState self, NamespacedKey recipe) {
            return used(self).integer(recipe.toString(), 0);
        }

        public static boolean hasRecipeUsedCount(HostBlockState self, NamespacedKey recipe) {
            return used(self).has(recipe.toString());
        }

        public static void setRecipeUsedCount(HostBlockState self, CookingRecipe<?> recipe, int count) {
            String name = recipe.getKey().toString();
            self.field(USED, count == 0 ? used(self).without(name) : used(self).with(name, count));
        }

        public static Map<CookingRecipe<?>, Integer> getRecipesUsed(HostBlockState self) {
            Map<CookingRecipe<?>, Integer> recipes = new HashMap<>();
            used(self).forEach((name, count) -> {
                if (Bukkit.getRecipe(NamespacedKey.fromString(name)) instanceof CookingRecipe<?> recipe) {
                    recipes.put(recipe, ((Number) count).intValue());
                }
            });
            return recipes;
        }

        public static void setRecipesUsed(HostBlockState self, Map<CookingRecipe<?>, Integer> recipes) {
            Compound.Builder counts = Compound.builder();
            recipes.forEach((recipe, count) -> counts.put(recipe.getKey().toString(), count));
            self.field(USED, counts.build());
        }
    }

    public static final class OfStand {
        private static final String NEEDED = "total_brew_time";
        private static final int USUAL = 400;

        private OfStand() {}

        /** Older clients always show a bar for the usual time. */
        public static int getRecipeBrewTime(HostBlockState self) {
            return self.field(NEEDED) instanceof Number needed && needed.intValue() > 0 ? needed.intValue() : USUAL;
        }

        public static void setRecipeBrewTime(HostBlockState self, int ticks) {
            if (ticks <= 0) {
                throw new IllegalArgumentException("brewing takes some time, not " + ticks);
            }
            self.field(NEEDED, ticks);
        }
    }

    public static final class OfCampfire {
        private static final String STOPPED = "Gopher.CookingDisabled";
        private static final int SPOTS = 4;

        private OfCampfire() {}

        private static int[] stopped(HostBlockState self) {
            int[] spots = new int[SPOTS];
            List<Object> stored = list(self.field(STOPPED));
            for (int i = 0; i < Math.min(SPOTS, stored.size()); i++) {
                spots[i] = ((Number) stored.get(i)).intValue();
            }
            return spots;
        }

        private static boolean stop(HostBlockState self, int spot, int stops) {
            int[] spots = stopped(self);
            boolean before = spots[spot] != 0;
            spots[spot] = stops;
            self.field(STOPPED, spots);
            return before;
        }

        public static boolean stopCooking(HostBlockState self, int spot) {
            return stop(self, spot, 1);
        }

        public static boolean startCooking(HostBlockState self, int spot) {
            return stop(self, spot, 0);
        }

        public static void stopCooking(HostBlockState self) {
            self.field(STOPPED, new int[] {1, 1, 1, 1});
        }

        public static void startCooking(HostBlockState self) {
            self.field(STOPPED, Compound.EMPTY);
        }

        public static boolean isCookingDisabled(HostBlockState self, int spot) {
            return stopped(self)[spot] != 0;
        }
    }

    /** The core plays what is in the jukebox as long as it counts the ticks of the song. */
    public static final class OfJukebox {
        private static final String RECORD = "RecordItem";
        private static final String TICKS = "ticks_since_song_started";

        private OfJukebox() {}

        /** What counts is the record in the world. The one that a copy has seen may be gone. */
        public static boolean startPlaying(HostBlockState self) {
            HostBlockState real = self.hasPlace() ? BlockStates.inWorld(self) : self;
            if (real == null || ((Compound) real.field(RECORD)).isEmpty()) {
                return false;
            }
            real.field(TICKS, 0L);
            if (self != real) {
                self.field(TICKS, 0L);
            }
            return true;
        }

        public static void stopPlaying(HostBlockState self) {
            HostBlockState real = BlockStates.inWorld(self);
            if (real != null) {
                real.field(TICKS, Compound.EMPTY);
            }
            self.field(TICKS, Compound.EMPTY);
        }

        public static boolean eject(HostBlockState self) {
            Block block = self.getBlock();
            if (!(block.getState(false) instanceof org.bukkit.block.Jukebox real)) {
                return false;
            }
            ItemStack record = real.getInventory().getItem(0);
            real.getInventory().setItem(0, null);
            // Somebody who has heard of this may have put another one into the world.
            self.change(inside -> self.isSnapshot() ? ContainerTraits.OfJukebox.with(inside, Compound.EMPTY) : inside);
            ContainerTraits.OfJukebox.show(self);
            if (record == null || record.isEmpty()) {
                return false;
            }
            block.getWorld().dropItemNaturally(block.getLocation().add(0.5, 1.01, 0.5), record);
            return true;
        }
    }

    /** Bees in a hive are saved like all entities. */
    public static final class OfHive {
        private static final String BEES = "bees";
        private static final int SOON = 600;
        private static final String ROOM = "Gopher.MaxEntities";
        private static final int USUAL_ROOM = 3;

        private OfHive() {}

        public static int getMaxEntities(HostBlockState self) {
            return self.field(ROOM) instanceof Number room ? room.intValue() : USUAL_ROOM;
        }

        public static void setMaxEntities(HostBlockState self, int room) {
            if (room <= 0) {
                throw new IllegalArgumentException("a hive has room for one bee at least");
            }
            self.field(ROOM, room);
        }

        public static boolean isFull(HostBlockState self) {
            return list(self.field(BEES)).size() >= getMaxEntities(self);
        }

        public static void addEntity(HostBlockState self, Entity bee) {
            if (!(bee instanceof Bee)) {
                throw new IllegalArgumentException("only bees live in a hive, not " + bee.getType());
            }
            Compound saved = ((Compound) ((Fields) bee).field("")).without("UUID").without("Pos").without("Motion")
                    .without("Rotation").without("Passengers").with("id", EntityType.BEE.getKey().toString());
            List<Object> bees = new ArrayList<>(list(self.field(BEES)));
            bees.add(Compound.builder().put("entity_data", saved).put("ticks_in_hive", 0).put("min_ticks_in_hive", SOON).build());
            self.field(BEES, bees);
            bee.remove();
        }

        public static List<Bee> releaseEntities(HostBlockState self) {
            HostBlockState hive = BlockStates.inWorld(self); // some may have left since the copy was made
            if (hive == null) {
                return List.of();
            }
            Block block = self.getBlock();
            BlockData data = self.getBlockData();
            Location out = block.getRelative(data instanceof Directional front ? front.getFacing() : BlockFace.UP)
                    .getLocation().add(0.5, 0.25, 0.5);
            List<Bee> released = new ArrayList<>();
            List<Object> bees = list(hive.field(BEES));
            hive.field(BEES, Compound.EMPTY);
            self.field(BEES, Compound.EMPTY);
            for (Object each : bees) {
                Compound saved = ((Compound) each).compound("entity_data");
                if (saved != null) {
                    released.add((Bee) Spawner.spawn(out, EntityType.BEE, saved.without("id"), null, SpawnReason.BEEHIVE));
                }
            }
            return released;
        }
    }

    /** One of the two sets of rules of a trial spawner. A name stands for rules that a datapack has. */
    public static final class OfTrials {
        private static final int USUAL_RANGE = 14;
        private static final int USUAL_COOLDOWN = 36000;

        private OfTrials() {}

        /** The rules as a plugin sees them. What it changes gets written out into the block. */
        private record Rules(HostBlockState spawner, String key) implements Fields {
            private Compound now() {
                Object stored = spawner.field(key);
                if (stored instanceof String name && spawner.hasPlace()) {
                    return order(spawner, "contest", Compound.of("name", name)) instanceof Compound rules ? rules : Compound.EMPTY;
                }
                return stored instanceof Compound rules ? rules : Compound.EMPTY;
            }

            @Override
            public Object field(String name) {
                Object value = now().get(name);
                return value == null ? Compound.EMPTY : value;
            }

            @Override
            public void field(String name, Object value) {
                Compound before = now();
                spawner.field(key, value instanceof Compound none && none.isEmpty() ? before.without(name) : before.with(name, value));
            }
        }

        private static TrialSpawnerConfiguration rules(HostBlockState self, String key) {
            return HostContext.current().synthesizer().create(TrialSpawnerConfiguration.class.getName(),
                    new Rules(self, key), OfRules.class.getName(), OfSpawns.class.getName());
        }

        public static TrialSpawnerConfiguration getNormalConfiguration(HostBlockState self) {
            return rules(self, "normal_config");
        }

        public static TrialSpawnerConfiguration getOminousConfiguration(HostBlockState self) {
            return rules(self, "ominous_config");
        }

        public static int getRequiredPlayerRange(HostBlockState self) {
            return self.field("required_player_range") instanceof Number range ? range.intValue() : USUAL_RANGE;
        }

        public static void setRequiredPlayerRange(HostBlockState self, int range) {
            self.field("required_player_range", range);
        }

        public static int getCooldownLength(HostBlockState self) {
            return self.field("target_cooldown_length") instanceof Number ticks ? ticks.intValue() : USUAL_COOLDOWN;
        }

        public static void setCooldownLength(HostBlockState self, int ticks) {
            self.field("target_cooldown_length", ticks);
        }

        private static long time(HostBlockState self, String key) {
            return self.field(key) instanceof Number time ? time.longValue() : 0;
        }

        public static long getCooldownEnd(HostBlockState self) {
            return time(self, "cooldown_ends_at");
        }

        public static void setCooldownEnd(HostBlockState self, long tick) {
            self.field("cooldown_ends_at", tick);
        }

        public static long getNextSpawnAttempt(HostBlockState self) {
            return time(self, "next_mob_spawns_at");
        }

        public static void setNextSpawnAttempt(HostBlockState self, long tick) {
            self.field("next_mob_spawns_at", tick);
        }

        private static Collection<Entity> tracked(HostBlockState self, String key) {
            List<Entity> found = new ArrayList<>();
            for (UUID id : ids(self.field(key))) {
                Entity entity = Bukkit.getEntity(id);
                if (entity != null) {
                    found.add(entity);
                }
            }
            return found;
        }

        private static void track(HostBlockState self, String key, UUID id, boolean on) {
            Set<UUID> ids = ids(self.field(key));
            if (on ? ids.add(id) : ids.remove(id)) {
                self.field(key, stored(ids));
            }
        }

        public static Collection<Entity> getTrackedEntities(HostBlockState self) {
            return tracked(self, "current_mobs");
        }

        public static boolean isTrackingEntity(HostBlockState self, Entity entity) {
            return ids(self.field("current_mobs")).contains(entity.getUniqueId());
        }

        public static void startTrackingEntity(HostBlockState self, Entity entity) {
            track(self, "current_mobs", entity.getUniqueId(), true);
        }

        public static void stopTrackingEntity(HostBlockState self, Entity entity) {
            track(self, "current_mobs", entity.getUniqueId(), false);
        }

        public static Collection<Player> getTrackedPlayers(HostBlockState self) {
            return tracked(self, "registered_players").stream().filter(Player.class::isInstance)
                    .map(Player.class::cast).toList();
        }

        public static boolean isTrackingPlayer(HostBlockState self, Player player) {
            return ids(self.field("registered_players")).contains(player.getUniqueId());
        }

        public static void startTrackingPlayer(HostBlockState self, Player player) {
            track(self, "registered_players", player.getUniqueId(), true);
        }

        public static void stopTrackingPlayer(HostBlockState self, Player player) {
            track(self, "registered_players", player.getUniqueId(), false);
        }
    }

    private static Set<UUID> ids(Object stored) {
        Set<UUID> ids = new HashSet<>();
        for (Object each : list(stored)) {
            UUID id = FieldTable.uuid(each);
            if (id != null) {
                ids.add(id);
            }
        }
        return ids;
    }

    private static Object stored(Collection<UUID> ids) {
        return ids.isEmpty() ? Compound.EMPTY : ids.stream().map(id -> (Object) Forms.stored(id)).toList();
    }

    /** Numbers and rewards of the rules of a trial. */
    public static final class OfRules {
        private static final String REWARDS = "loot_tables_to_eject";

        private OfRules() {}

        private static Fields of(Object self) {
            return HostObject.stateOf(self);
        }

        private static float number(Object self, String key, float usual) {
            return of(self).field(key) instanceof Number number ? number.floatValue() : usual;
        }

        public static float getBaseSpawnsBeforeCooldown(Object self) {
            return number(self, "total_mobs", 6);
        }

        public static void setBaseSpawnsBeforeCooldown(Object self, float mobs) {
            of(self).field("total_mobs", mobs);
        }

        public static float getBaseSimultaneousEntities(Object self) {
            return number(self, "simultaneous_mobs", 2);
        }

        public static void setBaseSimultaneousEntities(Object self, float mobs) {
            of(self).field("simultaneous_mobs", mobs);
        }

        public static float getAdditionalSpawnsBeforeCooldown(Object self) {
            return number(self, "total_mobs_added_per_player", 2);
        }

        public static void setAdditionalSpawnsBeforeCooldown(Object self, float mobs) {
            of(self).field("total_mobs_added_per_player", mobs);
        }

        public static float getAdditionalSimultaneousEntities(Object self) {
            return number(self, "simultaneous_mobs_added_per_player", 1);
        }

        public static void setAdditionalSimultaneousEntities(Object self, float mobs) {
            of(self).field("simultaneous_mobs_added_per_player", mobs);
        }

        public static int getDelay(Object self) {
            return (int) number(self, "ticks_between_spawn", 40);
        }

        public static void setDelay(Object self, int ticks) {
            of(self).field("ticks_between_spawn", ticks);
        }

        public static int getSpawnRange(Object self) {
            return (int) number(self, "spawn_range", 4);
        }

        public static void setSpawnRange(Object self, int blocks) {
            of(self).field("spawn_range", blocks);
        }

        /** The block itself has it, not one of its rules. */
        public static int getRequiredPlayerRange(Object self) {
            return of(self) instanceof OfTrials.Rules rules ? OfTrials.getRequiredPlayerRange(rules.spawner()) : 0;
        }

        public static void setRequiredPlayerRange(Object self, int range) {
            if (of(self) instanceof OfTrials.Rules rules) {
                OfTrials.setRequiredPlayerRange(rules.spawner(), range);
            }
        }

        public static Map<LootTable, Integer> getPossibleRewards(Object self) {
            Map<LootTable, Integer> rewards = new HashMap<>();
            for (Object each : list(of(self).field(REWARDS))) {
                Compound weighted = (Compound) each;
                if (weighted.get("data") instanceof String name) {
                    rewards.put(LootTraits.named(NamespacedKey.fromString(name)), weighted.integer("weight", 1));
                }
            }
            return rewards;
        }

        public static void setPossibleRewards(Object self, Map<LootTable, Integer> rewards) {
            List<Object> stored = new ArrayList<>();
            rewards.forEach((table, weight) ->
                    stored.add(Compound.builder().put("data", table.getKey().toString()).put("weight", weight).build()));
            of(self).field(REWARDS, stored.isEmpty() ? Compound.EMPTY : stored);
        }

        public static void addPossibleReward(Object self, LootTable table, int weight) {
            Map<LootTable, Integer> rewards = getPossibleRewards(self);
            rewards.put(table, weight);
            setPossibleRewards(self, rewards);
        }

        public static void removePossibleReward(Object self, LootTable table) {
            Map<LootTable, Integer> rewards = getPossibleRewards(self);
            rewards.keySet().removeIf(known -> known.getKey().equals(table.getKey()));
            setPossibleRewards(self, rewards);
        }
    }

    /** A vault keeps its rules, its guests and what it shows apart. */
    public static final class OfVault {
        private static final String RULES = "config";
        private static final String GUESTS = "server_data";
        private static final String SHOWN = "shared_data";
        private static final double NEAR = 4;
        private static final double FAR = 4.5;

        private OfVault() {}

        private static Compound part(HostBlockState self, String part) {
            return (Compound) self.field(part);
        }

        private static void put(HostBlockState self, String part, String key, Object value) {
            Compound before = part(self, part);
            self.field(part, value instanceof Compound none && none.isEmpty() ? before.without(key) : before.with(key, value));
        }

        public static double getActivationRange(HostBlockState self) {
            return part(self, RULES).decimal("activation_range", NEAR);
        }

        public static void setActivationRange(HostBlockState self, double range) {
            put(self, RULES, "activation_range", range);
        }

        public static double getDeactivationRange(HostBlockState self) {
            return part(self, RULES).decimal("deactivation_range", FAR);
        }

        public static void setDeactivationRange(HostBlockState self, double range) {
            put(self, RULES, "deactivation_range", range);
        }

        public static ItemStack getKeyItem(HostBlockState self) {
            return part(self, RULES).get("key_item") instanceof Compound key ? Stacks.fromForeign(key)
                    : new ItemStack(Material.TRIAL_KEY);
        }

        public static void setKeyItem(HostBlockState self, ItemStack key) {
            put(self, RULES, "key_item", FieldTable.stored(key));
        }

        private static LootTable table(HostBlockState self, String key) {
            return part(self, RULES).string(key) instanceof String name ? LootTraits.named(NamespacedKey.fromString(name)) : null;
        }

        public static LootTable getLootTable(HostBlockState self) {
            LootTable table = table(self, "loot_table");
            return table == null ? LootTraits.named(NamespacedKey.minecraft("chests/trial_chambers/reward")) : table;
        }

        public static void setLootTable(HostBlockState self, LootTable table) {
            put(self, RULES, "loot_table", table.getKey().toString());
        }

        public static LootTable getDisplayedLootTable(HostBlockState self) {
            return table(self, "override_loot_table_to_display");
        }

        public static void setDisplayedLootTable(HostBlockState self, LootTable table) {
            put(self, RULES, "override_loot_table_to_display", table == null ? Compound.EMPTY : table.getKey().toString());
        }

        public static long getNextStateUpdateTime(HostBlockState self) {
            return part(self, GUESTS).longInteger("state_updating_resumes_at", 0);
        }

        public static void setNextStateUpdateTime(HostBlockState self, long tick) {
            put(self, GUESTS, "state_updating_resumes_at", tick);
        }

        private static Set<UUID> rewarded(HostBlockState self) {
            return ids(part(self, GUESTS).get("rewarded_players"));
        }

        public static Collection<UUID> getRewardedPlayers(HostBlockState self) {
            return Set.copyOf(rewarded(self));
        }

        public static boolean hasRewardedPlayer(HostBlockState self, UUID player) {
            return rewarded(self).contains(player);
        }

        public static boolean addRewardedPlayer(HostBlockState self, UUID player) {
            Set<UUID> players = rewarded(self);
            boolean added = players.add(player);
            put(self, GUESTS, "rewarded_players", stored(players));
            return added;
        }

        public static boolean removeRewardedPlayer(HostBlockState self, UUID player) {
            Set<UUID> players = rewarded(self);
            boolean removed = players.remove(player);
            put(self, GUESTS, "rewarded_players", stored(players));
            return removed;
        }

        public static Set<UUID> getConnectedPlayers(HostBlockState self) {
            return Set.copyOf(ids(part(self, SHOWN).get("connected_players")));
        }

        public static boolean hasConnectedPlayer(HostBlockState self, UUID player) {
            return getConnectedPlayers(self).contains(player);
        }

        public static ItemStack getDisplayedItem(HostBlockState self) {
            return part(self, SHOWN).get("display_item") instanceof Compound item && !item.isEmpty()
                    ? Stacks.fromForeign(item) : Stacks.empty();
        }

        public static void setDisplayedItem(HostBlockState self, ItemStack item) {
            put(self, SHOWN, "display_item", FieldTable.stored(item));
        }
    }

    /** What a trial chooses from, as in other spawners. */
    public static final class OfSpawns {
        private OfSpawns() {}

        private static Fields of(Object self) {
            return HostObject.stateOf(self);
        }

        public static EntityType getSpawnedType(Object self) {
            var next = getPotentialSpawns(self);
            return next.isEmpty() ? null : next.getFirst().getSnapshot().getEntityType();
        }

        public static void setSpawnedType(Object self, EntityType type) {
            of(self).field("spawn_potentials", type == null ? Compound.EMPTY : List.of(Compound.of("data",
                    Compound.of("entity", Compound.of("id", type.getKey().toString()))).with("weight", 1)));
        }

        public static EntitySnapshot getSpawnedEntity(Object self) {
            var next = getPotentialSpawns(self);
            return next.isEmpty() ? null : next.getFirst().getSnapshot();
        }

        public static void setSpawnedEntity(Object self, EntitySnapshot entity) {
            setPotentialSpawns(self, List.of(new SpawnerEntry(entity, 1, null)));
        }

        public static void setSpawnedEntity(Object self, SpawnerEntry entry) {
            setPotentialSpawns(self, List.of(entry));
        }

        public static void addPotentialSpawn(Object self, EntitySnapshot entity, int weight,
                SpawnRule rule) {
            addPotentialSpawn(self, new SpawnerEntry(entity, weight, rule));
        }

        public static void addPotentialSpawn(Object self, SpawnerEntry entry) {
            var entries = getPotentialSpawns(self);
            entries.add(entry);
            setPotentialSpawns(self, entries);
        }

        public static void setPotentialSpawns(Object self, Collection<SpawnerEntry> entries) {
            of(self).field("spawn_potentials", SpawnerTraits.storedAll(entries));
        }

        public static List<SpawnerEntry> getPotentialSpawns(Object self) {
            return SpawnerTraits.readAll(of(self).field("spawn_potentials"));
        }
    }
}
