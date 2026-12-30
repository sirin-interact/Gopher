package gopher.value.meta;

import com.destroystokyo.paper.Namespaced;
import com.google.common.collect.LinkedHashMultimap;
import com.google.common.collect.Multimap;
import gopher.value.Values;
import gopher.value.block.BlockForms;
import gopher.value.component.ComponentShapes;
import gopher.value.data.Elements;
import gopher.value.data.EnumForms;
import gopher.value.data.Forms;
import gopher.value.item.Enchantments;
import gopher.value.item.ItemKind;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.Snbt;
import gopher.value.persistent.DataContainer;
import gopher.value.persistent.ItemTags;
import gopher.value.storage.TooltipParts;
import gopher.value.text.BungeeTexts;
import gopher.value.text.Texts;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.set.RegistryKeySet;
import java.util.ArrayList;
import java.util.Collection;
import java.util.EnumSet;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.function.Predicate;
import java.util.function.UnaryOperator;
import net.kyori.adventure.text.Component;
import net.md_5.bungee.api.chat.BaseComponent;
import org.bukkit.Bukkit;
import org.bukkit.Keyed;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Tag;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.block.data.BlockData;
import org.bukkit.damage.DamageType;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemFlag;
import org.bukkit.inventory.ItemRarity;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.BlockDataMeta;
import org.bukkit.inventory.meta.Damageable;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.Repairable;
import org.bukkit.inventory.meta.components.CustomModelDataComponent;
import org.bukkit.inventory.meta.components.EquippableComponent;
import org.bukkit.inventory.meta.components.FoodComponent;
import org.bukkit.inventory.meta.components.JukeboxPlayableComponent;
import org.bukkit.inventory.meta.components.ToolComponent;
import org.bukkit.inventory.meta.components.UseCooldownComponent;
import org.bukkit.inventory.meta.tags.CustomItemTagContainer;
import org.bukkit.persistence.PersistentDataContainer;

/**
 * Item meta as a view of the components that differ from those of the item type. All kinds of meta share this class,
 * so what one kind does not know survives unchanged.
 */
public abstract class HostMeta implements ItemMeta, Damageable, Repairable, BlockDataMeta {
    private static final String NAMESPACE = "minecraft:";
    private static final String FIRE = "#minecraft:is_fire";
    private static final String TOOLTIP = "tooltip_display";

    private ItemKind kind;
    private Compound patch;
    private DataContainer pluginData;
    private boolean forAnyItem;

    void fill(ItemKind kind, Compound patch) {
        this.kind = kind;
        this.patch = patch;
    }

    /** Files only name the kind of meta, so any item may take over what fits. */
    HostMeta forAnyItem() {
        forAnyItem = true;
        return this;
    }

    boolean fits(ItemKind item) {
        return forAnyItem || kind.metaType().isAssignableFrom(item.metaType());
    }

    ItemKind kind() {
        return kind;
    }

    /** What a plugin has put into a field of this class, once, or null. */
    protected Object leftInField() {
        return null;
    }

    /** All components, with the data that plugins changed in the container. */
    Compound patch() {
        if (leftInField() instanceof Object profile && Metas.profile(profile) instanceof Object stored) {
            set("profile", stored);
        }
        if (pluginData != null) {
            patch = Metas.withPluginData(patch, pluginData.toNbt());
        }
        return patch;
    }

    static ComponentShapes shapes() {
        return Values.current().shapes();
    }

    /** The disk form of a component that this meta sets, or null. */
    Object get(String component) {
        return patch.get(NAMESPACE + component);
    }

    boolean has(String component) {
        return patch.has(NAMESPACE + component);
    }

    /** The compound to change: what is set here, else what the item type has, else nothing. */
    Compound base(String component) {
        Object known = has(component) ? get(component) : kind.defaults().get(NAMESPACE + component);
        return known instanceof Compound compound ? compound : Compound.EMPTY;
    }

    /** Sets a component to a value that still has to be checked. Null leaves it to the item type. */
    void set(String component, Object value) {
        String name = NAMESPACE + component;
        Compound rest = patch().without(ComponentShapes.REMOVED + name);
        patch = value == null ? rest.without(name) : rest.with(name, shapes().shape(name).normalise(value));
        if (component.equals("custom_data")) {
            pluginData = null;
        }
    }

    void edit(String component, UnaryOperator<Compound> change) {
        set(component, change.apply(base(component)));
    }

