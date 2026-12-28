package gopher.live.entity;

import org.bukkit.util.Transformation;
import org.joml.Matrix3d;
import org.joml.Matrix4f;
import org.joml.Quaternionf;
import org.joml.Vector3d;
import org.joml.Vector3f;

/** Takes a matrix apart into a rotation, a scale and another rotation, which is what clients want of a display. */
final class MatrixParts {
    private static final int ROUNDS = 16;
    /** What floats cannot tell from nothing, and what doubles cannot. */
    private static final double NOTHING = 1e-6;
    private static final double EXACTLY_NOTHING = 1e-14;

    private MatrixParts() {}

    static Transformation of(Matrix4f matrix) {
        double unit = matrix.m33() == 0 ? 1 : 1 / matrix.m33();
        Matrix3d m = new Matrix3d(matrix).scale(unit);
        Matrix3d right = axes(new Matrix3d(m).transpose().mul(m));
        Matrix3d left = new Matrix3d(m).mul(right);
        Vector3d scale = left.getScale(new Vector3d());
        normalise(left, scale);
        if (left.determinant() < 0) {
            left.setColumn(0, left.getColumn(0, new Vector3d()).negate());
            scale.x = -scale.x;
        }
        Vector3f move = matrix.getTranslation(new Vector3f()).mul((float) unit);
        return new Transformation(move, left.getNormalizedRotation(new Quaternionf()),
                scale.get(new Vector3f()), right.transpose().getNormalizedRotation(new Quaternionf()));
    }

    /**
     * The axes along which a symmetric matrix only stretches, as the columns of a rotation. When they are the usual ones
     * but for some noise, the second rotation is not needed.
     */
    private static Matrix3d axes(Matrix3d a) {
        Matrix3d axes = new Matrix3d();
        double size = Math.abs(a.m00()) + Math.abs(a.m11()) + Math.abs(a.m22());
        if (Math.max(Math.abs(a.m01()), Math.max(Math.abs(a.m02()), Math.abs(a.m12()))) <= NOTHING * size) {
            return axes;
        }
        for (int round = 0; round < ROUNDS; round++) {
            boolean done = true;
            for (int p = 0; p < 2; p++) {
                for (int q = p + 1; q < 3; q++) {
                    double off = a.get(p, q);
                    if (Math.abs(off) <= EXACTLY_NOTHING * size) {
                        continue;
                    }
                    done = false;
                    double angle = 0.5 * Math.atan2(2 * off, a.get(q, q) - a.get(p, p));
                    Matrix3d turn = new Matrix3d().set(p, p, Math.cos(angle)).set(q, q, Math.cos(angle))
                            .set(q, p, Math.sin(angle)).set(p, q, -Math.sin(angle));
                    a = new Matrix3d(turn).transpose().mul(a).mul(turn);
                    axes.mul(turn);
                }
            }
            if (done) {
                break;
            }
        }
        return axes;
    }

    /** Gives all columns the length 1 and right angles, also those of a matrix that is flat. */
    private static void normalise(Matrix3d m, Vector3d lengths) {
        for (int i = 0; i < 3; i++) {
            Vector3d column = m.getColumn(i, new Vector3d());
            if (lengths.get(i) > NOTHING) {
                m.setColumn(i, column.div(lengths.get(i)));
            } else {
                lengths.setComponent(i, 0);
                m.setColumn(i, new Vector3d());
            }
        }
        for (int i = 0; i < 3; i++) {
            if (m.getColumn(i, new Vector3d()).lengthSquared() == 0) {
                m.setColumn(i, missing(m, i));
            }
        }
    }

    private static Vector3d missing(Matrix3d m, int column) {
        Vector3d one = m.getColumn((column + 1) % 3, new Vector3d());
        Vector3d other = m.getColumn((column + 2) % 3, new Vector3d());
        if (one.lengthSquared() > 0 && other.lengthSquared() > 0) {
            return one.cross(other);
        }
        Vector3d known = one.lengthSquared() > 0 ? one : other;
        if (known.lengthSquared() == 0) {
            return new Vector3d().setComponent(column, 1);
        }
        Vector3d any = Math.abs(known.x) < 0.5 ? new Vector3d(1, 0, 0) : new Vector3d(0, 1, 0);
        return known.cross(any, new Vector3d()).normalize();
    }
}
