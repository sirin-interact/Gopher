package gopher.live.event;

import com.destroystokyo.paper.event.brigadier.AsyncPlayerSendCommandsEvent;
import com.destroystokyo.paper.event.player.PlayerConnectionCloseEvent;
import com.destroystokyo.paper.event.player.PlayerPostRespawnEvent;
import com.destroystokyo.paper.event.player.PlayerTeleportEndGatewayEvent;
import com.mojang.brigadier.builder.LiteralArgumentBuilder;
import com.mojang.brigadier.tree.RootCommandNode;
import gopher.boot.HostSettings;
import gopher.gen.Action;
import gopher.gen.BedResult;
import gopher.gen.DeathCry;
import gopher.gen.Events;
import gopher.gen.Fishing;
import gopher.gen.Item;
import gopher.gen.KickCause;
import gopher.gen.Loc;
import gopher.gen.ModeCause;
import gopher.gen.QuitReason;
import gopher.gen.Toggle;
import gopher.live.Enums;
import gopher.live.Live;
import gopher.live.boss.Bars;
import gopher.live.entity.Teleports;
import gopher.live.player.HostPlayer;
import gopher.live.world.Places;
import gopher.live.world.Worlds;
import gopher.nms.Internals;
import gopher.value.data.DialogCallbacks;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import io.papermc.paper.block.bed.BedEnterAction;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import io.papermc.paper.event.player.PlayerCustomClickEvent;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.function.Consumer;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.TranslatableComponent;
import org.bukkit.Bukkit;
import org.bukkit.GameMode;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.block.EndGateway;
import org.bukkit.damage.DamageSource;
import org.bukkit.entity.Entity;
import org.bukkit.entity.FishHook;
import org.bukkit.entity.Player;
import org.bukkit.event.entity.FoodLevelChangeEvent;
import org.bukkit.event.entity.PlayerDeathEvent;
import org.bukkit.event.player.PlayerBedEnterEvent;
import org.bukkit.event.player.PlayerBucketEmptyEvent;
import org.bukkit.event.player.PlayerBucketEvent;
import org.bukkit.event.player.PlayerBucketFillEvent;
import org.bukkit.event.player.PlayerChangedWorldEvent;
import org.bukkit.event.player.PlayerCommandPreprocessEvent;
import org.bukkit.event.player.PlayerCommandSendEvent;
import org.bukkit.event.player.PlayerDropItemEvent;
import org.bukkit.event.player.PlayerFishEvent;
import org.bukkit.event.player.PlayerGameModeChangeEvent;
import org.bukkit.event.player.PlayerInteractAtEntityEvent;
import org.bukkit.event.player.PlayerInteractEntityEvent;
import org.bukkit.event.player.PlayerInteractEvent;
import org.bukkit.event.player.PlayerItemConsumeEvent;
import org.bukkit.event.player.PlayerItemHeldEvent;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.player.PlayerKickEvent;
import org.bukkit.event.player.PlayerMoveEvent;
import org.bukkit.event.player.PlayerPortalEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.event.player.PlayerRespawnEvent;
import org.bukkit.event.player.PlayerSwapHandItemsEvent;
import org.bukkit.event.player.PlayerTeleportEvent;
import org.bukkit.event.player.PlayerToggleFlightEvent;
import org.bukkit.event.player.PlayerToggleSneakEvent;
import org.bukkit.event.player.PlayerToggleSprintEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.messaging.Messenger;

/** What players do and what happens to them. */
final class PlayerEvents {
    static final String REGISTER = "minecraft:register";
    static final String UNREGISTER = "minecraft:unregister";
    /** What the client has registered before it came into the game. */
    private static final String KNOWN = "gopher:channels";
    private static final PlayerQuitEvent.QuitReason[] QUITS = Enums.table(
            PlayerQuitEvent.QuitReason.class, QuitReason.values(), PlayerQuitEvent.QuitReason.DISCONNECTED);
    private static final org.bukkit.event.block.Action[] ACTIONS =
            Enums.table(org.bukkit.event.block.Action.class, Action.values(), null);
    private static final PlayerKickEvent.Cause[] KICKS =
            Enums.table(PlayerKickEvent.Cause.class, KickCause.values(), PlayerKickEvent.Cause.UNKNOWN);
    private static final PlayerGameModeChangeEvent.Cause[] MODES = Enums.table(
            PlayerGameModeChangeEvent.Cause.class, ModeCause.values(), PlayerGameModeChangeEvent.Cause.UNKNOWN);
    private static final PlayerFishEvent.State[] FISHING =
            Enums.table(PlayerFishEvent.State.class, Fishing.values(), PlayerFishEvent.State.FISHING);
    static final PlayerBedEnterEvent.BedEnterResult[] BEDS = Enums.table(
            PlayerBedEnterEvent.BedEnterResult.class, BedResult.values(), PlayerBedEnterEvent.BedEnterResult.OTHER_PROBLEM);

