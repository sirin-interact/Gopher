package gopher.value.meta;

import gopher.value.component.ComponentShapes;
import gopher.value.data.Forms;
import gopher.value.data.Locations;
import org.bukkit.Bukkit;
import org.bukkit.Color;
import org.bukkit.Location;
import org.bukkit.map.MapView;

/** Maps and compasses. */
@SuppressWarnings("deprecation")
public final class PlaceMetas {
    private PlaceMetas() {}

    public static final class Map {
        private static final String COLOR = "map_color";
        private static final String PROCESSING = "map_post_processing";

        private Map() {}

        public static boolean hasMapId(HostMeta self) {
            return self.has("map_id");
        }

        public static int getMapId(HostMeta self) {
            return self.get("map_id") instanceof Number id ? id.intValue() : 0;
        }

        public static void setMapId(HostMeta self, int id) {
            self.set("map_id", id);
        }

        public static boolean hasMapView(HostMeta self) {
            return hasMapId(self);
        }

        public static MapView getMapView(HostMeta self) {
            return hasMapId(self) ? Bukkit.getMap(getMapId(self)) : null;
        }

        public static void setMapView(HostMeta self, MapView map) {
            self.set("map_id", map == null ? null : map.getId());
        }

        public static boolean isScaling(HostMeta self) {
            return "scale".equals(self.get(PROCESSING));
        }

        public static void setScaling(HostMeta self, boolean scaling) {
            self.set(PROCESSING, scaling ? "scale" : null);
        }

        /** Maps have had a colour of their own only up to 26.2. */
        private static boolean isColorable() {
            return HostMeta.shapes().vocabulary().id(ComponentShapes.REGISTRY, "minecraft:" + COLOR) >= 0;
        }

        public static boolean hasColor(HostMeta self) {
            return isColorable() && self.has(COLOR);
        }

        public static Color getColor(HostMeta self) {
            return hasColor(self) ? Forms.color((Number) self.get(COLOR)) : null;
        }

        public static void setColor(HostMeta self, Color color) {
            if (isColorable()) {
                self.set(COLOR, color == null ? null : color.asRGB());
            }
        }

        public static boolean hasLocationName(HostMeta self) {
            return false;
        }

        public static String getLocationName(HostMeta self) {
            return null;
        }

        public static void setLocationName(HostMeta self, String name) {}
    }

    public static final class Compass {
        private static final String TRACKER = "lodestone_tracker";

        private Compass() {}

        public static boolean isLodestoneCompass(HostMeta self) {
            return self.has(TRACKER);
        }

        public static boolean hasLodestone(HostMeta self) {
            return self.base(TRACKER).has("target");
        }

        public static Location getLodestone(HostMeta self) {
            return hasLodestone(self) ? Locations.toJava(self.base(TRACKER).compound("target")) : null;
        }

        public static void setLodestone(HostMeta self, Location location) {
            self.setField(TRACKER, "target", location == null ? null : Locations.stored(location));
        }

        public static boolean isLodestoneTracked(HostMeta self) {
            return isLodestoneCompass(self) && self.base(TRACKER).flag("tracked", true);
        }

        public static void setLodestoneTracked(HostMeta self, boolean tracked) {
            self.setField(TRACKER, "tracked", tracked);
        }

        public static void clearLodestone(HostMeta self) {
            self.set(TRACKER, null);
        }
    }
}
