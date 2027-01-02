package zookeeper;

import io.papermc.paper.datacomponent.item.SwingAnimation;
import java.lang.reflect.InvocationTargetException;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.function.Predicate;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.key.Namespaced;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.entity.Arrow;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.HumanEntity;
import org.bukkit.entity.Item;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;

/** What the API has had since 26.2 or 26.3. */
final class Newer extends Part {
    private boolean since(int year, int drop) {
        String[] numbers = zoo.getServer().getMinecraftVersion().split("\\.");
        int first = Integer.parseInt(numbers[0]);
        return first > year || first == year && Integer.parseInt(numbers[1]) >= drop;
    }

    /** Calls a method that this plugin cannot name, as it is built against an older API. */
    @SafeVarargs
    private static Object call(Class<?> type, Object on, String name, Map.Entry<Class<?>, Object>... arguments) {
        try {
            Class<?>[] types = Arrays.stream(arguments).map(Map.Entry::getKey).toArray(Class<?>[]::new);
            return type.getMethod(name, types).invoke(on, Arrays.stream(arguments).map(Map.Entry::getValue).toArray());
        } catch (InvocationTargetException e) {
            throw new IllegalStateException(e.getCause());
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    private static List<String> gone(Entity entity) {
        return List.of(String.valueOf(call(Entity.class, entity, "getRemovalReason")), String.valueOf(call(Entity.class, entity, "getRemoveEventCause")));
    }

    @Override
    void look() {
        if (!since(26, 2)) {
            done();
            return;
        }
        call(Player.class, alice(), "resetFlyingTicks");
        Cow cow = put(12.5, Cow.class);
        same(List.of("null", "null"), gone(cow), "why a cow is gone that is there");
        if (since(26, 3)) {
            later(cow);
        }
        cow.remove();
        same(List.of("DISCARDED", "PLUGIN"), gone(cow), "why a cow is gone");
        Item item = alice().getWorld().dropItem(alice().getLocation(), new ItemStack(Material.STICK));
        item.setPickupDelay(0);
        Cow dead = put(12.5, Cow.class);
        dead.setHealth(0);
        when(() -> !item.isValid() && gone(dead).contains("KILLED"), "a stick and a dead cow that are gone", () -> {
            same("PICKUP", gone(item).getLast(), "why a stick is gone");
            same(List.of("KILLED", "DEATH"), gone(dead), "why a dead cow is gone");
            done();
        });
    }

    private void later(Cow cow) {
        Player alice = alice();
        same(0.98f, call(Entity.class, cow, "getAirDrag"), "what the air leaves a cow");
        Arrow arrow = put(12.5, Arrow.class);
        same(0.99f, call(Entity.class, arrow, "getAirDrag"), "what the air leaves an arrow");
        arrow.remove();
        NamespacedKey rule = new NamespacedKey(zoo, "friends");
        Predicate<Entity> friends = alice::equals;
        same(List.of(false, Map.of()), likes(cow, alice), "a cow likes Alice");
        call(Entity.class, cow, "addAdditionalAlliedRule", Map.entry(Key.class, rule), Map.entry(Predicate.class, friends));
        same(List.of(true, Map.of(rule, friends)), likes(cow, alice), "a cow likes Alice now");
        call(Entity.class, cow, "removeAdditionalAlliedRule", Map.entry(Namespaced.class, rule));
        same(List.of(false, Map.of()), likes(cow, alice), "a cow likes Alice at last");
        same(false, call(HumanEntity.class, alice, "canCriticalAttack", Map.entry(Entity.class, cow)), "Alice can hit critically from the ground");
        SwingAnimation stab = SwingAnimation.swingAnimation().type(SwingAnimation.Animation.STAB).duration(12).build();
        call(LivingEntity.class, alice, "swingHand", Map.entry(EquipmentSlot.class, EquipmentSlot.OFF_HAND), Map.entry(SwingAnimation.class, stab));
    }

    private static List<Object> likes(Entity one, Entity other) {
        return List.of(call(Entity.class, one, "isAlliedTo", Map.entry(Entity.class, other)), call(Entity.class, one, "getAdditionalAlliedRules"));
    }
}
