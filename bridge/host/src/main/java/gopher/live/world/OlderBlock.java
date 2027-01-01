package gopher.live.world;

import gopher.boot.HostContext;
import gopher.synth.HostObject;
import org.bukkit.Sound;
import org.bukkit.SoundGroup;

/** Methods of blocks that name a type which newer versions of the API do not have. */
public final class OlderBlock {
    private static final String SOUNDS = "com.destroystokyo.paper.block.BlockSoundGroup";

    private OlderBlock() {}

    /** Up to 26.3. */
    public static Object getSoundGroup(HostBlock self) {
        return HostContext.current().synthesizer().create(SOUNDS, self.getBlockSoundGroup(), Sounds.class.getName());
    }

    /** The same sounds as in the type that is left. */
    public static final class Sounds {
        private Sounds() {}

        private static SoundGroup of(Object self) {
            return HostObject.stateOf(self);
        }

        public static Sound getBreakSound(Object self) {
            return of(self).getBreakSound();
        }

        public static Sound getStepSound(Object self) {
            return of(self).getStepSound();
        }

        public static Sound getPlaceSound(Object self) {
            return of(self).getPlaceSound();
        }

        public static Sound getHitSound(Object self) {
            return of(self).getHitSound();
        }

        public static Sound getFallSound(Object self) {
            return of(self).getFallSound();
        }
    }
}
