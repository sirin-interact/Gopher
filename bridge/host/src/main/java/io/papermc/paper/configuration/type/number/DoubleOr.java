package io.papermc.paper.configuration.type.number;

/** Paper settings that allow a plugin to supply the default. */
public final class DoubleOr {
    private DoubleOr() {}

    public record Default(double value) {
        public double or(double fallback) {
            return Double.isFinite(value) ? value : fallback;
        }
    }
}
