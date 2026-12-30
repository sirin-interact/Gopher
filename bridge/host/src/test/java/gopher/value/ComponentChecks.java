package gopher.value;

import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.patch;
import static gopher.value.Check.same;

import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import gopher.value.component.ComponentShapes;
import gopher.value.data.DataComponents;
import gopher.value.item.HostStack;
import gopher.value.item.Stacks;
import gopher.value.nbt.NbtJson;
import gopher.value.nbt.Snbt;
import io.papermc.paper.datacomponent.DataComponentBuilder;
import io.papermc.paper.datacomponent.DataComponentType;
import io.papermc.paper.datacomponent.DataComponentTypes;
import io.papermc.paper.datacomponent.item.Consumable;
import io.papermc.paper.datacomponent.item.CustomModelData;
import io.papermc.paper.datacomponent.item.DyedItemColor;
import io.papermc.paper.datacomponent.item.Equippable;
import io.papermc.paper.datacomponent.item.FoodProperties;
import io.papermc.paper.datacomponent.item.ItemAttributeModifiers;
import io.papermc.paper.datacomponent.item.ItemContainerContents;
import io.papermc.paper.datacomponent.item.ItemEnchantments;
import io.papermc.paper.datacomponent.item.ItemLore;
import io.papermc.paper.datacomponent.item.PotionContents;
import io.papermc.paper.datacomponent.item.ResolvableProfile;
import io.papermc.paper.datacomponent.item.Tool;
import io.papermc.paper.datacomponent.item.TooltipDisplay;
import io.papermc.paper.datacomponent.item.UseCooldown;
import io.papermc.paper.datacomponent.item.Weapon;
import io.papermc.paper.datacomponent.item.WrittenBookContent;
import io.papermc.paper.datacomponent.item.attribute.AttributeModifierDisplay;
import io.papermc.paper.datacomponent.item.consumable.ConsumeEffect;
import io.papermc.paper.datacomponent.item.consumable.ItemUseAnimation;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.TypedKey;
import io.papermc.paper.registry.keys.BlockTypeKeys;
import io.papermc.paper.registry.set.RegistrySet;
import io.papermc.paper.registry.tag.Tag;
import java.io.IOException;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;
import java.util.UUID;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.util.TriState;
import org.bukkit.Bukkit;
import org.bukkit.Color;
import org.bukkit.DyeColor;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.Rabbit;
import org.bukkit.entity.Wolf;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.EquipmentSlotGroup;
import org.bukkit.inventory.ItemStack;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.potion.PotionType;

/** The components of the newer API. */
final class ComponentChecks {
    private ComponentChecks() {}

    private static <T> T set(String expected, DataComponentType.Valued<T> type, T value) {
        ItemStack stack = new ItemStack(Material.STICK);
        stack.setData(type, value);
        patch(expected, stack);
        T read = stack.getData(type);
        same(value, read);
        same(value.hashCode(), read.hashCode());
        holds(stack.hasData(type) && stack.isDataOverridden(type) && stack.getDataTypes().contains(type), "it is not there");
        stack.resetData(type);
        holds(!stack.isDataOverridden(type), "it is still there");
        return read;
    }

    public static void simpleValues() {
        set("{'minecraft:damage':5}", DataComponentTypes.DAMAGE, 5);
        set("{'minecraft:custom_name':x}", DataComponentTypes.CUSTOM_NAME, Component.text("x"));
        set("{'minecraft:item_model':'a:b'}", DataComponentTypes.ITEM_MODEL, new NamespacedKey("a", "b"));
        set("{'minecraft:enchantment_glint_override':0b}", DataComponentTypes.ENCHANTMENT_GLINT_OVERRIDE, false);
        set("{'minecraft:potion_duration_scale':0.25f}", DataComponentTypes.POTION_DURATION_SCALE, 0.25f);
        set("{'minecraft:base_color':red}", DataComponentTypes.BASE_COLOR, DyeColor.RED);
        set("{'minecraft:rabbit/variant':evil}", DataComponentTypes.RABBIT_VARIANT,
                Rabbit.Type.THE_KILLER_BUNNY);
        set("{'minecraft:wolf/variant':'minecraft:black'}", DataComponentTypes.WOLF_VARIANT,
                Wolf.Variant.BLACK);
        ItemStack stack = new ItemStack(Material.STICK);
        stack.setData(DataComponentTypes.UNBREAKABLE);
        patch("{'minecraft:unbreakable':{}}", stack);
        holds(stack.getItemMeta().isUnbreakable(), "the meta does not know");
    }

