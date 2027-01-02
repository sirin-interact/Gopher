package ranger;

import com.destroystokyo.paper.event.entity.CreeperIgniteEvent;
import com.destroystokyo.paper.event.entity.EndermanAttackPlayerEvent;
import com.destroystokyo.paper.event.entity.EntityJumpEvent;
import com.destroystokyo.paper.event.entity.EntityPathfindEvent;
import com.destroystokyo.paper.event.entity.SlimePathfindEvent;
import com.destroystokyo.paper.event.entity.SlimeTargetLivingEntityEvent;
import io.papermc.paper.event.entity.WardenAngerChangeEvent;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Raid;
import org.bukkit.World;
import org.bukkit.boss.BarColor;
import org.bukkit.boss.BossBar;
import org.bukkit.boss.DragonBattle;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.AnimalTamer;
import org.bukkit.entity.EnderDragon;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.entity.Tameable;
import org.bukkit.entity.Wither;
import org.bukkit.event.Cancellable;
import org.bukkit.event.Event;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.BatToggleSleepEvent;
import org.bukkit.event.entity.EnderDragonChangePhaseEvent;
import org.bukkit.event.entity.EntityBreedEvent;
import org.bukkit.event.entity.EntityEnterBlockEvent;
import org.bukkit.event.entity.EntitySpellCastEvent;
import org.bukkit.event.entity.EntityTameEvent;
import org.bukkit.event.entity.EntityTransformEvent;
import org.bukkit.event.entity.HorseJumpEvent;
import org.bukkit.event.entity.PigZombieAngerEvent;
import org.bukkit.event.entity.PiglinBarterEvent;
import org.bukkit.event.entity.StriderTemperatureChangeEvent;
import org.bukkit.event.entity.VillagerCareerChangeEvent;
import org.bukkit.event.raid.RaidEvent;
import org.bukkit.event.raid.RaidFinishEvent;
import org.bukkit.event.raid.RaidSpawnWaveEvent;
import org.bukkit.event.raid.RaidStopEvent;
import org.bukkit.event.raid.RaidTriggerEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.plugin.java.JavaPlugin;

/** Says what it hears of the ways of mobs, refuses some on demand and changes others. */
public final class RangerPlugin extends JavaPlugin implements Listener {
    private static final List<Class<? extends Event>> EVENTS = List.of(EntityTameEvent.class, PiglinBarterEvent.class,
            HorseJumpEvent.class, EntityEnterBlockEvent.class, EntitySpellCastEvent.class, PigZombieAngerEvent.class,
            WardenAngerChangeEvent.class, BatToggleSleepEvent.class, StriderTemperatureChangeEvent.class,
            EntityTransformEvent.class, EntityBreedEvent.class, RaidTriggerEvent.class, RaidSpawnWaveEvent.class,
            RaidStopEvent.class, RaidFinishEvent.class, EnderDragonChangePhaseEvent.class, CreeperIgniteEvent.class,
            EntityJumpEvent.class, EntityPathfindEvent.class, SlimePathfindEvent.class, EndermanAttackPlayerEvent.class,
            VillagerCareerChangeEvent.class);

    private final Set<String> said = new HashSet<>();
    private final Set<String> refused = new HashSet<>();

    @Override
    public void onEnable() {
        List<Class<? extends Event>> events = new ArrayList<>(EVENTS);
        if (Fuses.event() != null) {
            events.add(Fuses.event());
        }
        for (Class<? extends Event> event : events) {
            getServer().getPluginManager().registerEvent(event, this, EventPriority.NORMAL, (listener, heard) -> {
                if (heard.getClass() == event || event.isInstance(heard) && event != Fuses.event()) {
                    hear(heard);
                }
            }, this);
        }
    }

    private void hear(Event event) {
        boolean no = event instanceof Cancellable && refused.contains(event.getEventName());
        if (no) {
            ((Cancellable) event).setCancelled(true);
        }
        say((no ? "Refused " : "Heard ") + event.getEventName() + ' ' + describe(event));
    }

    private void say(String line) {
        if (said.add(line)) {
            getLogger().info(line);
        }
    }

