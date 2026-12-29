package gopher.live.event;

import com.destroystokyo.paper.event.player.PlayerAdvancementCriterionGrantEvent;
import gopher.gen.Events;
import gopher.gen.Item;
import gopher.gen.Pos;
import gopher.live.Live;
import gopher.live.player.HostPlayer;
import gopher.synth.Constructors;
import gopher.value.item.Stacks;
import io.papermc.paper.event.player.PlayerInsertLecternBookEvent;
import io.papermc.paper.event.player.PlayerLecternPageChangeEvent;
import io.papermc.paper.event.player.PlayerLecternPageChangeEvent.PageChangeDirection;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodType;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.block.Block;
import org.bukkit.block.Lectern;
import org.bukkit.entity.Player;
import org.bukkit.event.block.CrafterCraftEvent;
import org.bukkit.event.player.PlayerAdvancementDoneEvent;
import org.bukkit.event.player.PlayerEditBookEvent;
import org.bukkit.event.player.PlayerRecipeBookClickEvent;
import org.bukkit.event.player.PlayerRecipeBookSettingsChangeEvent;
import org.bukkit.event.player.PlayerRecipeBookSettingsChangeEvent.RecipeBookType;
import org.bukkit.event.player.PlayerRecipeDiscoverEvent;
import org.bukkit.event.player.PlayerTakeLecternBookEvent;
import org.bukkit.inventory.CraftingRecipe;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.LecternInventory;
import org.bukkit.inventory.Recipe;
import org.bukkit.inventory.ShapelessRecipe;
import org.bukkit.inventory.meta.BookMeta;

/** Advancements, recipe books, crafters and what players do with books. */
final class ProgressEvents {
    /** Since 26.3 the lectern of an event need not have a block. */
    private static final MethodHandle TAKE = Constructors.of(MethodType.methodType(PlayerTakeLecternBookEvent.class,
            Player.class, LecternInventory.class, Lectern.class));
    private static final MethodHandle TURN = Constructors.of(MethodType.methodType(PlayerLecternPageChangeEvent.class,
            Player.class, LecternInventory.class, Lectern.class, ItemStack.class, PageChangeDirection.class, int.class, int.class));
    private static final boolean MAY_LACK_A_BLOCK = PlayerTakeLecternBookEvent.class.getConstructors()[0].getParameterCount() > 2;
    private static final RecipeBookType[] BOOKS =
            {RecipeBookType.CRAFTING, RecipeBookType.FURNACE, RecipeBookType.BLAST_FURNACE, RecipeBookType.SMOKER};

