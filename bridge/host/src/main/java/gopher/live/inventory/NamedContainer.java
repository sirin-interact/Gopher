package gopher.live.inventory;

import gopher.boot.HostContext;
import gopher.synth.ClassSpec;
import gopher.synth.Synthesizer;
import gopher.value.text.Texts;
import net.kyori.adventure.text.Component;

/** What plugins find inside an inventory that one of them has made. Some change the title in there before they open the window. */
public abstract class NamedContainer {
    private static final String CLASS = "org.bukkit.craftbukkit.inventory.CraftInventoryCustom$MinecraftInventory";

    private String given;

    public abstract String field$title();

    public abstract void field$title(String title);

    static void install(Synthesizer synthesizer) {
        synthesizer.register(ClassSpec.named(CLASS).extending(NamedContainer.class.getName()).field("title", String.class.getName()));
    }

    static NamedContainer of(Component title) {
        NamedContainer container = HostContext.current().synthesizer().create(CLASS);
        container.given = Texts.toLegacy(title);
        container.field$title(container.given);
        return container;
    }

    /** The title that a plugin has put here, or the usual one. */
    Component titleOr(Component usual) {
        String now = field$title();
        return now == null || now.equals(given) ? usual : Texts.fromPlainLegacy(now);
    }
}