    public static void buildersNeedNothing() throws ReflectiveOperationException {
        set("{'minecraft:food':{nutrition:5,saturation:0f}}", DataComponentTypes.FOOD, FoodProperties.food().nutrition(5).build());
        set("{'minecraft:tool':{rules:[]}}", DataComponentTypes.TOOL, Tool.tool().build());
        Class<?> bridge = Class.forName("io.papermc.paper.datacomponent.item.ItemComponentTypesBridge");
        Method instance = bridge.getDeclaredMethod("bridge");
        instance.setAccessible(true);
        List<String> failed = new ArrayList<>();
        for (Method method : bridge.getMethods()) {
            if (method.getParameterCount() == 0 && method.getReturnType().getSimpleName().equals("Builder")) {
                method.setAccessible(true);
                try {
                    ((DataComponentBuilder<?>) method.invoke(instance.invoke(null))).build();
                } catch (RuntimeException e) {
                    failed.add(method.getName() + ": " + e.getMessage());
                }
            }
        }
        same(List.of(), failed);
    }

    public static void buildersFillInWhatIsUsual() {
        FoodProperties food = set("{'minecraft:food':{nutrition:4,saturation:2.5f}}", DataComponentTypes.FOOD,
                FoodProperties.food().nutrition(4).saturation(2.5f).build());
        holds(food.nutrition() == 4 && !food.canAlwaysEat(), "food");
        holds(food.toBuilder().canAlwaysEat(true).build().canAlwaysEat(), "a changed copy");
        Weapon weapon = set("{'minecraft:weapon':{item_damage_per_attack:2}}", DataComponentTypes.WEAPON,
                Weapon.weapon().itemDamagePerAttack(2).build());
        same(0f, weapon.disableBlockingForSeconds());
        UseCooldown cooldown = set("{'minecraft:use_cooldown':{seconds:1.5f,cooldown_group:'a:b'}}",
                DataComponentTypes.USE_COOLDOWN, UseCooldown.useCooldown(1.5f).cooldownGroup(Key.key("a:b")).build());
        same(Key.key("a:b"), cooldown.cooldownGroup());
        set("{'minecraft:dyed_color':1193046}", DataComponentTypes.DYED_COLOR,
                DyedItemColor.dyedItemColor(Color.fromRGB(0x123456)));
    }

    public static void listsKeepTheirOrder() {
        ItemLore lore = set("{'minecraft:lore':[a,b,c]}", DataComponentTypes.LORE, ItemLore.lore()
                .addLine(Component.text("a")).addLines(List.of(Component.text("b"), Component.text("c"))).build());
        same(3, lore.lines().size());
        same(NamedTextColor.DARK_PURPLE, lore.styledLines().get(0).color());
        CustomModelData model = set("{'minecraft:custom_model_data':{floats:[1.0f,2.0f],flags:[1b,0b],strings:[x],"
                + "colors:[255]}}", DataComponentTypes.CUSTOM_MODEL_DATA, CustomModelData.customModelData()
                .addFloat(1).addFloats(List.of(2f)).addFlags(List.of(true, false)).addString("x")
                .addColor(Color.BLUE).build());
        same(List.of(1f, 2f), model.floats());
        same(List.of(true, false), model.flags());
        ItemEnchantments levels = set("{'minecraft:enchantments':{'minecraft:sharpness':5}}",
                DataComponentTypes.ENCHANTMENTS, ItemEnchantments.itemEnchantments().add(Enchantment.SHARPNESS, 5).build());
        same(Map.of(Enchantment.SHARPNESS, 5), levels.enchantments());
    }

