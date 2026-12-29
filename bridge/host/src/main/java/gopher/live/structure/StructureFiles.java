package gopher.live.structure;

import gopher.gen.Renewal;
import gopher.live.Live;
import gopher.live.structure.HostStructure.Body;
import gopher.live.structure.HostStructure.Cell;
import gopher.value.Values;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtException;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.OutputStream;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.locks.LockSupport;
import java.util.zip.GZIPInputStream;
import java.util.zip.GZIPOutputStream;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.block.data.BlockData;
import org.bukkit.util.BlockVector;
import org.bukkit.util.Vector;

/** Reads and writes structures as the game does. */
final class StructureFiles {
    private static final String DATA = "BukkitValues";
    /** Since 26.3 blocks are written in another way. */
    private static final int SHORT_BLOCKS = 777;

    private static final byte[] NOTHING = new byte[0];
    private static final long PAUSE = TimeUnit.MILLISECONDS.toNanos(1);

    private StructureFiles() {}

    @SuppressWarnings("deprecation")
    static HostStructure read(byte[] file) throws IOException {
        byte[] bytes = file;
        if (bytes.length > 1 && (bytes[0] & 0xFF) == 0x1F && (bytes[1] & 0xFF) == 0x8B) {
            bytes = new GZIPInputStream(new ByteArrayInputStream(bytes)).readAllBytes();
        }
        try {
            Compound form = NbtReader.file(bytes);
            if (form.integer("DataVersion", 0) < Bukkit.getUnsafe().getDataVersion()) {
                byte[] renewed = renew(bytes);
                form = renewed.length == 0 ? form : NbtReader.file(renewed);
            }
            return read(form);
        } catch (NbtException | ClassCastException | IndexOutOfBoundsException e) {
            throw new IOException("this is not a structure", e);
        }
    }

    /** Has the server bring an old file up to date. The answer is empty when it is good as it is. */
    private static byte[] renew(byte[] file) {
        Renewal renewal = Live.core().structureRenew(0, file);
        while (!renewal.done()) {
            LockSupport.parkNanos(PAUSE);
            renewal = Live.core().structureRenew(renewal.ticket(), NOTHING);
        }
        return renewal.file();
    }

    private static int integer(List<Object> list, int index) {
        return ((Number) list.get(index)).intValue();
    }

    private static HostStructure read(Compound form) {
        List<Object> size = HostStructure.list(form, "size");
        List<List<Object>> palettes = new ArrayList<>();
        for (Object palette : HostStructure.list(form, "palettes")) {
            @SuppressWarnings("unchecked")
            List<Object> blocks = (List<Object>) palette;
            palettes.add(blocks);
        }
        if (palettes.isEmpty()) {
            palettes.add(HostStructure.list(form, "palette"));
        }
        List<List<Cell>> read = new ArrayList<>();
        for (List<Object> palette : palettes) {
            List<BlockData> kinds = palette.stream().map(StructureFiles::block).toList();
            List<Cell> cells = new ArrayList<>();
            for (Object each : HostStructure.list(form, "blocks")) {
                Compound block = (Compound) each;
                List<Object> at = HostStructure.list(block, "pos");
                cells.add(new Cell(integer(at, 0), integer(at, 1), integer(at, 2), kinds.get(block.integer("state", 0)),
                        block.compound("nbt")));
            }
            read.add(cells);
        }
        List<Body> bodies = new ArrayList<>();
        for (Object each : HostStructure.list(form, "entities")) {
            Compound body = (Compound) each;
            List<Object> at = HostStructure.list(body, "pos");
            if (body.compound("nbt") != null) {
                bodies.add(new Body(new Vector(((Number) at.get(0)).doubleValue(), ((Number) at.get(1)).doubleValue(),
                        ((Number) at.get(2)).doubleValue()), body.compound("nbt")));
            }
        }
        return new HostStructure(size.isEmpty() ? new BlockVector(0, 0, 0)
                : new BlockVector(integer(size, 0), integer(size, 1), integer(size, 2)), read, bodies,
                form.compound(DATA) == null ? Compound.EMPTY : form.compound(DATA));
    }

