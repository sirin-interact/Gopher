package gopher.value.component;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.junit.jupiter.api.Assumptions.assumeTrue;

import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import gopher.boot.pack.Pack;
import gopher.boot.pack.PackTables;
import gopher.testing.HostRun;
import gopher.testing.PackWriter;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtJson;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.List;
import java.util.Set;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.MethodSource;

/** Compares the forms of all components with what the codecs of the game produced. */
class ComponentShapesTest {
    /** Written by hand in this shape of the network form, which the version pack never uses. */
    private static final Set<String> STORED_ONLY = Set.of(
            "minecraft:can_place_on", "minecraft:can_break", "minecraft:profile");

    static List<String> versions() {
        return HostRun.versions();
    }

    private static Pack pack(String version) throws IOException {
        Path packs = Path.of(System.getenv("GOPHER_PACKS"));
        return Pack.parse(PackWriter.join(Files.readAllBytes(packs.resolve(version + ".gvp")),
                Files.readAllBytes(packs.resolve(version + ".gvpd"))));
    }

    private static ComponentShapes shapes(Pack pack) {
        PackTables.Table meta = pack.tables().table("meta");
        int protocol = Integer.parseInt(meta.strings("value")[List.of(meta.strings("key")).indexOf("protocol")]);
        return new ComponentShapes(new Vocabulary(pack), protocol);
    }

    @ParameterizedTest
    @MethodSource("versions")
    void everyDefaultComponentOfThePackIsRead(String version) throws IOException {
        assumeTrue(HostRun.hasRealPacks(), "needs GOPHER_PACKS");
        Pack pack = pack(version);
        ComponentShapes shapes = shapes(pack);
        PackTables.Table values = pack.tables().table("component_value");
        int[] types = values.ints("type");
        int[] wire = values.ints("wire");
        int[] offsets = values.offsets("wire");
        List<String> failures = new ArrayList<>();
        for (int i = 0; i < types.length; i++) {
            byte[] network = new byte[offsets[i + 1] - offsets[i]];
            for (int j = 0; j < network.length; j++) {
                network[j] = (byte) wire[offsets[i] + j];
            }
            String name = shapes.vocabulary().names(ComponentShapes.REGISTRY).get(types[i]);
            Object value = shapes.read(name, network);
            if (!Nbt.equal(value, shapes.shape(name).normalise(value))) {
                failures.add(name + " " + value + " " + shapes.shape(name).normalise(value));
            }
        }
        assertEquals(List.of(), failures);
        assertTrue(types.length > 1000);
    }

    @ParameterizedTest
    @MethodSource("versions")
    void formsAreThoseOfTheGame(String version) throws IOException {
        String golden = System.getenv("GOPHER_GOLDEN");
        assumeTrue(golden != null && HostRun.hasRealPacks(), "needs GOPHER_GOLDEN and GOPHER_PACKS");
        ComponentShapes shapes = shapes(pack(version));
        JsonArray cases = JsonParser.parseString(
                Files.readString(Path.of(golden, version, "play", "components.json")))
                .getAsJsonObject().getAsJsonArray("cases");
        List<String> failures = new ArrayList<>();
        int compared = 0;
        for (JsonElement element : cases) {
            JsonObject vector = element.getAsJsonObject();
            JsonElement stored = vector.get("persistent");
            String name = vector.get("name").getAsString().split(" ")[0];
            if (stored == null || stored.isJsonNull() || !name.startsWith("minecraft:")) {
                continue;
            }
            compared++;
            String label = vector.get("name").getAsString();
            check(failures, label + " written", stored,
                    () -> shapes.shape(name).normalise(NbtJson.fromJson(stored)));
            if (!STORED_ONLY.contains(name)) {
                byte[] network = HexFormat.of().parseHex(vector.get("hex").getAsString());
                check(failures, label + " read", stored, () -> shapes.read(name, network));
            }
        }
        assertEquals(List.of(), failures);
        assertTrue(compared > 120, "compared " + compared);
    }

    private interface Value {
        Object get();
    }

    private static void check(List<String> failures, String label, JsonElement wanted, Value value) {
        try {
            Object actual = value.get();
            if (!same(wanted, actual)) {
                failures.add(label + ": wanted " + wanted + ", got " + actual);
            }
        } catch (RuntimeException e) {
            failures.add(label + ": " + e);
        }
    }

    /** JSON does not know the kinds of numbers. */
    private static boolean same(JsonElement wanted, Object actual) {
        if (wanted.isJsonObject()) {
            return actual instanceof Compound compound && compound.size() == wanted.getAsJsonObject().size()
                    && compound.entries().entrySet().stream().allMatch(entry ->
                    wanted.getAsJsonObject().has(entry.getKey())
                            && same(wanted.getAsJsonObject().get(entry.getKey()), entry.getValue()));
        }
        if (wanted.isJsonArray()) {
            List<Object> elements = Nbt.elements(actual);
            boolean same = elements != null && elements.size() == wanted.getAsJsonArray().size();
            for (int i = 0; same && i < elements.size(); i++) {
                same = same(wanted.getAsJsonArray().get(i), elements.get(i));
            }
            return same;
        }
        if (wanted.getAsJsonPrimitive().isBoolean()) {
            return Nbt.flag(wanted.getAsBoolean()).equals(actual);
        }
        if (wanted.getAsJsonPrimitive().isNumber()) {
            return actual instanceof Number number && (float) number.doubleValue() == wanted.getAsFloat();
        }
        return wanted.getAsString().equals(actual);
    }
}