    public static void consumables() {
        PotionEffect speed = new PotionEffect(PotionEffectType.SPEED, 100, 0, false, true, true);
        Consumable consumable = set("{'minecraft:consumable':{consume_seconds:2.0f,animation:drink,"
                + "has_consume_particles:0b,on_consume_effects:[{type:'minecraft:clear_all_effects'},"
                + "{type:'minecraft:apply_effects',effects:[{id:'minecraft:speed',duration:100,show_icon:1b}],"
                + "probability:0.5f}]}}", DataComponentTypes.CONSUMABLE, Consumable.consumable().consumeSeconds(2)
                .animation(ItemUseAnimation.DRINK).hasConsumeParticles(false)
                .addEffect(ConsumeEffect.clearAllStatusEffects())
                .addEffect(ConsumeEffect.applyStatusEffects(List.of(speed), 0.5f)).build());
        same(ItemUseAnimation.DRINK, consumable.animation());
        ConsumeEffect.ApplyStatusEffects effect =
                (ConsumeEffect.ApplyStatusEffects) consumable.consumeEffects().get(1);
        same(List.of(speed), effect.effects());
        same(0.5f, effect.probability());
        same(16f, ConsumeEffect.teleportRandomlyEffect(16).diameter());
    }

    public static void tools() {
        Tool tool = set("{'minecraft:tool':{rules:[{blocks:['minecraft:stone','minecraft:dirt'],speed:4.0f,"
                + "correct_for_drops:1b}],damage_per_block:0}}", DataComponentTypes.TOOL, Tool.tool().damagePerBlock(0)
                .addRule(Tool.rule(RegistrySet.keySet(RegistryKey.BLOCK, BlockTypeKeys.STONE, BlockTypeKeys.DIRT), 4f,
                        TriState.TRUE)).build());
        same(TriState.TRUE, tool.rules().get(0).correctForDrops());
        same(2, tool.rules().get(0).blocks().size());
        same(1f, tool.defaultMiningSpeed());
    }

    public static void modifiersAndTooltips() {
        AttributeModifier modifier = new AttributeModifier(new NamespacedKey("a", "b"), 1,
                AttributeModifier.Operation.ADD_SCALAR, EquipmentSlotGroup.HEAD);
        ItemAttributeModifiers modifiers = set("{'minecraft:attribute_modifiers':[{type:'minecraft:armor',id:'a:b',"
                + "amount:1.0d,operation:add_multiplied_base,slot:head}]}", DataComponentTypes.ATTRIBUTE_MODIFIERS,
                ItemAttributeModifiers.itemAttributes().addModifier(Attribute.ARMOR, modifier).build());
        same(modifier, modifiers.modifiers().get(0).modifier());
        same(Attribute.ARMOR, modifiers.modifiers().get(0).attribute());
        TooltipDisplay display = set("{'minecraft:tooltip_display':{hide_tooltip:1b,"
                + "hidden_components:['minecraft:damage']}}", DataComponentTypes.TOOLTIP_DISPLAY,
                TooltipDisplay.tooltipDisplay().hideTooltip(true).addHiddenComponents(DataComponentTypes.DAMAGE).build());
        same(Set.of(DataComponentTypes.DAMAGE), display.hiddenComponents());
    }

    public static void equipment() {
        Equippable equippable = set("{'minecraft:equippable':{slot:head,asset_id:'a:b',"
                + "allowed_entities:'minecraft:pig',dispensable:0b}}", DataComponentTypes.EQUIPPABLE,
                Equippable.equippable(EquipmentSlot.HEAD).assetId(Key.key("a:b")).dispensable(false)
                        .allowedEntities(RegistrySet.keySet(RegistryKey.ENTITY_TYPE,
                                TypedKey.create(RegistryKey.ENTITY_TYPE, Key.key("pig")))).build());
        same(EquipmentSlot.HEAD, equippable.slot());
        holds(equippable.swappable() && !equippable.canBeSheared(), "defaults");
        same(1, equippable.allowedEntities().size());
    }

