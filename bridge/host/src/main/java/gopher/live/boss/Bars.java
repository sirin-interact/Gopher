package gopher.live.boss;

import gopher.boot.HostContext;
import gopher.gen.BarFlag;
import gopher.gen.BarPart;
import gopher.live.Live;
import gopher.synth.ClassSpec;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import net.kyori.adventure.bossbar.BossBar;
import net.kyori.adventure.bossbar.BossBarImplementation;
import net.kyori.adventure.bossbar.BossBarViewer;
import net.kyori.adventure.text.Component;
import org.bukkit.NamespacedKey;
import org.bukkit.boss.BarColor;
import org.bukkit.boss.BarStyle;
import org.bukkit.boss.KeyedBossBar;
import org.bukkit.entity.Player;

/** All boss bars of plugins: those with a name, and those of the text library with their viewers. */
public final class Bars {
    private static final String PROVIDER = BossBarImplementation.Provider.class.getName();
    private static final Map<NamespacedKey, KeyedBossBar> NAMED = new ConcurrentHashMap<>();
    /** What each player sees, for as long as the player does. */
    private static final Map<Player, Set<BossBar>> SEEN = new ConcurrentHashMap<>();
    private static final Map<Player, Set<HostBossBar>> WATCHED = new ConcurrentHashMap<>();

    private Bars() {}

    public static void install(HostContext context) {
        context.provider(PROVIDER, Provider.class.getName());
        context.synthesizer().register(ClassSpec.named(HostBossBar.CLASS).extending(HostBossBar.class.getName()));
        context.synthesizer().register(ClassSpec.named(HostBossBar.KEYED).extending(NamedBossBar.class.getName())
                .implementing(KeyedBossBar.class.getName()));
    }

    public static KeyedBossBar create(NamespacedKey key, String title, BarColor color, BarStyle style,
            org.bukkit.boss.BarFlag... flags) {
        KeyedBossBar bar = HostBossBar.of(key, title, color, style, flags);
        ((NamedBossBar) bar).begin();
        NAMED.put(key, bar);
        return bar;
    }

    /** Commands make and remove such bars, too. */
    public static KeyedBossBar get(NamespacedKey key) {
        if (!Live.onServerThread()) {
            return NAMED.get(key);
        }
        if (!NamedBossBar.isThere(key)) {
            NAMED.remove(key);
            return null;
        }
        return NAMED.computeIfAbsent(key, name -> HostBossBar.of(name, "", BarColor.WHITE, BarStyle.SOLID));
    }

    public static List<KeyedBossBar> named() {
        return Live.onServerThread() ? NamedBossBar.names().stream().map(Bars::get).filter(Objects::nonNull).toList()
                : List.copyOf(NAMED.values());
    }

    public static boolean remove(NamespacedKey key) {
        boolean known = get(key) != null;
        NAMED.remove(key);
        if (known) {
            NamedBossBar.remove(key);
        }
        return known;
    }

    /** Tasks of plugins often go on with a player who has left. Nobody would ever take the bar away from that one. */
    public static void show(BossBar bar, Player player) {
        if (Live.players().isCurrent(player)) {
            BossBarImplementation.get(bar, Shown.class).add(player);
        }
    }

    public static void hide(BossBar bar, Player player) {
        BossBarImplementation.get(bar, Shown.class).remove(player);
    }

    public static Iterable<? extends BossBar> of(Player player) {
        return Set.copyOf(SEEN.getOrDefault(player, Set.of()));
    }

    static void watches(Player player, HostBossBar bar, boolean on) {
        WATCHED.compute(player, (ignored, known) -> {
            Set<HostBossBar> bars = known == null ? ConcurrentHashMap.newKeySet() : known;
            if (on) {
                bars.add(bar);
            } else {
                bars.remove(bar);
            }
            return bars.isEmpty() ? null : bars;
        });
    }

    /** Whoever comes back is somebody new, to whom a plugin has to show its bars again. */
    public static void left(Player player) {
        for (BossBar bar : of(player)) {
            hide(bar, player);
        }
        for (HostBossBar bar : Set.copyOf(WATCHED.getOrDefault(player, Set.of()))) {
            bar.removePlayer(player);
        }
    }

    /** Found by the text library when the first bar is shown. */
    public abstract static class Provider {
        public BossBarImplementation create(BossBar bar) {
            return new Shown(bar);
        }
    }

    public static final class Shown implements BossBarImplementation, BossBar.Listener {
        private final BossBar bar;
        private final WireBar wire = new WireBar();
        private final Set<Player> viewers = new LinkedHashSet<>();

        Shown(BossBar bar) {
            this.bar = bar;
        }

        private WireBar.Look look() {
            int bits = WireBar.bit(BarFlag.VISIBLE);
            for (BossBar.Flag flag : bar.flags()) {
                bits |= switch (flag) {
                    case DARKEN_SCREEN -> WireBar.bit(BarFlag.DARKSKY);
                    case PLAY_BOSS_MUSIC -> WireBar.bit(BarFlag.MUSIC);
                    case CREATE_WORLD_FOG -> WireBar.bit(BarFlag.FOG);
                };
            }
            return new WireBar.Look(bar.name(), bar.progress(), bar.color().ordinal(), bar.overlay().ordinal(), bits);
        }

        synchronized void add(Player player) {
            if (viewers.isEmpty()) {
                wire.create(look());
                bar.addListener(this);
            }
            if (viewers.add(player)) {
                wire.add(player);
                SEEN.computeIfAbsent(player, ignored -> ConcurrentHashMap.newKeySet()).add(bar);
            }
        }

        synchronized void remove(Player player) {
            if (!viewers.remove(player)) {
                return;
            }
            SEEN.computeIfPresent(player, (ignored, bars) -> {
                bars.remove(bar);
                return bars.isEmpty() ? null : bars;
            });
            wire.remove(player);
            if (viewers.isEmpty()) {
                bar.removeListener(this);
                wire.free();
            }
        }

        @Override
        public synchronized Iterable<? extends BossBarViewer> viewers() {
            return new ArrayList<>(viewers);
        }

        private synchronized void changed(BarPart part) {
            if (!viewers.isEmpty()) {
                wire.update(look(), WireBar.bit(part));
            }
        }

        @Override
        public void bossBarNameChanged(BossBar bar, Component before, Component now) {
            changed(BarPart.TITLE);
        }

        @Override
        public void bossBarProgressChanged(BossBar bar, float before, float now) {
            changed(BarPart.VALUE);
        }

        @Override
        public void bossBarColorChanged(BossBar bar, BossBar.Color before, BossBar.Color now) {
            changed(BarPart.STYLE);
        }

        @Override
        public void bossBarOverlayChanged(BossBar bar, BossBar.Overlay before, BossBar.Overlay now) {
            changed(BarPart.STYLE);
        }

        @Override
        public void bossBarFlagsChanged(BossBar bar, Set<BossBar.Flag> added, Set<BossBar.Flag> removed) {
            changed(BarPart.FLAGS);
        }
    }
}
