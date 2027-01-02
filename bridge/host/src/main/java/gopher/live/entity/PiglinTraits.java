package gopher.live.entity;

import gopher.value.nbt.Nbt;
import java.util.Collections;
import java.util.EnumSet;
import java.util.Set;
import org.bukkit.Material;

/** What a piglin likes besides gold, and its dance. */
public final class PiglinTraits {
    private static final String GOODS = "Gopher.Barters";
    private static final String CHARMS = "Gopher.Interests";

    private PiglinTraits() {}

    private static Set<Material> listed(HostEntity self, String list) {
        Set<Material> all = EnumSet.noneOf(Material.class);
        for (Object name : Nbt.list(self.field(list))) {
            Material material = Material.matchMaterial(name.toString());
            if (material != null) {
                all.add(material);
            }
        }
        return all;
    }

    private static boolean change(HostEntity self, String list, Material material, boolean add) {
        Set<Material> all = listed(self, list);
        boolean changed = add ? material.isItem() && all.add(material) : all.remove(material);
        if (changed) {
            self.field(list, all.stream().map(one -> one.getKey().toString()).toList());
        }
        return changed;
    }

    public static boolean addBarterMaterial(HostEntity self, Material material) {
        return change(self, GOODS, material, true);
    }

    public static boolean removeBarterMaterial(HostEntity self, Material material) {
        return change(self, GOODS, material, false);
    }

    public static Set<Material> getBarterList(HostEntity self) {
        return Collections.unmodifiableSet(listed(self, GOODS));
    }

    public static boolean addMaterialOfInterest(HostEntity self, Material material) {
        return change(self, CHARMS, material, true);
    }

    public static boolean removeMaterialOfInterest(HostEntity self, Material material) {
        return change(self, CHARMS, material, false);
    }

    public static Set<Material> getInterestList(HostEntity self) {
        return Collections.unmodifiableSet(listed(self, CHARMS));
    }

    public static void setDancing(HostEntity self, boolean dancing) {
        setDancing(self, dancing ? Integer.MAX_VALUE : 0);
    }

    public static void setDancing(HostEntity self, long ticks) {
        self.order("dance", Math.clamp(ticks, 0, Integer.MAX_VALUE));
    }
}