    private PlayerEvents() {}

    static void register(EventBridge bridge) {
        bridge.on(Events.PlayerJoin.NUMBER, PlayerEvents::join, PlayerJoinEvent.class);
        bridge.on(Events.PlayerQuit.NUMBER, PlayerEvents::quit, PlayerQuitEvent.class, PlayerConnectionCloseEvent.class);
        bridge.always(Events.PlayerQuit.NUMBER);
        bridge.on(Events.PlayerInteract.NUMBER, PlayerEvents::interact, PlayerInteractEvent.class);
        bridge.on(Events.PlayerMove.NUMBER, PlayerEvents::move, PlayerMoveEvent.class);
        bridge.on(Events.PlayerTeleport.NUMBER, PlayerEvents::teleport, PlayerTeleportEvent.class,
                PlayerTeleportEndGatewayEvent.class);
        bridge.on(Events.PlayerChangedWorld.NUMBER, PlayerEvents::changedWorld, PlayerChangedWorldEvent.class);
        bridge.on(Events.PlayerDeath.NUMBER, PlayerEvents::death, PlayerDeathEvent.class);
        bridge.on(Events.PlayerCommandPreprocess.NUMBER, PlayerEvents::command, PlayerCommandPreprocessEvent.class);
        bridge.on(Events.PlayerRespawn.NUMBER, PlayerEvents::respawn, PlayerRespawnEvent.class,
                PlayerPostRespawnEvent.class);
        bridge.on(Events.PlayerDropItem.NUMBER, PlayerEvents::drop, PlayerDropItemEvent.class);
        bridge.on(Events.PlayerInteractEntity.NUMBER, PlayerEvents::interactEntity, PlayerInteractEntityEvent.class,
                PlayerInteractAtEntityEvent.class);
        bridge.on(Events.PlayerFish.NUMBER, PlayerEvents::fish, PlayerFishEvent.class);
        bridge.on(Events.PlayerGameModeChange.NUMBER, PlayerEvents::mode, PlayerGameModeChangeEvent.class);
        bridge.on(Events.FoodLevelChange.NUMBER, PlayerEvents::food, FoodLevelChangeEvent.class);
        bridge.on(Events.PlayerBucket.NUMBER, PlayerEvents::bucket, PlayerBucketFillEvent.class,
                PlayerBucketEmptyEvent.class);
        bridge.on(Events.PlayerCommandSend.NUMBER, PlayerEvents::commands, PlayerCommandSendEvent.class, AsyncPlayerSendCommandsEvent.class);
        bridge.on(Events.PlayerItemHeld.NUMBER, PlayerEvents::held, PlayerItemHeldEvent.class);
        bridge.on(Events.PlayerSwapHands.NUMBER, PlayerEvents::swap, PlayerSwapHandItemsEvent.class);
        bridge.on(Events.PluginMessage.NUMBER, PlayerEvents::message);
        bridge.always(Events.PluginMessage.NUMBER);
        bridge.on(Events.PlayerKick.NUMBER, PlayerEvents::kick, PlayerKickEvent.class);
        bridge.on(Events.PlayerBedEnter.NUMBER, PlayerEvents::bed, PlayerBedEnterEvent.class);
        bridge.on(Events.PlayerItemConsume.NUMBER, PlayerEvents::consume, PlayerItemConsumeEvent.class);
        bridge.on(Events.PlayerPortal.NUMBER, PlayerEvents::portal, PlayerPortalEvent.class);
        bridge.on(Events.PlayerCustomClick.NUMBER, PlayerEvents::customClick, PlayerCustomClickEvent.class);
        bridge.always(Events.PlayerCustomClick.NUMBER);
        bridge.on(Events.PlayerToggle.NUMBER, PlayerEvents::toggle, PlayerToggleSneakEvent.class,
                PlayerToggleSprintEvent.class, PlayerToggleFlightEvent.class);
    }

