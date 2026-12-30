package gopher.live.event;

import gopher.gen.Events;
import gopher.live.boss.HostRaid;
import gopher.live.world.HostWorld;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import java.util.ArrayList;
import java.util.List;
import org.bukkit.entity.Player;
import org.bukkit.entity.Raider;
import org.bukkit.event.raid.RaidFinishEvent;
import org.bukkit.event.raid.RaidSpawnWaveEvent;
import org.bukkit.event.raid.RaidStopEvent;
import org.bukkit.event.raid.RaidTriggerEvent;

/** What becomes of raids. */
final class RaidEvents {
    private RaidEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.RaidCalled.NUMBER, RaidEvents::called, RaidTriggerEvent.class);
        bridge.on(Events.RaidWave.NUMBER, RaidEvents::arrived, RaidSpawnWaveEvent.class);
        bridge.on(Events.RaidDecided.NUMBER, RaidEvents::decided, RaidFinishEvent.class);
        bridge.on(Events.RaidEnds.NUMBER, RaidEvents::ended, RaidStopEvent.class);
    }

    private static HostRaid raid(HostWorld world, byte[] state) {
        return HostRaid.of(world, (Compound) NbtReader.network(state));
    }

    private static void called(Events.RaidCalled e) {
        HostWorld world = Wire.world(e.w());
        HostRaid raid = raid(world, e.raid());
        if (!EventBridge.call(e, new RaidTriggerEvent(raid, world, Wire.player(e.p()))) && !raid.isStarted() && raid.getActiveTicks() == 0) {
            HostRaid.forget(raid);
        }
    }

    /** One of them may lead the others. */
    private static void arrived(Events.RaidWave e) {
        HostWorld world = Wire.world(e.w());
        List<Raider> wave = new ArrayList<>();
        Raider leader = null;
        for (int id : e.wave()) {
            Raider raider = Wire.entity(id, Raider.class);
            wave.add(raider);
            if (leader == null && raider.isPatrolLeader()) {
                leader = raider;
            }
        }
        EventBridge.call(e, new RaidSpawnWaveEvent(raid(world, e.raid()), world, leader, wave));
    }

    private static void decided(Events.RaidDecided e) {
        HostWorld world = Wire.world(e.w());
        List<Player> heroes = new ArrayList<>();
        for (int id : e.heroes()) {
            heroes.add(Wire.player(id));
        }
        EventBridge.call(e, new RaidFinishEvent(raid(world, e.raid()), world, heroes));
    }

    private static void ended(Events.RaidEnds e) {
        HostWorld world = Wire.world(e.w());
        HostRaid raid = raid(world, e.raid());
        EventBridge.call(e, new RaidStopEvent(raid, world, RaidStopEvent.Reason.valueOf(e.why())));
        HostRaid.forget(raid);
    }
}
