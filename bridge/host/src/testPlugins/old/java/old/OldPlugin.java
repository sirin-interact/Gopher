package old;

import java.lang.reflect.Proxy;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.EnumMap;
import java.util.EnumSet;
import java.util.List;
import java.util.concurrent.Callable;
import java.util.function.Function;
import org.apache.commons.lang.StringUtils;
import org.bukkit.Bukkit;
import org.bukkit.DyeColor;
import org.bukkit.Effect;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Particle;
import org.bukkit.Sound;
import org.bukkit.World;
import org.bukkit.attribute.Attribute;
import org.bukkit.block.Biome;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.block.Chest;
import org.bukkit.block.banner.PatternType;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.FallingBlock;
import org.bukkit.entity.Player;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.ShapedRecipe;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.material.Door;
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
        check("removed material constant", "WOOL", () -> Material.WOOL.name());
        check("material with data", "true 4 true", () -> {
            ItemStack dye = new ItemStack(Material.INK_SACK, 1, (short) 4);
            return (dye.getType() == Material.INK_SACK) + " " + dye.getDurability() + " " + holds(dye, "LAPIS_LAZULI");
        });
        check("material by old name", "true", () -> Material.getMaterial("WOOL") == Material.WOOL);
        check("material whose old name means something else now", "true true true", () ->
                holds(new ItemStack(Material.GRASS), "GRASS_BLOCK") + " "
                + holds(new ItemStack(Material.MELON), "MELON_SLICE") + " "
                + holds(new ItemStack(Material.BRICK), "BRICKS"));
        check("material of today", "true", () ->
                holds(new ItemStack(Material.matchMaterial("diamond sword")), "DIAMOND_SWORD"));
        check("question to a material", "true 16 false", () ->
                Material.WOOL.isBlock() + " " + Material.SIGN.getMaxStackSize() + " " + Material.TORCH.isSolid());
        check("switch over materials", "wool", () -> name(new ItemStack(Material.WOOL, 1, (short) 3).getType()));
        check("damage of wool", "RED_WOOL", () -> {
            ItemStack wool = new ItemStack(Material.WOOL);
            wool.setDurability((short) 14);
            return holds(wool, "RED_WOOL") ? "RED_WOOL" : wool;
        });
        check("material data of an item", "GREEN", () ->
                ((org.bukkit.material.Wool) new ItemStack(Material.WOOL, 1, (short) 13).getData()).getColor());
        check("damage of a tool", "10", () -> new ItemStack(Material.STONE_SWORD, 1, (short) 10).getDurability());
        check("item by number", "true 276", () -> {
            ItemStack sword = new ItemStack(276);
            return holds(sword, "DIAMOND_SWORD") + " " + sword.getTypeId();
        });
        check("recipe with an old material", "true", () -> new ShapedRecipe(new NamespacedKey(this, "old"),
                new ItemStack(Material.WOOL)).shape("aa").setIngredient('a', Material.LOG).getIngredientMap().get('a')
                .getType() == Material.LOG);
        check("material identity", "true", () -> new ItemStack(Material.STONE).getType() == Material.STONE);
        check("material id", "1", () -> Material.STONE.getId());
        check("material id shared by two old names", "61 73", () ->
                Material.FURNACE.getId() + " " + Material.REDSTONE_ORE.getId());
        check("material that was forgotten", "true", () -> holds(new ItemStack(Material.GRASS_PATH), "DIRT_PATH"));
        check("renamed color", "LIGHT_GRAY", () -> DyeColor.SILVER);
        check("material by id", "WOOL", () -> Material.getMaterial(35).name());
        check("material data", "true", () -> holds(new MaterialData(Material.WOOL, (byte) 14).toItemStack(1), "RED_WOOL"));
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
        check("effect by old name", "INCREASE_DAMAGE", () -> PotionEffectType.getByName("Increase_Damage").getName());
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
        getCommand("old").setExecutor((sender, command, label, arguments) -> {
            if (arguments.length == 2) {
                Block above = ((Player) sender).getLocation().getBlock().getRelative(0, 3, 0);
                above.setTypeIdAndData(Integer.parseInt(arguments[0]), Byte.parseByte(arguments[1]), true);
                return true;
            }
            if (arguments.length == 1) {
                ((Player) sender).setItemInHand(new ItemStack(Material.INK_SACK, 3, (short) 4));
                return true;
            }
            passed = 0;
            failed = 0;
            useBlocks(Bukkit.getWorlds().get(0).getBlockAt(8, 100, 8));
            getLogger().info("CHECK blocks=" + passed + "/" + (passed + failed));
            return true;
        });
    }

    private static boolean holds(ItemStack item, String material) {
        return item.toString().startsWith("ItemStack{" + material + " x ");
    }

    private static String name(Material material) {
        switch (material) {
            case WOOL:
                return "wool";
            case WOOD:
                return "wood";
            default:
                return "other";
        }
    }

    /** What plugins did with blocks when they were numbers. */
    private void useBlocks(Block block) {
        World world = block.getWorld();
        check("block with data", "true 14 35", () -> {
            block.setType(Material.WOOL);
            block.setData((byte) 14);
            return (block.getType() == Material.WOOL) + " " + block.getData() + " " + block.getTypeId();
        });
        check("item for a block", "true 14", () -> {
            ItemStack drop = block.getState().getData().toItemStack(1);
            return holds(drop, "RED_WOOL") + " " + drop.getDurability();
        });
        check("block by number", "true NORTH true", () -> {
            block.setTypeIdAndData(53, (byte) (3 | 4), false);
            org.bukkit.material.Stairs stairs = (org.bukkit.material.Stairs) block.getState().getData();
            return (block.getType() == Material.WOOD_STAIRS) + " " + stairs.getAscendingDirection() + " "
                    + stairs.isInverted();
        });
        check("block number at a place", "53", () -> world.getBlockTypeIdAt(block.getLocation()));
        check("sign on a wall", "EAST WEST", () -> {
            block.setTypeIdAndData(68, (byte) 5, false);
            org.bukkit.material.Sign sign = (org.bukkit.material.Sign) block.getState().getData();
            return sign.getFacing() + " " + sign.getAttachedFace();
        });
        check("state with new data", "true WEST", () -> {
            block.setType(Material.CHEST);
            BlockState state = block.getState();
            state.setData(new org.bukkit.material.Chest(org.bukkit.block.BlockFace.WEST));
            state.update(true);
            return (block.getState() instanceof Chest) + " "
                    + ((org.bukkit.material.Directional) block.getState().getData()).getFacing();
        });
        check("door", "true true", () -> {
            block.setTypeIdAndData(64, (byte) 5, false);
            block.getRelative(0, 1, 0).setTypeIdAndData(64, (byte) 9, false);
            return ((Door) block.getState().getData()).isOpen() + " "
                    + ((Door) block.getRelative(0, 1, 0).getState().getData()).isTopHalf();
        });
        check("numbers of all blocks", "[]", () -> {
            block.getRelative(0, 1, 0).setType(Material.AIR);
            return lostNumbers(block);
        });
        check("material as an item and as a block", "true true", () -> {
            block.setTypeIdAndData(63, (byte) 4, false);
            return (block.getType() == Material.SIGN_POST) + " "
                    + (new ItemStack(Material.SIGN).getType() == Material.SIGN);
        });
        check("particle of a block", "null", () -> {
            world.spawnParticle(Particle.BLOCK_CRACK, block.getLocation(), 5, new MaterialData(Material.STONE));
            world.playEffect(block.getLocation(), Effect.STEP_SOUND, Material.WOOL);
            return null;
        });
        check("falling block", "SAND", () -> {
            FallingBlock sand = world.spawnFallingBlock(block.getLocation(), Material.SAND, (byte) 1);
            String name = sand.getMaterial().name();
            sand.remove();
            return name;
        });
        check("air", "AIR true", () -> {
            block.setType(Material.AIR);
            return block.getType().name() + " " + block.isEmpty();
        });
        block.setType(Material.AIR);
    }

    /** Blocks that come back with another number. A count of numbers is less than 0 when they do not begin with 0. */
    private static List<String> lostNumbers(Block block) {
        List<String> lost = new ArrayList<>();
        int[][] all = {
            {1, 7}, {3, 3}, {5, 6}, {6, 6}, {12, 2}, {17, 12}, {18, 8}, {23, 6}, {24, 3}, {26, 4}, {27, 6}, {29, 6},
            {31, -3}, {33, 6}, {35, 16}, {44, 16}, {50, -6}, {53, 8}, {54, -6}, {55, 16}, {59, 8}, {60, 8},
            {61, -6}, {63, 16}, {64, 8}, {65, -6}, {66, 10}, {67, 8}, {68, -6}, {69, 16}, {70, 2}, {77, 6}, {78, 8},
            {86, 4}, {92, 7}, {93, 16}, {95, 16}, {96, 16}, {97, 6}, {98, 4}, {106, 16}, {107, 16}, {115, 4},
            {117, 8}, {120, 8}, {126, 6}, {127, 12}, {131, 16}, {139, 2}, {141, 8}, {145, 12}, {149, 16}, {155, 5},
            {159, 16}, {160, 16}, {162, 2}, {167, 16}, {168, 3}, {171, 16}, {175, 6}, {176, 16}, {179, 1}, {198, 6},
            {218, 6}, {235, 4}, {251, 16}, {252, 16}
        };
        for (int[] kind : all) {
            for (int data = kind[1] < 0 ? kind[0] == 31 || kind[0] == 50 ? 1 : 2 : 0; data < Math.abs(kind[1]); data++) {
                block.setTypeIdAndData(kind[0], (byte) data, false);
                if (block.getTypeId() != kind[0] || block.getData() != data) {
                    lost.add(kind[0] + ":" + data + "=" + block.getTypeId() + ":" + block.getData());
                }
            }
        }
        return lost;
    }
}
