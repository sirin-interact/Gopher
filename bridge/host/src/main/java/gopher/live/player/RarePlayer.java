package gopher.live.player;

import com.destroystokyo.paper.ClientOption;
import com.destroystokyo.paper.event.player.PlayerElytraBoostEvent;
import gopher.gen.Num;
import gopher.live.FieldTable;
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
import io.papermc.paper.math.Position;
import org.bukkit.Bukkit;
import org.bukkit.Chunk;
import org.bukkit.Input;
import org.bukkit.Location;
import org.bukkit.World;
import org.bukkit.block.sign.Side;
import org.bukkit.entity.EnderPearl;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Firework;
import org.bukkit.entity.FishHook;
import org.bukkit.entity.Player;
import org.bukkit.event.player.PlayerExpCooldownChangeEvent;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.FireworkMeta;

/** Rarer methods of players. Most of them are one field of the core. */
public final class RarePlayer {
    private static final String HUNGER = "hunger";
    private static final String DREAD = "dread";
    private static final int USUAL_QUICK = 10;
    private static final int USUAL_SLOW = 80;

    private RarePlayer() {}

    private static int number(HostEntity self, String field, String name) {
        return self.field(field) instanceof Compound all ? all.integer(name, 0) : 0;
    }

    private static void number(HostEntity self, String field, String name, int value) {
        self.field(field, Compound.of(name, value));
    }

    /** What the client of a player holds down. */
    public static Input getCurrentInput(HostEntity self) {
        if (self instanceof HostPlayer player && player.listedBy == Live.players() && self.isInWorld()) {
            int keys = Live.region().playerInput(self.getEntityId());
            if (keys >= 0 && keys < 128) {
                return HostInput.of(keys);
            }
        }
        return HostInput.of((int) self.number(Num.INPUTKEYS));
    }

    private static float way(boolean there, boolean back) {
        return there == back ? 0 : there ? 1 : -1;
    }

    public static float getForwardsMovement(HostEntity self) {
        Input keys = getCurrentInput(self);
        return way(keys.isForward(), keys.isBackward());
    }

    public static float getSidewaysMovement(HostEntity self) {
        Input keys = getCurrentInput(self);
        return way(keys.isLeft(), keys.isRight());
    }

    /** The API says that players never have any. */
    public static float getUpwardsMovement(HostEntity self) {
        return 0;
    }

    public static boolean canCriticalAttack(HostEntity self, Entity target) {
        return self.did("crits", target.getEntityId());
    }

    public static void resetFlyingTicks(HostEntity self) {
        self.order("lands", Compound.EMPTY);
    }

    public static FishHook getFishHook(HostEntity self) {
        return Live.entities().byId(self.integer("cast", 0)) instanceof FishHook hook ? hook : null;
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
        return pause(swing(self));
    }

    private static Compound swing(HostEntity self) {
        return self.field("strikes") instanceof Compound swing ? swing : Compound.EMPTY;
    }

    private static float pause(Compound swing) {
        return (float) swing.decimal("pause", 1);
    }

    public static float getCooledAttackStrength(HostEntity self, float ahead) {
        Compound swing = swing(self);
        return Math.clamp((swing.integer("since", 0) + ahead) / pause(swing), 0, 1);
    }

    public static void resetCooldown(HostEntity self) {
        number(self, "strikes", "since", 0);
    }

    public static boolean getAffectsSpawning(HostEntity self) {
        return self.integer("ignored", 0) == 0;
    }

    public static void setAffectsSpawning(HostEntity self, boolean affects) {
        self.field("ignored", affects ? 0 : 1);
    }

    public static void openVirtualSign(HostEntity self, Position at, Side side) {
        self.order("sign", Compound.builder().put("pos", new int[] {at.blockX(), at.blockY(), at.blockZ()})
                .put("front", Nbt.flag(side == Side.FRONT)).build());
    }

    public static int getEnchantmentSeed(HostEntity self) {
        return self.integer("luck", 0);
    }

    public static void setEnchantmentSeed(HostEntity self, int seed) {
        self.field("luck", seed);
    }

    public static void startRiptideAttack(HostEntity self, int duration, float strength, ItemStack item) {
        if (duration <= 0) {
            throw new IllegalArgumentException("Duration must be greater than 0");
        }
        if (!(strength >= 0)) {
            throw new IllegalArgumentException("Damage must not be negative");
        }
        self.order("spin", Compound.of("ticks", duration).with("strength", (double) strength)
                .with("item", FieldTable.stored(item)));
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
        getSentChunkKeys(self).forEach(key -> sent.add(self.getWorld().getChunkAt((int) (long) key, (int) (key >> 32), false)));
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
        return self.integer("orbPause", 0);
    }

    public static void setExpCooldown(HostEntity self, int ticks) {
        if (Bukkit.isPrimaryThread()) {
            PlayerExpCooldownChangeEvent event = new PlayerExpCooldownChangeEvent(
                    (Player) self, ticks, PlayerExpCooldownChangeEvent.ChangeReason.PLUGIN);
            event.callEvent();
            ticks = event.getNewCooldown();
        }
        self.field("orbPause", ticks);
    }

    public static int getDeathScreenScore(HostEntity self) {
        return self.integer("score", 0);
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
