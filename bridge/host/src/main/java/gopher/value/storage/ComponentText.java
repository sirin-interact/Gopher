package gopher.value.storage;

import gopher.value.Values;
import gopher.value.component.ComponentShapes;
import gopher.value.nbt.Compound;
import gopher.value.nbt.SnbtParser;

/** The list of components that commands accept behind the name of an item. */
public final class ComponentText {
    private ComponentText() {}

    /** Reads [name=value,!name] from this position to the end of the text. */
    public static Compound parse(String text, int position) {
        Compound.Builder components = Compound.builder();
        SnbtParser in = new SnbtParser(text, position);
        in.require('[');
        while (!in.skip(']')) {
            boolean removed = in.skip('!');
            String name = name(in);
            if (removed) {
                components.put(ComponentShapes.REMOVED + name, Compound.EMPTY);
            } else {
                in.require('=');
                components.put(name, in.value());
            }
            if (!in.skip(',') && in.peek() != ']') {
                throw in.error("expected ',' or ']'");
            }
        }
        in.requireEnd();
        return Values.current().shapes().normalisePatch(components.build());
    }

    private static String name(SnbtParser in) {
        String name = in.name();
        return name.indexOf(':') < 0 ? "minecraft:" + name : name;
    }
}
