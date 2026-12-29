package gopher.live.recipe;

import gopher.gen.OpException;
import gopher.live.Live;
import gopher.value.data.Potions;
import gopher.value.nbt.NbtWriter;
import io.papermc.paper.potion.PotionMix;
import java.util.Collection;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.NamespacedKey;
import org.bukkit.potion.PotionBrewer;
import org.bukkit.potion.PotionData;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionType;

/** What plugins let brewing stands make. */
@SuppressWarnings({"deprecation", "removal"})
public final class HostBrewer implements PotionBrewer {
    private final Set<NamespacedKey> mixes = ConcurrentHashMap.newKeySet();

    @Override
    public void addPotionMix(PotionMix mix) {
        if (mixes.contains(mix.getKey())) {
            throw new IllegalArgumentException("Duplicate recipe ignored with ID " + mix.getKey());
        }
        Live.core().recipeMix(mix.getKey().toString(),
                NbtWriter.network(RecipeForms.mix(mix.getInput(), mix.getIngredient(), mix.getResult())));
        mixes.add(mix.getKey());
    }

    @Override
    public void removePotionMix(NamespacedKey key) {
        if (mixes.remove(key)) {
            change(key.toString());
        }
    }

    @Override
    public void resetPotionMixes() {
        mixes.clear();
        change("");
    }

    private static void change(String key) {
        try {
            Live.core().recipeMix(key, null);
        } catch (OpException e) {
            Live.requireRefusal(e);
        }
    }

    @Override
    public Collection<PotionEffect> getEffects(PotionType type, boolean upgraded, boolean extended) {
        return Potions.effects(Potions.fromData(new PotionData(type, extended, upgraded)).getKey());
    }
}