    /** Buttons that run plugin code are for the host itself, all others for the listeners of plugins. */
    private static void customClick(Events.PlayerCustomClick e) {
        Player player = Wire.player(e.p());
        Object payload = e.data() == null || e.data().length == 0 ? null : NbtReader.network(e.data());
        if (!DialogCallbacks.run(e.id(), payload instanceof Compound answers ? answers : Compound.EMPTY, player)) {
            EventBridge.call(e, new CustomClick(Key.key(e.id()), player.getConnection(), payload));
        }
    }

    private static void join(Events.PlayerJoin e) {
        Component message = Wire.text(e.message());
        PlayerJoinEvent event = new PlayerJoinEvent(Wire.player(e.p()), message);
        EventBridge.call(e, event);
        if (event.joinMessage() != message) {
            e.message(Wire.text(event.joinMessage()));
        }
    }

    private static void quit(Events.PlayerQuit e) {
        HostPlayer player = Wire.player(e.p());
        player.leaves();
        Internals.leaving(player);
        Component usual = Wire.text(e.message());
        Component message = HostSettings.QUIT_DISPLAYED ? displayed(usual, player.displayName()) : usual;
        PlayerQuitEvent event = new PlayerQuitEvent(player, message, QUITS[e.reason()]);
        EventBridge.call(e, event);
        if (event.quitMessage() != usual) {
            e.message(Wire.text(event.quitMessage()));
        }
        LoginEvents.closed(player);
        left(player);
    }

    /** Keeps what plugins may still ask for once the player has gone, and takes the bars away. */
    static void left(HostPlayer player) {
        player.remember();
        Bars.left(player);
    }

    /** The message of the game with another name. */
    private static Component displayed(Component message, Component name) {
        return message instanceof TranslatableComponent text && text.arguments().size() == 1
                ? text.arguments(name) : message;
    }

    private static void kick(Events.PlayerKick e) {
        Component reason = Wire.text(e.reason());
        Component leave = Wire.text(e.leave());
        PlayerKickEvent event = new PlayerKickEvent(Wire.player(e.p()), reason, leave, KICKS[e.cause()]);
        EventBridge.call(e, event);
        if (event.reason() != reason) {
            e.reason(Wire.text(event.reason()));
        }
        if (event.leaveMessage() != leave) {
            e.leave(Wire.text(event.leaveMessage()));
        }
    }

    /** The block and the hand can be refused one by one. Refusing both is the same as cancelling. */
    private static void interact(Events.PlayerInteract e) {
        HostPlayer player = Wire.player(e.p());
        org.bukkit.event.block.Action action = ACTIONS[e.action()];
        Block block = action == org.bukkit.event.block.Action.LEFT_CLICK_AIR
                || action == org.bukkit.event.block.Action.RIGHT_CLICK_AIR ? null : Wire.block(player, e.block());
        PlayerInteractEvent event = new PlayerInteractEvent(player, action,
                player.getInventory().held(e.hand(), e.held()), block, Places.face(e.face()), Wire.hand(e.hand()),
                action == org.bukkit.event.block.Action.RIGHT_CLICK_BLOCK ? Wire.vector(e.at()) : null);
        event.setUseInteractedBlock(Wire.result(e.useBlock()));
        event.setUseItemInHand(Wire.result(e.useItem()));
        Bukkit.getPluginManager().callEvent(event);
        int useBlock = Wire.number(event.useInteractedBlock());
        int useItem = Wire.number(event.useItemInHand());
        if (useBlock != e.useBlock()) {
            e.useBlock(useBlock);
        }
        if (useItem != e.useItem()) {
            e.useItem(useItem);
        }
        e.cancelled(useBlock == Wire.DENIED && useItem == Wire.DENIED);
    }

    private static void moved(Location before, Location now, Loc original, Consumer<Loc> set) {
        if (now != before || now.getX() != original.x() || now.getY() != original.y() || now.getZ() != original.z()
                || now.getYaw() != original.yaw() || now.getPitch() != original.pitch()
                || Worlds.idOf(now.getWorld()) != original.w()) {
            set.accept(Places.toWire(now));
        }
    }

    private static void move(Events.PlayerMove e) {
        Location from = Wire.location(e.from());
        Location to = Wire.location(e.to());
        PlayerMoveEvent event = new PlayerMoveEvent(Wire.player(e.p()), from, to);
        if (EventBridge.call(e, event)) {
            moved(to, event.getTo(), e.to(), e::to);
        } else { // the player goes back to where the event says that it came from
            moved(from, event.getFrom(), e.from(), e::to);
        }
    }

