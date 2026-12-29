package gopher.adapter;

import gopher.gen.Old;
import gopher.gen.OpException;
import gopher.live.Live;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.logging.Level;
import org.bukkit.Bukkit;

/** Brings what an editor finds in files of older versions up to date. */
public class EditorFixer {
    private static final String TYPES = "world.DataFixer$FixTypes";

    /** The kinds by the constants of the plugin. */
    private static final class Kinds {
        private static final Map<Object, Old> KNOWN = new HashMap<>();

        static {
            Map.of("BLOCK_STATE", Old.BLOCKSTATE, "ITEM_TYPE", Old.ITEM, "BIOME", Old.BIOME, "BLOCK_ENTITY", Old.BLOCKENTITY, "ENTITY", Old.ENTITY,
                    "CHUNK", Old.CHUNK).forEach((name, kind) -> KNOWN.put(Editor.finder().constant(TYPES, name), kind));
        }
    }

    private final AtomicBoolean warned = new AtomicBoolean();

    @SuppressWarnings("deprecation")
    private static int today() {
        return Bukkit.getUnsafe().getDataVersion();
    }

    /** What cannot be understood stays as it is. */
    public Object fixUp(Object type, Object thing, int from) {
        Old kind = Kinds.KNOWN.get(type);
        if (kind == null || thing == null || from <= 0 || from >= today()) {
            return thing;
        }
        try {
            if (thing instanceof String text) {
                byte[] fixed = Live.core().dataFix(kind.ordinal(), from, text.getBytes(StandardCharsets.UTF_8));
                return fixed.length == 0 ? text : new String(fixed, StandardCharsets.UTF_8);
            }
            byte[] fixed = Live.core().dataFix(kind.ordinal(), from, NbtWriter.file(Editor.data(thing)));
            return fixed.length == 0 ? thing : Editor.tag(NbtReader.file(fixed));
        } catch (OpException e) {
            if (!warned.getAndSet(true)) {
                Live.logger().log(Level.WARNING, "Things of older Minecraft versions stay as they are", e);
            }
            return thing;
        }
    }
}