    /** What this version does not know is air. */
    private static BlockData block(Object stored) {
        try {
            return known(stored);
        } catch (IllegalArgumentException e) {
            return Material.AIR.createBlockData();
        }
    }

    /** A name, or a name with properties. Their keys have changed. A list with both has names in compounds as well. */
    private static BlockData known(Object stored) {
        if (stored instanceof String name) {
            return Bukkit.createBlockData(name);
        }
        Compound form = (Compound) stored;
        if (form.string("") != null) {
            return Bukkit.createBlockData(form.string(""));
        }
        String name = form.string("Name") == null ? form.string("id") : form.string("Name");
        Compound properties = form.compound("Properties") == null ? form.compound("properties") : form.compound("Properties");
        if (properties == null) {
            return Bukkit.createBlockData(name);
        }
        List<String> pairs = new ArrayList<>();
        properties.forEach((key, value) -> pairs.add(key + "=" + value));
        return Bukkit.createBlockData(name + "[" + String.join(",", pairs) + "]");
    }

    private static Object stored(BlockData block, boolean brief) {
        String text = block.getAsString();
        int bracket = text.indexOf('[');
        if (bracket < 0) {
            return brief ? text : Compound.of("Name", text);
        }
        Compound.Builder properties = Compound.builder();
        Arrays.stream(text.substring(bracket + 1, text.length() - 1).split(",")).map(pair -> pair.split("="))
                .forEach(pair -> properties.put(pair[0], pair[1]));
        return Compound.of(brief ? "id" : "Name", text.substring(0, bracket))
                .with(brief ? "properties" : "Properties", properties.build());
    }

    @SuppressWarnings("deprecation")
    static void write(HostStructure structure, OutputStream out) throws IOException {
        List<Object> palettes = new ArrayList<>();
        List<Object> blocks = new ArrayList<>();
        boolean brief = Values.current().protocol() >= SHORT_BLOCKS;
        for (List<Cell> cells : structure.palettes()) {
            // all palettes number their blocks alike, so each gets one entry for every block
            boolean only = structure.palettes().size() == 1;
            Map<BlockData, Integer> numbers = HostStructure.numbers(cells);
            palettes.add(only ? numbers.keySet().stream().map(kind -> stored(kind, brief)).toList()
                    : cells.stream().map(cell -> stored(cell.block(), brief)).toList());
            if (palettes.size() > 1) {
                continue;
            }
            for (int i = 0; i < cells.size(); i++) {
                Cell cell = cells.get(i);
                Compound block = Compound.of("pos", List.<Object>of(cell.x(), cell.y(), cell.z()))
                        .with("state", only ? numbers.get(cell.block()) : i);
                blocks.add(cell.tile() == null ? block : block.with("nbt", cell.tile()));
            }
        }
        List<Object> bodies = new ArrayList<>();
        for (Body body : structure.bodies()) {
            Vector at = body.at();
            bodies.add(Compound.builder().put("pos", List.<Object>of(at.getX(), at.getY(), at.getZ()))
                    .put("blockPos", List.<Object>of(at.getBlockX(), at.getBlockY(), at.getBlockZ())).put("nbt", body.saved()).build());
        }
        BlockVector size = structure.getSize();
        Compound.Builder form = Compound.builder()
                .put("size", List.<Object>of(size.getBlockX(), size.getBlockY(), size.getBlockZ()))
                .put("blocks", blocks).put("entities", bodies)
                .put("DataVersion", Bukkit.getUnsafe().getDataVersion());
        if (palettes.size() > 1) {
            form.put("palettes", palettes);
        } else {
            form.put("palette", palettes.isEmpty() ? List.of() : palettes.getFirst());
        }
        GZIPOutputStream packed = new GZIPOutputStream(out);
        packed.write(NbtWriter.file(form.build()));
        packed.finish();
    }
}
