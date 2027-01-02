package gopher.live.event;

import gopher.gen.Events;
import gopher.live.entity.HostEntity;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Item;
import org.bukkit.entity.Player;
import org.bukkit.event.entity.EntityPickupItemEvent;
import org.bukkit.event.player.PlayerAttemptPickupItemEvent;
import org.bukkit.event.player.PlayerPickupItemEvent;

/** What players pick up, and whether it flies to them. */
final class Pickups {
    private Pickups() {}

    /** Old plugins listen to events that only know players. */
    @SuppressWarnings("deprecation")
    static void item(Events.EntityPickupItem e, Player player, Item item) {
        PlayerAttemptPickupItemEvent attempt = new PlayerAttemptPickupItemEvent(player, item, e.left());
        PlayerPickupItemEvent event = new PlayerPickupItemEvent(player, item, e.left());
        if (!EventBridge.call(e, attempt)) {
            refused(player, item, e.left(), attempt.getFlyAtPlayer());
        } else if (!EventBridge.call(e, event)) {
            refused(player, item, e.left(), event.getFlyAtPlayer());
        } else if (EventBridge.call(e, new EntityPickupItemEvent(player, item, e.left()))
                && !(attempt.getFlyAtPlayer() && event.getFlyAtPlayer())) {
            vanish(item);
        }
    }

    private static void refused(Player player, Item item, int left, boolean flies) {
        if (flies) {
            fly(player, item, item.getItemStack().getAmount() - left);
        }
    }

    /** Shows how a player takes what stays where it is. */
    static void fly(Player player, Entity what, int count) {
        ((HostEntity) player).order("take", Compound.builder().put("what", what.getEntityId()).put("count", count).build());
    }

    /** What a player takes now does not fly to him. */
    static void vanish(Entity taken) {
        ((HostEntity) taken).field("unseen", Nbt.flag(true));
    }
}
