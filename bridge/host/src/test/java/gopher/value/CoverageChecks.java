package gopher.value;

import static gopher.value.Check.hasPack;
import static gopher.value.Check.same;

import gopher.boot.HostContext;
import gopher.value.attribute.AttributeValues;
import gopher.value.damage.DamageSources;
import gopher.value.nbt.Compound;
import gopher.value.persistent.DataContainer;
import io.papermc.paper.InternalAPIBridge;
import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassModel;
import java.lang.classfile.instruction.InvokeDynamicInstruction;
import java.lang.reflect.Field;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.attribute.Attribute;
import org.bukkit.damage.DamageType;
import org.bukkit.inventory.ItemStack;

/** No method of a value type is left to the answer that is given for methods nobody wrote. */
final class CoverageChecks {
    /** These take a player, an entity, a world or the advancements, which only the live objects know. */
    private static final List<String> LIVE = List.of(
            "org.bukkit.inventory.MenuType$Typed.",
            "io.papermc.paper.InternalAPIBridge.createCombatEntry",
            "org.bukkit.UnsafeValues.deserializeEntity",
            "org.bukkit.UnsafeValues.serializeEntity",
            "org.bukkit.UnsafeValues.nextEntityId",
            "org.bukkit.UnsafeValues.getMainLevelName",
            "org.bukkit.UnsafeValues.loadAdvancement",
            "org.bukkit.UnsafeValues.removeAdvancement",
            "org.bukkit.UnsafeValues.getBiomeKey",
            "org.bukkit.UnsafeValues.setBiomeKey");

    private static final Set<String> SEEN = new HashSet<>();

    private CoverageChecks() {}

    private static void collect(Object value, Set<String> missing) {
        for (Class<?> type = value.getClass(); type != null; type = type.getSuperclass()) {
            if (!HostContext.current().loader().generates(type.getName()) || !SEEN.add(type.getName())) {
                continue;
            }
            ClassModel model = ClassFile.of().parse(HostContext.current().loader().classFile(type.getName()));
            model.methods().forEach(method -> method.code().ifPresent(code -> code.forEach(instruction -> {
                if (instruction instanceof InvokeDynamicInstruction call
                        && call.bootstrapMethod().methodName().equals("missing")) {
                    missing.add(call.bootstrapArgs().getFirst() + "." + method.methodName()
                            + method.methodType().stringValue());
                }
            })));
        }
    }

    public static void everyMethodHasAnImplementation() throws IllegalAccessException {
        Set<String> missing = new TreeSet<>();
        for (Material material : Material.values()) {
            if (material.isLegacy()) {
                continue;
            }
            if (material.isItem() && !new ItemStack(material).isEmpty()) {
                collect(new ItemStack(material).getItemMeta(), missing);
            }
            if (material.isBlock() && hasPack()) {
                collect(material.createBlockData(), missing);
            }
        }
        for (Field field : RegistryKey.class.getFields()) {
            if (field.getType() == RegistryKey.class) {
                entriesOf((RegistryKey<?>) field.get(null)).forEach(entry -> collect(entry, missing));
            }
        }
        ItemStack stack = new ItemStack(Material.STONE);
        for (Object value : List.of(Bukkit.getUnsafe(), InternalAPIBridge.get(),
                DataContainer.of(Compound.EMPTY), stack.getItemMeta().getCustomTagContainer(),
                Bukkit.createProfile("x"), Bukkit.createProfile("x").getTextures(), Bukkit.getItemFactory(),
                stack.getItemMeta().getFood(), stack.getItemMeta().getTool(), stack.getItemMeta().getEquippable(),
                stack.getItemMeta().getUseCooldown(), stack.getItemMeta().getCustomModelDataComponent(),
                DamageSources.builder(DamageType.LAVA), DamageSources.builder(DamageType.LAVA).build(),
                AttributeValues.of(Attribute.ARMOR, 1, instance -> { }), HostSkinParts.of(0))) {
            collect(value, missing);
        }
        missing.removeIf(method -> LIVE.stream().anyMatch(method::startsWith));
        same(Set.of(), missing);
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private static Iterable<Object> entriesOf(RegistryKey<?> key) {
        return (Iterable<Object>) (Iterable) RegistryAccess.registryAccess().getRegistry((RegistryKey) key);
    }
}