    private static void teleport(Events.PlayerTeleport e) {
        Location to = Wire.location(e.to());
        EndGateway gateway = e.cause().equals("END_GATEWAY") ? gatewayAt(Wire.player(e.p()).getLocation()) : null;
        PlayerTeleportEvent event = gateway != null
                ? new PlayerTeleportEndGatewayEvent(Wire.player(e.p()), Wire.location(e.from()), to, gateway)
                : new PlayerTeleportEvent(Wire.player(e.p()), Wire.location(e.from()), to,
                        cause(e.cause()), Teleports.relative(e.flags()));
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (event.getTo() == null) {
            e.cancelled(true);
            return;
        }
        moved(to, event.getTo(), e.to(), e::to);
    }

    static EndGateway gatewayAt(Location at) {
        for (int y = -1; y <= 1; y++) {
            for (int x = -1; x <= 1; x++) {
                for (int z = -1; z <= 1; z++) {
                    Block block = at.getBlock().getRelative(x, y, z);
                    if (block.getType() == Material.END_GATEWAY && block.getState(false) instanceof EndGateway gateway) {
                        return gateway;
                    }
                }
            }
        }
        return null;
    }

    private static PlayerTeleportEvent.TeleportCause cause(String name) {
        return Enums.named(PlayerTeleportEvent.TeleportCause.class, name, PlayerTeleportEvent.TeleportCause.UNKNOWN);
    }

    private static void changedWorld(Events.PlayerChangedWorld e) {
        EventBridge.call(e, new PlayerChangedWorldEvent(Wire.player(e.p()), Wire.world(e.from())));
    }

    private static void portal(Events.PlayerPortal e) {
        Location to = Wire.location(e.to());
        PlayerPortalEvent event = new PlayerPortalEvent(Wire.player(e.p()), Wire.location(e.from()), to,
                cause(e.cause()), e.search(), e.create(), e.reach());
        if (!EventBridge.call(e, event)) {
            return;
        }
        if (event.getTo() == null) {
            e.cancelled(true);
            return;
        }
        moved(to, event.getTo(), e.to(), e::to);
        if (event.getSearchRadius() != e.search()) {
            e.search(event.getSearchRadius());
        }
        if (event.getCanCreatePortal() != e.create()) {
            e.create(event.getCanCreatePortal());
        }
        if (event.getCreationRadius() != e.reach()) {
            e.reach(event.getCreationRadius());
        }
    }

    private static void respawn(Events.PlayerRespawn e) {
        HostPlayer player = Wire.player(e.p());
        Location at = Wire.location(e.at());
        PlayerRespawnEvent.RespawnReason reason = Enums.named(PlayerRespawnEvent.RespawnReason.class, e.reason(),
                PlayerRespawnEvent.RespawnReason.PLUGIN);
        PlayerRespawnEvent event = new PlayerRespawnEvent(player, at, e.bed(), e.anchor(), e.missing(), reason);
        EventBridge.call(e, event);
        moved(at, event.getRespawnLocation(), e.at(), e::at);
        if (e.told() && EventBridge.hasListener(PlayerPostRespawnEvent.getHandlerList())) {
            Location chosen = event.getRespawnLocation();
            player.comesBack(chosen.getWorld(), () -> Bukkit.getPluginManager().callEvent(
                    new PlayerPostRespawnEvent(player, chosen, e.bed(), e.anchor(), e.missing(), reason)));
        }
    }

    private static void death(Events.PlayerDeath e) {
        HostPlayer player = Wire.player(e.p());
        DamageSource source = Wire.source(e.type(), e.by(), e.direct(), e.at());
        Component message = Wire.text(e.message());
        List<ItemStack> drops = Wire.items(e.drops());
        PlayerDeathEvent event = new PlayerDeathEvent(player, source, drops, e.xp(), e.newXp(), e.newTotal(), e.newLevel(),
                message, e.shown(), true);
        event.setKeepInventory(e.keepInv());
        event.setKeepLevel(e.keepLevel());
        DeathCry cry = EntityEvents.lend(event, e.cry());
        if (e.health() > 0) {
            event.setReviveHealth(e.health());
        }
        EventBridge.call(e, event);
        e.drops(Wire.wire(event.getDrops()));
        if (event.deathMessage() != message) {
            e.message(Wire.text(event.deathMessage()));
        }
        if (event.deathScreenMessageOverride() != null) {
            e.screen(Wire.text(event.deathScreenMessageOverride()));
        }
        if (event.getShowDeathMessages() != e.shown()) {
            e.shown(event.getShowDeathMessages());
        }
        if (!event.getItemsToKeep().isEmpty()) {
            e.kept(Wire.wire(event.getItemsToKeep()));
        }
        int points = event.shouldDropExperience() ? event.getDroppedExp() : 0;
        if (points != e.xp()) {
            e.xp(points);
        }
        if (event.getNewLevel() != e.newLevel()) {
            e.newLevel(event.getNewLevel());
        }
        if (event.getNewTotalExp() != e.newTotal()) {
            e.newTotal(event.getNewTotalExp());
        }
        if (event.getReviveHealth() != e.health()) {
            e.health(event.getReviveHealth());
        }
        DeathCry now = EntityEvents.cry(event);
        if (!now.equals(cry)) {
            e.cry(now);
        }
        if (event.getKeepInventory() != e.keepInv()) {
            e.keepInv(event.getKeepInventory());
        }
        if (event.getKeepLevel() != e.keepLevel()) {
            e.keepLevel(event.getKeepLevel());
        }
        if (event.getNewExp() != e.newXp()) {
            e.newXp(event.getNewExp());
        }
    }

