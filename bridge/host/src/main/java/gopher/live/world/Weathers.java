package gopher.live.world;

import com.google.gson.JsonObject;
import gopher.boot.HostContext;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.block.Biome;

/** How warm and wet biomes are. */
final class Weathers {
    private static final String REGISTRY = "worldgen/biome";
    private static final double USUAL = 0.5;

    private record Weather(double temperature, double humidity) {}

    private static final Map<Biome, Weather> KNOWN = new ConcurrentHashMap<>();

    private Weathers() {}

    private static Weather of(Biome biome) {
        return KNOWN.computeIfAbsent(biome, key -> {
            JsonObject form = HostContext.current().pack().element(REGISTRY, key.getKey().toString());
            return new Weather(number(form, "temperature"), number(form, "downfall"));
        });
    }

    private static double number(JsonObject form, String name) {
        return form != null && form.has(name) ? form.get(name).getAsDouble() : USUAL;
    }

    static double temperature(Biome biome) {
        return of(biome).temperature;
    }

    static double humidity(Biome biome) {
        return of(biome).humidity;
    }
}
