package scholar;

import com.destroystokyo.paper.event.player.PlayerAdvancementCriterionGrantEvent;
import io.papermc.paper.advancement.AdvancementDisplay;
import io.papermc.paper.event.player.PlayerInsertLecternBookEvent;
import io.papermc.paper.event.player.PlayerLecternPageChangeEvent;
import java.util.Collection;
import java.util.HashSet;
import java.util.Iterator;
import java.util.List;
import java.util.Set;
import java.util.function.Consumer;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.advancement.Advancement;
import org.bukkit.advancement.AdvancementProgress;
import org.bukkit.block.Lectern;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.block.CrafterCraftEvent;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.event.player.PlayerAdvancementDoneEvent;
import org.bukkit.event.player.PlayerEditBookEvent;
import org.bukkit.event.player.PlayerRecipeBookClickEvent;
import org.bukkit.event.player.PlayerRecipeBookSettingsChangeEvent;
import org.bukkit.event.player.PlayerRecipeDiscoverEvent;
import org.bukkit.event.player.PlayerTakeLecternBookEvent;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.ShapelessRecipe;
import org.bukkit.inventory.meta.BookMeta;
import org.bukkit.inventory.view.LecternView;
import org.bukkit.plugin.java.JavaPlugin;

/** Uses advancements, recipe books and books the way plugins do. */
@SuppressWarnings("deprecation")
public final class ScholarPlugin extends JavaPlugin implements Listener {
    private static final String TOAST = """
            {"criteria": {"trigger": {"trigger": "minecraft:impossible"}}, "display": {"icon": {"id": "minecraft:diamond"},
            "title": {"text": "Look here"}, "description": {"text": "at this"}, "background": "minecraft:textures/gui/advancements/backgrounds/adventure.png",
            "frame": "goal", "announce_to_chat": false, "show_toast": true, "hidden": true}, "requirements": [["trigger"]]}""";

    private final NamespacedKey ruby = new NamespacedKey(this, "ruby");
    private final Set<String> refused = new HashSet<>();

    @Override
    public void onEnable() {
        getServer().getPluginManager().registerEvents(this, this);
        ShapelessRecipe recipe = new ShapelessRecipe(ruby, new ItemStack(Material.EMERALD, 2));
        recipe.addIngredient(Material.DIRT);
        recipe.setGroup("gems");
        must(Bukkit.addRecipe(recipe), "a recipe");
        must(Bukkit.getUnsafe().loadAdvancement(new NamespacedKey(this, "quests/root"), TOAST) != null, "an early advancement");
        must(find("scholar:quests/root") != null, "it is there");
    }

    private static void must(boolean condition, String what) {
        if (!condition) {
            throw new IllegalStateException(what);
        }
    }

    private static void same(Object wanted, Object got) {
        must(wanted == null ? got == null : wanted.equals(got), "want " + wanted + ", got " + got);
    }

    private static Advancement find(String name) {
        return Bukkit.getAdvancement(NamespacedKey.fromString(name));
    }

    private void tell(Player player, String text) {
        player.sendMessage("[" + text + "]");
    }

    private void advancements(Player player) {
        int count = 0;
        Set<Advancement> all = new HashSet<>();
        for (Iterator<Advancement> i = Bukkit.advancementIterator(); i.hasNext(); count++) {
            all.add(i.next());
        }
        must(count > 1000 && all.size() == count, count + " advancements");
        Advancement stone = find("minecraft:story/mine_stone");
        must(all.contains(stone), "the iterator has it");
        same(null, find("minecraft:nothing"));
        same("minecraft:story/root", stone.getParent().getKey().toString());
        same(stone.getParent(), stone.getRoot());
        must(stone.getChildren().contains(find("minecraft:story/upgrade_tools")), "children " + stone.getChildren());
        same(null, stone.getRoot().getParent());
        same(List.of("get_stone"), List.copyOf(stone.getCriteria()));
        same(List.of("get_stone"), stone.getRequirements().getRequirements().get(0).getRequiredCriteria());
        AdvancementDisplay display = stone.getDisplay();
        same(AdvancementDisplay.Frame.TASK, display.frame());
        same(Component.translatable("advancements.story.mine_stone.title"), display.title());
        same(Material.WOODEN_PICKAXE, display.icon().getType());
        must(display.doesAnnounceToChat() && display.doesShowToast() && !display.isHidden() && display.backgroundPath() == null, "the display");
        must(stone.getRoot().getDisplay().backgroundPath() != null, "a background");
        same(AdvancementDisplay.Frame.CHALLENGE, find("minecraft:nether/all_potions").getDisplay().frame());
        same(null, find("minecraft:recipes/root").getDisplay());
        must(display.displayName().equals(stone.displayName()), "the name");

        AdvancementProgress progress = player.getAdvancementProgress(stone);
        same(stone, progress.getAdvancement());
        must(!progress.isDone() && progress.getDateAwarded("get_stone") == null, "not done");
        same(List.of("get_stone"), List.copyOf(progress.getRemainingCriteria()));
        refused.add("get_stone");
        must(!progress.awardCriteria("get_stone") && !progress.isDone(), "refused");
        refused.clear();
        must(progress.awardCriteria("get_stone") && progress.isDone() && !progress.awardCriteria("get_stone"), "awarded");
        must(!progress.awardCriteria("nothing"), "an unknown criterion");
        must(Math.abs(progress.getDateAwarded("get_stone").getTime() - System.currentTimeMillis()) < 60_000, "the date");
        same(List.of("get_stone"), List.copyOf(progress.getAwardedCriteria()));
        must(progress.revokeCriteria("get_stone") && !progress.isDone() && progress.getRemainingCriteria().size() == 1, "revoked");
    }

