package gopher.value.item;

import gopher.value.Values;
import gopher.value.component.ComponentShapes;
import gopher.value.data.DataComponents;
import gopher.value.meta.Metas;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.persistent.DataContainer;
import gopher.value.storage.StackStorage;
import io.papermc.paper.datacomponent.DataComponentType;
import io.papermc.paper.inventory.tooltip.TooltipContext;
import io.papermc.paper.persistence.PersistentDataContainerView;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;
import java.util.function.Consumer;
import java.util.function.Predicate;
import net.kyori.adventure.text.Component;
import org.bukkit.Material;
import org.bukkit.configuration.serialization.DelegateDeserialization;
import org.bukkit.craftbukkit.inventory.CraftItemStack;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.persistence.PersistentDataContainer;

/**
 * The stack behind every stack of the API. It overrides whatever the API class forwards, because a method that is
 * missing here would call itself. Components are immutable and shared, so copies are cheap.
 */
@DelegateDeserialization(ItemStack.class)
public final class HostStack extends CraftItemStack {
    private static final String ENCHANTMENTS = "minecraft:enchantments";
    private static final String DAMAGE = "minecraft:damage";

    // Views of a slot share its content and official handle. A clone owns its data.
    private HostStack data;
    private ItemKind kind;
    private int count;
    private Compound patch;
    private Consumer<HostStack> onChange;
    private Twin twin;
    // A copy of a depleted handle represents the fixed empty stack of the server.
    private boolean fixedEmpty;

    /** Holds the same stack in another form. Whoever has that form may change it at any time. */
    public interface Twin {
        /** Brings changes of the other form here. */
        void pull(HostStack stack);

        /** Brings changes from here to the other form. */
        void push(HostStack stack);

        /** The new type will be visible when the stack gets a positive count. */
        default void pushEmptyType(HostStack stack) {
            push(stack);
        }

        /** The type and components are unchanged and both amounts are positive. */
        default void pushCount(HostStack stack, int count) {
            push(stack);
        }
    }

    HostStack(ItemKind kind, int count, Compound patch) {
        data = this;
        this.kind = kind;
        this.count = count;
        this.patch = patch;
    }

    private HostStack(HostStack source) {
        data = source.data;
    }

    /** A distinct wrapper around the same live item. */
    public HostStack view() {
        return new HostStack(this);
    }

    void onChange(Consumer<HostStack> onChange) {
        data.onChange = onChange;
    }

    /** Whether it stands for a place in the core, which hears of every change. */
    public boolean isMirror() {
        return data.onChange != null;
    }

    /** The other form of this stack, or null. */
    public Twin twin() {
        return data.twin;
    }

    public void twin(Twin twin) {
        data.twin = twin;
    }

    /** Takes over what the other form has become. */
    public void replace(ItemKind kind, int count, Compound patch) {
        data.kind = kind;
        data.count = count;
        data.patch = patch;
        report();
    }

    private void pull() {
        if (data.twin != null) {
            data.twin.pull(data);
        }
    }

    private void changed() {
        if (data.twin != null) {
            data.twin.push(data);
        }
        report();
    }

    private void report() {
        if (data.onChange != null) {
            data.onChange.accept(data);
        }
    }

    public ItemKind kind() {
        pull();
        return data.kind;
    }

    /** The components that differ from those of the item type. */
    public Compound patch() {
        pull();
        return data.patch;
    }

    /** The same without components that are never saved. */
    public Compound storedPatch() {
        Compound stored = patch();
        for (String name : stored.entries().keySet()) {
            if (ComponentShapes.isTransient(name)) {
                stored = stored.without(name);
            }
        }
        return stored;
    }

    /** Replaces all components. The values must be normalised. */
    public void patch(Compound replacement) {
        data.patch = kind().withoutDefaults(replacement);
        changed();
    }

    /** The disk form of a component, or null. */
    public Object component(String name) {
        Compound patch = patch();
        Object own = patch.get(name);
        if (own != null) {
            return own;
        }
        boolean removed = !patch.isEmpty() && patch.has(ComponentShapes.REMOVED + name);
        return removed ? null : data.kind.defaults().get(name);
    }

    /** Sets the normalised value of a component. */
    public void component(String name, Object value) {
        Compound rest = patch().without(ComponentShapes.REMOVED + name);
        data.patch = Nbt.equal(value, kind().defaults().get(name)) ? rest.without(name) : rest.with(name, value);
        changed();
    }

    private void removeComponent(String name) {
        Compound rest = patch().without(name);
        data.patch = kind().defaults().has(name) ? rest.with(ComponentShapes.REMOVED + name, Compound.EMPTY) : rest;
        changed();
    }

