package gopher.live.structure;

import gopher.live.Live;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.io.UncheckedIOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Collections;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.Bukkit;
import org.bukkit.NamespacedKey;
import org.bukkit.structure.Structure;
import org.bukkit.structure.StructureManager;

/** The structures in the folder of the main world, of datapacks and of the game, and those that plugins register. */
public final class HostStructures implements StructureManager {
    private static final String ENDING = ".nbt";
    /** The data version of 1.21.11. Since 26.1 the folder has the same name as in datapacks. */
    private static final int TWO_NAMES = 4671;
    private static final String FORMER = "structures";

    private final Path folder;
    private final Map<NamespacedKey, Structure> known = new ConcurrentHashMap<>();

    public HostStructures(Path level) {
        folder = level.resolve("generated").normalize();
    }

    @Override
    public Map<NamespacedKey, Structure> getStructures() {
        return Collections.unmodifiableMap(known);
    }

    @Override
    public Structure getStructure(NamespacedKey key) {
        return known.get(key);
    }

    @Override
    public Structure registerStructure(NamespacedKey key, Structure structure) {
        ByteArrayOutputStream file = new ByteArrayOutputStream();
        try {
            saveStructure(file, structure);
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
        Live.core().structurePut(key.toString(), file.toByteArray());
        return known.put(key, structure);
    }

    @Override
    public Structure unregisterStructure(NamespacedKey key) {
        Live.core().structurePut(key.toString(), null);
        return known.remove(key);
    }

    @Override
    public Structure loadStructure(NamespacedKey key) {
        return loadStructure(key, true);
    }

    /** Null when there is no such file. */
    @Override
    public Structure loadStructure(NamespacedKey key, boolean register) {
        Structure present = known.get(key);
        if (present != null) {
            return present;
        }
        try {
            Structure structure = find(key);
            if (structure == null) {
                return null;
            }
            if (register) {
                known.put(key, structure);
            }
            return structure;
        } catch (IOException e) {
            throw new UncheckedIOException("cannot read the structure " + key, e);
        }
    }

    private Structure find(NamespacedKey key) throws IOException {
        for (File file : new File[] {getStructureFile(key), file(key, FORMER)}) {
            if (file.isFile()) {
                return loadStructure(file);
            }
        }
        byte[] content = Live.core().structureGet(key.toString());
        return content == null ? null : StructureFiles.read(content);
    }

    @Override
    public void saveStructure(NamespacedKey key) {
        Structure structure = known.get(key);
        if (structure == null) {
            throw new IllegalArgumentException("there is no structure " + key);
        }
        try {
            saveStructure(key, structure);
        } catch (IOException e) {
            throw new UncheckedIOException("cannot write the structure " + key, e);
        }
    }

    @Override
    public void saveStructure(NamespacedKey key, Structure structure) throws IOException {
        File file = getStructureFile(key);
        Files.createDirectories(file.toPath().getParent());
        saveStructure(file, structure);
        Live.core().structurePut(key.toString(), null);
    }

    @Override
    public void deleteStructure(NamespacedKey key) throws IOException {
        deleteStructure(key, true);
    }

    @Override
    public void deleteStructure(NamespacedKey key, boolean unregister) throws IOException {
        if (unregister) {
            known.remove(key);
        }
        Files.deleteIfExists(getStructureFile(key).toPath());
        Files.deleteIfExists(file(key, FORMER).toPath());
        Live.core().structurePut(key.toString(), null);
    }

    @Override
    @SuppressWarnings("deprecation")
    public File getStructureFile(NamespacedKey key) {
        return file(key, Bukkit.getUnsafe().getDataVersion() > TWO_NAMES ? "structure" : FORMER);
    }

    private File file(NamespacedKey key, String named) {
        Path file = folder.resolve(key.getNamespace()).resolve(named).resolve(key.getKey() + ENDING).normalize();
        if (!file.startsWith(folder)) {
            throw new IllegalArgumentException(key + " leads out of the folder of the structures");
        }
        return file.toFile();
    }

    @Override
    public Structure loadStructure(File file) throws IOException {
        try (InputStream in = Files.newInputStream(file.toPath())) {
            return loadStructure(in);
        }
    }

    @Override
    public Structure loadStructure(InputStream in) throws IOException {
        return StructureFiles.read(in.readAllBytes());
    }

    @Override
    public void saveStructure(File file, Structure structure) throws IOException {
        try (OutputStream out = Files.newOutputStream(file.toPath())) {
            saveStructure(out, structure);
        }
    }

    @Override
    public void saveStructure(OutputStream out, Structure structure) throws IOException {
        StructureFiles.write((HostStructure) structure, out);
    }

    @Override
    public Structure createStructure() {
        return new HostStructure();
    }

    @Override
    public Structure copy(Structure structure) {
        return ((HostStructure) structure).copy();
    }
}
