package gopher.live.entity;

import org.bukkit.inventory.EntityEquipment;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;

/** The named accessors shared by creature equipment and player inventories. */
public interface EquipmentSlots extends EntityEquipment {
    @Override
    default void setItemInMainHand(ItemStack item, boolean silent) {
        setItem(EquipmentSlot.HAND, item, silent);
    }

    @Override
    default void setItemInOffHand(ItemStack item, boolean silent) {
        setItem(EquipmentSlot.OFF_HAND, item, silent);
    }

    @Override
    default void setHelmet(ItemStack item, boolean silent) {
        setItem(EquipmentSlot.HEAD, item, silent);
    }

    @Override
    default void setChestplate(ItemStack item, boolean silent) {
        setItem(EquipmentSlot.CHEST, item, silent);
    }

    @Override
    default void setLeggings(ItemStack item, boolean silent) {
        setItem(EquipmentSlot.LEGS, item, silent);
    }

    @Override
    default void setBoots(ItemStack item, boolean silent) {
        setItem(EquipmentSlot.FEET, item, silent);
    }

    @Override
    default float getItemInMainHandDropChance() {
        return getDropChance(EquipmentSlot.HAND);
    }

    @Override
    default void setItemInMainHandDropChance(float chance) {
        setDropChance(EquipmentSlot.HAND, chance);
    }

    @Override
    @SuppressWarnings("deprecation")
    default float getItemInHandDropChance() {
        return getItemInMainHandDropChance();
    }

    @Override
    @SuppressWarnings("deprecation")
    default void setItemInHandDropChance(float chance) {
        setItemInMainHandDropChance(chance);
    }

    @Override
    default float getItemInOffHandDropChance() {
        return getDropChance(EquipmentSlot.OFF_HAND);
    }

    @Override
    default void setItemInOffHandDropChance(float chance) {
        setDropChance(EquipmentSlot.OFF_HAND, chance);
    }

    @Override
    default float getHelmetDropChance() {
        return getDropChance(EquipmentSlot.HEAD);
    }

    @Override
    default void setHelmetDropChance(float chance) {
        setDropChance(EquipmentSlot.HEAD, chance);
    }

    @Override
    default float getChestplateDropChance() {
        return getDropChance(EquipmentSlot.CHEST);
    }

    @Override
    default void setChestplateDropChance(float chance) {
        setDropChance(EquipmentSlot.CHEST, chance);
    }

    @Override
    default float getLeggingsDropChance() {
        return getDropChance(EquipmentSlot.LEGS);
    }

    @Override
    default void setLeggingsDropChance(float chance) {
        setDropChance(EquipmentSlot.LEGS, chance);
    }

    @Override
    default float getBootsDropChance() {
        return getDropChance(EquipmentSlot.FEET);
    }

    @Override
    default void setBootsDropChance(float chance) {
        setDropChance(EquipmentSlot.FEET, chance);
    }
}