    @Override
    public boolean isEmpty() {
        pull();
        return amount() == 0;
    }

    private int amount() {
        return data.count <= 0 || data.kind.isAir() ? 0 : data.count;
    }

    @Override
    public Material getType() {
        return isEmpty() ? Material.AIR : data.kind.material();
    }

    @Override
    public void setType(Material type) {
        ItemKind wanted = Values.current().items().of(type);
        if (wanted == null) {
            throw new IllegalArgumentException(type + " is not an item");
        }
        if (data.fixedEmpty) {
            return;
        }
        if (wanted.isAir()) {
            if (!isEmpty()) {
                // Drop this wrapper's handle. The slot and other wrappers keep theirs.
                data = this;
                kind = wanted;
                count = 0;
                patch = Compound.EMPTY;
                onChange = null;
                twin = null;
            }
            return;
        }
        if (isEmpty()) {
            if (data.twin != null || !data.kind.isAir()) {
                // An exhausted item still has a handle. Changing its type resets the components.
                data.kind = wanted;
                data.patch = Compound.EMPTY;
                if (data.twin != null) {
                    data.twin.pushEmptyType(data);
                }
                report();
                return;
            }
            data.count = 1;
        }
        data.kind = wanted;
        data.patch = wanted.withoutDefaults(data.patch);
        changed();
    }

    @Override
    public ItemStack withType(Material type) {
        HostStack copy = clone();
        if (copy.isEmpty()) {
            return Stacks.empty();
        }
        copy.setType(type);
        return copy;
    }

    @Override
    public int getAmount() {
        pull();
        return amount();
    }

    @Override
    public void setAmount(int amount) {
        if (data.fixedEmpty) {
            return;
        }
        pull();
        int before = data.count;
        data.count = amount;
        if (data.twin != null && before > 0 && amount > 0 && !data.kind.isAir()) {
            data.twin.pushCount(data, amount);
            report();
        } else {
            changed();
        }
    }

    @Override
    public int getMaxStackSize() {
        return component("minecraft:max_stack_size") instanceof Number size ? size.intValue() : kind().maxStackSize();
    }

    @Override
    public short getDurability() {
        return component(DAMAGE) instanceof Number damage ? damage.shortValue() : 0;
    }

    @Override
    public void setDurability(short durability) {
        if (component("minecraft:max_damage") instanceof Number largest) {
            component(DAMAGE, Math.clamp(durability, 0, largest.intValue()));
        }
    }

    @Override
    public boolean isSimilar(ItemStack stack) {
        if (stack == null) {
            return false;
        }
        HostStack other = Stacks.unwrap(stack);
        boolean empty = isEmpty();
        if (data == other.data) {
            return true;
        }
        if (other.isEmpty()) {
            return empty;
        }
        return !empty && data.kind == other.data.kind && data.patch.equals(other.data.patch);
    }

    @Override
    public boolean equals(Object other) {
        if (!(other instanceof ItemStack stack) || !isSimilar(stack)) {
            return false;
        }
        // The comparison has pulled both stacks. Keep a plugin's own amount getter.
        return amount() == (stack instanceof HostStack host ? host.amount() : stack.getAmount());
    }

    @Override
    public int hashCode() {
        return isEmpty() ? 0 : 31 * (31 * data.kind.id() + data.count) + data.patch.hashCode();
    }

    @Override
    public HostStack clone() {
        pull();
        if (amount() == 0) {
            HostStack copy = Stacks.empty();
            copy.fixedEmpty = data.fixedEmpty || data.twin != null || !data.kind.isAir();
            return copy;
        }
        return new HostStack(data.kind, data.count, data.patch);
    }

    @Override
    public boolean hasItemMeta() {
        return !isEmpty() && !data.patch.isEmpty();
    }

    @Override
    public ItemMeta getItemMeta() {
        return isEmpty() ? null : Metas.of(data.kind, data.patch);
    }

    @Override
    public boolean setItemMeta(ItemMeta meta) {
        if (isEmpty() || meta != null && !Metas.fits(meta, kind())) {
            return false;
        }
        patch(meta == null ? Compound.EMPTY : Metas.patchFor(kind(), meta));
        return true;
    }

    @Override
    public Map<String, Object> serialize() {
        return StackStorage.toMap(this);
    }

    @Override
    public byte[] serializeAsBytes() {
        return StackStorage.toBytes(this);
    }

    @Override
    public PersistentDataContainerView getPersistentDataContainer() {
        return DataContainer.of(Metas.pluginData(patch()));
    }

    @Override
    public boolean editPersistentDataContainer(Consumer<PersistentDataContainer> editor) {
        if (isEmpty()) {
            return false;
        }
        DataContainer container = DataContainer.of(Metas.pluginData(patch()));
        editor.accept(container);
        patch(Metas.withPluginData(patch(), container.toNbt()));
        return true;
    }