    public static void containersKeepEmptySlots() {
        ItemStack dirt = new ItemStack(Material.DIRT, 5);
        ItemContainerContents contents = set("{'minecraft:container':[{slot:1,item:{id:'minecraft:dirt',count:5}}]}",
                DataComponentTypes.CONTAINER, ItemContainerContents.containerContents()
                        .add(ItemStack.empty()).add(dirt).build());
        same(List.of(ItemStack.empty(), dirt), contents.contents());
    }

    public static void potionsAndBooks() {
        PotionContents potion = set("{'minecraft:potion_contents':{potion:'minecraft:swiftness',custom_color:255}}",
                DataComponentTypes.POTION_CONTENTS, PotionContents.potionContents().potion(PotionType.SWIFTNESS)
                        .customColor(Color.BLUE).build());
        same(PotionType.SWIFTNESS, potion.potion());
        same(Color.BLUE, potion.computeEffectiveColor());
        WrittenBookContent book = set("{'minecraft:written_book_content':{title:{raw:T},author:A,pages:[{raw:p}]}}",
                DataComponentTypes.WRITTEN_BOOK_CONTENT,
                WrittenBookContent.writtenBookContent("T", "A").addPage(Component.text("p")).build());
        same("T", book.title().raw());
        same(Component.text("p"), book.pages().get(0).raw());
    }

    public static void modifiersKeepTheTextThatIsShown() {
        AttributeModifier modifier = new AttributeModifier(new NamespacedKey("a", "b"), 2, AttributeModifier.Operation.ADD_NUMBER);
        ItemStack stack = new ItemStack(Material.DIAMOND_SWORD);
        stack.setData(DataComponentTypes.ATTRIBUTE_MODIFIERS, ItemAttributeModifiers.itemAttributes().addModifier(Attribute.ATTACK_DAMAGE,
                modifier, EquipmentSlotGroup.HAND, AttributeModifierDisplay.override(Component.text("Strong"))).build());
        AttributeModifierDisplay display = stack.getData(DataComponentTypes.ATTRIBUTE_MODIFIERS).modifiers().getFirst().display();
        same(Component.text("Strong"), ((AttributeModifierDisplay.OverrideText) display).text());
    }

    public static void profiles() {
        UUID id = UUID.fromString("00112233-4455-6677-8899-aabbccddeeff");
        ResolvableProfile profile = set("{'minecraft:profile':{id:[I;1122867,1146447479,-2003195205,-857870593],"
                + "name:Steve}}", DataComponentTypes.PROFILE,
                ResolvableProfile.resolvableProfile().uuid(id).name("Steve").build());
        same(id, profile.uuid());
        same("Steve", profile.name());
        holds(!profile.dynamic() && ResolvableProfile.resolvableProfile().name("x").build().dynamic(), "dynamic");
        PlayerProfile dressed = Bukkit.createProfileExact(id, "Steve");
        dressed.setProperty(new ProfileProperty("textures", "abc", "def"));
        ResolvableProfile skin = ResolvableProfile.resolvableProfile(dressed);
        same("Steve", skin.name());
        same(dressed.getProperties(), Set.copyOf(skin.properties()));
    }

    public static void defaultsCanBeRemovedAndRestored() {
        needsPack();
        ItemStack apple = new ItemStack(Material.APPLE);
        holds(apple.hasData(DataComponentTypes.FOOD) && !apple.isDataOverridden(DataComponentTypes.FOOD), "food");
        same(4, apple.getData(DataComponentTypes.FOOD).nutrition());
        same(4, Material.APPLE.getDefaultData(DataComponentTypes.FOOD).nutrition());
        apple.unsetData(DataComponentTypes.FOOD);
        patch("{'!minecraft:food':{}}", apple);
        same(null, apple.getData(DataComponentTypes.FOOD));
        apple.setData(DataComponentTypes.FOOD, Material.APPLE.getDefaultData(DataComponentTypes.FOOD));
        patch("{}", apple);
        ItemStack stick = new ItemStack(Material.STICK);
        stick.copyDataFrom(apple, type -> type == DataComponentTypes.FOOD);
        same(4, stick.getData(DataComponentTypes.FOOD).nutrition());
        holds(stick.matchesWithoutData(new ItemStack(Material.STICK), Set.of(DataComponentTypes.FOOD)), "only food differs");
    }

