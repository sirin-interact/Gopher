package gopher.live.event;

import gopher.gen.Events;
import io.papermc.paper.event.entity.EntityCollideWithEntityEvent;
import io.papermc.paper.event.entity.EntityLandEvent;
import io.papermc.paper.event.entity.EntityPotentSulfurLaunchEvent;
import io.papermc.paper.event.inventory.TradeResultUpdateEvent;
import org.bukkit.Location;
import org.bukkit.entity.Entity;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.Merchant;
import org.bukkit.inventory.MerchantRecipe;
import org.bukkit.inventory.view.MerchantView;

/** Those of FrequentEvents that older versions do not have. */
final class NewerFrequentEvents {
    private NewerFrequentEvents() {}

    static final class Falls {
        private Falls() {}

        static void register(EventBridge bridge) {
            bridge.on(Events.Lands.NUMBER, Falls::landed, EntityLandEvent.class);
        }

        private static void landed(Events.Lands e) {
            EntityLandEvent event = new EntityLandEvent(
                    Wire.entity(e.id(), Entity.class), Wire.block(e.w(), e.block()), e.fallen());
            if (EventBridge.call(e, event) && event.getFallDistance() != e.fallen()) {
                e.fallen(event.getFallDistance());
            }
        }
    }

    static final class Clashes {
        private Clashes() {}

        static void register(EventBridge bridge) {
            bridge.<Events.Clash>on(Events.Clash.NUMBER, e -> EventBridge.call(e, new EntityCollideWithEntityEvent(
                    Wire.entity(e.id(), Entity.class), Wire.entity(e.other(), Entity.class))), EntityCollideWithEntityEvent.class);
        }
    }

    static final class Geysers {
        private Geysers() {}

        static void register(EventBridge bridge) {
            bridge.on(Events.GeyserLifts.NUMBER, Geysers::lifted, EntityPotentSulfurLaunchEvent.class);
        }

        private static void lifted(Events.GeyserLifts e) {
            Location from = new Location(Wire.world(e.w()), e.from().x(), e.from().y(), e.from().z());
            EventBridge.call(e, new EntityPotentSulfurLaunchEvent(
                    Wire.entity(e.id(), Entity.class), Wire.block(e.w(), e.block()), from, Wire.vector(e.v())));
        }
    }

    static final class Quotes {
        private Quotes() {}

        static void register(EventBridge bridge) {
            bridge.on(Events.TradeQuote.NUMBER, Quotes::quoted, TradeResultUpdateEvent.class);
        }

        private static void quoted(Events.TradeQuote e) {
            if (Wire.player(e.p()).view(e.view()) instanceof MerchantView view) {
                Merchant merchant = view.getMerchant();
                boolean known = e.offer() >= 0 && e.offer() < merchant.getRecipeCount();
                MerchantRecipe offer = known ? merchant.getRecipe(e.offer()) : null;
                ItemStack gives = Wire.itemOrNull(e.gives());
                EventBridge.call(e, new TradeResultUpdateEvent(view, offer, gives == null || gives.isEmpty() ? null : gives));
            }
        }
    }
}
