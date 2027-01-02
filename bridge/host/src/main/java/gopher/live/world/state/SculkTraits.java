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
        /** Paper has the range under this name, and only one that is not the usual one. */
        private static final String RANGE = "Paper.ListenerRange";
        private static final int USUAL = 8;
        private static final int CALIBRATED = 16;

        private OfSensor() {}

        private static int usual(HostBlockState self) {
            return self instanceof CalibratedSculkSensor ? CALIBRATED : USUAL;
        }

        public static int getListenerRange(HostBlockState self) {
            return self.integer(RANGE, usual(self));
        }

        public static void setListenerRange(HostBlockState self, int range) {
            if (range <= 0) {
                throw new IllegalArgumentException("a sensor hears farther than " + range + " blocks");
            }
            self.field(RANGE, range == usual(self) ? Compound.EMPTY : range);
        }
    }

    public static final class OfShrieker {
        private OfShrieker() {}

        public static void tryShriek(HostBlockState self, Player player) {
            RareStates.order(self.getBlock(), "shriek", Compound.of("by", player == null ? Entities.NOBODY : player.getEntityId()));
        }
    }

    public static final class OfCatalyst {
        private OfCatalyst() {}

        public static void bloom(HostBlockState self, Block block, int charges) {
            bloom(self, block.getX(), block.getY(), block.getZ(), charges);
        }

        public static void bloom(HostBlockState self, Position position, int charge) {
            bloom(self, position.blockX(), position.blockY(), position.blockZ(), charge);
        }

        private static void bloom(HostBlockState self, int x, int y, int z, int charge) {
            if (charge <= 0) {
                throw new IllegalArgumentException("a charge is more than " + charge);
            }
            RareStates.order(self.getBlock(), "bloom", Compound.of("at", new int[] {x, y, z}).with("charge", charge));
        }
    }
}
