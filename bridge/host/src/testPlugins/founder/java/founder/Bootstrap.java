package founder;

import io.papermc.paper.datapack.Datapack;
import io.papermc.paper.plugin.bootstrap.BootstrapContext;
import io.papermc.paper.plugin.bootstrap.PluginBootstrap;
import io.papermc.paper.plugin.lifecycle.event.LifecycleEventManager;
import io.papermc.paper.plugin.lifecycle.event.types.LifecycleEvents;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.TypedKey;
import io.papermc.paper.registry.data.EnchantmentRegistryEntry;
import io.papermc.paper.registry.event.RegistryEvents;
import io.papermc.paper.registry.keys.BlockTypeKeys;
import io.papermc.paper.registry.keys.EnchantmentKeys;
import io.papermc.paper.registry.keys.tags.EnchantmentTagKeys;
import io.papermc.paper.registry.keys.tags.ItemTypeTagKeys;
import io.papermc.paper.registry.set.RegistrySet;
import io.papermc.paper.registry.tag.TagKey;
import io.papermc.paper.tag.TagEntry;
import java.io.IOException;
import java.net.URISyntaxException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.Set;
import java.util.concurrent.atomic.AtomicBoolean;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import org.bukkit.Art;
import org.bukkit.block.BlockType;
import org.bukkit.damage.DamageEffect;
import org.bukkit.damage.DamageScaling;
import org.bukkit.damage.DamageType;
import org.bukkit.damage.DeathMessageType;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.inventory.EquipmentSlotGroup;

/** Changes registries, tags and datapacks before the server has a world. */
public final class Bootstrap implements PluginBootstrap {
    static final TypedKey<Enchantment> SWIFT = EnchantmentKeys.create(Key.key("founder:swift"));
    static final TypedKey<DamageType> BOREDOM = TypedKey.create(RegistryKey.DAMAGE_TYPE, "founder:boredom");
    static final TypedKey<Art> WIDE = TypedKey.create(RegistryKey.PAINTING_VARIANT, "founder:wide");
    static final TagKey<BlockType> SOFT = TagKey.create(RegistryKey.BLOCK, "founder:soft");

    @Override
    public void bootstrap(BootstrapContext context) {
        LifecycleEventManager<BootstrapContext> events = context.getLifecycleManager();
        events.registerEventHandler(LifecycleEvents.DATAPACK_DISCOVERY, event -> {
            try {
                context.getLogger().info("CHECK known=" + event.registrar().hasPackDiscovered("vanilla"));
                event.registrar().discoverPack(getClass().getResource("/packs/extra").toURI(), "extra", wishes ->
                        wishes.title(Component.text("Things")).position(true, Datapack.Position.BOTTOM));
                event.registrar().discoverPack(getClass().getResource("/packs/late").toURI(), "late");
                Path sky = context.getDataDirectory().resolve("sky");
                if (Files.isDirectory(sky)) {
                    event.registrar().discoverPack(sky, "sky");
                }
                context.getLogger().info("CHECK found=" + event.registrar().getDiscoveredPack("Founder/late")
                        .getDescription());
            } catch (IOException | URISyntaxException e) {
                throw new IllegalStateException(e);
            }
        });
        events.registerEventHandler(RegistryEvents.ENCHANTMENT.compose().newHandler(event ->
                event.registry().register(SWIFT, builder -> builder
                        .description(Component.text("Swift"))
                        .supportedItems(event.getOrCreateTag(ItemTypeTagKeys.SWORDS))
                        .exclusiveWith(RegistrySet.keySet(RegistryKey.ENCHANTMENT, EnchantmentKeys.SHARPNESS))
                        .anvilCost(2).maxLevel(3).weight(7)
                        .minimumCost(EnchantmentRegistryEntry.EnchantmentCost.of(1, 10))
                        .maximumCost(EnchantmentRegistryEntry.EnchantmentCost.of(50, 5))
                        .activeSlots(EquipmentSlotGroup.MAINHAND))));
        events.registerEventHandler(RegistryEvents.ENCHANTMENT.entryAdd().newHandler(event ->
                event.builder().maxLevel(event.builder().maxLevel() + 15)).filter(EnchantmentKeys.SHARPNESS));
        events.registerEventHandler(RegistryEvents.ENCHANTMENT.entryAdd().newHandler(event ->
                context.getLogger().info("CHECK added=" + event.key().key() + " " + event.builder().minimumCost().baseCost()
                        + " " + event.builder().activeSlots())).filter(key -> key.key().namespace().equals("founder")));
        AtomicBoolean tagged = new AtomicBoolean();
        events.registerEventHandler(RegistryEvents.ENCHANTMENT.compose().newHandler(event ->
                context.getLogger().info("CHECK tags of blocks first=" + tagged)));
        events.registerEventHandler(RegistryEvents.DAMAGE_TYPE.compose().newHandler(event ->
                event.registry().register(BOREDOM, builder -> builder.messageId("boredom").exhaustion(0.5f)
                        .damageScaling(DamageScaling.NEVER).damageEffect(DamageEffect.FREEZING)
                        .deathMessageType(DeathMessageType.DEFAULT))));
        events.registerEventHandler(RegistryEvents.PAINTING_VARIANT.compose().newHandler(event -> {
            event.registry().registerWith(WIDE, factory -> factory.empty()
                    .assetId(Key.key("minecraft:kebab")).width(4).height(1));
            event.registry().register(TypedKey.create(RegistryKey.PAINTING_VARIANT, "founder:broken"),
                    builder -> builder.width(4));
        }));
        events.registerEventHandler(LifecycleEvents.TAGS.preFlatten(RegistryKey.ENCHANTMENT).newHandler(event ->
                event.registrar().addToTag(EnchantmentTagKeys.IN_ENCHANTING_TABLE, Set.of(TagEntry.valueEntry(SWIFT)))));
        events.registerEventHandler(LifecycleEvents.TAGS.preFlatten(RegistryKey.BLOCK).newHandler(event ->
                event.registrar().setTag(SOFT, List.of(TagEntry.valueEntry(BlockTypeKeys.DIRT),
                        TagEntry.tagEntry(TagKey.create(RegistryKey.BLOCK, "minecraft:wool"))))));
        events.registerEventHandler(LifecycleEvents.TAGS.postFlatten(RegistryKey.BLOCK).newHandler(event -> {
            context.getLogger().info("CHECK soft=" + event.registrar().getTag(SOFT).size());
            tagged.set(true);
            event.registrar().addToTag(SOFT, List.of(BlockTypeKeys.SAND));
        }));
    }
}