    private static void command(Events.PlayerCommandPreprocess e) {
        Internals.beforeCommand();
        String line = '/' + e.line();
        PlayerCommandPreprocessEvent event = new PlayerCommandPreprocessEvent(
                Wire.player(e.p()), line, new HashSet<>(Live.players().online()));
        if (EventBridge.call(e, event) && !event.getMessage().equals(line)) {
            e.line(event.getMessage().startsWith("/") ? event.getMessage().substring(1) : event.getMessage());
        }
    }

    private static void commands(Events.PlayerCommandSend e) {
        List<String> names = new ArrayList<>(e.names());
        if (EventBridge.hasListener(AsyncPlayerSendCommandsEvent.getHandlerList())) {
            offer(e, names);
        }
        EventBridge.call(e, new PlayerCommandSendEvent(Wire.player(e.p()), names));
        if (!names.equals(e.names())) {
            e.names(names);
        }
    }

    /** The core has the tree of the commands, so plugins can only take whole commands out of this one. */
    private static void offer(Events.PlayerCommandSend e, List<String> names) {
        RootCommandNode<CommandSourceStack> root = new RootCommandNode<>();
        names.forEach(name -> root.addChild(LiteralArgumentBuilder.<CommandSourceStack>literal(name).build()));
        EventBridge.call(e, new AsyncPlayerSendCommandsEvent<>(Wire.player(e.p()), root, false));
        names.removeIf(name -> root.getChild(name) == null);
    }

    private static void drop(Events.PlayerDropItem e) {
        EventBridge.call(e, new PlayerDropItemEvent(
                Wire.player(e.p()), Wire.entity(e.id(), org.bukkit.entity.Item.class)));
    }

    /** Since 26.1 listeners to clicks also hear of those with a place, so the second event would reach them twice. */
    private static boolean sharesListeners() {
        return PlayerInteractAtEntityEvent.getHandlerList() == PlayerInteractEntityEvent.getHandlerList();
    }

    private static void interactEntity(Events.PlayerInteractEntity e) {
        if (!e.precise() && sharesListeners()) {
            return;
        }
        HostPlayer player = Wire.player(e.p());
        Entity clicked = Wire.entity(e.id(), Entity.class);
        EventBridge.call(e, e.precise()
                ? new PlayerInteractAtEntityEvent(player, clicked, Wire.vector(e.at()), Wire.hand(e.hand()))
                : new PlayerInteractEntityEvent(player, clicked, Wire.hand(e.hand())));
    }

    private static void fish(Events.PlayerFish e) {
        PlayerFishEvent event = new PlayerFishEvent(Wire.player(e.p()), Wire.entity(e.caught()),
                Wire.entity(e.hook(), FishHook.class), Wire.hand(e.hand()), FISHING[e.state()]);
        event.setExpToDrop(e.xp());
        EventBridge.call(e, event);
        if (event.getExpToDrop() != e.xp()) {
            e.xp(event.getExpToDrop());
        }
    }

    @SuppressWarnings("deprecation")
    private static void mode(Events.PlayerGameModeChange e) {
        Component message = Wire.text(e.message());
        PlayerGameModeChangeEvent event = new PlayerGameModeChangeEvent(Wire.player(e.p()),
                GameMode.getByValue(e.mode()), MODES[e.cause()], message);
        EventBridge.call(e, event);
        if (event.cancelMessage() != message) {
            e.message(Wire.text(event.cancelMessage()));
        }
    }

