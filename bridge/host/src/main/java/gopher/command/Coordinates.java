package gopher.command;

import com.mojang.brigadier.StringReader;
import com.mojang.brigadier.exceptions.CommandSyntaxException;
import org.bukkit.Location;
import org.bukkit.util.Vector;

/** Up to three coordinates, each absolute, relative to the source (~) or, all together, along its view (^). */
final class Coordinates {
    private enum Kind { ABSOLUTE, RELATIVE, LOCAL }

    private final Kind[] kinds;
    private final double[] values;

    private Coordinates(int count) {
        kinds = new Kind[count];
        values = new double[count];
    }

    /** Whole numbers mean the middle of a block when centred. The height is never moved. */
    static Coordinates read(StringReader reader, int count, boolean blocks, boolean centred)
            throws CommandSyntaxException {
        Coordinates result = new Coordinates(count);
        for (int i = 0; i < count; i++) {
            if (i > 0) {
                if (!reader.canRead() || reader.peek() != ' ') {
                    throw HostArgument.error(reader, count == 2 ? "argument.pos2d.incomplete" : "argument.pos3d.incomplete");
                }
                reader.skip();
            }
            boolean height = count == 3 && i == 1;
            result.readOne(reader, i, blocks, centred && !height);
        }
        boolean anyLocal = result.has(Kind.LOCAL);
        if (anyLocal && (count < 3 || result.has(Kind.ABSOLUTE) || result.has(Kind.RELATIVE))) {
            throw HostArgument.error(reader, "argument.pos.mixed");
        }
        return result;
    }

    private void readOne(StringReader reader, int i, boolean blocks, boolean centred) throws CommandSyntaxException {
        if (!reader.canRead()) {
            throw HostArgument.error(reader, "argument.pos.missing.double");
        }
        char first = reader.peek();
        kinds[i] = first == '~' ? Kind.RELATIVE : first == '^' ? Kind.LOCAL : Kind.ABSOLUTE;
        if (kinds[i] != Kind.ABSOLUTE) {
            reader.skip();
            values[i] = reader.canRead() && reader.peek() != ' ' ? reader.readDouble() : 0;
        } else if (blocks) {
            values[i] = reader.readInt();
        } else {
            int start = reader.getCursor();
            values[i] = reader.readDouble();
            boolean whole = reader.getString().indexOf('.', start) < 0
                    || reader.getString().indexOf('.', start) >= reader.getCursor();
            values[i] += centred && whole ? 0.5 : 0;
        }
    }

    private boolean has(Kind kind) {
        for (Kind own : kinds) {
            if (own == kind) {
                return true;
            }
        }
        return false;
    }

    /** Coordinate i on top of the value the source has there. */
    double at(int i, double base) {
        return kinds[i] == Kind.RELATIVE ? base + values[i] : values[i];
    }

    Vector resolve(Location base) {
        if (!has(Kind.LOCAL)) {
            return new Vector(at(0, base.getX()), at(1, base.getY()), at(2, base.getZ()));
        }
        double yaw = Math.toRadians(base.getYaw() + 90);
        Vector forward = direction(yaw, Math.toRadians(-base.getPitch()));
        Vector up = direction(yaw, Math.toRadians(90 - base.getPitch()));
        Vector left = up.clone().crossProduct(forward);
        return base.toVector()
                .add(left.multiply(values[0]))
                .add(up.multiply(values[1]))
                .add(forward.multiply(values[2]));
    }

    private static Vector direction(double yaw, double pitch) {
        return new Vector(Math.cos(yaw) * Math.cos(pitch), Math.sin(pitch), Math.sin(yaw) * Math.cos(pitch));
    }
}
