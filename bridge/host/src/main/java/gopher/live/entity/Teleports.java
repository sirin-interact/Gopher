package gopher.live.entity;

import gopher.gen.Keep;
import io.papermc.paper.entity.TeleportFlag;
import java.util.EnumSet;
import java.util.Set;

/** The flags of teleports. */
public final class Teleports {
    static final TeleportFlag[] NO_FLAGS = {};
    /** Only the direction changes. */
    static final int TURN = bit(Keep.PASSENGERS) | bit(Keep.VEHICLE) | bit(Keep.VIEW) | bit(Keep.VELOCITYX)
            | bit(Keep.VELOCITYY) | bit(Keep.VELOCITYZ);

    private Teleports() {}

    /** TURN by angles that a client adds to how it looks by itself, as far as they are relative. */
    static int turn(boolean yaw, boolean pitch) {
        return TURN | (yaw ? bit(Keep.YAW) : 0) | (pitch ? bit(Keep.PITCH) : 0);
    }

    private static int bit(Keep what) {
        return 1 << what.ordinal();
    }

    static int bits(TeleportFlag... flags) {
        int bits = 0;
        for (TeleportFlag flag : flags) {
            bits |= switch (flag) {
                case TeleportFlag.EntityState state -> switch (state) {
                    case RETAIN_PASSENGERS -> bit(Keep.PASSENGERS);
                    case RETAIN_VEHICLE -> 0; // Paper lets everybody get off all the same
                    case RETAIN_OPEN_INVENTORY -> bit(Keep.VIEW);
                };
                case TeleportFlag.Relative relative -> bit(of(relative));
                default -> throw new IllegalArgumentException("unknown flag " + flag);
            };
        }
        return bits;
    }

    /** Positions have two names in the API, and which of them is the constant depends on the version. */
    private static Keep of(TeleportFlag.Relative relative) {
        return switch (relative.name()) {
            case "X", "POSITION_X" -> Keep.X;
            case "Y", "POSITION_Y" -> Keep.Y;
            case "Z", "POSITION_Z" -> Keep.Z;
            case "YAW" -> Keep.YAW;
            case "PITCH" -> Keep.PITCH;
            case "VELOCITY_X" -> Keep.VELOCITYX;
            case "VELOCITY_Y" -> Keep.VELOCITYY;
            case "VELOCITY_Z" -> Keep.VELOCITYZ;
            default -> Keep.TURNVELOCITY;
        };
    }

    /** The flags of a teleport of the core. */
    public static Set<TeleportFlag.Relative> relative(int bits) {
        Set<TeleportFlag.Relative> flags = EnumSet.noneOf(TeleportFlag.Relative.class);
        for (TeleportFlag.Relative flag : TeleportFlag.Relative.values()) {
            if ((bits & bits(flag)) != 0) {
                flags.add(flag);
            }
        }
        return flags;
    }
}