    private static void food(Events.FoodLevelChange e) {
        FoodLevelChangeEvent event = new FoodLevelChangeEvent(
                Wire.player(e.p()), e.food(), Wire.itemOrNull(e.it()));
        EventBridge.call(e, event);
        if (event.getFoodLevel() != e.food()) {
            e.food(event.getFoodLevel());
        }
    }

    private static void bucket(Events.PlayerBucket e) {
        HostPlayer player = Wire.player(e.p());
        Block block = Wire.block(player, e.block());
        Block clicked = Wire.block(player, e.clicked());
        Material bucket = Wire.item(e.bucket()).getType();
        ItemStack result = Wire.item(e.result());
        PlayerBucketEvent event = e.fill()
                ? new PlayerBucketFillEvent(player, block, clicked, Wire.face(e.face()), bucket, result, Wire.hand(e.hand()))
                : new PlayerBucketEmptyEvent(player, block, clicked, Places.face(e.face()), bucket, result, Wire.hand(e.hand()));
        EventBridge.call(e, event);
        Item changed = Stacks.toWire(event.getItemStack());
        if (!Wire.same(changed, e.result())) {
            e.result(changed);
        }
    }

    private static void held(Events.PlayerItemHeld e) {
        EventBridge.call(e, new PlayerItemHeldEvent(Wire.player(e.p()), e.from(), e.to()));
    }

    private static void swap(Events.PlayerSwapHands e) {
        PlayerSwapHandItemsEvent event =
                new PlayerSwapHandItemsEvent(Wire.player(e.p()), Wire.item(e.main()), Wire.item(e.off()));
        EventBridge.call(e, event);
        Item main = Stacks.toWire(event.getMainHandItem());
        Item off = Stacks.toWire(event.getOffHandItem());
        if (!Wire.same(main, e.main())) {
            e.main(main);
        }
        if (!Wire.same(off, e.off())) {
            e.off(off);
        }
    }

    private static void message(Events.PluginMessage e) {
        HostPlayer player = Wire.player(e.p());
        if (e.channel().equals(KNOWN)) {
            player.known(new String(e.data(), StandardCharsets.UTF_8).split("\0"));
            return;
        }
        boolean on = e.channel().equals(REGISTER);
        if (on || e.channel().equals(UNREGISTER)) {
            for (String channel : new String(e.data(), StandardCharsets.UTF_8).split("\0")) {
                player.listens(channel, on);
            }
            return;
        }
        if (e.channel().length() <= Messenger.MAX_CHANNEL_SIZE) {
            Bukkit.getMessenger().dispatchIncomingMessage(player, e.channel(), e.data());
        }
    }

    private static void bed(Events.PlayerBedEnter e) {
        HostPlayer player = Wire.player(e.p());
        BedEnterAction action = BedActions.of(BEDS[e.result()], e.light());
        PlayerBedEnterEvent event = new PlayerBedEnterEvent(player, Wire.block(player, e.bed()), BEDS[e.result()], action);
        event.setUseBed(Wire.result(e.use()));
        Bukkit.getPluginManager().callEvent(event);
        if (event.useBed() == org.bukkit.event.Event.Result.DENY) { // by day the event says that it is cancelled before anybody has touched it
            e.cancelled(true);
        }
        int use = Wire.number(event.useBed());
        if (use != e.use()) {
            e.use(use);
        }
    }

    private static void consume(Events.PlayerItemConsume e) {
        PlayerItemConsumeEvent event = new PlayerItemConsumeEvent(
                Wire.player(e.p()), Wire.item(e.it()), Wire.hand(e.hand()));
        event.setReplacement(Wire.itemOrNull(e.left()));
        EventBridge.call(e, event);
        Item eaten = Stacks.toWire(event.getItem());
        if (!Wire.same(eaten, e.it())) {
            e.it(eaten);
        }
        Item left = event.getReplacement() == null ? null : Stacks.toWire(event.getReplacement());
        if (!Wire.same(left, e.left())) {
            e.left(left);
        }
    }

    private static void toggle(Events.PlayerToggle e) {
        HostPlayer player = Wire.player(e.p());
        EventBridge.call(e, switch (Toggle.values()[e.what()]) {
            case SNEAK -> new PlayerToggleSneakEvent(player, e.on());
            case SPRINT -> new PlayerToggleSprintEvent(player, e.on());
            case FLIGHT -> new PlayerToggleFlightEvent(player, e.on());
        });
    }
}
