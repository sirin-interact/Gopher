package gopher.live.player;

import com.destroystokyo.paper.ClientOption;
import com.destroystokyo.paper.event.player.PlayerElytraBoostEvent;
import gopher.live.Live;
import gopher.live.entity.HostEntity;
import gopher.value.data.Locations;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.util.ArrayList;
import java.util.Collection;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import io.papermc.paper.entity.PlayerGiveResult;
import io.papermc.paper.math.Position;
import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.Input;
import org.bukkit.Location;
import org.bukkit.World;
import org.bukkit.block.sign.Side;
import org.bukkit.entity.EnderPearl;
import org.bukkit.entity.Firework;
import org.bukkit.entity.FishHook;
import org.bukkit.entity.Item;
import org.bukkit.entity.Player;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.FireworkMeta;

/** Rarer methods of players. Most of them are one field of the core. */
public final class RarePlayer {
    private static final String HUNGER = "hunger";
    private static final String DREAD = "dread";
    private static final int USUAL_QUICK = 10;
    private static final int USUAL_SLOW = 80;

    /** What the client of a player holds down. */
    private record Keys(boolean isForward, boolean isBackward, boolean isLeft, boolean isRight, boolean isJump,
            boolean isSneak, boolean isSprint) implements Input {
        static Keys of(int bits) {
            return new Keys((bits & 1) != 0, (bits & 2) != 0, (bits & 4) != 0, (bits & 8) != 0, (bits & 16) != 0,
                    (bits & 32) != 0, (bits & 64) != 0);
        }
    }

    private RarePlayer() {}

    private static int number(HostEntity self, String field) {
        return self.field(field) instanceof Number number ? number.intValue() : 0;
    }

    private static int number(HostEntity self, String field, String name) {
        return self.field(field) instanceof Compound all ? all.integer(name, 0) : 0;
    }

    private static void number(HostEntity self, String field, String name, int value) {
        self.field(field, Compound.of(name, value));
    }

    public static Input getCurrentInput(HostEntity self) {
        return Keys.of(number(self, "keys"));
    }

    // ---- items ----

    private record Given(Collection<ItemStack> leftovers, Collection<Item> drops) implements PlayerGiveResult {}

    /** What has no room falls to the ground, where only this player can take it at first. */
    public static PlayerGiveResult give(HostEntity self, Collection<ItemStack> items, boolean drop) {
        Player player = (Player) self;
        List<ItemStack> left = new ArrayList<>();
        List<Item> dropped = new ArrayList<>();
        for (ItemStack item : items) {
            if (item == null || item.isEmpty()) {
                throw new IllegalArgumentException("cannot give nothing");
            }
            left.addAll(player.getInventory().addItem(item.clone()).values());
        }
        for (ItemStack item : drop ? left : List.<ItemStack>of()) {
            dropped.add(self.getWorld().dropItem(player.getEyeLocation().subtract(0, 0.3, 0), item, thing -> {
                thing.setThrower(player.getUniqueId());
                thing.setOwner(player.getUniqueId());
                thing.setPickupDelay(0);
            }));
        }
        return new Given(left, dropped);
    }

    public static FishHook getFishHook(HostEntity self) {
        return Live.entities().byId(number(self, "cast")) instanceof FishHook hook ? hook : null;
    }

    public static Collection<EnderPearl> getEnderPearls(HostEntity self) {
        List<EnderPearl> pearls = new ArrayList<>();
        for (World world : Bukkit.getWorlds()) {
            for (EnderPearl pearl : world.getEntitiesByClass(EnderPearl.class)) {
                if (self.equals(pearl.getShooter())) {
                    pearls.add(pearl);
                }
            }
        }
        return pearls;
    }

    public static Firework fireworkBoost(HostEntity self, ItemStack item) {
        Player player = (Player) self;
        if (!player.isGliding()) {
            throw new IllegalArgumentException("only who glides can be boosted");
        }
        if (item == null || !(item.getItemMeta() instanceof FireworkMeta)) {
            throw new IllegalArgumentException("only a firework rocket boosts");
        }
        Firework rocket = self.getWorld().createEntity(self.getLocation(), Firework.class);
        rocket.setItem(item.asOne());
        rocket.setAttachedTo(player);
        rocket.setShooter(player);
        if (!new PlayerElytraBoostEvent(player, item, rocket, EquipmentSlot.HAND).callEvent()) {
            return null;
        }
        self.getWorld().addEntity(rocket);
        return rocket;
    }

