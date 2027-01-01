package gopher.plugin;

import static org.junit.jupiter.api.Assertions.assertEquals;

import io.papermc.paper.datapack.DatapackRegistrar;
import java.io.IOException;
import java.io.StringReader;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.Set;
import java.util.logging.Logger;
import org.bukkit.FeatureFlag;
import org.bukkit.plugin.InvalidDescriptionException;
import org.bukkit.plugin.PluginDescriptionFile;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

class DatapackShelfTest {
    @TempDir
    Path folder;

    private Set<FeatureFlag> needed(DatapackRegistrar registrar, String name, String meta) throws IOException {
        Path pack = Files.createDirectory(folder.resolve(name));
        Files.writeString(pack.resolve("pack.mcmeta"), meta);
        return registrar.discoverPack(pack, name).getRequiredFeatures();
    }

    @Test
    void packsOfPluginsNameTheirExperiments() throws IOException, InvalidDescriptionException {
        DatapackRegistrar registrar = new DatapackShelf(List.of(), Logger.getAnonymousLogger()).of(
                new PluginDescriptionFile(new StringReader("name: Mine\nversion: 1\nmain: some.Main\n")));
        assertEquals(Set.of(), needed(registrar, "plain", "{\"pack\":{}}"));
        assertEquals(Set.of(FeatureFlag.MINECART_IMPROVEMENTS, FeatureFlag.TRADE_REBALANCE), needed(registrar, "fast",
                "{\"pack\":{},\"features\":{\"enabled\":[\"minecart_improvements\",\"minecraft:trade_rebalance\",\"my:own\"]}}"));
    }
}
