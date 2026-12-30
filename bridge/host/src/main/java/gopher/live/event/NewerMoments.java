package gopher.live.event;

import gopher.gen.Events;
import gopher.live.Live;
import gopher.value.item.Stacks;
import io.papermc.paper.event.entity.EntityConstructEvent;
import io.papermc.paper.event.entity.ItemTransportingEntitySortEvent;
import io.papermc.paper.event.entity.SulfurCubeSwallowItemEvent;
import org.bukkit.entity.Entity;
import org.bukkit.entity.SulfurCube;
import org.bukkit.event.Event;
import org.bukkit.inventory.ItemStack;

/** Those of MomentEvents that older versions do not have. Each came with another one, and a class loads only where all exist that it names. */
final class NewerMoments {
    private NewerMoments() {}

    static final class Buildings {
        private Buildings() {}

        static void register(EventBridge bridge) {
            bridge.<Events.BeingBuilt>on(Events.BeingBuilt.NUMBER, e -> EventBridge.call(e, new EntityConstructEvent(
                    Wire.entity(e.id(), Entity.class), Wire.blocks(Wire.world(e.w()), e.of()))), EntityConstructEvent.class);
        }
    }

    static final class Sorting {
        private Sorting() {}

        static void register(EventBridge bridge) {
            bridge.on(Events.GolemSorts.NUMBER, Sorting::sorted, ItemTransportingEntitySortEvent.class);
        }

        private static void sorted(Events.GolemSorts e) {
            var event = new ItemTransportingEntitySortEvent(
                    Wire.entity(e.id(), Entity.class), Wire.item(e.it()), Live.inventories().byId(e.i()));
            EventBridge.call(e, event);
            if (event.getResult() != Event.Result.DEFAULT) {
                e.result((byte) Wire.number(event.getResult()));
            }
        }
    }

    static final class Meals {
        private Meals() {}

        static void register(EventBridge bridge) {
            bridge.on(Events.CubeSwallows.NUMBER, Meals::swallowed, SulfurCubeSwallowItemEvent.class);
        }

        private static void swallowed(Events.CubeSwallows e) {
            ItemStack usual = Wire.item(e.it());
            SulfurCubeSwallowItemEvent event = new SulfurCubeSwallowItemEvent(
                    Wire.entity(e.id(), SulfurCube.class), Wire.player(e.p()), Wire.item(e.was()), usual.clone());
            if (EventBridge.call(e, event) && !usual.equals(event.getNewItem())) {
                e.it(Stacks.toWire(event.getNewItem()));
            }
        }
    }
}
