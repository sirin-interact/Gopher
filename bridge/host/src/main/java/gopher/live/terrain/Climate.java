package gopher.live.terrain;

import org.bukkit.generator.BiomeParameterPoint;

/** The climate that the game would calculate for a place. Nothing here can, so it is the same everywhere. */
public final class Climate implements BiomeParameterPoint {
    static final BiomeParameterPoint UNKNOWN = new Climate();
    private static final double LIMIT = 2;

    private Climate() {}

    @Override
    public double getTemperature() {
        return 0;
    }

    @Override
    public double getMaxTemperature() {
        return LIMIT;
    }

    @Override
    public double getMinTemperature() {
        return -LIMIT;
    }

    @Override
    public double getHumidity() {
        return 0;
    }

    @Override
    public double getMaxHumidity() {
        return LIMIT;
    }

    @Override
    public double getMinHumidity() {
        return -LIMIT;
    }

    @Override
    public double getContinentalness() {
        return 0;
    }

    @Override
    public double getMaxContinentalness() {
        return LIMIT;
    }

    @Override
    public double getMinContinentalness() {
        return -LIMIT;
    }

    @Override
    public double getErosion() {
        return 0;
    }

    @Override
    public double getMaxErosion() {
        return LIMIT;
    }

    @Override
    public double getMinErosion() {
        return -LIMIT;
    }

    @Override
    public double getDepth() {
        return 0;
    }

    @Override
    public double getMaxDepth() {
        return LIMIT;
    }

    @Override
    public double getMinDepth() {
        return -LIMIT;
    }

    @Override
    public double getWeirdness() {
        return 0;
    }

    @Override
    public double getMaxWeirdness() {
        return LIMIT;
    }

    @Override
    public double getMinWeirdness() {
        return -LIMIT;
    }
}