    private ProgressEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.AdvancementGrant.NUMBER, ProgressEvents::granted, PlayerAdvancementCriterionGrantEvent.class);
        bridge.on(Events.AdvancementDone.NUMBER, ProgressEvents::done, PlayerAdvancementDoneEvent.class);
        bridge.on(Events.RecipeDiscover.NUMBER, ProgressEvents::discovered, PlayerRecipeDiscoverEvent.class);
        bridge.on(Events.RecipeClick.NUMBER, ProgressEvents::clicked, PlayerRecipeBookClickEvent.class,
                com.destroystokyo.paper.event.player.PlayerRecipeBookClickEvent.class);
        bridge.on(Events.RecipeSettings.NUMBER, ProgressEvents::configured, PlayerRecipeBookSettingsChangeEvent.class);
        bridge.on(Events.CrafterCraft.NUMBER, ProgressEvents::crafted, CrafterCraftEvent.class);
        bridge.on(Events.EditBook.NUMBER, ProgressEvents::written, PlayerEditBookEvent.class);
        bridge.on(Events.LecternTake.NUMBER, ProgressEvents::taken, PlayerTakeLecternBookEvent.class);
        bridge.on(Events.LecternInsert.NUMBER, ProgressEvents::inserted, PlayerInsertLecternBookEvent.class);
        bridge.on(Events.LecternPage.NUMBER, ProgressEvents::turned, PlayerLecternPageChangeEvent.class);
    }

    private static void granted(Events.AdvancementGrant e) {
        EventBridge.call(e, new PlayerAdvancementCriterionGrantEvent(
                Wire.player(e.p()), Live.advancements().named(e.advancement()), e.criterion()));
    }

    private static void done(Events.AdvancementDone e) {
        Component message = Wire.text(e.message());
        PlayerAdvancementDoneEvent event = new PlayerAdvancementDoneEvent(
                Wire.player(e.p()), Live.advancements().named(e.advancement()), message);
        EventBridge.call(e, event);
        if (event.message() != message) {
            e.message(Wire.text(event.message()));
        }
    }

    private static void discovered(Events.RecipeDiscover e) {
        PlayerRecipeDiscoverEvent event =
                new PlayerRecipeDiscoverEvent(Wire.player(e.p()), NamespacedKey.fromString(e.recipe()), e.toast());
        EventBridge.call(e, event);
        if (event.shouldShowNotification() != e.toast()) {
            e.toast(event.shouldShowNotification());
        }
    }

    private static void clicked(Events.RecipeClick e) {
        HostPlayer player = Wire.player(e.p());
        String recipe = e.recipe();
        boolean all = e.all();
        if (EventBridge.hasListener(com.destroystokyo.paper.event.player.PlayerRecipeBookClickEvent.getHandlerList())) {
            var event = new com.destroystokyo.paper.event.player.PlayerRecipeBookClickEvent(
                    player, NamespacedKey.fromString(recipe), all);
            if (!EventBridge.call(e, event)) {
                return;
            }
            recipe = event.getRecipe().toString();
            all = event.isMakeAll();
        }
        Recipe chosen = Bukkit.getRecipe(NamespacedKey.fromString(recipe));
        if (chosen != null && EventBridge.hasListener(PlayerRecipeBookClickEvent.getHandlerList())) {
            PlayerRecipeBookClickEvent event = new PlayerRecipeBookClickEvent(player, chosen, all);
            EventBridge.call(e, event);
            all = event.isShiftClick();
            if (event.getRecipe() != chosen && event.getRecipe() instanceof org.bukkit.Keyed keyed) {
                recipe = keyed.getKey().toString();
            }
        }
        if (!recipe.equals(e.recipe())) {
            e.recipe(recipe);
        }
        if (all != e.all()) {
            e.all(all);
        }
    }

    private static void configured(Events.RecipeSettings e) {
        EventBridge.call(e, new PlayerRecipeBookSettingsChangeEvent(
                Wire.player(e.p()), BOOKS[e.book()], e.open(), e.filtering()));
    }

    /** What the game works out itself has no recipe in the API, so there is one that names it. */
    private static void crafted(Events.CrafterCraft e) {
        NamespacedKey key = NamespacedKey.fromString(e.recipe());
        CraftingRecipe recipe = Bukkit.getRecipe(key) instanceof CraftingRecipe known
                ? known : new ShapelessRecipe(key, Wire.item(e.result()));
        CrafterCraftEvent event = new CrafterCraftEvent(Wire.block(e.w(), e.block()), recipe, Wire.item(e.result()));
        EventBridge.call(e, event);
        Item made = Stacks.toWire(event.getResult());
        if (!Wire.same(made, e.result())) {
            e.result(made);
        }
    }

    private static void written(Events.EditBook e) {
        ItemStack now = Wire.item(e.now());
        PlayerEditBookEvent event = new PlayerEditBookEvent(Wire.player(e.p()), e.slot(),
                (BookMeta) Wire.item(e.was()).getItemMeta(), (BookMeta) now.getItemMeta(), e.signing());
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (event.isSigning() != e.signing()) {
            now = now.withType(event.isSigning() ? Material.WRITTEN_BOOK : Material.WRITABLE_BOOK);
        }
        now.setItemMeta(event.getNewBookMeta());
        Item changed = Stacks.toWire(now);
        if (!Wire.same(changed, e.now())) {
            e.now(changed);
        }
    }

    private static Lectern lectern(Player player, Pos at) {
        Block block = Wire.block(player, at);
        return block != null && block.getState() instanceof Lectern lectern ? lectern : null;
    }

    private static LecternInventory shown(HostPlayer player, int view, Lectern lectern) {
        if (player.view(view).getTopInventory() instanceof LecternInventory inventory) {
            return inventory;
        }
        return lectern == null ? null : (LecternInventory) lectern.getInventory();
    }

    private static void taken(Events.LecternTake e) {
        HostPlayer player = Wire.player(e.p());
        Lectern lectern = lectern(player, e.block());
        if (lectern == null && !MAY_LACK_A_BLOCK) {
            return;
        }
        try {
            EventBridge.call(e, (PlayerTakeLecternBookEvent) TAKE.invokeExact((Player) player, shown(player, e.view(), lectern), lectern));
        } catch (Throwable failure) {
            throw Failures.unchecked(failure);
        }
    }

    private static void inserted(Events.LecternInsert e) {
        HostPlayer player = Wire.player(e.p());
        PlayerInsertLecternBookEvent event =
                new PlayerInsertLecternBookEvent(player, Wire.block(player, e.block()), Wire.item(e.it()));
        EventBridge.call(e, event);
        Item book = Stacks.toWire(event.getBook());
        if (!Wire.same(book, e.it())) {
            e.it(book);
        }
    }

    private static void turned(Events.LecternPage e) {
        HostPlayer player = Wire.player(e.p());
        Lectern lectern = lectern(player, e.block());
        LecternInventory inventory = shown(player, e.view(), lectern);
        if (inventory == null || lectern == null && !MAY_LACK_A_BLOCK) {
            return;
        }
        PageChangeDirection direction = e.now() < e.old() ? PageChangeDirection.LEFT : PageChangeDirection.RIGHT;
        PlayerLecternPageChangeEvent event;
        try {
            event = (PlayerLecternPageChangeEvent) TURN.invokeExact(
                    (Player) player, inventory, lectern, inventory.getItem(0), direction, e.old(), e.now());
        } catch (Throwable failure) {
            throw Failures.unchecked(failure);
        }
        EventBridge.call(e, event);
        if (event.getNewPage() != e.now()) {
            e.now(event.getNewPage());
        }
    }
}
