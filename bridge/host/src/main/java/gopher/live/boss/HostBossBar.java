package gopher.live.boss;

import gopher.boot.HostContext;
import gopher.gen.BarPart;
import gopher.gen.BarFlag;
import gopher.live.Enums;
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
    private static final org.bukkit.boss.BarFlag[] FLAGS = {org.bukkit.boss.BarFlag.DARKEN_SKY,
        org.bukkit.boss.BarFlag.PLAY_BOSS_MUSIC, org.bukkit.boss.BarFlag.CREATE_FOG};

    private final WireBar bar = new WireBar();
    private final Set<Player> players = new LinkedHashSet<>();
    private final Set<org.bukkit.boss.BarFlag> flags = EnumSet.noneOf(org.bukkit.boss.BarFlag.class);
    private NamespacedKey key;
    private Component title = Component.empty();
    private BarColor color;
    private BarStyle style;
    private double progress = 1;
    private boolean visible = true;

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
            bits |= 1 << Enums.number(FLAGS, flag);
        }
        return new WireBar.Look(title, (float) progress, color.ordinal(), style.ordinal(), bits);
    }

    private void changed(BarPart part) {
        if (!players.isEmpty()) {
            bar.update(look(), WireBar.bit(part));
        }
    }

    public NamespacedKey getKey() {
        return key;
    }

    @Override
    public synchronized String getTitle() {
        return Texts.toLegacy(title);
    }

    @Override
    public synchronized void setTitle(String title) {
        this.title = title == null ? Component.empty() : Texts.fromLegacy(title);
        changed(BarPart.TITLE);
    }

    @Override
    public synchronized BarColor getColor() {
        return color;
    }

    @Override
    public synchronized void setColor(BarColor color) {
        this.color = color;
        changed(BarPart.STYLE);
    }

    @Override
    public synchronized BarStyle getStyle() {
        return style;
    }

    @Override
    public synchronized void setStyle(BarStyle style) {
        this.style = style;
        changed(BarPart.STYLE);
    }

    @Override
    public synchronized void addFlag(org.bukkit.boss.BarFlag flag) {
        if (flags.add(flag)) {
            changed(BarPart.FLAGS);
        }
    }

    @Override
    public synchronized void removeFlag(org.bukkit.boss.BarFlag flag) {
        if (flags.remove(flag)) {
            changed(BarPart.FLAGS);
        }
    }

    @Override
    public synchronized boolean hasFlag(org.bukkit.boss.BarFlag flag) {
        return flags.contains(flag);
    }

    @Override
    public synchronized double getProgress() {
        return progress;
    }

    @Override
    public synchronized void setProgress(double progress) {
        if (!(progress >= 0 && progress <= 1)) {
            throw new IllegalArgumentException("Progress must be between 0.0 and 1.0 (" + progress + ")");
        }
        this.progress = progress;
        changed(BarPart.VALUE);
    }

    @Override
    public synchronized void addPlayer(Player player) {
        if (!player.isOnline()) {
            return;
        }
        if (players.isEmpty()) {
            bar.create(look());
        }
        if (players.add(player)) {
            bar.add(player);
        }
    }

    @Override
    public synchronized void removePlayer(Player player) {
        if (players.remove(player)) {
            bar.remove(player);
            if (players.isEmpty()) {
                bar.free();
            }
        }
    }

    @Override
    public synchronized void removeAll() {
        if (!players.isEmpty()) {
            players.clear();
            bar.free();
        }
    }

    /** Whoever left in the meantime does not count. */
    @Override
    public synchronized List<Player> getPlayers() {
        for (Player player : List.copyOf(players)) {
            if (!player.isOnline()) {
                removePlayer(player);
            }
        }
        return List.copyOf(players);
    }

    @Override
    public synchronized boolean isVisible() {
        return visible;
    }

    @Override
    public synchronized void setVisible(boolean visible) {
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