    private static String name(Object who) {
        return who == null ? "nobody" : who instanceof Player player ? player.getName()
                : who instanceof Entity entity ? entity.getType().name() : ((AnimalTamer) who).getName();
    }

    private String describe(Event event) {
        if (event.getClass() == Fuses.event()) {
            return Fuses.longer(this, event);
        }
        return switch (event) {
            case EntityTameEvent e -> name(e.getEntity()) + " by " + name(e.getOwner()) + ' ' + ((Tameable) e.getEntity()).isTamed();
            case PiglinBarterEvent e -> {
                boolean some = !e.getOutcome().isEmpty();
                e.getOutcome().clear();
                e.getOutcome().add(new ItemStack(Material.DIAMOND, 7));
                yield name(e.getEntity()) + " for " + e.getInput().getType() + ' ' + e.getInput().getAmount() + ' ' + some;
            }
            case HorseJumpEvent e -> name(e.getEntity()) + ' ' + e.getPower();
            case EntityEnterBlockEvent e -> name(e.getEntity()) + ' ' + e.getBlock().getType();
            case EntitySpellCastEvent e -> name(e.getEntity()) + (e.getSpell().ordinal() > 0 ? " casts" : " does nothing");
            case PigZombieAngerEvent e -> {
                boolean long_ = e.getNewAnger() > 300;
                e.setNewAnger(40);
                yield name(e.getEntity()) + " at " + name(e.getTarget()) + ' ' + long_;
            }
            case WardenAngerChangeEvent e -> {
                String text = name(e.getEntity()) + " at " + name(e.getTarget()) + " from " + e.getOldAnger() + " to " + e.getNewAnger();
                e.setNewAnger(42);
                yield text;
            }
            case BatToggleSleepEvent e -> name(e.getEntity()) + ' ' + e.isAwake();
            case StriderTemperatureChangeEvent e -> name(e.getEntity()) + ' ' + e.isShivering();
            case EntityTransformEvent e -> name(e.getEntity()) + ' ' + e.getTransformReason() + " into " + name(e.getTransformedEntity());
            case EntityBreedEvent e -> name(e.getEntity()) + " of " + name(e.getMother()) + " by " + name(e.getBreeder());
            case CreeperIgniteEvent e -> name(e.getEntity()) + ' ' + e.isIgnited();
            case EntityJumpEvent e -> name(e.getEntity());
            case EntityPathfindEvent e -> name(e.getEntity()) + " after " + name(e.getTargetEntity());
            case SlimeTargetLivingEntityEvent e -> name(e.getEntity()) + " after " + name(e.getTarget());
            case SlimePathfindEvent e -> name(e.getEntity());
            case EndermanAttackPlayerEvent e -> {
                boolean starts = !e.isCancelled();
                e.setCancelled(false);
                yield name(e.getEntity()) + " at " + name(e.getPlayer()) + ' ' + starts;
            }
            case VillagerCareerChangeEvent e -> e.getProfession().getKey().getKey() + ' ' + e.getReason();
            case RaidTriggerEvent e -> name(e.getPlayer()) + ' ' + about(e);
            case RaidSpawnWaveEvent e -> name(e.getPatrolLeader()) + ' ' + (e.getRaiders().size() > 3) + ' '
                    + e.getRaiders().getFirst().getRaid().equals(e.getRaid()) + ' ' + about(e);
            case RaidStopEvent e -> e.getReason() + " " + e.getRaid().getStatus();
            case RaidFinishEvent e -> e.getWinners().stream().map(Player::getName).toList() + " " + e.getRaid().getStatus();
            case EnderDragonChangePhaseEvent e -> e.getCurrentPhase() + " to " + e.getNewPhase();
            default -> "";
        };
    }

    private static String about(RaidEvent event) {
        Raid raid = event.getRaid();
        return raid.getStatus() + " " + raid.getSpawnedGroups() + ' ' + raid.isStarted() + ' ' + raid.getBadOmenLevel();
    }

