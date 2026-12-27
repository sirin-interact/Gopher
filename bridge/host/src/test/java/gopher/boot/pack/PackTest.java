package gopher.boot.pack;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import gopher.testing.PackWriter;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.junit.jupiter.api.Test;

class PackTest {
    private static final byte[] TABLES = PackWriter.tables(Map.of(
            "item", List.of("stone", "dirt"), "enchantment", List.of("sharpness", "mending")));
    private static final byte[] VANILLA = PackWriter.datapack(Map.of(
            "data/minecraft/enchantment/sharpness.json", "{\"max_level\":5}",
            "data/minecraft/enchantment/mending.json", "{\"max_level\":1}",
            "data/minecraft/tags/item/ground.json", "{\"values\":[\"dirt\",\"#minecraft:hard\"]}",
            "data/minecraft/tags/item/hard.json", "{\"values\":[{\"id\":\"minecraft:stone\",\"required\":false}]}"));

    private static Pack pack(byte[]... datapacks) {
        return Pack.parse(PackWriter.join(TABLES, PackWriter.join(datapacks)));
    }

    @Test
    void keysKeepTheOrderOfNetworkIds() {
        assertEquals(List.of("minecraft:stone", "minecraft:dirt"), pack(VANILLA).keys("item"));
        assertEquals(List.of(), pack(VANILLA).keys("nothing"));
    }

    @Test
    void entriesOfServerDatapacksFollowAtTheEnd() {
        byte[] extra = PackWriter.datapack(Map.of(
                "data/custom/enchantment/zeal.json", "{}", "data/custom/enchantment/anger.json", "{\"max_level\":9}"));
        Pack pack = pack(VANILLA, extra);
        assertEquals(List.of("minecraft:sharpness", "minecraft:mending", "custom:anger", "custom:zeal"),
                pack.keys("enchantment"));
        assertEquals(9, pack.element("enchantment", "custom:anger").get("max_level").getAsInt());
        assertTrue(pack.element("enchantment", "custom:none").isEmpty());
    }

    @Test
    void laterDatapacksReplaceFilesAndExtendTags() {
        byte[] extra = PackWriter.datapack(Map.of(
                "data/minecraft/enchantment/sharpness.json", "{\"max_level\":10}",
                "data/minecraft/tags/item/ground.json", "{\"values\":[\"custom:mud\"]}"));
        byte[] replacing = PackWriter.datapack(Map.of(
                "data/minecraft/tags/item/ground.json", "{\"replace\":true,\"values\":[\"stone\"]}"));
        assertEquals(10, pack(VANILLA, extra).element("enchantment", "minecraft:sharpness").get("max_level").getAsInt());
        assertEquals(Set.of("minecraft:dirt", "minecraft:stone", "custom:mud"),
                pack(VANILLA, extra).tags("item").get("minecraft:ground"));
        assertEquals(Set.of("minecraft:stone"),
                pack(VANILLA, extra, replacing).tags("item").get("minecraft:ground"));
    }

    @Test
    void tagsThatContainEachOtherEnd() {
        byte[] circle = PackWriter.datapack(Map.of(
                "data/minecraft/tags/item/a.json", "{\"values\":[\"#b\",\"stone\"]}",
                "data/minecraft/tags/item/b.json", "{\"values\":[\"#a\"]}"));
        assertTrue(pack(circle).tags("item").get("minecraft:a").contains("minecraft:stone"));
    }

    @Test
    void damagedArchivesAreRefused() {
        byte[] whole = PackWriter.join(TABLES, VANILLA);
        assertThrows(IllegalArgumentException.class, () -> Pack.parse(new byte[10]));
        assertThrows(IllegalArgumentException.class, () -> Pack.parse(Arrays.copyOf(whole, whole.length - 1)));
        assertThrows(IllegalArgumentException.class, () -> Pack.parse(Arrays.copyOf(whole, whole.length + 40)));
        byte[] altered = whole.clone();
        altered[40]++;
        assertThrows(IllegalArgumentException.class, () -> Pack.parse(altered));
    }
}
