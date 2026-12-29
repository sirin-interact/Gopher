package gopher.live.player;

import com.destroystokyo.paper.ClientOption;
import gopher.live.entity.HostEntity;
import gopher.value.data.Locations;
import gopher.value.nbt.Compound;
import java.util.HashSet;
import java.util.Set;
import org.bukkit.Chunk;
import org.bukkit.Input;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.entity.Player;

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
