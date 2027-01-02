package gopher.live.player;

import gopher.gen.Err;
import gopher.gen.Flag;
import gopher.gen.Loc;
import gopher.gen.Num;
import gopher.gen.OpException;
import gopher.gen.ViewInfo;
import gopher.live.Lent;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.entity.Entities;
import gopher.live.entity.HostLiving;
import gopher.live.entity.Snapshots;
import gopher.live.entity.Spawner;
import gopher.live.inventory.HostInventory;
import gopher.live.inventory.HostPlayerInventory;
import gopher.live.inventory.HostView;
import gopher.live.inventory.PluginWindow;
import gopher.live.inventory.Mirrors;
import gopher.live.trade.Merchants;
import gopher.live.world.Places;
import gopher.nms.Internals;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.lang.ref.Reference;
import java.util.Collection;
import java.util.Collections;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.concurrent.atomic.AtomicReferenceFieldUpdater;
import java.util.function.Consumer;
import net.kyori.adventure.key.Key;
import org.bukkit.GameMode;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.HumanEntity;
import org.bukkit.entity.Item;
import org.bukkit.entity.Player;
import org.bukkit.event.inventory.InventoryCloseEvent;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.MainHand;
import org.bukkit.inventory.MenuType;
import org.bukkit.inventory.Merchant;
import org.bukkit.inventory.meta.ItemMeta;

/** What a player has beyond other creatures: things, hunger and a mode. */
public abstract class HostHuman extends HostLiving implements HumanEntity {
    private static final int ENDER_CHEST = 1;
    private static final int LONG_SLEEP = 100;
    private static final double EYES = 1.62;

    private static final AtomicReferenceFieldUpdater<HostHuman, HostPlayerInventory> INVENTORY =
            AtomicReferenceFieldUpdater.newUpdater(HostHuman.class, HostPlayerInventory.class, "inventory");
    private volatile HostPlayerInventory inventory;
    /** Kept at the end, because the core forgets it with the player. */
    private volatile HostInventory enderChest;
    private HostView view;
    /** A window of a plugin that is being opened. */
    private HostView planned;
    /** What a plugin shows instead of a window of the core, or null. */
    private volatile PluginWindow window;

    @Override
    public HostPlayerInventory getInventory() {
        HostPlayerInventory current = inventory;
        if (current != null) {
            return current;
        }
        // Plugins on different threads must see the same slot views, even on the first read.
        INVENTORY.compareAndSet(this, null, HostPlayerInventory.of(this));
        return inventory;
    }

    @Override
    public HostPlayerInventory getEquipment() {
        return getInventory();
    }

    @Override
    public Inventory getEnderChest() {
        HostInventory kept = enderChest;
        return kept != null ? kept : Live.inventories().of(this, ENDER_CHEST);
    }

    final void keepEnderChest() {
        HostInventory chest = ask(id -> Live.inventories().of(this, ENDER_CHEST));
        if (chest != null) {
            chest.remember();
            enderChest = chest;
        }
    }

    @Override
    public MainHand getMainHand() {
        return flag(Flag.LEFTHANDED) ? MainHand.LEFT : MainHand.RIGHT;
    }

    // ---- windows ----

    /** The open window. The object stays the same while the window does, and keeps its inventory alive. */
    @Override
    public InventoryView getOpenInventory() {
        PluginWindow shown = window;
        if (shown != null) {
            return shown.view();
        }
        HostView open = ask(id -> view(HostView.CURRENT));
        return open == null ? HostView.closed(this) : open;
    }

    public PluginWindow window() {
        return window;
    }

    public void window(PluginWindow shown) {
        window = shown;
    }

    /** The client shows only one window at a time. */
    private void replaceWindow() {
        PluginWindow shown = window;
        if (shown != null) {
            shown.close(InventoryCloseEvent.Reason.OPEN_NEW, false);
        }
    }

    /** The window with this number, which an event of the core has named. */
    public HostView view(int id) {
        HostView known = view;
        if (known == null || id == HostView.CURRENT || known.id() != id) {
            ViewInfo open = Live.core().viewInfo(getEntityId());
            HostInventory top = HostView.topOf(this, open);
            if (planned == null && known != null && known.id() == open.view()) {
                return known;
            }
            HostView fresh = HostView.open(this, open, top);
            if (planned != null && planned.becomes(fresh)) {
                fresh = planned;
            }
            if (known != null && known.id() == fresh.id()) {
                return known;
            }
            view = known = fresh;
            Internals.windowChanged(this, fresh.id());
        }
        return known;
    }

