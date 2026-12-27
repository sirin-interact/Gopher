package gopher.boot;

import gopher.command.CommandSource;
import gopher.plugin.LifecycleManager;
import gopher.synth.HostObject;
import gopher.synth.Synthesizer;
import io.papermc.paper.InternalAPIBridge;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import io.papermc.paper.entity.poi.PoiType;
import io.papermc.paper.plugin.lifecycle.event.LifecycleEventManager;
import java.util.Map;
import java.util.function.BooleanSupplier;
import java.util.function.Function;
import java.util.function.Predicate;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.flattener.ComponentFlattener;
import org.bukkit.GameRule;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.Sound;
import org.bukkit.block.Biome;
import org.bukkit.command.CommandSender;
import org.bukkit.damage.DamageEffect;
import org.bukkit.entity.Entity;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.java.JavaPlugin;

/** The part of the API's back door that plugins and API initialisers cannot do without. */
public abstract class ApiBridge implements InternalAPIBridge {
    public static final String SERVICE = "io.papermc.paper.InternalAPIBridge";

    private static Synthesizer synthesizer() {
        return HostContext.current().synthesizer();
    }

    @Override
    public LifecycleEventManager<Plugin> createPluginLifecycleEventManager(JavaPlugin plugin, BooleanSupplier open) {
        return new LifecycleManager<>(plugin, open);
    }

    @Override
    public ComponentFlattener componentFlattener() {
        return ComponentFlattener.basic();
    }

    @Override
    public Component resolveWithContext(Component component, CommandSender sender, Entity subject, boolean elevated) {
        return component;
    }

    @Override
    public Predicate<CommandSourceStack> restricted(Predicate<CommandSourceStack> predicate, boolean restricted) {
        return new CommandSource.Requirement(predicate, restricted);
    }

    /** The shape of this method up to 1.21.11. */
    public Predicate<CommandSourceStack> restricted(Predicate<CommandSourceStack> predicate) {
        return restricted(predicate, true);
    }

    @Override
    public Predicate<CommandSourceStack> hasPermission(String permission) {
        return source -> source.getSender().hasPermission(permission);
    }

    @Override
    public Biome constructLegacyCustomBiome() {
        return synthesizer().create(Biome.class.getName(), NamespacedKey.minecraft("custom"), KeyTraits.class.getName());
    }

    @Override
    @SuppressWarnings({"unchecked", "rawtypes"})
    public <M, L> GameRule<L> legacyGameRuleBridge(
            GameRule<M> modern, Function<L, M> toModern, Function<M, L> toLegacy, Class<L> type) {
        LegacyGameRule view = new LegacyGameRule(modern, (Function) toModern, (Function) toLegacy, type);
        return synthesizer().create(GameRule.class.getName(), view, LegacyGameRule.Traits.class.getName());
    }

    @Override
    public DamageEffect getDamageEffect(String name) {
        return synthesizer().create(DamageEffect.class.getName(), name, DamageEffectTraits.class.getName());
    }

    @Override
    public PoiType.Occupancy createOccupancy(String name) {
        return synthesizer().create(PoiType.Occupancy.class.getName(), name, NameTraits.class.getName());
    }

    public static final class KeyTraits {
        private KeyTraits() {}

        public static NamespacedKey getKey(Object self) {
            return HostObject.stateOf(self);
        }

        public static String name(Object self) {
            return "CUSTOM";
        }

        public static int ordinal(Object self) {
            return Integer.MAX_VALUE;
        }

        public static String toString(Object self) {
            return name(self);
        }
    }

    public static final class NameTraits {
        private NameTraits() {}

        public static String toString(Object self) {
            return HostObject.stateOf(self);
        }
    }

    public static final class DamageEffectTraits {
        private static final Map<String, String> SOUNDS = Map.of(
                "hurt", "entity.player.hurt",
                "thorns", "enchant.thorns.hit",
                "drowning", "entity.player.hurt_drown",
                "burning", "entity.player.hurt_on_fire",
                "poking", "entity.player.hurt_sweet_berry_bush",
                "freezing", "entity.player.hurt_freeze");

        private DamageEffectTraits() {}

        public static Sound getSound(Object self) {
            String name = HostObject.stateOf(self);
            return Registry.SOUNDS.get(NamespacedKey.minecraft(SOUNDS.get(name)));
        }

        public static String toString(Object self) {
            return HostObject.stateOf(self);
        }
    }
}
