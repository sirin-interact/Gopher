package gopher.live.boss;

import gopher.boot.HostContext;
import gopher.gen.BarPart;
import gopher.live.Live;
import gopher.live.world.HostWorld;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.text.Texts;
import java.util.function.Supplier;
import org.bukkit.boss.BarColor;
import org.bukkit.boss.BarFlag;
import org.bukkit.boss.BarStyle;
import org.bukkit.boss.BossBar;
import org.bukkit.entity.Player;

/** The bar of a raid, a wither or a dragon. The core shows it to those nearby; plugins see and change what the server thread knows. */
public abstract class FightBar extends HostBossBar {
    static final String FIGHT = "org.bukkit.craftbukkit.boss.CraftFightBar";
    private static final String FIELD = "fightBar:";

    private Supplier<HostWorld> world;
    private String name;

    /** The name is dragon, raid:ID or wither:ENTITY. */
    public static BossBar of(Supplier<HostWorld> world, String name) {
        FightBar bar = HostContext.current().synthesizer().create(FIGHT);
        bar.world = world;
        bar.name = FIELD + name;
        bar.color = BarColor.WHITE;
        bar.style = BarStyle.SOLID;
        return bar;
    }

    @Override
    void follow() {
        if (!Live.onServerThread() || !(NbtReader.network(Live.core().worldGet(world.get().id(), name)) instanceof Compound now)
                || now.isEmpty()) {
            return;
        }
        title = Texts.fromNbt(now.get("title"));
        progress = Math.clamp(now.decimal("value", 0), 0, 1);
        color = BarColor.values()[now.integer("color", 0)];
        style = BarStyle.values()[now.integer("style", 0)];
        visible = !now.flag("hidden", false);
        flags.clear();
        for (BarFlag flag : FLAGS) {
            if ((now.integer("flags", 0) & bit(flag)) != 0) {
                flags.add(flag);
            }
        }
        players.clear();
        if (now.get("players") instanceof int[] ids) {
            for (int id : ids) {
                if (Live.entities().byId(id) instanceof Player player) {
                    players.add(player);
                }
            }
        }
    }

    private void tell(Compound change) {
        if (Live.onServerThread()) {
            Live.core().worldSet(world.get().id(), name, NbtWriter.network(change));
        } else {
            Live.nextTick(() -> tell(change));
        }
    }

    @Override
    void changed(BarPart part) {
        tell(switch (part) {
            case TITLE -> Compound.of("title", Texts.toNbt(title));
            case VALUE -> Compound.of("value", (float) progress);
            case STYLE -> Compound.of("color", color.ordinal()).with("style", style.ordinal());
            case FLAGS -> Compound.of("flags", flags.stream().mapToInt(HostBossBar::bit).sum()).with("hidden", (byte) (visible ? 0 : 1));
        });
    }

    @Override
    void show(Player player) {
        tell(Compound.of("show", player.getEntityId()));
    }

    @Override
    void hide(Player player) {
        tell(Compound.of("hide", player.getEntityId()));
    }

    @Override
    void hideFromAll() {
        players.forEach(this::hide);
    }
}
