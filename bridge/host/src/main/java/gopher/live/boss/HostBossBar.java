package gopher.live.boss;

import gopher.boot.HostContext;
import gopher.gen.BarPart;
import gopher.gen.BarFlag;
import gopher.live.Enums;
import gopher.live.Live;
import gopher.value.text.Texts;
import java.util.EnumSet;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import net.kyori.adventure.text.Component;
import org.bukkit.NamespacedKey;
import org.bukkit.boss.BarColor;
import org.bukkit.boss.BarStyle;
import org.bukkit.boss.BossBar;
import org.bukkit.boss.KeyedBossBar;
import org.bukkit.entity.Player;

/** A bar that a plugin has made. Any thread may change it. */
public abstract class HostBossBar implements BossBar {
    static final String CLASS = "org.bukkit.craftbukkit.boss.CraftBossBar";
    static final String KEYED = "org.bukkit.craftbukkit.boss.CraftKeyedBossbar";
    static final org.bukkit.boss.BarFlag[] FLAGS = {org.bukkit.boss.BarFlag.DARKEN_SKY,
        org.bukkit.boss.BarFlag.PLAY_BOSS_MUSIC, org.bukkit.boss.BarFlag.CREATE_FOG};

    private final WireBar bar = new WireBar();
    final Set<Player> players = new LinkedHashSet<>();
    final Set<org.bukkit.boss.BarFlag> flags = EnumSet.noneOf(org.bukkit.boss.BarFlag.class);
    private NamespacedKey key;
    Component title = Component.empty();
    BarColor color;
    BarStyle style;
    double progress = 1;
    boolean visible = true;

    public static BossBar of(String title, BarColor color, BarStyle style, org.bukkit.boss.BarFlag... flags) {
        return fill(HostContext.current().synthesizer().<HostBossBar>create(CLASS), null, title, color, style, flags);
    }

    static KeyedBossBar of(NamespacedKey key, String title, BarColor color, BarStyle style,
            org.bukkit.boss.BarFlag... flags) {
        return (KeyedBossBar) fill(HostContext.current().synthesizer().<HostBossBar>create(KEYED), key, title, color,
                style, flags);
    }

    private static HostBossBar fill(HostBossBar bar, NamespacedKey key, String title, BarColor color, BarStyle style,
            org.bukkit.boss.BarFlag... flags) {
        bar.key = key;
        bar.title = title == null ? Component.empty() : Texts.fromLegacy(title);
        bar.color = color;
        bar.style = style;
        bar.flags.addAll(List.of(flags));
        return bar;
    }

    private WireBar.Look look() {
        int bits = visible ? WireBar.bit(BarFlag.VISIBLE) : 0;
        for (org.bukkit.boss.BarFlag flag : flags) {
            bits |= bit(flag);
        }
        return new WireBar.Look(title, (float) progress, color.ordinal(), style.ordinal(), bits);
    }

    static int bit(org.bukkit.boss.BarFlag flag) {
        return 1 << Enums.number(FLAGS, flag);
    }

    /** Brings in what others have changed. */
    void follow() {}

    void changed(BarPart part) {
        if (!players.isEmpty()) {
            bar.update(look(), WireBar.bit(part));
        }
    }

    /** The player is among those who see it already. */
    void show(Player player) {
        if (players.size() == 1) {
            bar.create(look());
        }
        bar.add(player);
        Bars.watches(player, this, true);
    }

    void hide(Player player) {
        Bars.watches(player, this, false);
        bar.remove(player);
        if (players.isEmpty()) {
            bar.free();
        }
    }

    void hideFromAll() {
        players.forEach(player -> Bars.watches(player, this, false));
        bar.free();
    }

    public NamespacedKey getKey() {
        return key;
    }

    @Override
    public synchronized String getTitle() {
        follow();
        return Texts.toLegacy(title);
    }

    @Override
    public synchronized void setTitle(String title) {
        follow();
        Component wanted = title == null ? Component.empty() : Texts.fromLegacy(title);
        if (!wanted.equals(this.title)) {
            this.title = wanted;
            changed(BarPart.TITLE);
        }
    }

    @Override
    public synchronized BarColor getColor() {
        follow();
        return color;
    }

    @Override
    public synchronized void setColor(BarColor color) {
        follow();
        if (color != this.color) {
            this.color = color;
            changed(BarPart.STYLE);
        }
    }

    @Override
    public synchronized BarStyle getStyle() {
        follow();
        return style;
    }

    @Override
    public synchronized void setStyle(BarStyle style) {
        follow();
        if (style != this.style) {
            this.style = style;
            changed(BarPart.STYLE);
        }
    }

    @Override
    public synchronized void addFlag(org.bukkit.boss.BarFlag flag) {
        follow();
        if (flags.add(flag)) {
            changed(BarPart.FLAGS);
        }
    }

    @Override
    public synchronized void removeFlag(org.bukkit.boss.BarFlag flag) {
        follow();
        if (flags.remove(flag)) {
            changed(BarPart.FLAGS);
        }
    }

    @Override
    public synchronized boolean hasFlag(org.bukkit.boss.BarFlag flag) {
        follow();
        return flags.contains(flag);
    }

    @Override
    public synchronized double getProgress() {
        follow();
        return progress;
    }

    @Override
    public synchronized void setProgress(double progress) {
        follow();
        if (!(progress >= 0 && progress <= 1)) {
            throw new IllegalArgumentException("a bar cannot be filled to " + progress);
        }
        if (progress != this.progress) {
            this.progress = progress;
            changed(BarPart.VALUE);
        }
    }

    @Override
    public synchronized void addPlayer(Player player) {
        follow();
        if (Live.players().isCurrent(player) && players.add(player)) {
            show(player);
        }
    }

    @Override
    public synchronized void removePlayer(Player player) {
        follow();
        if (players.remove(player)) {
            hide(player);
        }
    }

    @Override
    public synchronized void removeAll() {
        follow();
        if (!players.isEmpty()) {
            hideFromAll();
            players.clear();
        }
    }

    @Override
    public synchronized List<Player> getPlayers() {
        follow();
        return List.copyOf(players);
    }

    @Override
    public synchronized boolean isVisible() {
        follow();
        return visible;
    }

    @Override
    public synchronized void setVisible(boolean visible) {
        follow();
        if (this.visible != visible) {
            this.visible = visible;
            changed(BarPart.FLAGS);
        }
    }

    @Override
    @SuppressWarnings("deprecation")
    public void show() {
        setVisible(true);
    }

    @Override
    @SuppressWarnings("deprecation")
    public void hide() {
        setVisible(false);
    }
}
