package gopher.live.trade;

import gopher.boot.HostContext;
import gopher.gen.Trading;
import gopher.live.Live;
import gopher.live.entity.HostEntity;
import gopher.live.inventory.HostInventory;
import gopher.live.inventory.HostView;
import gopher.synth.ClassSpec;
import gopher.synth.HostObject;
import gopher.synth.Synthesizer;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.text.Texts;
import java.lang.ref.ReferenceQueue;
import java.lang.ref.WeakReference;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicInteger;
import net.kyori.adventure.text.Component;
import org.bukkit.entity.Entity;
import org.bukkit.entity.HumanEntity;
import org.bukkit.entity.Player;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.Merchant;
import org.bukkit.inventory.MerchantRecipe;

/** Villagers, and shops that plugins make. The core keeps the offers of both under a number. */
public final class Merchants {
    private static final String CUSTOM = "org.bukkit.craftbukkit.inventory.CraftMerchantCustom";
    private static final String LIST = "Recipes";
    private static final int FIRST = -10;
    private static final int REFUSED = -1;

    /** What a shop of a plugin is. The name of its window belongs to it. */
    private record Shop(int id, Component title) {}

    private static final class Handle extends WeakReference<Merchant> {
        private final int id;

        Handle(Merchant merchant, int id) {
            super(merchant, COLLECTED);
            this.id = id;
        }
    }

    private static final ReferenceQueue<Merchant> COLLECTED = new ReferenceQueue<>();
    private static final Map<Integer, Handle> SHOPS = new ConcurrentHashMap<>();
    private static final AtomicInteger LAST = new AtomicInteger(FIRST + 1);

    private Merchants() {}

