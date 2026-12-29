package founder;

import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.keys.tags.EnchantmentTagKeys;
import java.util.List;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.Tag;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.java.JavaPlugin;

/** Looks at what its bootstrapper has done. */
public final class Founder extends JavaPlugin {
    @Override
    public void onLoad() {
        Registry<Enchantment> enchantments = RegistryAccess.registryAccess().getRegistry(RegistryKey.ENCHANTMENT);
        Enchantment swift = enchantments.getOrThrow(Bootstrap.SWIFT);
        check("swift", swift.getMaxLevel() + " " + swift.getWeight() + " " + swift.getMinModifiedCost(2)
                + " " + swift.conflictsWith(Enchantment.SHARPNESS)
                + " " + enchantments.getTag(EnchantmentTagKeys.IN_ENCHANTING_TABLE).contains(Bootstrap.SWIFT));
        check("sharpness", Enchantment.SHARPNESS.getMaxLevel());
        check("sword", swift.canEnchantItem(ItemStack.of(Material.IRON_SWORD)));
        check("ids", List.of(of("x").getMaxLevel(), of("x-1").getMaxLevel()));
        check("boredom", RegistryAccess.registryAccess().getRegistry(RegistryKey.DAMAGE_TYPE)
                .getOrThrow(Bootstrap.BOREDOM).getExhaustion());
        check("art", Registry.ART.getOrThrow(Bootstrap.WIDE).getBlockWidth() + " "
                + Registry.ART.get(NamespacedKey.fromString("founder:broken")));
        Tag<Material> soft = getServer().getTag(Tag.REGISTRY_BLOCKS, new NamespacedKey("founder", "soft"), Material.class);
        check("tag", soft.isTagged(Material.SAND) + " " + soft.isTagged(Material.RED_WOOL) + " "
                + soft.isTagged(Material.STONE));
    }

    private static Enchantment of(String name) {
        return RegistryAccess.registryAccess().getRegistry(RegistryKey.ENCHANTMENT)
                .getOrThrow(new NamespacedKey("founder", name));
    }

    @Override
    public void onEnable() {
        getServer().getScheduler().runTask(this, () -> getServer().getDatapackManager().getPacks().stream()
                .filter(pack -> pack.getName().startsWith("Founder/")).forEach(pack ->
                        check("pack", pack.getName() + " " + pack.isEnabled() + " " + pack.getSource())));
        registerCommand("hold", (source, arguments) -> {
            ItemStack sword = getServer().getPlayerExact(arguments[0]).getInventory().getItemInMainHand();
            check("held", sword.getEnchantments());
        });
    }

    private void check(String what, Object value) {
        getLogger().info("CHECK " + what + "=" + value);
    }
}
