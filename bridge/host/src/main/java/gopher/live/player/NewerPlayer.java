package gopher.live.player;

import io.papermc.paper.entity.PlayerPostEffects;
import io.papermc.paper.mods.ModList;
import java.util.List;
import java.util.SequencedCollection;
import java.util.stream.Stream;
import net.kyori.adventure.key.Key;
import org.bukkit.Particle;

/** Methods of players that name a type which older versions of the API do not have. */
public final class NewerPlayer {
    static final String MODS = "mods";

    private NewerPlayer() {}

    public static <T> void spawnParticle(HostPlayer self, Particle particle, double x, double y, double z, int count,
            double offsetX, double offsetY, double offsetZ, double speed, double speedY, double speedZ, T data,
            boolean force, Particle.RandomizationType randomization) {
        self.spawnParticle(particle, x, y, z, count, offsetX, offsetY, offsetZ, speed, data, force);
    }

    public static PlayerPostEffects postEffects(HostPlayer self) {
        return new Drawn(self);
    }

    public static ModList getModList(HostPlayer self) {
        return Mods.of(self.field(MODS));
    }

    public record Drawn(HostPlayer player) implements PlayerPostEffects {
        private static final String FIELD = "post_effects";

        @Override
        public List<Key> values() {
            return player.field(FIELD) instanceof List<?> names ? names.stream().map(name -> Key.key((String) name)).toList() : List.of();
        }

        private boolean replace(List<Key> now) {
            if (now.equals(values())) {
                return false;
            }
            player.field(FIELD, now.stream().map(Key::asString).toList());
            return true;
        }

        @Override
        public boolean set(SequencedCollection<Key> effects) {
            return replace(effects.stream().distinct().toList());
        }

        @Override
        public boolean add(Key effect) {
            return replace(Stream.concat(values().stream(), Stream.of(effect)).distinct().toList());
        }

        @Override
        public boolean remove(Key effect) {
            return replace(values().stream().filter(known -> !known.equals(effect)).toList());
        }

        @Override
        public boolean clear() {
            return replace(List.of());
        }

        @Override
        public void update() {
            player.field(FIELD, values().stream().map(Key::asString).toList());
        }
    }
}