    /** As many plugins do it: an advancement for a moment. */
    private void toast(Player player) {
        NamespacedKey key = new NamespacedKey(this, "toast_" + System.nanoTime());
        Advancement advancement = Bukkit.getUnsafe().loadAdvancement(key, TOAST);
        same(advancement, Bukkit.getAdvancement(key));
        Collection<String> left = player.getAdvancementProgress(advancement).getRemainingCriteria();
        left.forEach(player.getAdvancementProgress(advancement)::awardCriteria);
        must(player.getAdvancementProgress(advancement).isDone(), "it is done");
        try {
            Bukkit.getUnsafe().loadAdvancement(key, TOAST);
            must(false, "the same twice");
        } catch (IllegalArgumentException expected) {
            must(Bukkit.getUnsafe().removeAdvancement(key), "removed");
        }
        try {
            Bukkit.getUnsafe().loadAdvancement(new NamespacedKey(this, "broken"), "{");
            must(false, "a broken one");
        } catch (IllegalArgumentException expected) {
            same(null, find("scholar:broken"));
        }
        must(!Bukkit.getUnsafe().removeAdvancement(NamespacedKey.minecraft("story/root")), "one of the game");
        Bukkit.getScheduler().runTaskLater(this, () -> {
            must(player.getAdvancementProgress(advancement).revokeCriteria("trigger"), "revoked");
            tell(player, "toast over");
        }, 10);
    }

    private void recipes(Player player) {
        player.undiscoverRecipes(player.getDiscoveredRecipes());
        same(Set.of(), player.getDiscoveredRecipes());
        NamespacedKey stick = NamespacedKey.minecraft("stick");
        must(!player.hasDiscoveredRecipe(stick) && !player.undiscoverRecipe(stick), "not known");
        refused.add("minecraft:stick");
        must(!player.discoverRecipe(stick), "refused");
        refused.clear();
        same(2, player.discoverRecipes(List.of(stick, ruby, NamespacedKey.minecraft("nothing"))));
        must(player.hasDiscoveredRecipe(stick) && !player.discoverRecipe(stick), "known");
        same(Set.of(stick, ruby), player.getDiscoveredRecipes());
        must(player.undiscoverRecipe(stick), "forgotten");
        same(Set.of(ruby), player.getDiscoveredRecipes());
    }

    private static ItemStack book(int pages) {
        ItemStack book = new ItemStack(Material.WRITTEN_BOOK);
        BookMeta meta = (BookMeta) book.getItemMeta();
        meta.setTitle("Title");
        meta.setAuthor("Author");
        for (int i = 0; i < pages; i++) {
            meta.addPage("page " + i);
        }
        book.setItemMeta(meta);
        return book;
    }

