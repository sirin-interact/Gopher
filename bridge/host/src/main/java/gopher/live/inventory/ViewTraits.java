package gopher.live.inventory;

import gopher.live.trade.Merchants;

/** What windows of some kinds can tell besides their slots. */
final class ViewTraits {
    private ViewTraits() {}

    static String[] of(String view) {
        return switch (view) {
            case "AnvilView" -> new String[] {AnvilTraits.class.getName()};
            case "LecternView" -> new String[] {LecternTraits.class.getName()};
            case "EnchantmentView" -> new String[] {StationViews.Enchanting.class.getName()};
            case "FurnaceView" -> new String[] {StationViews.Furnaces.class.getName()};
            case "BrewingStandView" -> new String[] {StationViews.BrewingStands.class.getName()};
            case "BeaconView" -> new String[] {StationViews.Beacons.class.getName()};
            case "StonecutterView" -> new String[] {StationViews.Stonecutters.class.getName()};
            case "LoomView" -> new String[] {StationViews.Looms.class.getName()};
            case "CrafterView" -> new String[] {StationViews.Crafters.class.getName()};
            case "MerchantView" -> new String[] {Merchants.View.class.getName()};
            default -> new String[0];
        };
    }
}