    /** The game would lose the whole component when it reads the item again. */
    public static void valuesTheGameRefusesAreRefusedAtOnce() {
        for (String component : List.of("food={nutrition:-1,saturation:1}", "use_cooldown={seconds:0}",
                "minimum_attack_charge=1.5", "weapon={item_damage_per_attack:-1}", "attack_range={max_reach:65}",
                "consumable={consume_seconds:-1}", "tool={rules:[{blocks:stone,speed:0}]}", "damage=-1")) {
            fails(IllegalArgumentException.class,
                    () -> Bukkit.getItemFactory().createItemStack("stone[" + component + "]"));
        }
        if (Values.current().protocol() > 774) {
            fails(IllegalArgumentException.class,
                    () -> Bukkit.getItemFactory().createItemStack("stone[bundle_contents=[{id:stone,count:100}]]"));
        }
    }

    public static void containersAreOrderedBySlot() {
        same("{\"minecraft:container\":[" + slot(0, "dirt") + "," + slot(2, "apple") + "]}",
                Snbt.print(Stacks.unwrap(Bukkit.getItemFactory().createItemStack("stone[container=[{slot:2,item:{id:stone}},"
                        + "{slot:0,item:{id:dirt}},{slot:2,item:{id:apple}}]]")).patch()));
    }

    private static String slot(int index, String item) {
        return Snbt.print(Snbt.parse("{slot:" + index + ",item:" + MetaChecks.single(item) + "}"));
    }

    public static void valuesWithTagsAreEqual() {
        needsPack();
        ItemStack sword = new ItemStack(Material.DIAMOND_SWORD);
        same(sword.getData(DataComponentTypes.REPAIRABLE).types(), sword.getData(DataComponentTypes.REPAIRABLE).types());
        holds(sword.getData(DataComponentTypes.REPAIRABLE).types() instanceof Tag, "no tag");
    }

    /** Reads every value that the codecs of the game have written, through the type of the API and back. */
    public static void everyComponentSurvivesTheApi() throws IOException, IllegalAccessException {
        needsPack();
        String golden = System.getenv("GOPHER_GOLDEN");
        if (golden == null) {
            throw new Check.NeedsPack();
        }
        Path file = Path.of(golden, Values.current().host().version().minecraft(), "play", "components.json");
        List<String> failed = new ArrayList<>();
        Set<String> seen = new TreeSet<>();
        for (JsonElement element : JsonParser.parseString(Files.readString(file)).getAsJsonObject().getAsJsonArray("cases")) {
            JsonObject vector = element.getAsJsonObject();
            JsonElement stored = vector.get("persistent");
            String label = vector.get("name").getAsString();
            String name = label.split(" ")[0];
            if (stored == null || stored.isJsonNull() || !name.startsWith("minecraft:")) {
                continue;
            }
            try {
                Object value = Values.current().shapes().shape(name).normalise(NbtJson.fromJson(stored));
                seen.add(name);
                roundTrip(name, value);
            } catch (Throwable e) {
                failed.add(label + ": " + e);
            }
        }
        same(List.of(), failed);
        List<String> missing = new ArrayList<>();
        for (Field field : DataComponentTypes.class.getFields()) {
            String name = ((DataComponentType) field.get(null)).getKey().toString();
            if (!seen.contains(name) && !ComponentShapes.isTransient(name)) {
                missing.add(name);
            }
        }
        same(List.of(), missing);
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private static void roundTrip(String name, Object value) {
        DataComponentType type = DataComponents.type(name);
        HostStack stack = Stacks.of(Material.STICK, 1);
        stack.component(name, value);
        Check.written("item", Stacks.toTemplate(stack));
        if (type instanceof DataComponentType.Valued valued) {
            Object read = stack.getData(valued);
            HostStack copy = Stacks.of(Material.STICK, 1);
            copy.setData(valued, read);
            same(stack.patch(), copy.patch());
            read.toString();
        }
    }
}
