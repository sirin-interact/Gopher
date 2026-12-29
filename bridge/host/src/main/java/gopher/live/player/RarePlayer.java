package gopher.live.player;

import com.destroystokyo.paper.ClientOption;
import gopher.live.entity.HostEntity;
import gopher.value.data.Locations;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.text.Texts;
import java.time.Duration;
import java.util.Collection;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import org.bukkit.Chunk;
import org.bukkit.Input;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.ServerLinks;
import org.bukkit.entity.Player;
import org.bukkit.event.player.PlayerResourcePackStatusEvent;

/** Rarer methods of players. Most of them are one field of the core. */
public final class RarePlayer {
    private static final int TICK = 50;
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

    // ---- the list of players ----

    private static boolean list(HostEntity self, Player other, boolean on) {
        if (!((Player) self).canSee(other)) {
            throw new IllegalStateException(self.getName() + " cannot see " + other.getName());
        }
        return self.did("list", Compound.builder().put("id", other.getEntityId()).put("on", Nbt.flag(on)).build());
    }

    public static boolean listPlayer(HostEntity self, Player other) {
        return list(self, other, true);
    }

    public static boolean unlistPlayer(HostEntity self, Player other) {
        return list(self, other, false);
    }

    public static boolean isListed(HostEntity self, Player other) {
        return self.did("list", Compound.of("id", other.getEntityId()));
    }

    // ---- words, links and other servers ----

    private static void words(HostEntity self, int how, Collection<String> words) {
        self.order("words", Compound.builder().put("how", how).put("names", List.copyOf(words)).build());
    }

    public static void addCustomChatCompletions(HostEntity self, Collection<String> words) {
        words(self, 0, words);
    }

    public static void removeCustomChatCompletions(HostEntity self, Collection<String> words) {
        words(self, 1, words);
    }

    public static void setCustomChatCompletions(HostEntity self, Collection<String> words) {
        words(self, 2, words);
    }

    public static void addAdditionalChatCompletions(HostEntity self, Collection<String> words) {
        words(self, 0, words);
    }

    public static void removeAdditionalChatCompletions(HostEntity self, Collection<String> words) {
        words(self, 1, words);
    }

    public static void transfer(HostEntity self, String host, int port) {
        self.order("transfer", Compound.builder().put("host", host).put("port", port).build());
    }

    public static void sendLinks(HostEntity self, ServerLinks links) {
        self.order("links", Compound.of("links", links.getLinks().stream().map(link -> {
            Compound.Builder about = Compound.builder().put("url", link.getUrl().toString());
            return (Object) (link.getType() != null ? about.put("kind", link.getType().ordinal())
                    : about.put("name", Texts.toNbt(link.displayName()))).build();
        }).toList()));
    }

    public static void storeCookie(HostEntity self, NamespacedKey key, byte[] data) {
        self.order("cookie", Compound.builder().put("key", key.toString()).put("data", data).build());
    }

    public static boolean isTransferred(HostEntity self) {
        return false;
    }

    // ---- what the client says ----

    public static PlayerResourcePackStatusEvent.Status getResourcePackStatus(HostEntity self) {
        int status = self.field("pack") instanceof Number last ? last.intValue() : -1;
        return status < 0 ? null : PlayerResourcePackStatusEvent.Status.values()[status];
    }

    public static Duration getIdleDuration(HostEntity self) {
        return Duration.ofMillis(self.field("idle") instanceof Number ticks ? ticks.longValue() * TICK : 0);
    }

    public static void resetIdleDuration(HostEntity self) {
        self.order("stir", Compound.EMPTY);
    }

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

    public static void sendHurtAnimation(HostEntity self, float yaw) {
        self.order("tilt", Compound.builder().put("yaw", yaw).put("to", self.getEntityId()).build());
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

    public static boolean hasSeenWinScreen(HostEntity self) {
        return number(self, "seenCredits") != 0;
    }

    public static void setHasSeenWinScreen(HostEntity self, boolean seen) {
        self.field("seenCredits", Nbt.flag(seen));
    }
}
