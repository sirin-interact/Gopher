package old;

import java.lang.reflect.Proxy;
import java.util.Arrays;
import java.util.EnumMap;
import java.util.EnumSet;
import java.util.concurrent.Callable;
import java.util.function.Function;
import org.apache.commons.lang.StringUtils;
import org.bukkit.Material;
import org.bukkit.Particle;
import org.bukkit.Sound;
import org.bukkit.attribute.Attribute;
import org.bukkit.block.Biome;
import org.bukkit.block.banner.PatternType;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.EntityType;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.material.MaterialData;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.potion.PotionEffectType;
import org.json.simple.parser.JSONParser;

/** Compiled against 1.12.2. Every check is something the API has changed since then. */
@SuppressWarnings("deprecation")
public final class OldPlugin extends JavaPlugin {
    private int passed;
    private int failed;

    private void check(String name, Object expected, Callable<Object> action) {
        String outcome;
        boolean ok;
        try {
            Object actual = action.call();
            ok = expected.equals(String.valueOf(actual));
            outcome = String.valueOf(actual);
        } catch (Throwable e) {
            ok = false;
            outcome = e.toString();
        }
        if (ok) {
            passed++;
        } else {
            failed++;
        }
        getLogger().info((ok ? "passed " : "FAILED ") + name + ": " + outcome);
    }

    enum Own { FIRST, SECOND }

    abstract static class Shape {
        abstract String name();
    }

    static final class Round extends Shape {
        @Override
        String name() {
            return "round";
        }
    }

    static final class Square extends Shape {
        @Override
        String name() {
            return "square";
        }
    }

    /** Two types of this plugin meet after a branch, in a method that has to be rewritten. */
    static final class Branches {
        static String nameFor(InventoryView view) {
            Shape shape = view.getTitle().isEmpty() ? new Round() : new Square();
            return shape.name();
        }
    }

    private static InventoryView viewTitled(String title) {
        return (InventoryView) Proxy.newProxyInstance(InventoryView.class.getClassLoader(),
                new Class<?>[] {InventoryView.class}, (proxy, method, arguments) -> title);
    }

    private static String describe(Biome biome) {
        switch (biome) {
            case DESERT:
                return "desert";
            case PLAINS:
                return "plains";
            default:
                return "other";
        }
    }

    @Override
    public void onEnable() {
        check("removed material constant", "WHITE_WOOL", () -> Material.WOOL);
        check("material with data", "LAPIS_LAZULI", () -> new ItemStack(Material.INK_SACK, 1, (short) 4).getType());
        check("material by old name", "WHITE_WOOL", () -> Material.getMaterial("WOOL"));
        check("material identity", "true", () -> new ItemStack(Material.STONE).getType() == Material.STONE);
        check("material id", "1", () -> Material.STONE.getId());
        check("material id shared by two old names", "61 73", () ->
                Material.FURNACE.getId() + " " + Material.REDSTONE_ORE.getId());
        check("material that was forgotten", "DIRT_PATH", () -> Material.GRASS_PATH);
        check("material by id", "WHITE_WOOL", () -> Material.getMaterial(35));
        check("material data", "RED_WOOL", () -> new MaterialData(Material.WOOL, (byte) 14).toItemStack(1).getType());
        check("sound name", "ENTITY_PLAYER_LEVELUP", () -> Sound.ENTITY_PLAYER_LEVELUP.name());
        check("sound by name", "ENTITY_PLAYER_LEVELUP", () -> Sound.valueOf("ENTITY_PLAYER_LEVELUP"));
        check("all sounds", "true", () -> Sound.values().length > 100);
        check("renamed sound", "BLOCK_NOTE_BLOCK_PLING", () -> Sound.BLOCK_NOTE_PLING);
        check("Enum.valueOf", "ENTITY_PLAYER_LEVELUP", () -> Enum.valueOf(Sound.class, "ENTITY_PLAYER_LEVELUP"));
        check("EnumMap", "{PLAINS=1}", () -> {
            EnumMap<Biome, Integer> map = new EnumMap<>(Biome.class);
            map.put(Biome.PLAINS, 1);
            return map;
        });
        check("EnumSet", "true", () -> EnumSet.of(Biome.PLAINS, Biome.DESERT).contains(Biome.DESERT));
        check("EnumSet.allOf", "true", () -> EnumSet.allOf(Biome.class).size() == Biome.values().length);
        check("EnumSet of an own enum", "2", () -> EnumSet.allOf(Own.class).size());
        check("own types after a branch", "square", () -> Branches.nameFor(viewTitled("a title")));
        check("switch over a former enum", "plains", () -> describe(Biome.PLAINS));
        check("ordinal", "true", () -> Biome.PLAINS.ordinal() == Arrays.asList(Biome.values()).indexOf(Biome.PLAINS));
        check("compareTo", "true", () -> Biome.PLAINS.compareTo(Biome.DESERT) != 0);
        check("former enum as Enum", "PLAINS", () -> {
            Enum<?> constant = Biome.PLAINS;
            return constant.name();
        });
        check("banner pattern", "BASE", () -> PatternType.valueOf("BASE").name());
        check("renamed enchantment", "DAMAGE_ALL", () -> Enchantment.DAMAGE_ALL.getName());
        check("enchantment by id", "SHARPNESS", () -> Enchantment.getById(16));
        check("renamed effect", "INCREASE_DAMAGE", () -> PotionEffectType.INCREASE_DAMAGE.getName());
        check("renamed entity type", "ZOMBIFIED_PIGLIN", () -> EntityType.PIG_ZOMBIE);
        check("renamed particle", "DUST", () -> Particle.REDSTONE);
        check("entity type by old name", "ZOMBIFIED_PIGLIN", () -> EntityType.valueOf("PIG_ZOMBIE"));
        check("entity type by present name", "ZOMBIE", () -> EntityType.valueOf("ZOMBIE"));
        check("enchantment by old name", "DAMAGE_ALL", () -> Enchantment.getByName("DAMAGE_ALL").getName());
        check("attribute by old name", "MAX_HEALTH", () -> Attribute.valueOf("GENERIC_MAX_HEALTH").name());
        check("class that became an interface", "a title", () -> viewTitled("a title").getTitle());
        check("reference to its method", "a title", () -> {
            Function<InventoryView, String> title = InventoryView::getTitle;
            return title.apply(viewTitled("a title"));
        });
        check("removed ItemMeta.spigot", "true", () -> {
            ItemMeta meta = new ItemStack(Material.DIAMOND_SWORD).getItemMeta();
            meta.spigot().setUnbreakable(true);
            return meta.spigot().isUnbreakable();
        });
        check("commons-lang 2", "a-b", () -> StringUtils.join(new String[] {"a", "b"}, "-"));
        check("json-simple", "{\"a\":1}", () -> new JSONParser().parse("{\"a\":1}"));
        getLogger().info("CHECK old=" + passed + "/" + (passed + failed));
    }
}
