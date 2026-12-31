package gopher.live.entity;

import gopher.gen.Item;
import gopher.live.Live;
import gopher.live.inventory.Mirrors;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import java.util.List;
import org.bukkit.entity.Entity;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;

/** What a creature wears and holds. */
public abstract class HostEquipment implements EquipmentSlots {
    static final String CLASS = "org.bukkit.craftbukkit.inventory.CraftEntityEquipment";
    /** In the order of the bridge. */
    private static final EquipmentSlot[] SLOTS = EquipmentSlot.values();
    /** The chance stays as it is. */
    private static final float SAME_CHANCE = -1;
    private static final EquipmentSlot[] ARMOR =
            {EquipmentSlot.FEET, EquipmentSlot.LEGS, EquipmentSlot.CHEST, EquipmentSlot.HEAD};

    private HostEntity holder;

    public static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(CLASS).extending(HostEquipment.class.getName()));
    }

    HostEquipment of(HostEntity holder) {
        this.holder = holder;
        return this;
    }

    @Override
    public Entity getHolder() {
        return holder;
    }

    /** Changes of the stack reach the holder, as plugins expect. */
    @Override
    public ItemStack getItem(EquipmentSlot slot) {
        return lent(slot, holder.ask(Live.core()::entityEquip));
    }

    private ItemStack lent(EquipmentSlot slot, List<Item> worn) {
        return holder.handles().of(slot.ordinal(), in(slot, worn), () -> in(slot, holder.ask(Live.core()::entityEquip)),
                stack -> setItem(slot, stack));
    }

    private static HostStack in(EquipmentSlot slot, List<Item> worn) {
        return worn != null && slot.ordinal() < worn.size()
                ? Stacks.fromWire(worn.get(slot.ordinal())) : Stacks.empty();
    }

    @Override
    public void setItem(EquipmentSlot slot, ItemStack item) {
        setItem(slot, item, false);
    }

    @Override
    public void setItem(EquipmentSlot slot, ItemStack item, boolean silent) {
        Item stored = Stacks.toWire(item);
        holder.change(core -> core.entitySetEquip(holder.getEntityId(), slot.ordinal(), stored, SAME_CHANCE));
    }

    @Override
    public ItemStack getItemInMainHand() {
        return getItem(EquipmentSlot.HAND);
    }

    @Override
    public void setItemInMainHand(ItemStack item) {
        setItem(EquipmentSlot.HAND, item);
    }

    @Override
    public ItemStack getItemInOffHand() {
        return getItem(EquipmentSlot.OFF_HAND);
    }

    @Override
    public void setItemInOffHand(ItemStack item) {
        setItem(EquipmentSlot.OFF_HAND, item);
    }

    @Override
    @SuppressWarnings("deprecation")
    public ItemStack getItemInHand() {
        return getItemInMainHand();
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setItemInHand(ItemStack item) {
        setItemInMainHand(item);
    }

    @Override
    public ItemStack getHelmet() {
        return getItem(EquipmentSlot.HEAD);
    }

    @Override
    public void setHelmet(ItemStack item) {
        setItem(EquipmentSlot.HEAD, item);
    }

    @Override
    public ItemStack getChestplate() {
        return getItem(EquipmentSlot.CHEST);
    }

    @Override
    public void setChestplate(ItemStack item) {
        setItem(EquipmentSlot.CHEST, item);
    }

    @Override
    public ItemStack getLeggings() {
        return getItem(EquipmentSlot.LEGS);
    }

    @Override
    public void setLeggings(ItemStack item) {
        setItem(EquipmentSlot.LEGS, item);
    }

    @Override
    public ItemStack getBoots() {
        return getItem(EquipmentSlot.FEET);
    }

    @Override
    public void setBoots(ItemStack item) {
        setItem(EquipmentSlot.FEET, item);
    }

    @Override
    public ItemStack[] getArmorContents() {
        ItemStack[] armor = new ItemStack[ARMOR.length];
        List<Item> worn = holder.ask(Live.core()::entityEquip);
        for (int i = 0; i < armor.length; i++) {
            armor[i] = lent(ARMOR[i], worn);
        }
        return armor;
    }

    @Override
    public void setArmorContents(ItemStack[] items) {
        for (int i = 0; i < ARMOR.length; i++) {
            setItem(ARMOR[i], i < items.length ? items[i] : null);
        }
    }

    @Override
    public void clear() {
        for (EquipmentSlot slot : SLOTS) {
            setItem(slot, null);
        }
    }

    @Override
    public float getDropChance(EquipmentSlot slot) {
        return (float) holder.decimal("drop_chances:" + slot.ordinal(), 0);
    }

    @Override
    public void setDropChance(EquipmentSlot slot, float chance) {
        Item worn = Stacks.toWire(getItem(slot));
        holder.change(core -> core.entitySetEquip(holder.getEntityId(), slot.ordinal(), worn, chance));
    }
}
