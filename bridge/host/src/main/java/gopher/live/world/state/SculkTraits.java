package gopher.live.world.state;

import gopher.live.entity.Entities;
import gopher.value.nbt.Compound;
import io.papermc.paper.math.Position;
import org.bukkit.block.Block;
import org.bukkit.block.CalibratedSculkSensor;
import org.bukkit.entity.Player;

/** What blocks of sculk hear and do. */
public final class SculkTraits {
    private SculkTraits() {}

    public static final class OfSensor {
        /** The core hears by it. Files of the game have no place for it. */
        private static final String RANGE = "Gopher.ListenerRange";
        private static final int USUAL = 8;
        private static final int CALIBRATED = 16;

        private OfSensor() {}

        public static int getListenerRange(HostBlockState self) {
            return self.integer(RANGE, self instanceof CalibratedSculkSensor ? CALIBRATED : USUAL);
        }

        public static void setListenerRange(HostBlockState self, int range) {
            if (range <= 0) {
                throw new IllegalArgumentException("a sensor hears farther than " + range + " blocks");
            }
            self.field(RANGE, range);
        }
    }

    public static final class OfShrieker {
        private OfShrieker() {}

        public static void tryShriek(HostBlockState self, Player player) {
            RareStates.order(self.getBlock(), "shriek", Compound.of("by", player == null ? Entities.NOBODY : player.getEntityId()));
        }
    }

    public static final class OfCatalyst {
        /** The charge of a death starts in the block half a block above its place. */
        private static final double UP = 0.5;

        private OfCatalyst() {}

        public static void bloom(HostBlockState self, Block block, int charges) {
            bloom(self, block.getX(), block.getY(), block.getZ(), charges);
        }

        public static void bloom(HostBlockState self, Position position, int charge) {
            bloom(self, position.blockX(), (int) Math.floor(position.y() + UP), position.blockZ(), charge);
        }

        private static void bloom(HostBlockState self, int x, int y, int z, int charge) {
            RareStates.order(self.getBlock(), "bloom", Compound.of("at", new int[] {x, y, z}).with("charge", charge));
        }
    }
}