    private Compound enchantments() {
        return component(ENCHANTMENTS) instanceof Compound levels ? levels : Compound.EMPTY;
    }

    @Override
    public boolean containsEnchantment(Enchantment enchantment) {
        return getEnchantmentLevel(enchantment) > 0;
    }

    @Override
    public int getEnchantmentLevel(Enchantment enchantment) {
        return Enchantments.level(enchantments(), enchantment);
    }

    @Override
    public Map<Enchantment, Integer> getEnchantments() {
        return Enchantments.toJava(enchantments());
    }

    @Override
    public void addUnsafeEnchantment(Enchantment enchantment, int level) {
        if (!isEmpty()) {
            component(ENCHANTMENTS, Enchantments.with(enchantments(), enchantment, level));
        }
    }

    @Override
    public int removeEnchantment(Enchantment enchantment) {
        int level = getEnchantmentLevel(enchantment);
        if (level > 0) {
            component(ENCHANTMENTS, Enchantments.with(enchantments(), enchantment, 0));
        }
        return level;
    }

    @Override
    public void removeEnchantments() {
        component(ENCHANTMENTS, Compound.EMPTY);
    }

    @Override
    public String translationKey() {
        return StackTexts.translationKey(this);
    }

    @Override
    @SuppressWarnings("deprecation")
    public String getTranslationKey() {
        return translationKey();
    }

    @Override
    public Component effectiveName() {
        return StackTexts.effectiveName(this);
    }

    @Override
    public List<Component> computeTooltipLines(TooltipContext context, Player player) {
        return StackTexts.tooltip(this);
    }

    @Override
    public int getMaxItemUseDuration(LivingEntity user) {
        return ItemUse.duration(this);
    }

    @Override
    public boolean isRepairableBy(ItemStack material) {
        return ItemUse.isRepairableBy(this, material);
    }

    @Override
    public boolean canRepair(ItemStack damaged) {
        return ItemUse.isRepairableBy(Stacks.unwrap(damaged), this);
    }

    @Override
    @SuppressWarnings("unchecked")
    public <T> T getData(DataComponentType.Valued<T> type) {
        String name = DataComponents.name(type);
        Object stored = component(name);
        return stored == null ? null : (T) DataComponents.toJava(name, stored);
    }

    @Override
    public boolean hasData(DataComponentType type) {
        return component(DataComponents.name(type)) != null;
    }

    @Override
    public Set<DataComponentType> getDataTypes() {
        return DataComponents.types(kind().defaults(), patch());
    }

    @Override
    public <T> void setData(DataComponentType.Valued<T> type, T value) {
        String name = DataComponents.name(type);
        component(name, DataComponents.toStored(name, value));
    }

    @Override
    public void setData(DataComponentType.NonValued type) {
        component(DataComponents.name(type), Compound.EMPTY);
    }

    @Override
    public void unsetData(DataComponentType type) {
        removeComponent(DataComponents.name(type));
    }

    @Override
    public void resetData(DataComponentType type) {
        String name = DataComponents.name(type);
        data.patch = patch().without(name).without(ComponentShapes.REMOVED + name);
        changed();
    }

    @Override
    public void copyDataFrom(ItemStack source, Predicate<DataComponentType> filter) {
        HostStack other = Stacks.unwrap(source);
        Set<String> names = new TreeSet<>(other.kind().defaults().entries().keySet());
        other.patch().forEach((name, value) ->
                names.add(name.startsWith(ComponentShapes.REMOVED) ? name.substring(1) : name));
        for (String name : names) {
            if (filter.test(DataComponents.type(name))) {
                Object value = other.component(name);
                if (value == null) {
                    removeComponent(name);
                } else {
                    component(name, value);
                }
            }
        }
    }

    @Override
    public boolean isDataOverridden(DataComponentType type) {
        String name = DataComponents.name(type);
        return patch().has(name) || patch().has(ComponentShapes.REMOVED + name);
    }

    @Override
    public boolean matchesWithoutData(ItemStack stack, Set<DataComponentType> excluded, boolean ignoreCount) {
        HostStack other = Stacks.unwrap(stack);
        if (kind() != other.kind() || !ignoreCount && getAmount() != other.getAmount()) {
            return false;
        }
        return without(excluded).equals(other.without(excluded));
    }

    private Compound without(Set<DataComponentType> types) {
        Compound result = patch();
        for (DataComponentType type : types) {
            String name = DataComponents.name(type);
            result = result.without(name).without(ComponentShapes.REMOVED + name);
        }
        return result;
    }
}