    /** The number will belong to another window some day. */
    public void closed(int id) {
        HostView known = view;
        if (known != null && known.id() == id) {
            known.over();
            view = null;
            Internals.windowChanged(this, 0);
        }
    }

    /** The inventory is held until the window holds it, because the core frees what nobody holds. */
    @Override
    public InventoryView openInventory(Inventory inventory) {
        replaceWindow();
        try {
            return isGone() || !Live.inventories().open(this, inventory) ? null : getOpenInventory();
        } finally {
            Reference.reachabilityFence(inventory);
        }
    }

    @Override
    public void openInventory(InventoryView view) {
        if (!(view instanceof HostView made) || !made.isPlanned()) {
            openInventory(view.getTopInventory());
            return;
        }
        if (made.getPlayer() != this) {
            throw new IllegalArgumentException("the window belongs to " + made.getPlayer().getName());
        }
        replaceWindow();
        HostView before = planned;
        planned = made;
        try {
            made.getTopInventory();
            if (!isGone() && made.show()) {
                view(HostView.CURRENT);
            }
        } catch (OpException e) {
            if (e.code != Err.STATE) {
                Live.requireRefusal(e);
            }
        } finally {
            planned = before;
        }
    }

    @Override
    public InventoryView openMerchant(Merchant merchant, boolean force) {
        try {
            return isGone() ? null : Merchants.open(this, merchant);
        } catch (OpException e) {
            Live.requireRefusal(e);
            return null;
        }
    }

    @Override
    @SuppressWarnings("deprecation")
    public boolean setWindowProperty(InventoryView.Property property, int value) {
        return getOpenInventory().setProperty(property, value);
    }

    @Override
    public boolean isHandRaised() {
        return hasActiveItem();
    }

    /** What a click on such a block opens. Unless it is forced, the block has to be there. */
    private InventoryView open(MenuType menu, Location at, boolean force, Material... blocks) {
        Location place = at == null ? getLocation() : at;
        if (isGone() || !force && !List.of(blocks).contains(place.getBlock().getType())) {
            return null;
        }
        replaceWindow();
        try {
            int view = Live.core().viewOpenBlock(getEntityId(), Registries.MENUS.of(menu), Places.toWire(place));
            return view < 0 ? null : getOpenInventory();
        } catch (OpException e) {
            if (e.code != Err.STATE) {
                Live.requireRefusal(e);
            }
            return null;
        }
    }

    @Override
    public InventoryView openWorkbench(Location at, boolean force) {
        return open(MenuType.CRAFTING, at, force, Material.CRAFTING_TABLE);
    }

    @Override
    public InventoryView openEnchanting(Location at, boolean force) {
        return open(MenuType.ENCHANTMENT, at, force, Material.ENCHANTING_TABLE);
    }

    @Override
    public InventoryView openAnvil(Location at, boolean force) {
        return open(MenuType.ANVIL, at, force, Material.ANVIL, Material.CHIPPED_ANVIL, Material.DAMAGED_ANVIL);
    }

    @Override
    public InventoryView openCartographyTable(Location at, boolean force) {
        return open(MenuType.CARTOGRAPHY_TABLE, at, force, Material.CARTOGRAPHY_TABLE);
    }

    @Override
    public InventoryView openGrindstone(Location at, boolean force) {
        return open(MenuType.GRINDSTONE, at, force, Material.GRINDSTONE);
    }

    @Override
    public InventoryView openLoom(Location at, boolean force) {
        return open(MenuType.LOOM, at, force, Material.LOOM);
    }

    @Override
    public InventoryView openSmithingTable(Location at, boolean force) {
        return open(MenuType.SMITHING, at, force, Material.SMITHING_TABLE);
    }

    @Override
    public InventoryView openStonecutter(Location at, boolean force) {
        return open(MenuType.STONECUTTER, at, force, Material.STONECUTTER);
    }

    @Override
    public void closeInventory(InventoryCloseEvent.Reason reason) {
        PluginWindow shown = window;
        if (shown != null) {
            shown.close(reason, true);
            return;
        }
        change(core -> core.viewClose(getEntityId(), reason.name()));
        Lent.changed(); // what was on the cursor goes back
    }

    @Override
    public ItemStack getItemOnCursor() {
        if (window != null) {
            return window.cursor();
        }
        return handles().of(OWN_STACK, cursor(), this::cursor, this::setItemOnCursor);
    }

    private HostStack cursor() {
        gopher.gen.Item stored = ask(Live.core()::viewCursor);
        return stored == null ? Stacks.empty() : Stacks.fromWire(stored);
    }

    @Override
    public void setItemOnCursor(ItemStack item) {
        if (window != null) {
            window.cursor(item);
            return;
        }
        change(core -> core.viewSetCursor(getEntityId(), Stacks.toWire(item)));
    }

