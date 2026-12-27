package gopher.live.entity;

import gopher.gen.Item;
import gopher.gen.OpException;
import gopher.live.Live;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import gopher.value.item.Stacks;
import java.util.List;
import org.bukkit.entity.Entity;
import org.bukkit.inventory.EntityEquipment;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;

/** What a creature wears and holds. */
public abstract class HostEquipment implements EntityEquipment {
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
        if (!holder.isGone()) {
            try {
                List<Item> worn = Live.core().entityEquip(holder.getEntityId());
                return slot.ordinal() < worn.size()
                        ? Stacks.mirror(worn.get(slot.ordinal()), stack -> setItem(slot, stack)) : Stacks.empty();
            } catch (OpException e) {
                Live.requireGone(e);
            }
        }
        return Stacks.empty();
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
    public void setItemInMainHand(ItemStack item, boolean silent) {
        setItem(EquipmentSlot.HAND, item, silent);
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
    public void setItemInOffHand(ItemStack item, boolean silent) {
        setItem(EquipmentSlot.OFF_HAND, item, silent);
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
    public void setHelmet(ItemStack item, boolean silent) {
        setItem(EquipmentSlot.HEAD, item, silent);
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
    public void setChestplate(ItemStack item, boolean silent) {
        setItem(EquipmentSlot.CHEST, item, silent);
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
    public void setLeggings(ItemStack item, boolean silent) {
        setItem(EquipmentSlot.LEGS, item, silent);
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
    public void setBoots(ItemStack item, boolean silent) {
        setItem(EquipmentSlot.FEET, item, silent);
    }

    @Override
    public ItemStack[] getArmorContents() {
        ItemStack[] armor = new ItemStack[ARMOR.length];
        for (int i = 0; i < armor.length; i++) {
            armor[i] = getItem(ARMOR[i]);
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
        return holder.field("drop_chances:" + slot.ordinal()) instanceof Number chance ? chance.floatValue() : 0;
    }

    @Override
    public void setDropChance(EquipmentSlot slot, float chance) {
        Item worn = Stacks.toWire(getItem(slot));
        holder.change(core -> core.entitySetEquip(holder.getEntityId(), slot.ordinal(), worn, chance));
    }

    @Override
    public float getItemInMainHandDropChance() {
        return getDropChance(EquipmentSlot.HAND);
    }

    @Override
    public void setItemInMainHandDropChance(float chance) {
        setDropChance(EquipmentSlot.HAND, chance);
    }

    @Override
    @SuppressWarnings("deprecation")
    public float getItemInHandDropChance() {
        return getItemInMainHandDropChance();
    }

    @Override
    @SuppressWarnings("deprecation")
    public void setItemInHandDropChance(float chance) {
        setItemInMainHandDropChance(chance);
    }

    @Override
    public float getItemInOffHandDropChance() {
        return getDropChance(EquipmentSlot.OFF_HAND);
    }

    @Override
    public void setItemInOffHandDropChance(float chance) {
        setDropChance(EquipmentSlot.OFF_HAND, chance);
    }

    @Override
    public float getHelmetDropChance() {
        return getDropChance(EquipmentSlot.HEAD);
    }

    @Override
    public void setHelmetDropChance(float chance) {
        setDropChance(EquipmentSlot.HEAD, chance);
    }

    @Override
    public float getChestplateDropChance() {
        return getDropChance(EquipmentSlot.CHEST);
    }

    @Override
    public void setChestplateDropChance(float chance) {
        setDropChance(EquipmentSlot.CHEST, chance);
    }

    @Override
    public float getLeggingsDropChance() {
        return getDropChance(EquipmentSlot.LEGS);
    }

    @Override
    public void setLeggingsDropChance(float chance) {
        setDropChance(EquipmentSlot.LEGS, chance);
    }

    @Override
    public float getBootsDropChance() {
        return getDropChance(EquipmentSlot.FEET);
    }

    @Override
    public void setBootsDropChance(float chance) {
        setDropChance(EquipmentSlot.FEET, chance);
    }
}
