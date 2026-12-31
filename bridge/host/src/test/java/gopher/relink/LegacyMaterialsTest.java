package gopher.relink;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertSame;

import org.bukkit.Material;
import org.junit.jupiter.api.Test;

@SuppressWarnings("deprecation")
class LegacyMaterialsTest {
    private static final String PREFIX = "LEGACY_";

    /** The search through all materials for each question. */
    private static Material search(int id) {
        for (Material material : Material.values()) {
            if (material.isLegacy() && material.getId() == id) {
                return material;
            }
        }
        return null;
    }

    private static Material translate(Material material, int data) {
        if (material == null || !material.isLegacy()) {
            return material;
        }
        Material modern = LegacyMaterials.modern(material.name().substring(PREFIX.length()), data);
        return modern == null ? Material.AIR : modern;
    }

    @Test
    void numbersMeanTheFirstMaterialThatHasThem() {
        for (int id = -10; id < 5000; id++) {
            assertSame(search(id), LegacyMaterials.byId(id), "number " + id);
            assertSame(translate(search(id), 0), RemovedMembers.materialById(id), "number " + id);
        }
    }

    @Test
    void everyMaterialHasTheSamePresentOneAsItsName() {
        assertEquals(null, LegacyMaterials.modern((Material) null, 0));
        for (Material material : Material.values()) {
            for (int data = -1; data < 17; data++) {
                assertSame(translate(material, data), LegacyMaterials.modern(material, data), material + " " + data);
            }
        }
    }
}