    @Override
    @SuppressWarnings("deprecation")
    public ItemStack getItemInHand() {
        return getInventory().getItemInMainHand();
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setItemInHand(ItemStack item) {
        getInventory().setItemInMainHand(item);
    }

    /** With what the player holds, as if he had hit the entity himself. */
    @Override
    public void attack(Entity target) {
        change(core -> core.playerHit(getEntityId(), Entities.idOf(target)));
    }

    @Override
    public boolean dropItem(boolean all) {
        ItemStack held = getInventory().getItemInMainHand();
        return dropItem(EquipmentSlot.HAND, all ? held.getAmount() : 1, true, null) != null;
    }

    @Override
    public Item dropItem(int slot, int amount, boolean thrown, Consumer<Item> change) {
        return drop(getInventory().getItem(slot), amount, thrown, change);
    }

    @Override
    public Item dropItem(EquipmentSlot slot, int amount, boolean thrown, Consumer<Item> change) {
        return drop(getInventory().getItem(slot), amount, thrown, change);
    }

    private Item drop(ItemStack from, int amount, boolean thrown, Consumer<Item> change) {
        if (from == null || from.isEmpty() || amount <= 0) {
            return null;
        }
        ItemStack part = from.clone();
        part.setAmount(Math.min(amount, from.getAmount()));
        from.setAmount(from.getAmount() - part.getAmount());
        return dropItem(part, thrown, change);
    }

    @Override
    public Item dropItem(ItemStack item, boolean thrown, Consumer<Item> change) {
        if (item == null || item.isEmpty()) {
            return null;
        }
        Location eyes = getEyeLocation().subtract(0, 0.3, 0);
        return Spawner.drop(eyes, item, false, dropped -> {
            dropped.setThrower(getUniqueId());
            dropped.setPickupDelay(40);
            dropped.setVelocity(eyes.getDirection().multiply(0.3));
            if (change != null) {
                change.accept(dropped);
            }
        });
    }

    // ---- recipe book ----

    private int learn(Collection<NamespacedKey> recipes, boolean on) {
        List<String> names = recipes.stream().map(NamespacedKey::toString).toList();
        Integer changed = ask(id -> Live.core().playerLearn(id, names, on));
        return changed == null ? 0 : changed;
    }

    @Override
    public boolean discoverRecipe(NamespacedKey recipe) {
        return learn(List.of(recipe), true) != 0;
    }

    @Override
    public int discoverRecipes(Collection<NamespacedKey> recipes) {
        return learn(recipes, true);
    }

    @Override
    public boolean undiscoverRecipe(NamespacedKey recipe) {
        return learn(List.of(recipe), false) != 0;
    }

    @Override
    public int undiscoverRecipes(Collection<NamespacedKey> recipes) {
        return learn(recipes, false);
    }

    @Override
    public boolean hasDiscoveredRecipe(NamespacedKey recipe) {
        return Boolean.TRUE.equals(ask(id -> Live.core().playerKnows(id, recipe.toString())));
    }

    @Override
    public Set<NamespacedKey> getDiscoveredRecipes() {
        List<String> names = ask(Live.core()::playerRecipes);
        Set<NamespacedKey> recipes = new LinkedHashSet<>();
        if (names != null) {
            names.forEach(name -> recipes.add(NamespacedKey.fromString(name)));
        }
        return Collections.unmodifiableSet(recipes);
    }

    // ---- pauses between uses ----

    /** Items of one group wait together. Without a group of their own that is all items of the type. */
    private static Key groupOf(ItemStack item) {
        Key group = item.getItemMeta() instanceof ItemMeta meta && meta.hasUseCooldown()
                ? meta.getUseCooldown().getCooldownGroup() : null;
        return group == null ? item.getType().getKey() : group;
    }

    @Override
    public int getCooldown(Key group) {
        return integer("cooldown:" + group.asString(), 0);
    }

    @Override
    public void setCooldown(Key group, int ticks) {
        if (ticks < 0) {
            throw new IllegalArgumentException("an item cannot wait for " + ticks + " ticks");
        }
        field("cooldown:" + group.asString(), ticks);
    }

    @Override
    public int getCooldown(Material material) {
        return getCooldown(material.getKey());
    }

    @Override
    public boolean hasCooldown(Material material) {
        return getCooldown(material) > 0;
    }

    @Override
    public int getCooldown(ItemStack item) {
        return getCooldown(groupOf(item));
    }

    @Override
    public void setCooldown(ItemStack item, int ticks) {
        setCooldown(groupOf(item), ticks);
    }

    @Override
    public boolean hasCooldown(ItemStack item) {
        return getCooldown(item) > 0;
    }

    // ---- mode, hunger and sleep ----

    @Override
    @SuppressWarnings("deprecation")
    public GameMode getGameMode() {
        return GameMode.getByValue(integer(Num.MODE));
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setGameMode(GameMode mode) {
        changeShown(core -> core.playerSetMode(getEntityId(), mode.getValue()));
    }

    @Override
    public int getFoodLevel() {
        return integer(Num.FOOD);
    }

    @Override
    public void setFoodLevel(int level) {
        number(Num.FOOD, level);
    }

    @Override
    public float getSaturation() {
        return (float) number(Num.SATURATION);
    }

    @Override
    public void setSaturation(float saturation) {
        number(Num.SATURATION, saturation);
    }

    @Override
    public float getExhaustion() {
        return (float) number(Num.EXHAUSTION);
    }

    @Override
    public void setExhaustion(float exhaustion) {
        number(Num.EXHAUSTION, exhaustion);
    }

    @Override
    public int getSleepTicks() {
        return integer(Num.SLEPTFOR);
    }

    @Override
    public double getEyeHeight(boolean ignorePose) {
        return ignorePose ? EYES : getEyeHeight();
    }

    @Override
    public boolean isDeeplySleeping() {
        return isSleeping() && getSleepTicks() >= LONG_SLEEP;
    }

    /** Forced, a bed is all that it takes. Else the game decides as if the player had clicked on it. */
    @Override
    public boolean sleep(Location at, boolean force) {
        return getWorld().equals(at.getWorld()) && did("lie", Compound.builder()
                .put("pos", new int[] {at.getBlockX(), at.getBlockY(), at.getBlockZ()}).put("forced", Nbt.flag(force)).build());
    }

    @Override
    public void wakeup(boolean setSpawn) {
        if (!did("wake", Compound.EMPTY)) {
            throw new IllegalStateException(getName() + " does not sleep");
        }
    }

    @Override
    public Location getBedLocation() {
        if (!isSleeping()) {
            throw new IllegalStateException(getName() + " does not sleep");
        }
        return getLocation().getBlock().getLocation();
    }

    @Override
    public Location getPotentialRespawnLocation() {
        return respawnPlace(false);
    }

    /** The block of the bed or anchor, or where the player would stand beside it. */
    final Location respawnPlace(boolean stands) {
        Loc place = ask(id -> Live.core().playerRespawnAt(id, stands));
        return place == null ? null : Places.toJava(place);
    }

    @Override
    public boolean isBlocking() {
        return flag(Flag.BLOCKING);
    }

    @Override
    public float getAttackCooldown() {
        return (float) number(Num.ATTACKCOOLDOWN);
    }

    @Override
    public int getExpToLevel() {
        return Levels.toNext(integer(Num.LEVEL));
    }

    @Override
    public void setHurtDirection(float direction) {
        field("hurtDirection", direction);
    }

    @Override
    public Entity getShoulderEntityLeft() {
        return onShoulder("leftShoulder");
    }

    @Override
    public Entity getShoulderEntityRight() {
        return onShoulder("rightShoulder");
    }

    @Override
    public void setShoulderEntityLeft(Entity entity) {
        perch("leftShoulder", entity);
    }

    @Override
    public void setShoulderEntityRight(Entity entity) {
        perch("rightShoulder", entity);
    }

    @Override
    public Entity releaseLeftShoulderEntity() {
        return freeShoulder(0);
    }

    @Override
    public Entity releaseRightShoulderEntity() {
        return freeShoulder(1);
    }

    /** What sits there is in no world, so each call makes another one that looks the same. */
    private Entity onShoulder(String shoulder) {
        if (!(field(shoulder) instanceof Compound saved) || !(saved.get("id") instanceof String name)) {
            return null;
        }
        NamespacedKey key = NamespacedKey.fromString(name);
        EntityType type = key == null ? null : Registry.ENTITY_TYPE.get(key);
        return type == null ? null : Spawner.make(getLocation(), type, saved.without("UUID"));
    }

    private void perch(String shoulder, Entity entity) {
        field(shoulder, entity == null ? Compound.EMPTY : Snapshots.saved(entity));
        if (entity != null) {
            entity.remove();
        }
    }

    private Entity freeShoulder(int side) {
        return order("freeShoulder", side) instanceof Number id ? Live.entities().byId(id.intValue()) : null;
    }

    boolean isHimself(Entity entity) {
        return entity instanceof Player && Entities.idOf(entity) == getEntityId();
    }
}
