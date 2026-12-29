package gopher.live.inventory;

import gopher.live.trade.Merchants;

/** What windows of some kinds can tell besides their slots. */
final class ViewTraits {
    private ViewTraits() {}

    static String[] of(String view) {
        return switch (view) {
            case "AnvilView" -> new String[] {AnvilTraits.class.getName()};
            case "LecternView" -> new String[] {LecternTraits.class.getName()};
            case "MerchantView" -> new String[] {Merchants.View.class.getName()};
            default -> new String[0];
        };
    }
}
