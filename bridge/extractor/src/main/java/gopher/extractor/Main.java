package gopher.extractor;

import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;

/** Reads the static data of the server jar on the class path and writes it as one pack file. */
public final class Main {
    private interface Section {
        void run() throws Exception;
    }

    private final Pack pack = new Pack();

    private Main() {
    }

    public static void main(String[] arguments) {
        if (arguments.length != 2) {
            System.err.println("usage: gopher.extractor.Main <output file> <extractor id>");
            System.exit(2);
        }
        // The game leaves threads behind, so the process has to be ended explicitly.
        System.exit(run(Path.of(arguments[0]), arguments[1]) ? 0 : 1);
    }

    private static boolean run(Path output, String extractorId) {
        try {
            Main main = new Main();
            main.extract(extractorId);
            Files.write(output, PackEncoder.encode(main.pack));
            System.out.printf("wrote %d tables with %d warnings%n", main.pack.tables.size(), main.pack.warnings.size());
            return true;
        } catch (IOException | RuntimeException | Error e) {
            e.printStackTrace(System.out);
            return false;
        }
    }

    /** A section that fails leaves a warning, so that one run reports everything that is wrong with a version. */
    private void section(String name, Section section) {
        long start = System.nanoTime();
        try {
            section.run();
        } catch (Exception | LinkageError | StackOverflowError e) {
            pack.warn(name + ": " + e);
            e.printStackTrace(System.out);
        }
        System.out.printf("%-20s %6d ms%n", name, (System.nanoTime() - start) / 1_000_000);
    }

    private void extract(String extractorId) {
        Game game = new Game();
        Describer describer = new Describer(game);
        Wire wire = new Wire(game);
        BlockProbe probe = new BlockProbe(game);
        HollowLevel hollow = new HollowLevel(game);

        RegistryTables registries = new RegistryTables(game, pack);
        section("version", () -> registries.version(extractorId));
        section("registries", registries::registries);
        section("synced entries", registries::syncedEntries);

        BlockTables blocks = new BlockTables(game, pack, describer, probe);
        section("blocks", blocks::blocks);
        section("block states", () -> new StateTable(game, pack).write());
        section("block maps", blocks::blockMaps);

        ItemTables items = new ItemTables(game, pack, describer, wire);
        section("component types", items::components);
        section("items", items::items);

        EntityTables entities = new EntityTables(game, pack, describer, wire, hollow);
        section("data serializers", entities::serializers);
        section("mob categories", entities::categories);
        section("entities", entities::entities);

        GameplayTables gameplay = new GameplayTables(game, pack, describer, blocks);
        section("attributes", gameplay::attributes);
        section("effects", gameplay::effects);
        section("potions", gameplay::potions);
        section("sounds", gameplay::sounds);
        section("game rules", gameplay::gameRules);
        section("particles", gameplay::particles);
        section("game events", gameplay::gameEvents);
        section("points of interest", gameplay::pointsOfInterest);
        section("chunk tickets", gameplay::chunkTickets);
        section("map colors", gameplay::mapColors);
        section("chunk statuses", gameplay::chunkStatuses);
        section("block entities", gameplay::blockEntities);
        section("fluids", gameplay::fluids);
        section("villagers", gameplay::villagers);
        section("dyes", gameplay::dyes);
        section("menus", () -> gameplay.menus(hollow));
        section("biome parameters", gameplay::biomeParameters);
        section("recipe properties", gameplay::recipePropertySets);

        CookingTables cooking = new CookingTables(game, pack);
        section("cooking", cooking::cooking);
        section("brewing", cooking::brewing);
        section("transforms", () -> new TransformTables(game, pack, probe).write());
        section("dispensers", () -> new DispenserTable(game, pack).write());
        section("trades", () -> new TradeDocuments(game, pack).write());

        EnumTables enums = new EnumTables(pack);
        section("enums", enums::enums);
        section("numbers", enums::numbers);
        PacketTables packets = new PacketTables(game, pack);
        section("packets", packets::packets);
        section("layouts", packets::layouts);

        Pack.Table warnings = pack.table("warning");
        pack.warnings.forEach(text -> warnings.string("text", text).end());
    }
}
