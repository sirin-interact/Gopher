package gopher.value.meta;

import com.destroystokyo.paper.Namespaced;
import com.destroystokyo.paper.NamespacedTag;
import gopher.value.Values;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.util.ArrayList;
import java.util.Collection;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import org.bukkit.Keyed;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;

/** The blocks that adventure mode allows, as names and tags. */
final class BlockSets {
    private BlockSets() {}

    static Set<Namespaced> toJava(Object predicates) {
        Set<Namespaced> result = new LinkedHashSet<>();
        if (predicates != null) {
            List<Object> all = Nbt.elements(predicates);
            for (Object predicate : all == null ? List.of(predicates) : all) {
                Object blocks = ((Compound) predicate).get("blocks");
                List<Object> names = Nbt.elements(blocks);
                (names != null ? names : blocks == null ? List.of() : List.of(blocks))
                        .forEach(name -> result.add(toJava((String) name)));
            }
        }
        return result;
    }

    /** The members of a tag, or the blocks themselves. */
    static Set<Namespaced> expanded(Object blocks) {
        Set<Namespaced> result = new LinkedHashSet<>();
        List<Object> names = Nbt.elements(blocks);
        if (names == null && ((String) blocks).startsWith("#")) {
            names = List.copyOf(Values.current().host().pack().tags("block").get(((String) blocks).substring(1)));
        }
        (names == null ? List.of(blocks) : names).forEach(name -> result.add(NamespacedKey.fromString((String) name)));
        return result;
    }

    private static Namespaced toJava(String name) {
        if (!name.startsWith("#")) {
            return NamespacedKey.fromString(name);
        }
        NamespacedKey key = NamespacedKey.fromString(name.substring(1));
        return new NamespacedTag(key.getNamespace(), key.getKey());
    }

    static Set<Material> materials(Set<Namespaced> names) {
        Set<Material> materials = new LinkedHashSet<>();
        for (Namespaced name : names) {
            if (name instanceof NamespacedKey key && Registry.MATERIAL.get(key) instanceof Material material) {
                materials.add(material);
            }
        }
        return materials;
    }

    /** One predicate for all blocks and one for every tag, or null when nothing is allowed. */
    static Object stored(Collection<?> blocks) {
        if (blocks == null || blocks.isEmpty()) {
            return null;
        }
        List<Object> names = new ArrayList<>();
        List<Object> predicates = new ArrayList<>();
        for (Object block : blocks) {
            switch (block) {
                case NamespacedTag tag -> predicates.add(
                        Compound.of("blocks", "#" + tag.getNamespace() + ':' + tag.getKey()));
                case Namespaced name -> names.add(name.getNamespace() + ':' + name.getKey());
                default -> names.add(((Keyed) block).getKey().toString());
            }
        }
        if (!names.isEmpty()) {
            predicates.addFirst(Compound.of("blocks", List.copyOf(names)));
        }
        return List.copyOf(predicates);
    }
}