    /** Changes one field. Null removes it. */
    void setField(String component, String field, Object value) {
        Object stored = value instanceof Boolean flag ? Nbt.flag(flag) : value;
        edit(component, base -> stored == null ? base.without(field) : base.with(field, stored));
    }

    void setFlag(String component, boolean present) {
        set(component, present ? Compound.EMPTY : null);
    }

    private void requirePresent(String component) {
        if (!has(component)) {
            throw new IllegalStateException("this meta has no " + component + ", ask for it before reading it");
        }
    }

    private int requireInt(String component) {
        requirePresent(component);
        return ((Number) get(component)).intValue();
    }

    /** Only the first line, because names and lore have no more. */
    private static Object line(String text) {
        int end = text.indexOf('\n');
        return Texts.toNbt(Texts.fromLegacy(end < 0 ? text : text.substring(0, end)));
    }

    static Object legacy(String text) {
        return Texts.toNbt(Texts.fromPlainLegacy(text));
    }

    /** Bukkit takes empty text as no name at all. */
    private void setLegacyName(String component, String name) {
        set(component, name == null || name.isEmpty() ? null : line(name));
    }

    private String legacyText(String component) {
        return has(component) ? Texts.toLegacy(Texts.fromNbt(get(component))) : "";
    }

    private Component text(String component) {
        return has(component) ? Texts.fromNbt(get(component)) : null;
    }

    private void setText(String component, Component text) {
        set(component, text == null ? null : Texts.toNbt(text));
    }

    private static NamespacedKey key(Object name) {
        return name == null ? null : NamespacedKey.fromString((String) name);
    }

    @Override
    public boolean hasCustomName() {
        return has("custom_name");
    }

    @Override
    public Component customName() {
        return text("custom_name");
    }

    @Override
    public void customName(Component name) {
        setText("custom_name", name);
    }

    @Override
    public String getDisplayName() {
        return legacyText("custom_name");
    }

    @Override
    public void setDisplayName(String name) {
        setLegacyName("custom_name", name);
    }

    @Override
    public BaseComponent[] getDisplayNameComponent() {
        return hasCustomName() ? BungeeTexts.toBungee(customName()) : new BaseComponent[0];
    }

    @Override
    public void setDisplayNameComponent(BaseComponent[] name) {
        customName(name == null ? null : BungeeTexts.fromBungee(name));
    }

    @Override
    public boolean hasItemName() {
        return has("item_name");
    }

    @Override
    public Component itemName() {
        return text("item_name");
    }

    @Override
    public void itemName(Component name) {
        setText("item_name", name);
    }

    @Override
    public String getItemName() {
        return legacyText("item_name");
    }

    @Override
    public void setItemName(String name) {
        setLegacyName("item_name", name);
    }

    /** Items have not had such names since 1.20.5. */
    @Override
    public boolean hasLocalizedName() {
        return false;
    }

    @Override
    public String getLocalizedName() {
        return getDisplayName();
    }

    @Override
    public void setLocalizedName(String name) {}

    @Override
    public boolean hasLore() {
        return has("lore") && !patch.list(NAMESPACE + "lore").isEmpty();
    }

    @Override
    public List<Component> lore() {
        return hasLore() ? Texts.all(patch.list(NAMESPACE + "lore")) : null;
    }

    @Override
    public void lore(List<? extends Component> lore) {
        set("lore", lore == null || lore.isEmpty() ? null : lore.stream().map(Texts::toNbt).toList());
    }

    @Override
    public List<String> getLore() {
        return hasLore() ? new ArrayList<>(lore().stream().map(Texts::toLegacy).toList()) : null;
    }

    @Override
    public void setLore(List<String> lore) {
        set("lore", lore == null || lore.isEmpty() ? null
                : lore.stream().map(line -> line(line == null ? "" : line)).toList());
    }

    @Override
    public List<BaseComponent[]> getLoreComponents() {
        return hasLore() ? new ArrayList<>(lore().stream().map(BungeeTexts::toBungee).toList()) : null;
    }

    @Override
    public void setLoreComponents(List<BaseComponent[]> lore) {
        lore(lore == null ? null : lore.stream().map(BungeeTexts::fromBungee).toList());
    }

    @Override
    public boolean hasCustomModelData() {
        return get("custom_model_data") instanceof Compound data && !data.list("floats").isEmpty();
    }

    @Override
    public int getCustomModelData() {
        if (!hasCustomModelData()) {
            throw new IllegalStateException("this meta has no custom model data, ask for it before reading it");
        }
        return ((Number) base("custom_model_data").list("floats").getFirst()).intValue();
    }

