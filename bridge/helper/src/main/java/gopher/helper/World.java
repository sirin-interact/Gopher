package gopher.helper;

import java.nio.file.Path;
import java.util.Map;

/**
 * What the core knows about the world: its settings as the game saves them, and where its files are.
 *
 * @param settings world_gen_settings
 * @param level    the parts of level.dat that name datapacks and features
 * @param seeds    those of the owner's choice, by dimension
 * @param scratch  the folder for chunks that are only begun
 * @param folders  of the dimensions
 */
record World(Object settings, Object level, Object seeds, Path datapacks, Path scratch, Map<String, Path> folders) {
    /** Returns the type of the generator of a dimension, or nothing when the settings do not say it. */
    String generator(String dimension) {
        Object found = settings;
        for (String key : new String[]{"dimensions", dimension, "generator"}) {
            found = found == null ? null : Nbt.compound(found, key);
        }
        return found == null ? "" : Nbt.string(found, "type");
    }
}
