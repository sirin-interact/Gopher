package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.type;

import com.destroystokyo.paper.event.player.PlayerUseUnknownEntityEvent;
import gopher.live.Live;
import org.bukkit.entity.Player;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.util.Vector;

/** Tells plugins when somebody clicks an entity that exists only in packets. */
final class Clicks {
    private static final Class<?> INTERACT = type("network.protocol.game.ServerboundInteractPacket");
    /** Before 26.1 one packet was for everything, and its action says more. */
    private static final Class<?> ATTACK = Official.exists("network.protocol.game.ServerboundAttackPacket")
            ? type("network.protocol.game.ServerboundAttackPacket") : null;

    private Clicks() {}

    static boolean areWanted() {
        return PlayerUseUnknownEntityEvent.getHandlerList().getRegisteredListeners().length > 0;
    }

    static void look(PlayerConnection connection, Object packet) {
        boolean separate = ATTACK != null && ATTACK.isInstance(packet);
        if (!separate && !INTERACT.isInstance(packet) || connection.player() == null || !areWanted()) {
            return;
        }
        int id = (int) Official.get(packet, "entityId");
        if (id < HollowLevels.FIRST_ENTITY) {
            return;
        }
        Object action = ATTACK == null ? Official.get(packet, "action") : packet;
        boolean attack = !Official.hasField(action.getClass(), "hand");
        EquipmentSlot hand = attack || !Official.get(action, "hand").toString().equals("OFF_HAND")
                ? EquipmentSlot.HAND : EquipmentSlot.OFF_HAND;
        Vector at = Official.hasField(action.getClass(), "location") ? vector(Official.get(action, "location")) : null;
        Live.nextTick(() -> {
            Player player = Live.players().byUuid(connection.player());
            if (player != null) {
                new PlayerUseUnknownEntityEvent(player, id, attack, hand, at).callEvent();
            }
        });
    }

    private static Vector vector(Object point) {
        return new Vector((double) call(point, "x"), (double) call(point, "y"), (double) call(point, "z"));
    }
}
