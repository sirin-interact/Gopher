package gopher.value.block;

import gopher.value.Values;
import gopher.value.data.Elements;
import org.bukkit.Sound;
import org.bukkit.SoundGroup;

/** The sounds of one block in the order break, step, place, hit, fall. Each is an id plus one, or 0 for silence. */
public record HostSoundGroup(float volume, float pitch, int[] sounds) implements SoundGroup {
    private static final String SILENCE = "minecraft:intentionally_empty";
    private static final String[] PARTS = {"break", "step", "place", "hit", "fall"};

    private Sound sound(int index) {
        int id = sounds[index] - 1;
        if (id >= 0) {
            return Elements.find(Sound.class, Values.current().shapes().vocabulary().names("sound_event").get(id));
        }
        Sound silence = Elements.find(Sound.class, SILENCE);
        // 26.4.1 has no such sound any more, and Paper names that of stone there.
        return silence != null ? silence : Elements.find(Sound.class, "minecraft:block.stone." + PARTS[index]);
    }

    @Override
    public float getVolume() {
        return pitch == 0 ? 1 : volume;
    }

    @Override
    public float getPitch() {
        return pitch == 0 ? 1 : pitch;
    }

    @Override
    public Sound getBreakSound() {
        return sound(0);
    }

    @Override
    public Sound getStepSound() {
        return sound(1);
    }

    @Override
    public Sound getPlaceSound() {
        return sound(2);
    }

    @Override
    public Sound getHitSound() {
        return sound(3);
    }

    @Override
    public Sound getFallSound() {
        return sound(4);
    }
}
