package gopher.live.player;

import gopher.value.nbt.Compound;
import io.papermc.paper.mods.ClientMod;
import io.papermc.paper.mods.ModList;
import io.papermc.paper.mods.ModProperty;
import java.util.Collection;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.Map;
import net.kyori.adventure.key.Key;

/** The mods that a client has named, by their full names. */
public record Mods(Map<String, Mod> byName) implements ModList {
    public record Property(Key key, String value) implements ModProperty {}

    public record Mod(Key key, Map<String, Property> byName) implements ClientMod {
        @Override
        public Collection<Property> properties() {
            return byName.values();
        }

        @Override
        public ModProperty property(Key key) {
            return byName.get(key.asString());
        }
    }

    /** The core has the properties of each mod under its name. */
    static ModList of(Object stored) {
        Map<String, Mod> mods = new LinkedHashMap<>();
        if (stored instanceof Compound known) {
            known.entries().forEach((name, about) -> {
                Map<String, Property> properties = new LinkedHashMap<>();
                ((Compound) about).entries().forEach((property, value) ->
                        properties.put(property, new Property(Key.key(property), (String) value)));
                mods.put(name, new Mod(Key.key(name), Collections.unmodifiableMap(properties)));
            });
        }
        return new Mods(Collections.unmodifiableMap(mods));
    }

    @Override
    public Collection<Mod> mods() {
        return byName.values();
    }

    @Override
    public ClientMod mod(Key key) {
        return byName.get(key.asString());
    }
}
