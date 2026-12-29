package gopher.live.world;

import gopher.live.Live;
import gopher.live.Registries;
import gopher.value.block.BlockForms;
import gopher.value.block.BlockNumbers;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtWriter;
import java.util.List;
import java.util.concurrent.ThreadLocalRandom;
import org.bukkit.Axis;
import org.bukkit.Color;
import org.bukkit.Effect;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Particle;
import org.bukkit.Registry;
import org.bukkit.Sound;
import org.bukkit.SoundCategory;
import org.bukkit.Vibration;
import org.bukkit.block.BlockFace;
import org.bukkit.block.data.BlockData;
import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemStack;
import org.bukkit.material.MaterialData;
import org.bukkit.util.Vector;

/** Sounds, particles and level events, for everybody near a place or for some players. */
public final class Effects {
    public static final int[] EVERYBODY = {};
    private static final byte[] NO_OPTIONS = {};

    private Effects() {}

    public static String nameOf(Sound sound) {
        NamespacedKey key = Registry.SOUNDS.getKey(sound);
        if (key == null) {
            throw new IllegalArgumentException(sound + " is not a registered sound");
        }
        return key.toString();
    }

    /** A sound without a seed gets a random one, so that it does not always sound the same. */
    public static void sound(Location at, String sound, SoundCategory category, float volume, float pitch, Long seed,
            int[] receivers) {
        if (at == null || sound == null || category == null) {
            return;
        }
        Live.core().worldSound(Places.toWire(at), sound, category.ordinal(), volume, pitch,
                seed == null ? ThreadLocalRandom.current().nextLong() : seed, receivers);
    }

    static void play(Location at, Effect effect, int data, int[] receivers) {
        Live.core().worldEffect(Worlds.idOf(at.getWorld()), at.getBlockX(), at.getBlockY(), at.getBlockZ(),
                effect.getId(), data, receivers);
    }

    public static void play(Player receiver, Location at, Effect effect, int data) {
        play(at, effect, data, new int[] {receiver.getEntityId()});
    }

    static int[] around(Location at, int radius) {
        return at.getWorld().getPlayers().stream().filter(player ->
                player.getLocation().distanceSquared(at) <= (double) radius * radius)
                .mapToInt(Player::getEntityId).toArray();
    }

    public static int dataOf(Effect effect, Object data) {
        return switch (data) {
            case null -> 0;
            case Integer number -> number;
            case Boolean flag -> flag ? 1 : 0;
            case Color color -> color.asRGB();
            case BlockData block -> BlockForms.stateOf(block);
            case Material material -> BlockForms.stateOf(material.createBlockData());
            case BlockFace face -> Places.number(face);
            case Axis axis -> axis.ordinal();
            default -> throw new IllegalArgumentException(effect + " takes no " + data.getClass().getName());
        };
    }

    public static void particles(Location at, Particle particle, int count, Vector spread, double speed, Object given,
            boolean force, int[] receivers) {
        Object data = given instanceof MaterialData old && particle.getDataType() == BlockData.class
                ? BlockNumbers.block(old.getItemType(), old.getData()) : given;
        if (data == null && particle.getDataType() != Void.class && particle != Particle.DUST) {
            throw new IllegalArgumentException(particle + " needs " + particle.getDataType().getName());
        }
        if (data != null && !particle.getDataType().isInstance(data)) {
            throw new IllegalArgumentException(particle + " takes no " + data.getClass().getName());
        }
        Live.core().worldParticle(Places.toWire(at), Registries.PARTICLES.of(particle), options(particle, data), count,
                spread.getX(), spread.getY(), spread.getZ(), speed, force, receivers);
    }

    private static byte[] options(Particle particle, Object data) {
        return data == null ? NO_OPTIONS : NbtWriter.network(described(particle, data).build());
    }

    /** A particle with its options, as an entity shows it. */
    public static Compound stored(Particle particle, Object data) {
        Object needed = data != null || particle.getDataType() != Color.class ? data : Color.WHITE;
        return (needed == null ? Compound.builder() : described(particle, needed))
                .put("type", particle.getKey().toString()).build();
    }

    private static Compound.Builder described(Particle particle, Object data) {
        Compound.Builder options = Compound.builder();
        switch (data) {
            case Particle.DustTransition dust -> options.put("from_color", dust.getColor().asRGB())
                    .put("to_color", dust.getToColor().asRGB()).put("scale", dust.getSize());
            case Particle.DustOptions dust ->
                    options.put("color", dust.getColor().asRGB()).put("scale", dust.getSize());
            case Particle.Spell spell -> options.put("color", spell.getColor().asRGB()).put("power", spell.getPower());
            case Particle.Trail trail -> options.put("target", List.of(trail.getTarget().getX(),
                            trail.getTarget().getY(), trail.getTarget().getZ()))
                    .put("color", trail.getColor().asRGB()).put("duration", trail.getDuration());
            case Color color -> options.put("color", color.asARGB());
            case BlockData block -> options.put("block_state", BlockForms.stateOf(block));
            case ItemStack item -> options.put("item", Stacks.toTemplate(item));
            case Float number -> options.put(particle == Particle.SCULK_CHARGE ? "roll" : "power", number);
            case Integer number -> options.put("delay", number);
            case Vibration vibration -> options.put("arrival_in_ticks", vibration.getArrivalTime())
                    .put("destination", destination(vibration.getDestination()));
            default -> GeyserOptions.write(options, data);
        }
        return options;
    }

    private static Compound destination(Vibration.Destination destination) {
        return switch (destination) {
            case Vibration.Destination.BlockDestination block -> Compound.builder().put("type", "minecraft:block")
                    .put("pos", new int[] {block.getLocation().getBlockX(), block.getLocation().getBlockY(),
                        block.getLocation().getBlockZ()}).build();
            case Vibration.Destination.EntityDestination entity -> Compound.builder().put("type", "minecraft:entity")
                    .put("source_entity", entity.getEntity().getEntityId()).build();
            default -> throw new IllegalArgumentException("a vibration cannot reach " + destination);
        };
    }

    /** Particles that only the newest versions have. This class is loaded when somebody uses one. */
    private static final class GeyserOptions {
        private GeyserOptions() {}

        static void write(Compound.Builder options, Object data) {
            switch (data) {
                case Particle.GeyserBase base -> options.put("water_blocks", base.getWaterBlocks())
                        .put("burst_impulse", base.getBurstImpulse());
                case Particle.Geyser geyser -> options.put("water_blocks", geyser.getWaterBlocks());
                default -> throw new IllegalArgumentException("particles take no " + data.getClass().getName());
            }
        }
    }
}
