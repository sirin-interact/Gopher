package gopher.live.boss;

import gopher.gen.BarPart;
import gopher.live.Live;
import gopher.live.world.HostWorld;
import gopher.value.data.Forms;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.text.Texts;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.NamespacedKey;
import org.bukkit.boss.BarColor;
import org.bukkit.boss.BarFlag;
import org.bukkit.boss.BarStyle;
import org.bukkit.entity.Player;

/**
 * A bar with a name. The core keeps it, because commands work with it as well and it outlasts the server. Threads of plugins see
 * what the server thread has seen last, and what they want happens in the next tick.
 */
public abstract class NamedBossBar extends HostBossBar {
    private static final String FIELD = "bossBar";
    private static final List<String> COLORS = List.of("pink", "blue", "red", "green", "yellow", "purple", "white");
    private static final List<String> STYLES = List.of("progress", "notched_6", "notched_10", "notched_12", "notched_20");
    private static final Map<BarFlag, String> SAVED = Map.of(BarFlag.DARKEN_SKY, "DarkenScreen",
            BarFlag.PLAY_BOSS_MUSIC, "PlayBossMusic", BarFlag.CREATE_FOG, "CreateWorldFog");

    private static Object read(String field) {
        return NbtReader.network(Live.core().worldGet(((HostWorld) Bukkit.getWorlds().getFirst()).id(), field));
    }

    static List<NamespacedKey> names() {
        List<NamespacedKey> names = new ArrayList<>();
        if (read("bossBars") instanceof List<?> all) {
            all.forEach(name -> names.add(NamespacedKey.fromString((String) name)));
        }
        return names;
    }

    static boolean isThere(NamespacedKey key) {
        return read(FIELD + ':' + key) instanceof Compound bar && !bar.isEmpty();
    }

    static void remove(NamespacedKey key) {
        tell(key, Compound.of("Gone", (byte) 1));
    }

    private static void tell(NamespacedKey key, Compound change) {
        if (Live.onServerThread()) {
            Live.core().serverSet(FIELD, NbtWriter.network(change.with("name", key.toString())));
        } else {
            Live.nextTick(() -> tell(key, change));
        }
    }

    private void tell(Compound change) {
        tell(getKey(), change);
    }

    @Override
    void follow() {
        if (!Live.onServerThread() || !(read(FIELD + ':' + getKey()) instanceof Compound bar) || bar.isEmpty()) {
            return;
        }
        title = Texts.fromNbt(bar.get("Name"));
        color = BarColor.values()[Math.max(COLORS.indexOf(bar.string("Color")), 0)];
        style = BarStyle.values()[Math.max(STYLES.indexOf(bar.string("Overlay")), 0)];
        progress = bar.decimal("Progress", 0);
        visible = bar.flag("Visible", true);
        SAVED.forEach((flag, name) -> {
            if (bar.flag(name, false)) {
                flags.add(flag);
            } else {
                flags.remove(flag);
            }
        });
        players.clear();
        for (Object id : bar.list("Players")) {
            Player player = id instanceof int[] parts ? Bukkit.getPlayer(Forms.uuid(parts)) : null;
            if (player != null) {
                players.add(player);
            }
        }
    }

    /** Puts it into the core in place of any that has the name. */
    void begin() {
        Compound all = Compound.of("Fresh", (byte) 1);
        for (BarPart part : BarPart.values()) {
            for (Map.Entry<String, Object> entry : saved(part).entries().entrySet()) {
                all = all.with(entry.getKey(), entry.getValue());
            }
        }
        tell(all);
    }

    private Compound saved(BarPart part) {
        return switch (part) {
            case TITLE -> Compound.of("Name", Texts.toNbt(title));
            case VALUE -> Compound.of("Progress", progress);
            case STYLE -> Compound.of("Color", COLORS.get(color.ordinal())).with("Overlay", STYLES.get(style.ordinal()));
            case FLAGS -> {
                Compound result = Compound.of("Visible", (byte) (visible ? 1 : 0));
                for (Map.Entry<BarFlag, String> flag : SAVED.entrySet()) {
                    result = result.with(flag.getValue(), (byte) (flags.contains(flag.getKey()) ? 1 : 0));
                }
                yield result;
            }
        };
    }

    @Override
    void changed(BarPart part) {
        tell(saved(part));
    }

    private void people(String what, UUID player) {
        tell(Compound.of(what, List.of(Forms.stored(player))));
    }

    @Override
    void show(Player player) {
        people("Come", player.getUniqueId());
    }

    @Override
    void hide(Player player) {
        people("Go", player.getUniqueId());
    }

    /** Also from those who are not here. */
    @Override
    public synchronized void removeAll() {
        players.clear();
        tell(Compound.of("Players", List.of()));
    }
}