    @Override
    public void setCustomModelData(Integer data) {
        set("custom_model_data", data == null ? null : Compound.of("floats", List.of(data.floatValue())));
    }

    @Override
    public boolean hasCustomModelDataComponent() {
        return has("custom_model_data");
    }

    @Override
    public CustomModelDataComponent getCustomModelDataComponent() {
        return MetaComponents.of(CustomModelDataComponent.class, base("custom_model_data"));
    }

    @Override
    public void setCustomModelDataComponent(CustomModelDataComponent component) {
        set("custom_model_data", MetaComponents.stored(component));
    }

    @Override
    public boolean hasEnchantable() {
        return has("enchantable");
    }

    @Override
    public int getEnchantable() {
        requirePresent("enchantable");
        return base("enchantable").integer("value", 0);
    }

    @Override
    public void setEnchantable(Integer value) {
        set("enchantable", value == null ? null : Compound.of("value", value));
    }

    private Compound enchantments() {
        return get("enchantments") instanceof Compound levels ? levels : Compound.EMPTY;
    }

    @Override
    public boolean hasEnchants() {
        return !enchantments().isEmpty();
    }

    @Override
    public boolean hasEnchant(Enchantment enchantment) {
        return getEnchantLevel(enchantment) > 0;
    }

    @Override
    public int getEnchantLevel(Enchantment enchantment) {
        return Enchantments.level(enchantments(), enchantment);
    }

    @Override
    public Map<Enchantment, Integer> getEnchants() {
        return Enchantments.toJava(enchantments());
    }

    @Override
    public boolean addEnchant(Enchantment enchantment, int level, boolean ignoreLevelRestriction) {
        return addTo("enchantments", enchantment, level, ignoreLevelRestriction);
    }

    /** Returns whether anything changed. */
    boolean addTo(String component, Enchantment enchantment, int level, boolean ignoreLevelRestriction) {
        if (!ignoreLevelRestriction && !Enchantments.allows(enchantment, level)) {
            return false;
        }
        Compound levels = get(component) instanceof Compound known ? known : Compound.EMPTY;
        set(component, Enchantments.with(levels, enchantment, level));
        return Enchantments.level(levels, enchantment) != level;
    }

    @Override
    public boolean removeEnchant(Enchantment enchantment) {
        boolean known = hasEnchant(enchantment);
        if (known) {
            Compound rest = Enchantments.with(enchantments(), enchantment, 0);
            set("enchantments", rest.isEmpty() ? null : rest);
        }
        return known;
    }

    @Override
    public void removeEnchantments() {
        set("enchantments", null);
    }

    @Override
    public boolean hasConflictingEnchant(Enchantment enchantment) {
        return getEnchants().keySet().stream().anyMatch(enchantment::conflictsWith);
    }

    private Set<Object> hidden() {
        return new LinkedHashSet<>(base(TOOLTIP).list("hidden_components"));
    }

    private void hide(Set<Object> components) {
        setField(TOOLTIP, "hidden_components", components.isEmpty() ? null : List.copyOf(components));
        dropUsualTooltip();
    }

    /** Showing everything again leaves no trace, so the stack fits onto untouched ones. */
    private void dropUsualTooltip() {
        Object usual = kind.defaults().get(NAMESPACE + TOOLTIP);
        if (Nbt.equal(get(TOOLTIP), usual == null ? Compound.EMPTY : usual)) {
            set(TOOLTIP, null);
        }
    }

    @Override
    public void addItemFlags(ItemFlag... flags) {
        Set<Object> hidden = hidden();
        for (ItemFlag flag : flags) {
            hidden.addAll(TooltipParts.of(flag));
        }
        hide(hidden);
    }

    @Override
    public void removeItemFlags(ItemFlag... flags) {
        Set<Object> hidden = hidden();
        for (ItemFlag flag : flags) {
            TooltipParts.of(flag).forEach(hidden::remove);
        }
        hide(hidden);
    }

    @Override
    public Set<ItemFlag> getItemFlags() {
        Set<ItemFlag> flags = EnumSet.noneOf(ItemFlag.class);
        Set<Object> hidden = hidden();
        for (ItemFlag flag : ItemFlag.values()) {
            if (hidden.containsAll(TooltipParts.of(flag))) {
                flags.add(flag);
            }
        }
        return flags;
    }

    @Override
    public boolean hasItemFlag(ItemFlag flag) {
        return hidden().containsAll(TooltipParts.of(flag));
    }

