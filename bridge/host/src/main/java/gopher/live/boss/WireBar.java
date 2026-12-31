package gopher.live.boss;

import gopher.gen.BarPart;
import gopher.live.Live;
import gopher.value.text.Texts;
import java.util.UUID;
import net.kyori.adventure.text.Component;
import org.bukkit.entity.Player;

/** A bar in the core. It exists there from the first viewer to the last. */
final class WireBar {
    private static final int[] NOBODY = {};
    private static final byte[] UNCHANGED = Texts.toBytes(Component.empty());

    /** What a bar looks like. The numbers are those of the bridge. */
    record Look(Component title, float progress, int color, int style, int flags) {}

    private final UUID id = UUID.randomUUID();

    static int bit(Enum<?> part) {
        return 1 << part.ordinal();
    }

    void create(Look look) {
        Live.core().barCreate(id, Texts.toBytes(look.title), look.color, look.style, look.flags);
        update(look, bit(BarPart.VALUE));
    }

    void update(Look look, int parts) {
        byte[] title = (parts & bit(BarPart.TITLE)) == 0 ? UNCHANGED : Texts.toBytes(look.title);
        Live.core().barUpdate(id, parts, title, look.progress, look.color, look.style, look.flags);
    }

    void add(Player player) {
        Live.core().barViewers(id, new int[] {player.getEntityId()}, NOBODY);
    }

    void remove(Player player) {
        Live.core().barViewers(id, NOBODY, new int[] {player.getEntityId()});
    }


    void free() {
        Live.core().barFree(id);
    }
}
