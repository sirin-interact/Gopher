package gopher.live.player;

import gopher.gen.PackStatus;
import gopher.live.Enums;
import gopher.live.entity.Entities;
import gopher.value.nbt.Nbt;
import io.papermc.paper.entity.LookAnchor;
import java.time.Duration;
import java.util.Collection;
import java.util.List;
import java.util.UUID;
import net.kyori.adventure.resource.ResourcePackCallback;
import net.kyori.adventure.resource.ResourcePackStatus;
import org.bukkit.Input;
import org.bukkit.Location;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.event.player.PlayerResourcePackStatusEvent;

/** What the client of a player tells, and what it is asked to do or to show in its own windows. */
public final class Clients {
    private static final PlayerResourcePackStatusEvent.Status[] PACKS = Enums.table(
            PlayerResourcePackStatusEvent.Status.class, PackStatus.values(), PlayerResourcePackStatusEvent.Status.DECLINED);
    private static final int MILLIS_PER_TICK = 50;
    private static final int ADD = 0;
    private static final int REMOVE = 1;
    private static final int REPLACE = 2;

    private Clients() {}

    // ---- the list of players ----

    public static boolean isListed(HostPlayer self, Player other) {
        return self.canSee(other) && !self.unlisted().contains(other.getUniqueId());
    }

    private static boolean list(HostPlayer self, Player other, boolean on) {
        if (!self.canSee(other)) {
            throw new IllegalStateException(self.getName() + " cannot see " + other.getName());
        }
        boolean changed = on ? self.unlisted().remove(other.getUniqueId()) : self.unlisted().add(other.getUniqueId());
        if (changed) {
            self.change(core -> core.playerList(self.getEntityId(), new int[] {other.getEntityId()}, on));
        }
        return changed;
    }

    public static boolean unlistPlayer(HostPlayer self, Player other) {
        return list(self, other, false);
    }

    public static boolean listPlayer(HostPlayer self, Player other) {
        return list(self, other, true);
    }

    // ---- words in the chat ----

    private static void words(HostPlayer self, int what, Collection<String> words) {
        self.change(core -> core.playerWords(self.getEntityId(), what, List.copyOf(words)));
    }

    public static void addCustomChatCompletions(HostPlayer self, Collection<String> words) {
        words(self, ADD, words);
    }

    public static void removeCustomChatCompletions(HostPlayer self, Collection<String> words) {
        words(self, REMOVE, words);
    }

    public static void setCustomChatCompletions(HostPlayer self, Collection<String> words) {
        words(self, REPLACE, words);
    }

    public static void addAdditionalChatCompletions(HostPlayer self, Collection<String> words) {
        words(self, ADD, words);
    }

    public static void removeAdditionalChatCompletions(HostPlayer self, Collection<String> words) {
        words(self, REMOVE, words);
    }

    // ---- hands and eyes ----

    /** The keys as the client sends them. */
    public record Keys(int flags) implements Input {
        private boolean has(int bit) {
            return (flags & 1 << bit) != 0;
        }

        @Override
        public boolean isForward() {
            return has(0);
        }

        @Override
        public boolean isBackward() {
            return has(1);
        }

        @Override
        public boolean isLeft() {
            return has(2);
        }

        @Override
        public boolean isRight() {
            return has(3);
        }

        @Override
        public boolean isJump() {
            return has(4);
        }

        @Override
        public boolean isSneak() {
            return has(5);
        }

        @Override
        public boolean isSprint() {
            return has(6);
        }
    }

    public static Input getCurrentInput(HostPlayer self) {
        return new Keys(self.field("input") instanceof Number flags ? flags.intValue() : 0);
    }

    public static void sendHurtAnimation(HostPlayer self, float yaw) {
        self.change(core -> core.playerHurt(self.getEntityId(), yaw));
    }

    private static int number(LookAnchor anchor) {
        return anchor == LookAnchor.EYES ? 1 : 0;
    }

    public static void lookAt(HostPlayer self, double x, double y, double z, LookAnchor anchor) {
        self.change(core -> core.playerLook(self.getEntityId(), number(anchor), x, y, z, Entities.NOBODY, 0));
    }

    public static void lookAt(HostPlayer self, Entity target, LookAnchor anchor, LookAnchor targetAnchor) {
        Location at = target.getLocation();
        double height = targetAnchor == LookAnchor.EYES ? target.getHeight() : 0;
        self.change(core -> core.playerLook(self.getEntityId(), number(anchor), at.getX(), at.getY() + height, at.getZ(),
                target.getEntityId(), number(targetAnchor)));
    }

    // ---- idle players ----

    public static Duration getIdleDuration(HostPlayer self) {
        return Duration.ofMillis(self.field("idle") instanceof Number ticks ? ticks.longValue() * MILLIS_PER_TICK : 0);
    }

    public static void resetIdleDuration(HostPlayer self) {
        self.field("active", Nbt.flag(true));
    }

    public static boolean hasSeenWinScreen(HostPlayer self) {
        return self.field("seenCredits") instanceof Number seen && seen.intValue() != 0;
    }

    public static void setHasSeenWinScreen(HostPlayer self, boolean seen) {
        self.field("seenCredits", Nbt.flag(seen));
    }

    // ---- resource packs ----

    /** Null while the client has not said anything. */
    public static PlayerResourcePackStatusEvent.Status getResourcePackStatus(HostPlayer self) {
        int status = self.packStatus();
        return status < 0 ? null : PACKS[status];
    }

    /** Remembers what the client says about a pack, and tells whoever has sent it. */
    public static void unpacked(HostPlayer self, UUID pack, int status) {
        self.packStatus(status);
        ResourcePackStatus told = ResourcePackStatus.valueOf(PACKS[status].name());
        ResourcePackCallback callback = told.intermediate() ? self.packs().get(pack) : self.packs().remove(pack);
        if (callback != null) {
            callback.packEventReceived(pack, told, self);
        }
    }
}