    @Override
    public boolean isHideTooltip() {
        return base(TOOLTIP).flag("hide_tooltip", false);
    }

    @Override
    public void setHideTooltip(boolean hide) {
        setField(TOOLTIP, "hide_tooltip", hide);
        dropUsualTooltip();
    }

    @Override
    public boolean hasTooltipStyle() {
        return has("tooltip_style");
    }

    @Override
    public NamespacedKey getTooltipStyle() {
        return key(get("tooltip_style"));
    }

    @Override
    public void setTooltipStyle(NamespacedKey style) {
        set("tooltip_style", style == null ? null : style.toString());
    }

    @Override
    public boolean hasItemModel() {
        return has("item_model");
    }

    @Override
    public NamespacedKey getItemModel() {
        return key(get("item_model"));
    }

    @Override
    public void setItemModel(NamespacedKey model) {
        set("item_model", model == null ? null : model.toString());
    }

    @Override
    public boolean isUnbreakable() {
        return has("unbreakable");
    }

    @Override
    public void setUnbreakable(boolean unbreakable) {
        setFlag("unbreakable", unbreakable);
    }

    @Override
    public boolean hasEnchantmentGlintOverride() {
        return has("enchantment_glint_override");
    }

    @Override
    public Boolean getEnchantmentGlintOverride() {
        return get("enchantment_glint_override") instanceof Number shown ? shown.byteValue() != 0 : null;
    }

    @Override
    public void setEnchantmentGlintOverride(Boolean shown) {
        set("enchantment_glint_override", shown == null ? null : Forms.toStored(shown));
    }

    @Override
    public boolean isGlider() {
        return has("glider");
    }

    @Override
    public void setGlider(boolean glider) {
        setFlag("glider", glider);
    }

    @Override
    public boolean isFireResistant() {
        return FIRE.equals(base("damage_resistant").get("types")) && hasDamageResistant();
    }

    @Override
    public void setFireResistant(boolean resistant) {
        set("damage_resistant", resistant ? Compound.of("types", FIRE) : null);
    }

    @Override
    public boolean hasDamageResistant() {
        return has("damage_resistant");
    }

    @Override
    public Tag<DamageType> getDamageResistant() {
        boolean tagged = hasDamageResistant() && base("damage_resistant").get("types") instanceof String name
                && name.startsWith("#");
        return tagged ? Bukkit.getTag("damage_types",
                key(base("damage_resistant").string("types").substring(1)), DamageType.class) : null;
    }

    @Override
    public void setDamageResistant(Tag<DamageType> tag) {
        set("damage_resistant", tag == null ? null : Compound.of("types", "#" + tag.getKey()));
    }

    @Override
    public RegistryKeySet<DamageType> getDamageResistantTypes() {
        return hasDamageResistant()
                ? Forms.toKeySet(RegistryKey.DAMAGE_TYPE, base("damage_resistant").get("types")) : null;
    }

    @Override
    public void setDamageResistantTypes(RegistryKeySet<DamageType> types) {
        set("damage_resistant", types == null ? null : Compound.of("types", Forms.toStored(types)));
    }

    @Override
    public boolean hasMaxStackSize() {
        return has("max_stack_size");
    }

    @Override
    public int getMaxStackSize() {
        return requireInt("max_stack_size");
    }

    @Override
    public void setMaxStackSize(Integer size) {
        set("max_stack_size", size);
    }

    @Override
    public boolean hasRarity() {
        return has("rarity");
    }

    /** Without an own rarity this is the one of the item type, because ItemStack#getRarity asks here. */
    @Override
    public ItemRarity getRarity() {
        Object rarity = hasRarity() ? get("rarity") : kind.defaults().get("minecraft:rarity");
        return rarity == null ? ItemRarity.COMMON : EnumForms.find(ItemRarity.class, rarity);
    }

    @Override
    public void setRarity(ItemRarity rarity) {
        set("rarity", rarity == null ? null : EnumForms.stored(rarity));
    }

    @Override
    public boolean hasUseRemainder() {
        return has("use_remainder");
    }

    @Override
    public ItemStack getUseRemainder() {
        return hasUseRemainder() ? Stacks.fromTemplate(base("use_remainder")) : null;
    }

    @Override
    public void setUseRemainder(ItemStack remainder) {
        set("use_remainder", remainder == null || remainder.isEmpty() ? null : Stacks.toTemplate(remainder));
    }

    @Override
    public boolean hasUseCooldown() {
        return has("use_cooldown");
    }