    @Override
    public boolean onCommand(CommandSender sender, Command command, String label, String[] arguments) {
        switch (arguments[0]) {
            case "refuse" -> refused.add(arguments[1]);
            case "allow" -> refused.remove(arguments[1]);
            case "fuses" -> {
                Fuses.light(this);
                return true;
            }
            case "raid" -> {
                raid();
                return true;
            }
            case "dragon" -> {
                dragon();
                return true;
            }
            case "goals" -> {
                new Shepherd(this).goals();
                return true;
            }
            case "doors" -> {
                new Shepherd(this).doors();
                return true;
            }
            case "walk" -> {
                new Shepherd(this).walk();
                return true;
            }
            case "bar" -> {
                bar();
                return true;
            }
            default -> {
                new Census(this).take(arguments[0]);
                return true;
            }
        }
        getLogger().info("Now to " + arguments[0] + ' ' + arguments[1]);
        return true;
    }

    /** Looks at the raid that goes on, and changes it. */
    private void raid() {
        World world = getServer().getWorlds().getFirst();
        Player alice = getServer().getOnlinePlayers().iterator().next();
        Raid raid = world.locateNearestRaid(alice.getLocation(), 100);
        NamespacedKey note = new NamespacedKey(this, "note");
        raid.getPersistentDataContainer().set(note, PersistentDataType.STRING, "kept");
        raid.setBadOmenLevel(3);
        Raid same = world.getRaid(raid.getId());
        getLogger().info("The raid " + world.getRaids().size() + ' ' + (same == raid) + ' ' + raid.getBadOmenLevel() + ' '
                + raid.getTotalGroups() + ' ' + raid.getTotalWaves() + ' ' + (raid.getRaiders().size() > 3) + ' '
                + (raid.getTotalHealth() > 50) + ' ' + raid.getPersistentDataContainer().get(note, PersistentDataType.STRING)
                + ' ' + raid.getHeroes().size() + ' ' + raid.getBossBar().getPlayers().contains(alice));
        raid.getBossBar().setColor(BarColor.GREEN);
        getLogger().info("Its bar is " + raid.getBossBar().getColor() + ' ' + raid.getBossBar().getStyle());
        raid.setBadOmenLevel(1);
        raid.setTotalWaves(1);
    }

    private void bar() {
        World world = getServer().getWorlds().getFirst();
        Player alice = getServer().getOnlinePlayers().iterator().next();
        Wither wither = world.getEntitiesByClass(Wither.class).iterator().next();
        wither.setTarget(alice);
        getLogger().info("The wither hunts " + name(wither.getTarget()));
        BossBar bar = wither.getBossBar();
        bar.setTitle("Mine");
        bar.setVisible(false);
        getLogger().info("The wither has " + bar.getTitle() + ' ' + bar.getColor() + ' ' + bar.isVisible() + ' ' + bar.getPlayers().size());
        bar.setVisible(true);
        getServer().getScheduler().runTaskLater(this, () -> {
            getLogger().info("Its bar is back for " + bar.getPlayers().contains(alice) + ' ' + bar.getTitle());
            bar.removePlayer(alice);
        }, 5);
        getServer().getScheduler().runTaskLater(this, () -> getLogger().info("Then it is gone for " + bar.getPlayers().isEmpty()), 10);
    }

    private void dragon() {
        World end = getServer().getWorlds().stream().filter(each -> each.getEnvironment() == World.Environment.THE_END).findFirst().orElseThrow();
        DragonBattle battle = end.getEnderDragonBattle();
        EnderDragon dragon = battle.getEnderDragon();
        getLogger().info("The fight " + (getServer().getWorlds().getFirst().getEnderDragonBattle() == null) + ' '
                + (dragon.getDragonBattle() == battle) + ' ' + (battle.getEndPortalLocation() != null) + ' '
                + battle.hasBeenPreviouslyKilled() + ' ' + battle.getRespawnPhase() + ' ' + battle.getHealingCrystals().size()
                + ' ' + battle.getGatewayCount() + ' ' + (dragon.getBossBar() == battle.getBossBar()));
        battle.setPreviouslyKilled(true);
        dragon.setPhase(EnderDragon.Phase.FLY_TO_PORTAL);
        getLogger().info("The dragon goes " + dragon.getPhase() + ' ' + battle.hasBeenPreviouslyKilled() + ' ' + battle.spawnNewGateway()
                + ' ' + battle.getGatewayCount() + ' ' + battle.getBossBar().getTitle());
    }
}