    public static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(CUSTOM).implementing(Merchant.class.getName())
                .traits(OfShop.class.getName()));
    }

    /** The core forgets shops that no plugin holds any more. */
    private static void sweep() {
        for (Object handle = COLLECTED.poll(); handle != null; handle = COLLECTED.poll()) {
            int id = ((Handle) handle).id;
            SHOPS.remove(id);
            Live.core().tradeFree(id);
        }
    }

    public static Merchant create(Component title) {
        sweep();
        Synthesizer synthesizer = HostContext.current().synthesizer();
        int id = LAST.decrementAndGet();
        Merchant merchant = synthesizer.instantiate(synthesizer.load(CUSTOM),
                new Shop(id, title == null ? Component.translatable("merchant.trades") : title));
        SHOPS.put(id, new Handle(merchant, id));
        return merchant;
    }

    /** The merchant with a number, or null when a plugin has let go of it. */
    public static Merchant byId(int id) {
        if (id > FIRST) {
            return Live.entities().byId(id) instanceof Merchant merchant ? merchant : null;
        }
        Handle handle = SHOPS.get(id);
        return handle == null ? null : handle.get();
    }

    /** The window that a player gets, or null when he gets none. */
    public static InventoryView open(HumanEntity player, Merchant merchant) {
        int id = idOf(merchant);
        Component title = merchant instanceof Entity ? Component.empty() : HostObject.<Shop>stateOf(merchant).title();
        int view = Live.core().tradeOpen(player.getEntityId(), id, Texts.toBytes(title, player));
        return view == REFUSED ? null : player.getOpenInventory();
    }

    public static int idOf(Merchant merchant) {
        return merchant instanceof Entity trader ? trader.getEntityId() : HostObject.<Shop>stateOf(merchant).id();
    }

    // ---- offers ----

    /** All offers of a merchant in the form in which the game saves them. */
    public static Compound saved(int id) {
        return (Compound) NbtReader.network(Live.core().tradeOffers(id));
    }

    private static List<Object> stored(int id) {
        return saved(id).list(LIST);
    }

    private static void store(int id, List<Object> offers) {
        Live.core().tradeSetOffers(id, NbtWriter.network(Compound.of(LIST, offers)));
    }

    private static List<MerchantRecipe> offers(int id) {
        List<MerchantRecipe> offers = new ArrayList<>();
        for (Object offer : stored(id)) {
            offers.add(Offer.read((Compound) offer, id, offers.size()));
        }
        return offers;
    }

    private static void offers(int id, List<MerchantRecipe> offers) {
        List<Object> written = new ArrayList<>(offers.size());
        offers.forEach(offer -> written.add(Offer.write(offer)));
        store(id, written);
    }

    /** What a plugin changes in an offer that it was given counts at once. */
    static void replace(int id, int index, MerchantRecipe offer) {
        List<Object> all = new ArrayList<>(stored(id));
        if (index < all.size()) {
            all.set(index, Offer.write(offer));
            store(id, all);
        }
    }

    /** An offer in the form of the core that a player is about to accept. */
    public static MerchantRecipe offer(byte[] form, int id, int index) {
        return Offer.read((Compound) ((Compound) NbtReader.network(form)).list(LIST).getFirst(), id, index);
    }

    public static byte[] written(MerchantRecipe offer) {
        return NbtWriter.network(Compound.of(LIST, List.of(Offer.write(offer))));
    }

    private static MerchantRecipe offer(int id, int index) {
        return Offer.read((Compound) stored(id).get(index), id, index);
    }

    private static void offer(int id, int index, MerchantRecipe offer) {
        List<Object> all = new ArrayList<>(stored(id));
        all.set(index, Offer.write(offer));
        store(id, all);
    }

    private static HumanEntity customer(int id) {
        int[] customers = Live.core().tradeCustomers(id);
        if (customers.length > 0) {
            for (Player player : Live.players().online()) {
                if (Arrays.stream(customers).anyMatch(customer -> customer == player.getEntityId())) {
                    return player;
                }
            }
        }
        return null;
    }

    public static final class OfShop {
        private OfShop() {}

        private static int id(Object self) {
            return HostObject.<Shop>stateOf(self).id();
        }

        public static List<MerchantRecipe> getRecipes(Object self) {
            return offers(id(self));
        }

        public static void setRecipes(Object self, List<MerchantRecipe> offers) {
            offers(id(self), offers);
        }

        public static MerchantRecipe getRecipe(Object self, int index) {
            return offer(id(self), index);
        }

        public static void setRecipe(Object self, int index, MerchantRecipe offer) {
            offer(id(self), index, offer);
        }

        public static int getRecipeCount(Object self) {
            return stored(id(self)).size();
        }

        public static boolean isTrading(Object self) {
            return getTrader(self) != null;
        }

        public static HumanEntity getTrader(Object self) {
            return customer(id(self));
        }
    }

    /** Nobody is left to trade with when the entity is gone. */
    public static final class OfTrader {
        private OfTrader() {}

        public static List<MerchantRecipe> getRecipes(HostEntity self) {
            List<MerchantRecipe> offers = self.ask(Merchants::offers);
            return offers == null ? List.of() : offers;
        }

        public static void setRecipes(HostEntity self, List<MerchantRecipe> offers) {
            self.change(core -> offers(self.getEntityId(), offers));
        }

        public static MerchantRecipe getRecipe(HostEntity self, int index) {
            MerchantRecipe offer = self.ask(id -> {
                List<Object> all = stored(id);
                return Offer.read((Compound) all.get(Objects.checkIndex(index, all.size())), id, index);
            });
            return offer == null ? List.<MerchantRecipe>of().get(index) : offer;
        }

        public static void setRecipe(HostEntity self, int index, MerchantRecipe offer) {
            self.change(core -> offer(self.getEntityId(), index, offer));
        }

        public static int getRecipeCount(HostEntity self) {
            Integer count = self.ask(id -> stored(id).size());
            return count == null ? 0 : count;
        }

        public static boolean isTrading(HostEntity self) {
            return getTrader(self) != null;
        }

        public static HumanEntity getTrader(HostEntity self) {
            return self.isGone() ? null : customer(self.getEntityId());
        }
    }

    /** The window of a merchant and what lies in it. */
    public static final class Window {
        private Window() {}

        private static Trading seen(HostInventory self) {
            for (HumanEntity player : self.getViewers()) {
                Trading seen = Live.core().tradeSeen(player.getEntityId());
                if (seen != null) {
                    return seen;
                }
            }
            return null;
        }

        public static Merchant getMerchant(HostInventory self) {
            Trading seen = seen(self);
            return seen == null ? null : byId(seen.id());
        }

        public static int getSelectedRecipeIndex(HostInventory self) {
            Trading seen = seen(self);
            return seen == null ? 0 : seen.chosen();
        }

        public static MerchantRecipe getSelectedRecipe(HostInventory self) {
            Trading seen = seen(self);
            List<Object> all = seen == null ? List.of() : stored(seen.id());
            return seen == null || seen.chosen() >= all.size() ? null
                    : Offer.read((Compound) all.get(seen.chosen()), seen.id(), seen.chosen());
        }
    }

    public static final class View {
        private View() {}

        public static Merchant getMerchant(HostView self) {
            Trading seen = Live.core().tradeSeen(self.getPlayer().getEntityId());
            return seen == null ? null : byId(seen.id());
        }

        public static void updateRecipes(HostView self) {
            Trading seen = Live.core().tradeSeen(self.getPlayer().getEntityId());
            if (seen != null) {
                store(seen.id(), stored(seen.id()));
            }
        }
    }
}