    @Override
    public UseCooldownComponent getUseCooldown() {
        return MetaComponents.of(UseCooldownComponent.class, base("use_cooldown"));
    }

    @Override
    public void setUseCooldown(UseCooldownComponent cooldown) {
        set("use_cooldown", MetaComponents.stored(cooldown));
    }

    @Override
    public boolean hasFood() {
        return has("food");
    }

    @Override
    public FoodComponent getFood() {
        return MetaComponents.of(FoodComponent.class, base("food"));
    }

    @Override
    public void setFood(FoodComponent food) {
        set("food", MetaComponents.stored(food));
    }

    @Override
    public boolean hasTool() {
        return has("tool");
    }

    @Override
    public ToolComponent getTool() {
        return MetaComponents.of(ToolComponent.class, base("tool"));
    }

    @Override
    public void setTool(ToolComponent tool) {
        set("tool", MetaComponents.stored(tool));
    }

    @Override
    public boolean hasEquippable() {
        return has("equippable");
    }

    @Override
    public EquippableComponent getEquippable() {
        return MetaComponents.of(EquippableComponent.class, base("equippable"));
    }

    @Override
    public void setEquippable(EquippableComponent equippable) {
        set("equippable", MetaComponents.stored(equippable));
    }

    @Override
    public boolean hasJukeboxPlayable() {
        return has("jukebox_playable");
    }

    @Override
    public JukeboxPlayableComponent getJukeboxPlayable() {
        return hasJukeboxPlayable() ? MetaComponents.jukebox(get("jukebox_playable")) : null;
    }

    @Override
    public void setJukeboxPlayable(JukeboxPlayableComponent playable) {
        set("jukebox_playable", MetaComponents.stored(playable));
    }

    private List<Object> modifiers() {
        return patch.list(NAMESPACE + "attribute_modifiers");
    }

    @Override
    public boolean hasAttributeModifiers() {
        return !modifiers().isEmpty();
    }

    @Override
    public Multimap<Attribute, AttributeModifier> getAttributeModifiers() {
        return hasAttributeModifiers() ? Modifiers.toJava(modifiers()) : null;
    }

    @Override
    public Multimap<Attribute, AttributeModifier> getAttributeModifiers(EquipmentSlot slot) {
        Multimap<Attribute, AttributeModifier> result = LinkedHashMultimap.create();
        Modifiers.toJava(modifiers()).forEach((attribute, modifier) -> {
            if (modifier.getSlotGroup().test(slot)) {
                result.put(attribute, modifier);
            }
        });
        return result;
    }

    @Override
    public Collection<AttributeModifier> getAttributeModifiers(Attribute attribute) {
        Collection<AttributeModifier> modifiers = Modifiers.toJava(modifiers()).get(attribute);
        return modifiers.isEmpty() ? null : List.copyOf(modifiers);
    }

    @Override
    public boolean addAttributeModifier(Attribute attribute, AttributeModifier modifier) {
        List<Object> modifiers = new ArrayList<>(modifiers());
        if (modifiers.stream().anyMatch(known -> Modifiers.isSame(known, attribute, modifier))) {
            throw new IllegalArgumentException("the modifier " + modifier.getKey() + " is already there");
        }
        modifiers.add(Modifiers.stored(attribute, modifier));
        set("attribute_modifiers", modifiers);
        return true;
    }

    /** An empty map also hides the modifiers of the item type. */
    @Override
    public void setAttributeModifiers(Multimap<Attribute, AttributeModifier> modifiers) {
        set("attribute_modifiers", modifiers == null ? null : modifiers.entries().stream()
                .map(entry -> (Object) Modifiers.stored(entry.getKey(), entry.getValue())).toList());
    }

    private boolean removeModifiers(Predicate<Object> unwanted) {
        List<Object> rest = modifiers().stream().filter(unwanted.negate()).toList();
        boolean removed = rest.size() < modifiers().size();
        if (removed) {
            set("attribute_modifiers", rest.isEmpty() ? null : rest);
        }
        return removed;
    }

    @Override
    public boolean removeAttributeModifier(Attribute attribute) {
        return removeModifiers(modifier -> Modifiers.changes(modifier, attribute));
    }

    @Override
    public boolean removeAttributeModifier(EquipmentSlot slot) {
        return removeModifiers(modifier -> Modifiers.toJava(modifier).getSlotGroup().test(slot));
    }