    /** The lectern in front of the player, or one that is not there. */
    private void lectern(Player player, boolean there) {
        Inventory inventory;
        if (there) {
            Lectern lectern = (Lectern) player.getLocation().add(2, 0, 0).getBlock().getState();
            lectern.getInventory().setItem(0, book(5));
            inventory = lectern.getInventory();
        } else {
            inventory = Bukkit.createInventory(null, InventoryType.LECTERN);
            inventory.setItem(0, book(5));
        }
        LecternView view = (LecternView) player.openInventory(inventory);
        view.setPage(3);
        same(3, view.getPage());
        same(Material.WRITTEN_BOOK, view.getTopInventory().getBook().getType());
        view.setPage(1);
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] args) {
        Player player = (Player) sender;
        Consumer<Player> part = switch (args[0]) {
            case "advancements" -> this::advancements;
            case "toast" -> this::toast;
            case "recipes" -> this::recipes;
            case "lectern" -> p -> lectern(p, true);
            case "reading" -> p -> lectern(p, false);
            case "refuse" -> p -> refused.add(args[1]);
            case "allow" -> p -> refused.clear();
            default -> throw new IllegalArgumentException(args[0]);
        };
        try {
            part.accept(player);
            player.sendMessage(args[0] + " works");
        } catch (RuntimeException e) {
            getLogger().log(java.util.logging.Level.SEVERE, args[0], e);
            player.sendMessage(args[0] + " fails: " + e.getMessage());
        }
        return true;
    }

    // ---- events ----

    @EventHandler
    public void granted(PlayerAdvancementCriterionGrantEvent event) {
        event.setCancelled(refused.contains(event.getCriterion()));
        must(event.getAdvancementProgress().getAwardedCriteria().contains(event.getCriterion()), "the criterion counts");
    }

    @EventHandler
    public void done(PlayerAdvancementDoneEvent event) {
        if (event.getAdvancement().getDisplay() != null && event.message() != null) {
            event.message(Component.text("Bravo ").append(event.getPlayer().displayName()).append(Component.text(" for "))
                    .append(event.getAdvancement().getDisplay().title()));
        }
        getLogger().info("done " + event.getAdvancement().getKey() + " " + (event.message() != null));
    }

    @EventHandler
    public void discovered(PlayerRecipeDiscoverEvent event) {
        event.setCancelled(refused.contains(event.getRecipe().toString()));
    }

    @EventHandler
    public void clicked(com.destroystokyo.paper.event.player.PlayerRecipeBookClickEvent event) {
        getLogger().info("clicked " + event.getRecipe() + " " + event.isMakeAll());
        event.setMakeAll(true);
        event.setCancelled(refused.contains("click"));
    }

    @EventHandler
    public void clicked(PlayerRecipeBookClickEvent event) {
        getLogger().info("chosen " + event.getRecipe().getResult().getType() + " " + event.isShiftClick());
    }

    @EventHandler
    public void configured(PlayerRecipeBookSettingsChangeEvent event) {
        getLogger().info("configured " + event.getRecipeBookType() + " " + event.isOpen() + " " + event.isFiltering());
    }

    @EventHandler
    public void crafted(CrafterCraftEvent event) {
        getLogger().info("crafter " + event.getRecipe().getKey() + " " + event.getResult());
        event.setCancelled(refused.contains("crafter"));
        event.setResult(new ItemStack(Material.GOLD_INGOT, 3));
    }

    @EventHandler
    public void written(PlayerEditBookEvent event) {
        getLogger().info("book " + event.getSlot() + " " + event.getPreviousBookMeta().getPageCount() + " "
                + event.getNewBookMeta().getPages() + " " + event.isSigning());
        event.setCancelled(refused.contains("book"));
        BookMeta meta = event.getNewBookMeta();
        meta.addPage("and more");
        if (event.isSigning()) {
            meta.setTitle("Better");
        }
        event.setNewBookMeta(meta);
    }

    @EventHandler
    public void taken(PlayerTakeLecternBookEvent event) {
        getLogger().info("taken " + (event.getLectern() == null ? "nowhere" : event.getBook().getType() + " " + event.getLectern().getPage()));
        event.setCancelled(refused.contains("take"));
    }

    @EventHandler
    public void inserted(PlayerInsertLecternBookEvent event) {
        getLogger().info("inserted " + event.getBook().getType() + " " + event.getBlock().getType());
        event.setCancelled(refused.contains("insert"));
        event.setBook(book(7));
    }

    @EventHandler
    public void turned(PlayerLecternPageChangeEvent event) {
        getLogger().info("turned " + event.getPageChangeDirection() + " " + event.getOldPage() + " " + event.getNewPage() + " "
                + event.getBook().getType());
        if (event.getNewPage() == 2) {
            event.setNewPage(4);
        }
        event.setCancelled(refused.contains("turn"));
    }
}
