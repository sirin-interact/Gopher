package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.type;

import com.destroystokyo.paper.event.player.PlayerUseUnknownEntityEvent;
import gopher.live.Live;
import gopher.live.player.HostPlayer;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.util.Vector;

/** Tells plugins when somebody clicks an entity that exists only in packets. */
public final class Clicks {
    private static final Class<?> INTERACT = type("network.protocol.game.ServerboundInteractPacket");
    /** Before 26.1 one packet was for everything, and its action says more. */
    private static final Class<?> ATTACK = Official.exists("network.protocol.game.ServerboundAttackPacket")
            ? type("network.protocol.game.ServerboundAttackPacket") : null;

    private Clicks() {}

    static boolean areWanted() {
        return PlayerUseUnknownEntityEvent.getHandlerList().getRegisteredListeners().length > 0;
    }

    /** A model engine can route a hit on a display to the entity behind it. The
     * codec accepts the original packet class, with the target chosen by the plugin. */
    static Object relayed(Object packet) {
        Class<?> wrapper = packet.getClass();
        if (wrapper.getClassLoader() == INTERACT.getClassLoader() || !Official.hasMethod(wrapper, "getRelayedId", 0)
                || !Official.hasMethod(wrapper, "getOriginal", 0)) {
            return packet;
        }
        Object original = call(packet, "getOriginal");
        if (ATTACK != null && ATTACK.isInstance(original)) {
            return Official.create(ATTACK, call(packet, "getRelayedId"));
        }
        if (!INTERACT.isInstance(original)) {
            return packet;
        }
        Object id = call(packet, "getRelayedId");
        Object secondary = Official.get(original, "usingSecondaryAction");
        return ATTACK == null ? Official.create(INTERACT, id, secondary, Official.get(original, "action"))
                : Official.create(INTERACT, id, Official.get(original, "hand"), Official.get(original, "location"), secondary);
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

    /** Keep slot selection, events and creative-mode checks in the core. */
    public static void pick(Object listener, Object stack, Object position, Object target, boolean data) {
        if (!(Handles.entityOf(Official.get(listener, "player")) instanceof HostPlayer player)
                || (boolean) call(stack, "isEmpty")) {
            return;
        }
        Compound.Builder request = Compound.builder().put("item", Stacks.toTemplate(Bridges.fromOfficial(stack)))
                .put("data", data);
        if (position != null) {
            request.put("pos", new int[] {LevelAccess.x(position), LevelAccess.y(position), LevelAccess.z(position)});
        } else if (target != null && Handles.entityOf(target) instanceof Entity entity) {
            request.put("entity", entity.getEntityId());
        } else {
            return;
        }
        player.order("pickItem", request.build());
    }

    /** A packet listener installed by a plugin can dispatch the same event as the server. */
    public static void unknown(Object player, int id, boolean attack, Object hand, Object location) {
        if (areWanted() && Handles.entityOf(player) instanceof Player who) {
            EquipmentSlot slot = hand != null && hand.toString().equals("OFF_HAND") ? EquipmentSlot.OFF_HAND : EquipmentSlot.HAND;
            new PlayerUseUnknownEntityEvent(who, id, attack, slot, location == null ? null : vector(location)).callEvent();
        }
    }

    private static Vector vector(Object point) {
        return new Vector((double) call(point, "x"), (double) call(point, "y"), (double) call(point, "z"));
    }
}