    @Override
    public boolean removeAttributeModifier(Attribute attribute, AttributeModifier modifier) {
        return removeModifiers(known -> Modifiers.isSame(known, attribute, modifier));
    }

    @Override
    public String getAsString() {
        return Snbt.print(patch());
    }

    /** The form that the give command takes after the name of the item. */
    @Override
    public String getAsComponentString() {
        List<String> components = new ArrayList<>();
        patch().forEach((name, value) -> components.add(
                name.startsWith(ComponentShapes.REMOVED) ? name : name + '=' + Snbt.print(value)));
        return "[" + String.join(",", components) + "]";
    }

    @Override
    public PersistentDataContainer getPersistentDataContainer() {
        if (pluginData == null) {
            pluginData = DataContainer.of(Metas.pluginData(patch));
        }
        return pluginData;
    }

    @Override
    public CustomItemTagContainer getCustomTagContainer() {
        return ItemTags.of(getPersistentDataContainer());
    }

    /** Stored items are brought up to date while they are read. */
    @Override
    public void setVersion(int version) {}

    private Set<Namespaced> blocks(String component) {
        return BlockSets.toJava(get(component));
    }

    @Override
    public Set<Material> getCanDestroy() {
        return BlockSets.materials(blocks("can_break"));
    }

    @Override
    public void setCanDestroy(Set<Material> materials) {
        set("can_break", BlockSets.stored(materials));
    }

    @Override
    public Set<Material> getCanPlaceOn() {
        return BlockSets.materials(blocks("can_place_on"));
    }

    @Override
    public void setCanPlaceOn(Set<Material> materials) {
        set("can_place_on", BlockSets.stored(materials));
    }

    @Override
    public Set<Namespaced> getDestroyableKeys() {
        return blocks("can_break");
    }

    @Override
    public void setDestroyableKeys(Collection<Namespaced> keys) {
        set("can_break", BlockSets.stored(keys));
    }

    @Override
    public Set<Namespaced> getPlaceableKeys() {
        return blocks("can_place_on");
    }

    @Override
    public void setPlaceableKeys(Collection<Namespaced> keys) {
        set("can_place_on", BlockSets.stored(keys));
    }

    @Override
    public boolean hasPlaceableKeys() {
        return !getPlaceableKeys().isEmpty();
    }

    @Override
    public boolean hasDestroyableKeys() {
        return !getDestroyableKeys().isEmpty();
    }

    @Override
    public boolean hasDamage() {
        return getDamage() > 0;
    }

    @Override
    public int getDamage() {
        return get("damage") instanceof Number damage ? damage.intValue() : 0;
    }

    @Override
    public void setDamage(int damage) {
        set("damage", damage);
    }

    @Override
    public boolean hasDamageValue() {
        return has("damage");
    }

    @Override
    public void resetDamage() {
        set("damage", null);
    }

    @Override
    public boolean hasMaxDamage() {
        return has("max_damage");
    }

    @Override
    public int getMaxDamage() {
        return requireInt("max_damage");
    }

    @Override
    public void setMaxDamage(Integer damage) {
        set("max_damage", damage);
    }

    @Override
    public boolean hasRepairCost() {
        return getRepairCost() > 0;
    }

    @Override
    public int getRepairCost() {
        return get("repair_cost") instanceof Number cost ? cost.intValue() : 0;
    }

    @Override
    public void setRepairCost(int cost) {
        set("repair_cost", cost <= 0 ? null : cost);
    }

    @Override
    public boolean hasBlockData() {
        return has("block_state");
    }

    @Override
    public BlockData getBlockData(Material material) {
        BlockData data = BlockForms.of(material);
        return hasBlockData() ? BlockForms.with(data, base("block_state").entries()) : data;
    }

    @Override
    public void setBlockData(BlockData data) {
        set("block_state", data == null ? null
                : Compound.owning(BlockForms.properties(data)));
    }

    @Override
    public HostMeta clone() {
        HostMeta copy = Metas.of(kind, patch());
        copy.forAnyItem = forAnyItem;
        return copy;
    }

    @Override
    public Map<String, Object> serialize() {
        return MetaStorage.toMap(this);
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostMeta meta && patch().equals(meta.patch());
    }

    @Override
    public int hashCode() {
        return patch().hashCode();
    }

    @Override
    public String toString() {
        return MetaStorage.typeOf(this) + "_META:" + getAsString();
    }

    static <T extends Keyed> T element(Class<T> type, Object stored) {
        return stored == null ? null : Elements.require(type, stored);
    }
}