    // ---- attacks and what others make of the player ----

    public static float getCooldownPeriod(HostEntity self) {
        return self.field("strikes") instanceof Compound swing ? (float) swing.decimal("pause", 1) : 1;
    }

    public static float getCooledAttackStrength(HostEntity self, float ahead) {
        return Math.clamp((number(self, "strikes", "since") + ahead) / getCooldownPeriod(self), 0, 1);
    }

    public static void resetCooldown(HostEntity self) {
        number(self, "strikes", "since", 0);
    }

    public static boolean getAffectsSpawning(HostEntity self) {
        return number(self, "ignored") == 0;
    }

    public static void setAffectsSpawning(HostEntity self, boolean affects) {
        self.field("ignored", affects ? 0 : 1);
    }

    public static void openVirtualSign(HostEntity self, Position at, Side side) {
        self.order("sign", Compound.builder().put("pos", new int[] {at.blockX(), at.blockY(), at.blockZ()})
                .put("front", Nbt.flag(side == Side.FRONT)).build());
    }

    public static int getEnchantmentSeed(HostEntity self) {
        return number(self, "luck");
    }

    public static void setEnchantmentSeed(HostEntity self, int seed) {
        self.field("luck", seed);
    }

    public static void saveData(HostEntity self) {
        self.order("save", Compound.EMPTY);
    }

    // ---- what the client says ----

    public static boolean isAllowingServerListings(HostEntity self) {
        return ((Player) self).getClientOption(ClientOption.ALLOW_SERVER_LISTINGS);
    }

    public static Set<Long> getSentChunkKeys(HostEntity self) {
        Set<Long> sent = new HashSet<>();
        if (self.order("sent", Compound.EMPTY) instanceof long[] chunks) {
            for (long chunk : chunks) {
                sent.add(chunk);
            }
        }
        return sent;
    }

    public static Set<Chunk> getSentChunks(HostEntity self) {
        Set<Chunk> sent = new HashSet<>();
        getSentChunkKeys(self).forEach(key -> sent.add(self.getWorld().getChunkAt((int) (long) key, (int) (key >> 32))));
        return sent;
    }

    // ---- hunger, experience and dread ----

    private static int rate(HostEntity self, String name, int usual) {
        int rate = number(self, HUNGER, name);
        return rate == 0 ? usual : rate;
    }

    public static int getSaturatedRegenRate(HostEntity self) {
        return rate(self, "quick", USUAL_QUICK);
    }

    public static void setSaturatedRegenRate(HostEntity self, int ticks) {
        number(self, HUNGER, "quick", ticks);
    }

    public static int getUnsaturatedRegenRate(HostEntity self) {
        return rate(self, "slow", USUAL_SLOW);
    }

    public static void setUnsaturatedRegenRate(HostEntity self, int ticks) {
        number(self, HUNGER, "slow", ticks);
    }

    public static int getStarvationRate(HostEntity self) {
        return rate(self, "starve", USUAL_SLOW);
    }

    public static void setStarvationRate(HostEntity self, int ticks) {
        number(self, HUNGER, "starve", ticks);
    }

    public static int getExpCooldown(HostEntity self) {
        return number(self, "orbPause");
    }

    public static void setExpCooldown(HostEntity self, int ticks) {
        self.field("orbPause", ticks);
    }

    public static int getDeathScreenScore(HostEntity self) {
        return number(self, "score");
    }

    public static void setDeathScreenScore(HostEntity self, int score) {
        self.field("score", score);
    }

    public static int getWardenWarningLevel(HostEntity self) {
        return number(self, DREAD, "level");
    }

    public static void setWardenWarningLevel(HostEntity self, int level) {
        number(self, DREAD, "level", level);
    }

    public static void increaseWardenWarningLevel(HostEntity self) {
        setWardenWarningLevel(self, getWardenWarningLevel(self) + 1);
    }

    public static int getWardenWarningCooldown(HostEntity self) {
        return number(self, DREAD, "pause");
    }

    public static void setWardenWarningCooldown(HostEntity self, int ticks) {
        number(self, DREAD, "pause", ticks);
    }

    public static int getWardenTimeSinceLastWarning(HostEntity self) {
        return number(self, DREAD, "since");
    }

    public static void setWardenTimeSinceLastWarning(HostEntity self, int ticks) {
        number(self, DREAD, "since", ticks);
    }

    public static void setLastDeathLocation(HostEntity self, Location at) {
        self.field("died", at == null ? Compound.EMPTY : Locations.stored(at));
    }
}
