package gopher.live;

import static gopher.live.LiveChecks.player;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.same;

import java.util.Date;
import java.util.List;
import java.util.Set;
import org.bukkit.Bukkit;
import org.bukkit.NamespacedKey;
import org.bukkit.advancement.Advancement;
import org.bukkit.advancement.AdvancementProgress;
import org.bukkit.entity.Player;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.view.LecternView;

/** Advancements, recipe books and lecterns. */
@SuppressWarnings("deprecation")
final class ProgressChecks {
    private static final NamespacedKey FIRST = new NamespacedKey("gopher", "first");
    private static final NamespacedKey SECOND = new NamespacedKey("gopher", "second");

    private ProgressChecks() {}

    public static void advancementsAreGranted() {
        Player alice = player("Alice");
        Advancement first = Bukkit.getAdvancement(FIRST);
        same(first, Bukkit.advancementIterator().next());
        same(null, Bukkit.getAdvancement(SECOND));
        same(null, first.getDisplay());
        same(null, first.getParent());
        same(List.of(), List.copyOf(first.getChildren()));
        same(List.of("two"), first.getRequirements().getRequirements().get(1).getRequiredCriteria());
        AdvancementProgress progress = alice.getAdvancementProgress(first);
        holds(progress.awardCriteria("one") && !progress.awardCriteria("one") && !progress.isDone(), "it is");
        same(List.of("two"), List.copyOf(progress.getRemainingCriteria()));
        same(new Date(1_700_000_000_000L), progress.getDateAwarded("one"));
        same(null, progress.getDateAwarded("two"));
        holds(progress.awardCriteria("two") && progress.isDone(), "it is");
        holds(progress.revokeCriteria("one") && !progress.revokeCriteria("one") && !progress.isDone(), "it is");
        same(List.of("two"), List.copyOf(alice.getAdvancementProgress(first).getAwardedCriteria()));
    }

    public static void pluginsAddAdvancements() {
        Advancement second = Bukkit.getUnsafe().loadAdvancement(SECOND, "{}");
        same(second, Bukkit.getAdvancement(SECOND));
        Advancement first = Bukkit.getAdvancement(FIRST);
        same(first, second.getParent());
        same(first, second.getRoot());
        same(List.of(second), List.copyOf(first.getChildren()));
        fails(IllegalArgumentException.class, () -> Bukkit.getUnsafe().loadAdvancement(SECOND, "{}"));
        fails(IllegalArgumentException.class, () -> Bukkit.getUnsafe().loadAdvancement(new NamespacedKey("gopher", "third"), "?"));
        holds(Bukkit.getUnsafe().removeAdvancement(SECOND) && !Bukkit.getUnsafe().removeAdvancement(SECOND), "it is");
        same(null, Bukkit.getAdvancement(SECOND));
        same(SECOND, second.getKey());
    }

    public static void recipesAreLearned() {
        Player alice = player("Alice");
        same(2, alice.discoverRecipes(List.of(FIRST, SECOND, FIRST)));
        holds(alice.hasDiscoveredRecipe(FIRST) && !alice.discoverRecipe(FIRST) && alice.undiscoverRecipe(FIRST), "it is");
        same(Set.of(SECOND), alice.getDiscoveredRecipes());
        same(1, alice.undiscoverRecipes(List.of(FIRST, SECOND)));
    }

    public static void lecternsHavePages() {
        Player alice = player("Alice");
        InventoryView view = alice.openInventory(Bukkit.createInventory(null, InventoryType.LECTERN));
        ((LecternView) view).setPage(4);
        same(4, ((LecternView) view).getPage());
        alice.closeInventory();
    }
}
