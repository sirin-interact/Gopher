package middle;

import java.util.concurrent.Callable;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.Particle;
import org.bukkit.World;
import org.bukkit.attribute.Attribute;
import org.bukkit.block.Biome;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.Arrow;
import org.bukkit.entity.ArmorStand;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Item;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.world.TimeSkipEvent;
import org.bukkit.inventory.ItemFlag;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.PotionMeta;
import org.bukkit.map.MapCursor;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.potion.PotionData;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.potion.PotionType;
import org.spigotmc.event.entity.EntityDismountEvent;
import org.spigotmc.event.entity.EntityMountEvent;

/** Compiled against 1.16.5, with an API version. Every check is something the API has changed since then. */
@SuppressWarnings("deprecation")
public final class MiddlePlugin extends JavaPlugin implements Listener {
    private int passed;
    private int failed;

    private void check(String name, Object expected, Callable<Object> action) {
        String outcome;
        try {
            outcome = String.valueOf(action.call());
        } catch (Throwable e) {
            outcome = e.toString();
        }
        boolean ok = expected.equals(outcome);
        if (ok) {
            passed++;
        } else {
            failed++;
        }
        getLogger().info((ok ? "passed " : "FAILED ") + name + ": " + outcome);
    }

    @Override
    public void onEnable() {
        check("listener for events that moved", "null", () -> {
            Bukkit.getPluginManager().registerEvents(this, this);
            return null;
        });
        check("renamed material", "IRON_CHAIN", () -> Material.CHAIN);
        check("material by its former name", "IRON_CHAIN", () -> Material.valueOf("CHAIN"));
        check("renamed biome", "WINDSWEPT_HILLS", () -> Biome.MOUNTAINS.name());
        check("biome by its former name", "SNOWY_PLAINS", () -> Biome.valueOf("SNOWY_TUNDRA").name());
        check("renamed particle", "ENTITY_EFFECT", () -> Particle.SPELL_MOB_AMBIENT);
        check("renamed cursor", "PLAYER", () -> MapCursor.Type.WHITE_POINTER.name());
        check("renamed attribute", "MAX_HEALTH", () -> Attribute.GENERIC_MAX_HEALTH.name());
        check("type that moved", "CREATIVE_ONLY", () -> Arrow.PickupStatus.CREATIVE_ONLY);
        check("reason that moved", "NIGHT_SKIP", () -> TimeSkipEvent.SkipReason.NIGHT_SKIP);
        check("builder whose type is gone", "&ahi", () -> LegacyComponentSerializer.legacySection().toBuilder()
                .character('&').build().serialize(LegacyComponentSerializer.legacySection().deserialize("\u00a7ahi")));
        check("item with old names", "true true", () -> {
            ItemStack item = new ItemStack(Material.DIAMOND_SWORD);
            ItemMeta meta = item.getItemMeta();
            meta.addEnchant(Enchantment.DAMAGE_ALL, 5, true);
            meta.addItemFlags(ItemFlag.HIDE_POTION_EFFECTS);
            meta.displayName(Component.text("Old"));
            item.setItemMeta(meta);
            return item.containsEnchantment(Enchantment.getByName("DAMAGE_ALL")) + " " + item.getItemMeta().hasDisplayName();
        });
        check("potion", "SPEED true", () -> {
            PotionMeta meta = (PotionMeta) new ItemStack(Material.POTION).getItemMeta();
            meta.setBasePotionData(new PotionData(PotionType.SPEED, true, false));
            meta.addCustomEffect(PotionEffectType.INCREASE_DAMAGE.createEffect(20, 1), true);
            return meta.getBasePotionData().getType().name().replace("SWIFTNESS", "SPEED") + " "
                    + meta.hasCustomEffect(PotionEffectType.INCREASE_DAMAGE);
        });
        getLogger().info("CHECK middle=" + passed + "/" + (passed + failed));
        getCommand("middle").setExecutor((sender, command, label, arguments) -> {
            passed = 0;
            failed = 0;
            use(((Player) sender).getLocation());
            getLogger().info("CHECK entities=" + passed + "/" + (passed + failed));
            return true;
        });
    }

    private void use(Location at) {
        World world = at.getWorld();
        check("entity that is changed before it appears", "Old", () -> {
            ArmorStand stand = world.spawn(at, ArmorStand.class, made -> made.setCustomName("Old"));
            Entity rider = world.spawn(at, ArmorStand.class);
            stand.addPassenger(rider);
            stand.removePassenger(rider);
            rider.remove();
            String name = stand.getCustomName();
            stand.remove();
            return name;
        });
        check("item that is changed before it drops", "77", () -> {
            Item item = world.dropItem(at.clone().add(0, 20, 0), new ItemStack(Material.CHAIN),
                    made -> made.setPickupDelay(77));
            int delay = item.getPickupDelay();
            item.remove();
            return delay;
        });
        check("events that moved", "mounted dismounted ", () -> seen);
    }

    private String seen = "";

    @EventHandler
    public void onMount(EntityMountEvent event) {
        seen += "mounted ";
    }

    @EventHandler
    public void onDismount(EntityDismountEvent event) {
        seen += "dismounted ";
    }

    @EventHandler
    public void onSkip(TimeSkipEvent event) {
        if (event.getSkipReason() == TimeSkipEvent.SkipReason.COMMAND) {
            getLogger().info("CHECK skipped=" + event.getSkipReason());
        }
    }
}
