package gopher.live.inventory;

import gopher.boot.registry.Element;
import gopher.gen.Loc;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.player.HostHuman;
import gopher.live.trade.Merchants;
import gopher.live.world.Places;
import gopher.value.text.Texts;
import java.util.Set;
import java.util.function.Predicate;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.entity.HumanEntity;
import org.bukkit.event.inventory.InventoryType;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.MenuType;
import org.bukkit.inventory.Merchant;
import org.bukkit.inventory.view.builder.InventoryViewBuilder;
import org.bukkit.inventory.view.builder.LocationInventoryViewBuilder;
import org.bukkit.inventory.view.builder.MerchantInventoryViewBuilder;

/** Makes windows of any menu that a player sees only when a plugin opens them. */
public final class MenuBuilder<V extends InventoryView>
        implements LocationInventoryViewBuilder<V>, MerchantInventoryViewBuilder<V> {
    /** Menus whose windows compute something and exist without a block. */
    private static final Set<String> TABLES = Set.of("crafting", "anvil", "enchantment", "grindstone", "loom", "smithing",
            "stonecutter", "cartography_table", "merchant");
    private static final int NO_TRADER = -1;
    private static final double REACH = 8;

    private final MenuType menu;
    private Component title;
    private Location place;
    private boolean near;
    private Merchant merchant;
    private Predicate<? super HumanEntity> validator;

    private MenuBuilder(MenuType menu) {
        this.menu = menu;
    }

    /** What every menu type can do with players. */
    public static final class Traits {
        private Traits() {}

        public static InventoryView create(Object self, HumanEntity player, Component title) {
            return new MenuBuilder<>((MenuType) self).title(title).build(player);
        }

        public static InventoryView create(Object self, HumanEntity player, String title) {
            return create(self, player, title == null ? null : Texts.fromPlainLegacy(title));
        }

        public static InventoryViewBuilder<?> builder(Object self) {
            return new MenuBuilder<>((MenuType) self);
        }
    }

    @Override
    public MenuBuilder<V> copy() {
        MenuBuilder<V> copy = new MenuBuilder<>(menu);
        copy.title = title;
        copy.place = place == null ? null : place.clone();
        copy.near = near;
        copy.merchant = merchant;
        copy.validator = validator;
        return copy;
    }

    @Override
    public MenuBuilder<V> title(Component title) {
        this.title = title;
        return this;
    }

    @Override
    public MenuBuilder<V> validator(Predicate<? super HumanEntity> validator) {
        this.validator = validator;
        return this;
    }

    @Override
    public MenuBuilder<V> checkReachable(boolean check) {
        near = check;
        return this;
    }

    @Override
    public MenuBuilder<V> location(Location place) {
        this.place = place.clone();
        return this;
    }

    @Override
    public MenuBuilder<V> merchant(Merchant merchant) {
        this.merchant = merchant;
        return this;
    }

    private Component titleOrUsual() {
        if (title != null) {
            return title;
        }
        for (InventoryType type : InventoryType.values()) {
            if (type.getMenuType() == menu) {
                return type.defaultTitle();
            }
        }
        return InventoryType.CHEST.defaultTitle();
    }

    boolean isTable() {
        return TABLES.contains(Element.of(menu).key().getKey());
    }

    /** The inventory at the top. A block at the place gives its own one. */
    Inventory top(HumanEntity player) {
        if (!isTable()) {
            Inventory there = place == null ? null : Live.inventories().of(place.getBlock(), true);
            return there != null && there.getType().getMenuType() == menu ? there : Live.inventories().create(menu, titleOrUsual());
        }
        Loc at = place == null ? null : Places.toWire(place);
        int trader = NO_TRADER;
        if (menu == MenuType.MERCHANT) {
            if (merchant == null) {
                merchant = Bukkit.createMerchant();
            }
            trader = Merchants.idOf(merchant);
        }
        return Live.inventories().made(
                Live.core().viewMake(player.getEntityId(), Registries.MENUS.of(menu), at, trader), titleOrUsual());
    }

    @Override
    @SuppressWarnings("unchecked")
    public V build(HumanEntity player) {
        if (!(player instanceof HostHuman)) {
            throw new IllegalArgumentException("only a player of this server can have a window");
        }
        return (V) HostView.planned(player, top(player), menu, titleOrUsual(), copy());
    }

    /** Whether a player may go on looking at the window. */
    boolean allows(HumanEntity player) {
        boolean reaches = !near || place != null && player.getWorld().equals(place.getWorld())
                && player.getLocation().distanceSquared(place.toBlockLocation().add(0.5, 0.5, 0.5)) <= REACH * REACH;
        return reaches && (validator == null || validator.test(player));
    }

    boolean hasConditions() {
        return near || validator != null;
    }
}
