package gopher.adapter;

import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import gopher.gen.Old;
import gopher.gen.OpException;
import gopher.live.Live;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import java.io.IOException;
import java.io.InputStream;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;
import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.logging.Level;
import org.bukkit.Bukkit;

/** Brings what an editor finds in files of older versions up to date. */
public class EditorFixer {
    private static final String TYPES = "world.DataFixer$FixTypes";
    /** What the numbers of blocks and items before Minecraft 1.13 meant, in names of 1.13.2. */
    private static final String NUMBERS = "world/registry/legacy.json";
    private static final int NAMED = 1631;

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

    /**
     * Has the core learn the names behind old numbers. The editor asks for all of them, one after the other, when the first command
     * needs one, and the server would stand still until Minecraft's code has started and answered.
     */
    void learnNumbers() {
        Thread.ofPlatform().daemon().name("Old numbers of an editor").start(() -> {
            try (InputStream in = Editor.finder().file(NUMBERS)) {
                if (in == null) {
                    return;
                }
                JsonObject numbers = JsonParser.parseReader(new InputStreamReader(in, StandardCharsets.UTF_8)).getAsJsonObject();
                learn(Old.BLOCKSTATE, numbers.getAsJsonObject("blocks"));
                learn(Old.ITEM, numbers.getAsJsonObject("items"));
            } catch (IOException | RuntimeException e) {
                return; // whoever needs one hears of it
            }
        });
    }

    private static void learn(Old kind, JsonObject numbers) {
        if (numbers != null && NAMED < today()) {
            numbers.asMap().values().forEach(name -> now(kind, name.getAsString(), NAMED));
        }
    }

    private static String now(Old kind, String name, int from) {
        byte[] fixed = Live.core().dataFix(kind.ordinal(), from, name.getBytes(StandardCharsets.UTF_8));
        return fixed.length == 0 ? name : new String(fixed, StandardCharsets.UTF_8);
    }

    /** What cannot be understood stays as it is. */
    public Object fixUp(Object type, Object thing, int from) {
        Old kind = Kinds.KNOWN.get(type);
        if (kind == null || thing == null || from <= 0 || from >= today()) {
            return thing;
        }
        try {
            if (thing instanceof String text) {
                return now(kind, text, from);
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
