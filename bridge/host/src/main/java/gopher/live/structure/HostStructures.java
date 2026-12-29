package gopher.live.structure;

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
import org.bukkit.NamespacedKey;
import org.bukkit.structure.Structure;
import org.bukkit.structure.StructureManager;

/** The structures in the folder of the main world and those that plugins register. */
public final class HostStructures implements StructureManager {
    private static final String ENDING = ".nbt";

    private final Path folder;
    private final Map<NamespacedKey, Structure> known = new ConcurrentHashMap<>();

    public HostStructures(Path level) {
        folder = level.resolve("generated");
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
        return known.put(key, structure);
    }

    @Override
    public Structure unregisterStructure(NamespacedKey key) {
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
        File file = getStructureFile(key);
        if (!file.isFile()) {
            return null;
        }
        try {
            Structure structure = loadStructure(file);
            if (register) {
                known.put(key, structure);
            }
            return structure;
        } catch (IOException e) {
            throw new UncheckedIOException("cannot read the structure " + key, e);
        }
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
    }

    @Override
    public File getStructureFile(NamespacedKey key) {
        Path file = folder.resolve(key.getNamespace()).resolve("structures").resolve(key.getKey() + ENDING).normalize();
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
        return StructureFiles.read(in);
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
