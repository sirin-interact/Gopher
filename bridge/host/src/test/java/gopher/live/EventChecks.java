package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.elsewhere;
import static gopher.live.LiveChecks.ticks;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.same;

import com.destroystokyo.paper.event.player.PlayerHandshakeEvent;
import com.destroystokyo.paper.event.profile.FillProfileEvent;
import com.destroystokyo.paper.event.profile.LookupProfileEvent;
import com.destroystokyo.paper.event.profile.PreFillProfileEvent;
import com.destroystokyo.paper.event.profile.PreLookupProfileEvent;
import com.destroystokyo.paper.event.server.ServerTickEndEvent;
import com.destroystokyo.paper.event.server.ServerTickStartEvent;
import com.destroystokyo.paper.profile.PlayerProfile;
import com.destroystokyo.paper.profile.ProfileProperty;
import gopher.boot.HostContext;
import gopher.gen.BedResult;
import gopher.gen.Events;
import gopher.gen.Fuse;
import gopher.gen.Ignition;
import gopher.gen.In;
import gopher.gen.Item;
import gopher.gen.Loc;
import gopher.gen.Out;
import gopher.gen.Pos;
import gopher.gen.Vec;
import gopher.live.core.EventSamples;
import gopher.live.core.MemoryCore;
import gopher.live.entity.HostEntity;
import gopher.live.event.EventBridge;
import gopher.plugin.Silence;
import gopher.value.Check;
import gopher.value.profile.ProfileSource;
import gopher.value.profile.Profiles;
import gopher.value.text.Texts;
import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStreamReader;
import java.lang.classfile.ClassFile;
import java.lang.classfile.MethodModel;
import java.lang.classfile.instruction.ConstantInstruction;
import java.lang.classfile.instruction.NewObjectInstruction;
import java.lang.constant.ClassDesc;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.net.URISyntaxException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.HashSet;
import gopher.testing.PackWriter;
import org.bukkit.NamespacedKey;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.StonecuttingRecipe;
import io.papermc.paper.event.player.PlayerBedFailEnterEvent;
import io.papermc.paper.event.server.ServerResourcesReloadedEvent;
import java.util.Map;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import java.util.UUID;
import java.util.function.Consumer;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.stream.Collectors;
import java.util.stream.Stream;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.block.BlockState;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.event.Cancellable;
import org.bukkit.event.Event;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.HandlerList;
import org.bukkit.event.Listener;
import org.bukkit.event.block.Action;
import org.bukkit.event.block.BlockIgniteEvent;
import org.bukkit.event.block.BlockPlaceEvent;
import org.bukkit.event.block.BlockRedstoneEvent;
import org.bukkit.event.entity.ArrowBodyCountChangeEvent;
import org.bukkit.event.entity.EntityAirChangeEvent;
import org.bukkit.event.entity.EntityBreakDoorEvent;
import org.bukkit.event.entity.EntityChangeBlockEvent;
import org.bukkit.event.entity.EntityDamageByBlockEvent;
import org.bukkit.event.entity.EntityDamageEvent;
import org.bukkit.event.entity.EntityDamageEvent.DamageModifier;
import org.bukkit.event.entity.EntityDeathEvent;
import org.bukkit.event.entity.EntityPortalEvent;
import org.bukkit.event.inventory.FurnaceExtractEvent;
import org.bukkit.event.inventory.InventoryOpenEvent;
import org.bukkit.event.player.PlayerBedEnterEvent;
import org.bukkit.event.player.PlayerChangedWorldEvent;
import org.bukkit.event.player.PlayerInteractEvent;
import org.bukkit.event.player.PlayerItemMendEvent;
import org.bukkit.event.player.PlayerMoveEvent;
import org.bukkit.event.server.ServiceRegisterEvent;
import org.bukkit.event.server.ServiceUnregisterEvent;
import org.bukkit.event.vehicle.VehicleBlockCollisionEvent;
import org.bukkit.event.vehicle.VehicleCollisionEvent;
import org.bukkit.event.vehicle.VehicleEntityCollisionEvent;
import org.bukkit.plugin.RegisteredListener;

/** The way of events from the core to plugins and back. */
final class EventChecks {
    private static final Set<Integer> STATELY = Set.of(Events.NotePlays.NUMBER, Events.BeaconShines.NUMBER, Events.WorkBegins.NUMBER);
    /** The host deals with these itself, or they are about somebody whom it does not know here, see GuestChecks. */
    private static final Set<Integer> NOT_FOR_LISTENERS = Set.of(Events.PluginMessage.NUMBER, Events.MapRender.NUMBER, Events.GuestGone.NUMBER,
            Events.GuestClick.NUMBER, Events.GuestMessage.NUMBER, Events.GuestPack.NUMBER, Events.GuestSettings.NUMBER, Events.CookieAnswer.NUMBER, Events.HostReport.NUMBER);

    private static final String SLIMES = "com.destroystokyo.paper.event.entity.";
    /** Only for servers that tick each region on a thread of its own, what no server fires any more, or what the bytecode does not name. */
    private static final Set<String> ELSEWHERE = Set.of("io.papermc.paper.threadedregions.RegionizedServerInitEvent",
            "org.bukkit.event.inventory.InventoryEvent", "org.bukkit.event.player.AsyncPlayerChatPreviewEvent",
            "org.bukkit.event.player.PlayerChatTabCompleteEvent", SLIMES + "SlimePathfindEvent", SLIMES + "SlimeWanderEvent",
            SLIMES + "SlimeTargetLivingEntityEvent", SLIMES + "SlimeSwimEvent", SLIMES + "SlimeChangeDirectionEvent");

    private static final Map<String, String> NEWER = Map.ofEntries(
            Map.entry("HopperChoice", "io.papermc.paper.event.inventory.PrepareHopperTransferEvent"),
            Map.entry("PlaylistTurn", "io.papermc.paper.event.block.JukeboxPlaylistAdvanceEvent"),
            Map.entry("Lunge", "io.papermc.paper.event.entity.EntityLungeEvent"),
            Map.entry("FuseLit", "io.papermc.paper.event.entity.EntityIgniteEvent"),
            Map.entry("AgeLock", "io.papermc.paper.event.player.PlayerToggleEntityAgeLockEvent"),
            Map.entry("BundleChoice", "io.papermc.paper.event.inventory.PlayerBundleItemSelectEvent"),
            Map.entry("AdvancementRevoke", "io.papermc.paper.event.player.PlayerAdvancementCriterionRevokeEvent"),
            Map.entry("AdvancementUndone", "io.papermc.paper.event.player.PlayerAdvancementRevokeEvent"),
            Map.entry("BeingBuilt", "io.papermc.paper.event.entity.EntityConstructEvent"),
            Map.entry("GolemSorts", "io.papermc.paper.event.entity.ItemTransportingEntitySortEvent"),
            Map.entry("CubeSwallows", "io.papermc.paper.event.entity.SulfurCubeSwallowItemEvent"),
            Map.entry("Clash", "io.papermc.paper.event.entity.EntityCollideWithEntityEvent"),
            Map.entry("Lands", "io.papermc.paper.event.entity.EntityLandEvent"),
            Map.entry("TradeQuote", "io.papermc.paper.event.inventory.TradeResultUpdateEvent"),
            Map.entry("GeyserLifts", "io.papermc.paper.event.entity.EntityPotentSulfurLaunchEvent"),
            Map.entry("RulesSend", "io.papermc.paper.event.connection.configuration.PlayerCodeOfConductSendEvent"));

    private EventChecks() {}

    /** Hears everything that any plugin could hear. */
    private static void listening(Consumer<Event> handler, Runnable action) {
        RegisteredListener listener = new RegisteredListener(new Listener() {}, (ignored, event) -> handler.accept(event),
                EventPriority.NORMAL, Anybody.PLUGIN, false);
        List<HandlerList> lists = HandlerList.getHandlerLists();
        lists.forEach(list -> list.register(listener));
        LiveChecks.runtime.plugins().subscriptions().refresh();
        try {
            action.run();
        } finally {
            lists.forEach(list -> list.unregister(listener));
        }
    }

    private static MemoryCore.Answer fire(EventSamples.Kind kind) {
        MemoryCore.Answer[] answer = new MemoryCore.Answer[1];
        Out fields = new Out();
        kind.write(fields);
        Runnable firing = () -> answer[0] = core.fire(kind.number(), fields);
        try {
            if (kind.async()) {
                elsewhere(firing);
            } else {
                firing.run();
            }
        } catch (InterruptedException e) {
            throw new IllegalStateException(e);
        }
        return answer[0];
    }

    /** Only the blocks of a real pack have the states that these events show. */
    private static boolean lacksForms(EventSamples.Kind kind) {
        return !Check.hasPack() && (kind.name().startsWith("Lectern") || STATELY.contains(kind.number()));
    }

    /** The first versions do not have the event of the API for these. */
    private static boolean isTooNew(EventSamples.Kind kind) {
        String event = NEWER.get(kind.name());
        return event != null && !HostContext.current().synthesizer().exists(event);
    }

    /** A handler has kicked somebody whom the core had still something to say about. */
    public static void eventsAboutThoseWhoHaveGoneAreSkipped() {
        Player henry = LiveChecks.player("Henry");
        int id = henry.getEntityId();
        List<String> heard = new ArrayList<>();
        Runnable event = () -> core.fire(Events.PlayerChangedWorld.NUMBER, out -> {
            out.i32(id);
            out.i32(0);
        });
        listening(changed -> heard.add(changed.getEventName()), () -> {
            event.run();
            core.quit(id);
            event.run();
        });
        same(1L, heard.stream().filter("PlayerChangedWorldEvent"::equals).count());
    }

    /** Up to 1.21.11 a player is gone as soon as a handler kicks him, and the game still tells of what he was doing. */
    public static void whoIsKickedInAnEventIsStillHeardOf() {
        Player irene = LiveChecks.player("Irene");
        int id = irene.getEntityId();
        List<String> heard = new ArrayList<>();
        Runnable event = () -> core.fire(Events.PlayerChangedWorld.NUMBER, out -> {
            out.i32(id);
            out.i32(0);
        });
        listening(happened -> {
            if (!(happened instanceof PlayerChangedWorldEvent changed)) {
                return;
            }
            boolean here = irene.isOnline();
            heard.add((changed.getPlayer() == irene ? "Irene" : "somebody else") + (here ? " is here" : " has left"));
            if (here) {
                core.quit(id);
                event.run(); // nobody hears of how he is taken out of the world
            }
        }, () -> {
            event.run();
            event.run();
            ticks(1);
            event.run();
        });
        boolean atOnce = HostContext.current().version().minecraft().equals("1.21.11");
        same(atOnce ? List.of("Irene is here", "Irene has left") : List.of("Irene is here"), heard);
    }

    /** The newest Paper only has the event of Bukkit. */
    public static void litTntIsNotHeardTwice() {
        int alice = LiveChecks.player("Alice").getEntityId();
        List<String> heard = new ArrayList<>();
        listening(event -> heard.add(event.getClass().getName()), () -> core.fire(Events.TntLit.NUMBER, out -> {
            out.i32(0);
            out.pos(new Pos(4, 100, 4));
            out.u8(Fuse.PLAYER.ordinal());
            out.i32(alice);
            out.pos(new Pos(4, 100, 4));
        }));
        String usual = "org.bukkit.event.block.TNTPrimeEvent";
        same(Bukkit.getMinecraftVersion().equals("26.4.1") ? List.of(usual)
                : List.of(usual, "com.destroystokyo.paper.event.block.TNTPrimeEvent"), heard);
    }

    /** Every event of the schema becomes one of the API, whose methods all answer. */
    public static void everyEventArrives() throws IOException {
        core.sendEverything(true);
        Set<String> failed = new TreeSet<>();
        for (EventSamples.Kind kind : new EventSamples(LiveChecks.schema, core).kinds()) {
            if (kind.number() == Events.ChunkGenerate.NUMBER) { // needs a world with a generator, see TerrainChecks
                continue;
            }
            if (kind.number() == Events.DataRenewed.NUMBER) { // needs a real bundle, see dataIsRenewed
                continue;
            }
            if (kind.number() == Events.PlayerOpenSign.NUMBER || kind.number() == Events.LootRefill.NUMBER || kind.number() == Events.BlockLock.NUMBER // need the block entities of a real pack
                    || lacksForms(kind) || isTooNew(kind)) {
                continue;
            }
            Set<String> seen = new HashSet<>();
            listening(event -> {
                seen.add(event.getEventName());
                for (Method method : event.getClass().getMethods()) {
                    if (reads(method)) {
                        try {
                            method.invoke(event);
                        } catch (InvocationTargetException e) {
                            failed.add(kind.name() + ": " + event.getEventName() + '.' + method.getName() + " " + e.getCause());
                        } catch (IllegalAccessException e) {
                            failed.add(kind.name() + ": " + e);
                        }
                    }
                }
            }, () -> fire(kind));
            if (seen.isEmpty() && !NOT_FOR_LISTENERS.contains(kind.number())) {
                failed.add(kind.name() + " does not arrive");
            }
        }
        core.sendEverything(false);
        same(Set.of(), failed);
    }

    private static void renew(Map<String, String> files) {
        core.fire(Events.DataRenewed.NUMBER, out -> {
            out.bytes(PackWriter.datapack(files));
            out.bool(false);
        });
    }

    public static void dataIsRenewed() {
        needsPack();
        NamespacedKey gem = new NamespacedKey("a", "gem");
        NamespacedKey own = new NamespacedKey("rules", "renewed");
        Bukkit.addRecipe(new StonecuttingRecipe(own, new ItemStack(Material.STICK), Material.DIRT));
        Bukkit.removeRecipe(NamespacedKey.minecraft("furnace"));
        List<String> heard = new ArrayList<>();
        ServerResourcesReloadedEvent.getHandlerList(); // which makes the list
        listening(event -> heard.add(event.getEventName()), () -> renew(Map.of(
                "data/a/tags/block/soft.json", "{\"replace\":true,\"values\":[\"minecraft:dirt\"]}",
                "data/a/recipe/gem.json", "{\"type\":\"minecraft:crafting_shapeless\",\"ingredients\":[\"minecraft:dirt\"],\"result\":{\"id\":\"minecraft:diamond\"}}",
                "data/a/recipe/odd.json", "{\"type\":\"minecraft:crafting_shaped\"}")));
        same(true, heard.contains("ServerResourcesReloadedEvent"));
        same(Set.of(Material.DIRT), Bukkit.getTag("blocks", new NamespacedKey("a", "soft"), Material.class).getValues());
        same(Material.DIAMOND, Bukkit.getRecipe(gem).getResult().getType());
        same(null, Bukkit.getRecipe(new NamespacedKey("a", "odd")));
        same(Material.STICK, Bukkit.getRecipe(own).getResult().getType());
        same(null, Bukkit.getRecipe(NamespacedKey.minecraft("furnace")));
        renew(Map.of());
        same(null, Bukkit.getRecipe(gem));
        same(null, Bukkit.getTag("blocks", new NamespacedKey("a", "soft"), Material.class));
        Bukkit.removeRecipe(own);
        Bukkit.resetRecipes();
    }

    /** These go to the channels of plugins and are no event of the API. */
    public static void messagesOfClientsArrive() {
        Player alice = LiveChecks.player("Alice");
        List<String> heard = new ArrayList<>();
        Bukkit.getMessenger().registerIncomingPluginChannel(Anybody.PLUGIN, "gopher:test",
                (channel, player, data) -> heard.add(channel + ' ' + player.getName() + ' ' + data.length));
        core.fire(Events.PluginMessage.NUMBER, out -> {
            out.i32(alice.getEntityId());
            out.str("gopher:test");
            out.bytes(new byte[3]);
        });
        Bukkit.getMessenger().unregisterIncomingPluginChannel(Anybody.PLUGIN);
        same(List.of("gopher:test Alice 3"), heard);
    }

    /** Somebody may leave between typing a line and the moment in which plugins would hear of it. */
    public static void linesOfThoseWhoHaveLeftAreForgotten() {
        int gone = 99_999;
        List<String> heard = new ArrayList<>();
        MemoryCore.Answer[] chat = new MemoryCore.Answer[1];
        core.sendEverything(true);
        Consumer<Event> hear = event -> {
            if (!(event instanceof ServerTickStartEvent)) { // ticks go on
                heard.add(event.getEventName());
            }
        };
        listening(hear, () -> {
            try {
                chat[0] = core.chat(gone, "bye");
                elsewhere(() -> core.fire(Events.AsyncTabComplete.NUMBER, out -> {
                    out.i32(gone);
                    out.str("/hel");
                    out.bool(false);
                    out.list(List.<String>of(), Out::str);
                    out.list(List.<byte[]>of(), Out::bytes);
                }));
            } catch (InterruptedException e) {
                throw new IllegalStateException(e);
            }
        });
        core.sendEverything(false);
        holds(chat[0] != null && chat[0].cancelled(), "a line without a speaker is said");
        same(List.of(), heard);
    }

    private static boolean reads(Method method) {
        return method.getParameterCount() == 0 && !Modifier.isStatic(method.getModifiers())
                && method.getDeclaringClass() != Object.class && method.getReturnType() != void.class
                && !method.getName().equals("callEvent");
    }

    /** When a plugin forbids what the core lets it forbid, the core hears of it. */
    public static void everyRefusalArrives() throws IOException {
        core.sendEverything(true);
        Set<String> ignored = new TreeSet<>();
        for (EventSamples.Kind kind : new EventSamples(LiveChecks.schema, core).kinds()) {
            if (!kind.cancellable() || kind.number() == Events.PlayerOpenSign.NUMBER || lacksForms(kind) || isTooNew(kind)) {
                continue;
            }
            List<MemoryCore.Answer> answers = new ArrayList<>();
            boolean opens = kind.number() == Events.InventoryOpen.NUMBER;
            listening(event -> {
                if (event instanceof Cancellable cancellable && (opens || !(event instanceof InventoryOpenEvent))) { // which other samples need
                    cancellable.setCancelled(true);
                }
            }, () -> answers.add(fire(kind)));
            if (!answers.getFirst().cancelled()) {
                ignored.add(kind.name());
            }
        }
        core.sendEverything(false);
        same(Set.of(), ignored);
    }

    /** Plugins that guard doors listen to an event of their own for that. */
    public static void brokenDoorsAreHeard() {
        Pos at = new Pos(4, 100, 4);
        Block block = Bukkit.getWorlds().getFirst().getBlockAt(at.x(), at.y(), at.z());
        List<String> heard = new ArrayList<>();
        listening(event -> {
            if (event instanceof EntityChangeBlockEvent change) {
                heard.add(change.getEntityType() + " " + change.getBlock().getType() + " to " + change.getTo() + ": " + (event instanceof EntityBreakDoorEvent));
            }
        }, () -> {
            for (Material was : List.of(Material.OAK_DOOR, Material.STONE)) {
                for (Material to : List.of(Material.AIR, Material.DIRT)) {
                    for (String who : List.of("zombie", "wither")) {
                        block.setType(was);
                        core.fire(Events.EntityChangeBlock.NUMBER, out -> {
                            out.i32(core.spawn(who, new Loc(0, 4, 101, 4, 0, 0)));
                            out.i32(0);
                            out.pos(at);
                            out.i32(MemoryCore.state(to));
                        });
                    }
                }
            }
        });
        block.setType(Material.STONE);
        same(List.of("ZOMBIE OAK_DOOR to AIR: true", "WITHER OAK_DOOR to AIR: false", "ZOMBIE OAK_DOOR to DIRT: false", "WITHER OAK_DOOR to DIRT: false",
                "ZOMBIE STONE to AIR: false", "WITHER STONE to AIR: false", "ZOMBIE STONE to DIRT: false", "WITHER STONE to DIRT: false"), heard);
    }

    /** The orb of experience that a plugin gives is only there for the event. */
    public static void givenOrbsDoNotStay() {
        List<Entity> made = new ArrayList<>();
        listening(event -> {
            if (event instanceof PlayerItemMendEvent mend) {
                made.add(mend.getExperienceOrb());
                made.add(mend.getPlayer().getWorld().createEntity(mend.getPlayer().getLocation(), Cow.class));
                mend.setRepairAmount(3);
            }
        }, () -> {
            MemoryCore.Answer answer = core.fire(Events.ItemWear.NUMBER, out -> {
                out.i32(LiveChecks.player("Alice").getEntityId());
                out.item(Item.EMPTY);
                out.u8(0);
                out.i32(-2);
                out.i32(5);
                out.i32(10);
            });
            same(3, answer.changed().i32());
        });
        same(List.of(true, false), made.stream().map(entity -> ((HostEntity) entity).isGone()).toList());
        made.getLast().remove();
    }

    public static void handlersChangeWhatHappens() {
        int alice = LiveChecks.player("Alice").getEntityId();
        Location aside = new Location(world(), 7.5, 64, 7.5);
        listening(event -> {
            if (event instanceof PlayerMoveEvent move) {
                move.setTo(aside);
            }
        }, () -> core.move(alice, 1, 64, 1));
        same(aside, LiveChecks.player("Alice").getLocation());
        listening(event -> {
            if (event instanceof PlayerMoveEvent move) {
                move.setCancelled(true);
            }
        }, () -> holds(!core.move(alice, 1, 64, 1), "refused"));
        same(aside, LiveChecks.player("Alice").getLocation());
    }

    /** Without a proxy the event begins as cancelled, and then nothing counts that plugins write into it. */
    public static void pluginsHearHandshakes() {
        UUID id = new UUID(3, 4);
        List<String> heard = new ArrayList<>();
        Map<String, Consumer<PlayerHandshakeEvent>> plugins = Map.of(
                "changes nothing", event -> {},
                "is cancelled", event -> {
                    event.setServerHostname("elsewhere");
                    event.setCancelled(true);
                },
                "changes", event -> {
                    event.setServerHostname("play.example.org");
                    event.setSocketAddressHostname("192.0.2.7");
                    event.setUniqueId(id);
                    event.setPropertiesJson("[]");
                    event.setCancelled(false);
                },
                "fails", event -> {
                    event.failMessage(Component.text("Not this way"));
                    event.setFailed(true);
                    event.setCancelled(false);
                });
        for (String plugin : new TreeSet<>(plugins.keySet())) {
            for (boolean forwarded : new boolean[] {false, true}) {
                MemoryCore.Answer[] answer = new MemoryCore.Answer[1];
                listening(event -> {
                    if (event instanceof PlayerHandshakeEvent handshake) {
                        plugins.get(plugin).accept(handshake);
                    }
                }, () -> {
                    try {
                        elsewhere(() -> answer[0] = core.fire(Events.PlayerHandshake.NUMBER, out -> {
                            out.str("localhost\0" + "192.0.2.1");
                            out.str("127.0.0.1");
                            out.bool(forwarded);
                            out.str("");
                            out.str("");
                            out.opt(null, Out::uuid);
                            out.str("");
                            out.opt(null, Out::bytes);
                        }));
                    } catch (InterruptedException e) {
                        throw new IllegalStateException(e);
                    }
                });
                heard.add(plugin + (forwarded ? " with a proxy: " : ": ") + (answer[0].cancelled() ? "cancelled"
                        : answer[0].has(4) ? PlainTextComponentSerializer.plainText().serialize(Texts.fromBytes(answer[0].changed().opt(In::bytes)))
                        : answer[0].changed().str() + ' ' + answer[0].changed().str() + ' ' + answer[0].changed().opt(In::uuid) + ' '
                                + answer[0].changed().str()));
            }
        }
        same(List.of("changes: play.example.org 192.0.2.7 " + id + " []", "changes with a proxy: play.example.org 192.0.2.7 " + id + " []",
                "changes nothing: cancelled", "changes nothing with a proxy:   null ", "fails: Not this way", "fails with a proxy: Not this way",
                "is cancelled: cancelled", "is cancelled with a proxy: cancelled"), heard);
    }

    /** Plugins may know somebody before anybody asks the services of Mojang. */
    public static void pluginsKnowProfiles() {
        UUID id = new UUID(5, 6);
        ProfileProperty skin = new ProfileProperty("textures", "e30=", "s");
        List<String> asked = new ArrayList<>();
        ProfileSource before = Profiles.source(new ProfileSource() {
            @Override
            public PlayerProfile cached(UUID who, String name) {
                return null;
            }

            @Override
            public UUID idOf(String name) {
                asked.add(name);
                return name.equals("Nobody") ? null : id;
            }

            @Override
            public PlayerProfile find(UUID who) {
                asked.add(who.toString());
                return Profiles.of(who, "Walter", List.of(skin));
            }
        });
        try {
            List.of(PreLookupProfileEvent.getHandlerList(), LookupProfileEvent.getHandlerList(),
                    PreFillProfileEvent.getHandlerList(), FillProfileEvent.getHandlerList()); // which makes the lists
            List<String> heard = new ArrayList<>();
            listening(event -> heard.add(event.getEventName()), () -> {
                holds(Bukkit.createProfile("Walter").complete(true, true), "Walter is found");
                holds(!Bukkit.createProfile("Nobody").complete(true, true), "nobody is found");
            });
            same(List.of("Walter", id.toString(), "Nobody"), asked);
            same(List.of("PreLookupProfileEvent", "LookupProfileEvent", "PreFillProfileEvent", "FillProfileEvent", "PreLookupProfileEvent"),
                    heard);
            asked.clear();
            listening(event -> {
                if (event instanceof PreLookupProfileEvent lookup) {
                    lookup.setUUID(new UUID(7, 8));
                } else if (event instanceof PreFillProfileEvent fill) {
                    fill.setProperties(List.of(skin));
                }
            }, () -> {
                PlayerProfile wilma = Bukkit.createProfile("Wilma");
                holds(wilma.complete(true, true), "Wilma is known");
                same(new UUID(7, 8), wilma.getId());
                same(Set.of(skin), wilma.getProperties());
            });
            same(List.of(), asked);
        } finally {
            Profiles.source(before);
        }
    }

    /** The list has every event of the API that no class of the host makes, and those that the core never sends. */
    public static void eventsThatNeverComeAreKnown() throws IOException, ReflectiveOperationException {
        Set<String> made = new HashSet<>(Set.of(ServiceRegisterEvent.class.getName(), ServiceUnregisterEvent.class.getName()));
        for (Path file : classFiles(EventBridge.class)) {
            for (MethodModel method : ClassFile.of().parse(Files.readAllBytes(file)).methods()) {
                boolean constants = method.methodName().equalsString("<clinit>"); // where constructors are looked up
                method.code().ifPresent(code -> code.forEach(element -> {
                    if (element instanceof NewObjectInstruction creation) {
                        made.add(creation.className().asInternalName().replace('/', '.'));
                    } else if (constants && element instanceof ConstantInstruction constant
                            && constant.constantValue() instanceof ClassDesc type && type.isClassOrInterface()) {
                        made.add(type.packageName() + '.' + type.displayName());
                    }
                }));
            }
        }
        made.removeAll(fromCore());
        List<Class<?>> events = eventsOfTheApi();
        Set<String> wrong = new TreeSet<>();
        for (Class<?> event : events) {
            boolean heard = ELSEWHERE.contains(event.getName());
            for (Class<?> other : events) { // listeners hear of all events in the same list that are of their type
                heard |= made.contains(other.getName()) && event.isAssignableFrom(other) && list(event) == list(other);
            }
            if (heard == Silence.events().contains(event.getName())) {
                wrong.add(event.getName());
            }
        }
        same(Set.of(), wrong);
    }

    /** The class that has the handler list of an event. */
    private static Class<?> list(Class<?> event) {
        for (Class<?> type = event; type != null; type = type.getSuperclass()) {
            try {
                return type.getDeclaredMethod("getHandlerList").getDeclaringClass();
            } catch (NoSuchMethodException e) {
                continue;
            }
        }
        return event;
    }

    private static Set<String> fromCore() throws IOException {
        try (BufferedReader lines = new BufferedReader(new InputStreamReader(
                Silence.class.getResourceAsStream("/gopher/plugin/silent-events.txt"), StandardCharsets.UTF_8))) {
            return lines.lines().filter(line -> line.contains(" ") && !line.startsWith("#")).map(line -> line.split(" ")[0]).collect(Collectors.toSet());
        }
    }

    private static List<Path> classFiles(Class<?> neighbour) throws IOException {
        Path root;
        try {
            root = Path.of(neighbour.getProtectionDomain().getCodeSource().getLocation().toURI());
        } catch (URISyntaxException e) {
            throw new IOException(e);
        }
        try (Stream<Path> files = Files.walk(root)) {
            return files.filter(file -> file.toString().endsWith(".class")).toList();
        }
    }

    private static List<Class<?>> eventsOfTheApi() throws IOException, ReflectiveOperationException {
        List<Class<?>> names = new ArrayList<>();
        try (JarFile jar = new JarFile(Path.of(Event.class.getProtectionDomain().getCodeSource().getLocation().toURI()).toFile())) {
            for (JarEntry entry : (Iterable<JarEntry>) jar.stream()::iterator) {
                String name = entry.getName();
                if (!name.endsWith(".class") || !name.contains("/event/") && !name.contains("threadedregions/")) {
                    continue;
                }
                Class<?> type = Class.forName(name.substring(0, name.length() - ".class".length()).replace('/', '.'),
                        false, Event.class.getClassLoader());
                if (Event.class.isAssignableFrom(type) && !Modifier.isAbstract(type.getModifiers())) {
                    names.add(type);
                }
            }
        } catch (URISyntaxException e) {
            throw new IOException(e);
        }
        return names;
    }

    public static void frequentEventsAreSubscribedToIndependently() {
        Listener arrowsAndBlocks = new Listener() {
            @EventHandler
            void arrows(ArrowBodyCountChangeEvent event) {}

            @EventHandler
            void blocks(VehicleBlockCollisionEvent event) {}
        };
        Listener airAndEntities = new Listener() {
            @EventHandler
            void air(EntityAirChangeEvent event) {}

            @EventHandler
            void entities(VehicleEntityCollisionEvent event) {}
        };
        try {
            Bukkit.getPluginManager().registerEvents(arrowsAndBlocks, Anybody.PLUGIN);
            ticks(1);
            same(true, core.wants(Events.ArrowBodyCount.NUMBER));
            same(false, core.wants(Events.EntityAirChange.NUMBER));
            same(true, core.wants(Events.VehicleBlockCollision.NUMBER));
            same(false, core.wants(Events.VehicleEntityCollision.NUMBER));

            HandlerList.unregisterAll(arrowsAndBlocks);
            Bukkit.getPluginManager().registerEvents(airAndEntities, Anybody.PLUGIN);
            ticks(1);
            same(false, core.wants(Events.ArrowBodyCount.NUMBER));
            same(true, core.wants(Events.EntityAirChange.NUMBER));
            same(false, core.wants(Events.VehicleBlockCollision.NUMBER));
            same(true, core.wants(Events.VehicleEntityCollision.NUMBER));
        } finally {
            HandlerList.unregisterAll(arrowsAndBlocks);
            HandlerList.unregisterAll(airAndEntities);
            ticks(1);
        }
        same(false, core.wants(Events.EntityAirChange.NUMBER));
        same(false, core.wants(Events.VehicleEntityCollision.NUMBER));
    }

    /** Skript registers one executor for a whole list, under the first event that a script needs. */
    public static void anExecutorOfAPluginGetsTheWholeList() {
        Listener listener = new Listener() {};
        try {
            Bukkit.getPluginManager().registerEvent(FurnaceExtractEvent.class, listener, EventPriority.NORMAL, (own, event) -> {}, Anybody.PLUGIN);
            ticks(1);
            same(true, core.wants(Events.FurnaceExtract.NUMBER));
            same(true, core.wants(Events.BlockBreak.NUMBER));
        } finally {
            HandlerList.unregisterAll(listener);
            ticks(1);
        }
        same(false, core.wants(Events.FurnaceExtract.NUMBER));
    }

    public static void aListenerForAllCollisionsGetsBothKinds() {
        Listener listener = new Listener() {
            @EventHandler
            void on(VehicleCollisionEvent event) {}
        };
        try {
            Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
            ticks(1);
            same(true, core.wants(Events.VehicleBlockCollision.NUMBER));
            same(true, core.wants(Events.VehicleEntityCollision.NUMBER));
        } finally {
            HandlerList.unregisterAll(listener);
            ticks(1);
        }
    }

    public static void whoeverHearsOfADeathKnowsItsCause() {
        Listener listener = new Listener() {
            @EventHandler
            void on(EntityDeathEvent event) {}
        };
        ticks(1);
        same(false, core.wants(Events.EntityDamage.NUMBER));
        Bukkit.getPluginManager().registerEvents(listener, Anybody.PLUGIN);
        ticks(1);
        same(true, core.wants(Events.EntityDamage.NUMBER));
        HandlerList.unregisterAll(listener);
        ticks(1);
    }

    public static void ticksBeginAndEnd() {
        List<String> heard = new ArrayList<>();
        long[] left = new long[1];
        Consumer<Event> hear = event -> {
            if (event instanceof ServerTickStartEvent start) {
                heard.add("start " + (start.getTickNumber() - Bukkit.getCurrentTick()));
            } else if (event instanceof ServerTickEndEvent end) {
                heard.add("end " + end.getTickNumber() + ' ' + end.getTickDuration());
                left[0] = end.getTimeRemaining();
            }
        };
        listening(hear, () -> {
            ticks(1);
            holds(core.wants(Events.TickEnd.NUMBER), "asked for");
            core.fire(Events.TickEnd.NUMBER, out -> {
                out.i64(7);
                out.i64(12_500_000);
                out.i64(-3);
            });
        });
        same(List.of("start 0", "end 7 12.5"), heard);
        holds(left[0] <= -3 && left[0] > -60_000_000_000L, "time runs on during the event: " + left[0]);
    }

    /** A plugin hears through which kind of portal something goes, and decides how the other side is looked for. */
    public static void portalsHaveAKind() {
        int cow = world().spawn(new Location(world(), 40, 64, 40), Cow.class).getEntityId();
        List<String> heard = new ArrayList<>();
        Consumer<Event> look = event -> {
            if (event instanceof EntityPortalEvent portal) {
                heard.add(portal.getPortalType() + " " + portal.getSearchRadius() + ' ' + portal.getCanCreatePortal() + ' ' + portal.getCreationRadius());
                portal.setSearchRadius(5);
                portal.setCanCreatePortal(false);
                portal.setCreationRadius(3);
            }
        };
        listening(look, () -> {
            for (boolean end : new boolean[] {false, true}) {
                In changed = core.fire(Events.EntityPortal.NUMBER, out -> {
                    out.i32(cow);
                    MemoryCore.writeLoc(out, new Loc(0, 40, 64, 40, 0, 0));
                    MemoryCore.writeLoc(out, new Loc(0, 50, 64, 50, 0, 0));
                    out.i32(128);
                    out.bool(true);
                    out.bool(false);
                    out.bool(end);
                    out.bool(true);
                    out.i32(16);
                }).changed();
                heard.add(changed.i32() + " " + changed.bool() + ' ' + changed.i32());
            }
        });
        same(List.of("NETHER 128 true 16", "5 false 3", "ENDER 128 true 16", "5 false 3"), heard);
    }

    /** During the event the new block seems to be there already. The core places it afterwards, or not at all. */
    public static void aPlacedBlockIsSeenBeforeItIsThere() {
        int alice = LiveChecks.player("Alice").getEntityId();
        Block block = world().getBlockAt(30, 64, 30);
        List<Material> seen = new ArrayList<>();
        Consumer<Event> look = event -> {
            if (event instanceof BlockPlaceEvent place) {
                seen.add(place.getBlock().getType());
                seen.add(block.getType());
                seen.add(place.getBlockReplacedState().getType());
                place.setCancelled(true);
            }
        };
        listening(look, () -> holds(!core.place(alice, 30, 64, 30, Material.STONE), "refused"));
        same(List.of(Material.STONE, Material.STONE, Material.AIR), seen);
        same(Material.AIR, block.getType());
    }

    /** Plugins may say less than no power, which is none. Newer versions of the API refuse such numbers. */
    public static void noPowerIsLessThanNone() {
        MemoryCore.Answer[] answer = new MemoryCore.Answer[1];
        listening(event -> {
            if (event instanceof BlockRedstoneEvent power) {
                try {
                    power.setNewCurrent(-3);
                } catch (IllegalArgumentException e) {
                    power.setNewCurrent(0);
                }
            }
        }, () -> answer[0] = core.fire(Events.BlockRedstone.NUMBER, out -> {
            out.i32(0);
            out.pos(new Pos(4, 100, 4));
            out.u8(0);
            out.u8(15);
        }));
        same(0, answer[0].changed().u8());
    }

    /** By day the event about a bed begins as a cancelled one, also when a plugin puts somebody to bed. That is not the word of a plugin. */
    public static void bedsByDayAreNotRefused() {
        bedByDay(BedResult.NOTPOSSIBLENOW, Component.translatable("block.minecraft.bed.no_sleep"));
        bedByDay(BedResult.OK, null);
    }

    private static void bedByDay(BedResult how, Component why) {
        int alice = LiveChecks.player("Alice").getEntityId();
        for (boolean refuses : new boolean[] {false, true}) {
            List<Boolean> before = new ArrayList<>();
            Consumer<Event> look = event -> {
                if (event instanceof PlayerBedEnterEvent bed) {
                    before.add(bed.isCancelled());
                    same(why, bed.enterAction().errorMessage());
                    if (refuses) {
                        bed.setCancelled(true);
                    }
                }
            };
            MemoryCore.Answer[] answer = new MemoryCore.Answer[1];
            listening(look, () -> answer[0] = core.fire(Events.PlayerBedEnter.NUMBER, out -> {
                out.i32(alice);
                out.pos(new Pos(30, 64, 30));
                out.u8(how.ordinal());
                out.bool(true);
                out.u8(org.bukkit.event.Event.Result.DEFAULT.ordinal());
            }));
            same(List.of(true), before);
            same(refuses, answer[0].cancelled());
        }
    }

    /** By day the light speaks against a sleep that fails for another reason, too. */
    public static void failedSleepsKnowOfTheLight() {
        int alice = LiveChecks.player("Alice").getEntityId();
        for (boolean light : new boolean[] {false, true}) {
            List<Boolean> seen = new ArrayList<>();
            Consumer<Event> look = event -> {
                if (event instanceof PlayerBedFailEnterEvent bed) {
                    seen.add(bed.enterAction().canSleep().success());
                }
            };
            listening(look, () -> core.fire(Events.BedFail.NUMBER, out -> {
                out.i32(alice);
                out.pos(new Pos(30, 64, 30));
                out.u8(BedResult.OBSTRUCTED.ordinal());
                out.bool(light);
                out.bool(false);
                out.opt(null, Out::bytes);
            }));
            same(List.of(!light), seen);
        }
    }

    /** Steps come without a hand, an item and a clicked place. */
    public static void stepsHaveNoHand() {
        int alice = LiveChecks.player("Alice").getEntityId();
        for (boolean refuses : new boolean[] {false, true}) {
            List<Object> seen = new ArrayList<>();
            Consumer<Event> look = event -> {
                if (event instanceof PlayerInteractEvent step) {
                    seen.addAll(Arrays.asList(step.getAction(), step.getHand(), step.getItem(), step.getClickedPosition(),
                            step.getClickedBlock().getX(), step.useInteractedBlock()));
                    step.setCancelled(refuses);
                }
            };
            MemoryCore.Answer[] answer = new MemoryCore.Answer[1];
            listening(look, () -> answer[0] = core.fire(Events.PlayerInteract.NUMBER, out -> {
                out.i32(alice);
                out.u8(Action.PHYSICAL.ordinal());
                out.u8(255);
                out.item(Item.EMPTY);
                out.pos(new Pos(30, 64, 30));
                out.u8(255);
                out.vec(new Vec(0, 0, 0));
                out.u8(org.bukkit.event.Event.Result.ALLOW.ordinal());
                out.u8(org.bukkit.event.Event.Result.DEFAULT.ordinal());
            }));
            same(Arrays.asList(Action.PHYSICAL, null, null, null, 30, org.bukkit.event.Event.Result.ALLOW), seen);
            same(refuses, answer[0].cancelled() || answer[0].has(0));
        }
    }

    /** A plugin that refuses a move may say where the player goes back to. */
    public static void refusedMovesLeadBack() {
        int alice = LiveChecks.player("Alice").getEntityId();
        for (boolean aside : new boolean[] {false, true}) {
            Consumer<Event> refuse = event -> {
                if (event instanceof PlayerMoveEvent move) {
                    move.setCancelled(true);
                    if (aside) {
                        move.setFrom(new Location(world(), 1, 65, 2));
                    }
                }
            };
            MemoryCore.Answer[] answer = new MemoryCore.Answer[1];
            listening(refuse, () -> answer[0] = core.fire(Events.PlayerMove.NUMBER, out -> {
                out.i32(alice);
                MemoryCore.writeLoc(out, new Loc(0, 5, 64, 5, 0, 0));
                MemoryCore.writeLoc(out, new Loc(0, 6, 64, 5, 0, 0));
                out.bool(true);
            }));
            holds(answer[0].cancelled(), "refused");
            same(aside, answer[0].has(0));
            if (aside) {
                In back = answer[0].changed();
                same(List.of(0, 1.0, 65.0, 2.0), List.of(back.i32(), back.f64(), back.f64(), back.f64()));
            }
        }
    }

    /** Handlers decide over every part of a hit. When they only make it harder the core counts the rest again. */
    public static void aHitHasParts() {
        Player alice = LiveChecks.player("Alice");
        int cow = world().spawn(new Location(world(), 40, 64, 40), Cow.class).getEntityId();
        double absorption = alice.getAbsorptionAmount();
        alice.setAbsorptionAmount(1);
        double[] parts = {10, 0, 0, 0, 0, -5, -1, 0, -1};
        same("3.0 of 10.0, blocks true, kept", struck(alice.getEntityId(), parts, event -> { }));
        same("7.0 of 20.0, blocks true, 20.0", struck(alice.getEntityId(), parts, event -> event.setDamage(20)));
        same("8.0 of 10.0, blocks true, 10.0 [10.0, 0.0, 0.0, 0.0, 0.0, 0.0, -1.0, 0.0, -1.0]",
                struck(alice.getEntityId(), parts, event -> event.setDamage(DamageModifier.ARMOR, 0)));
        same("3.0 of 10.0, blocks false, kept", struck(cow, parts, event -> { }));
        same("4.0 of 4.0, blocks false, kept", struck(cow, new double[0], event -> { }));
        alice.setAbsorptionAmount(absorption);
    }

    /** A handler hears which block hurts. Only an explosion has a place and a state from before it. The void and some explosions are blocks without a name. */
    public static void blocksHurt() {
        int cow = world().spawn(new Location(world(), 40, 64, 40), Cow.class).getEntityId();
        List<String> heard = new ArrayList<>();
        Consumer<Event> look = event -> {
            if (event instanceof EntityDamageByBlockEvent hit) {
                Block block = hit.getDamager();
                BlockState was = hit.getDamagerBlockState();
                heard.add(hit.getCause() + " " + (block == null ? null : block.getX() + " " + block.getY() + ' ' + block.getZ()) + ' '
                        + (was == null ? null : was.getType()) + ' ' + (hit.getDamageSource().getDamageLocation() != null));
            }
        };
        world().getBlockAt(41, 64, 40).setType(Material.STONE);
        listening(look, () -> {
            for (String cause : List.of("CONTACT", "LAVA", "BLOCK_EXPLOSION")) {
                hurt(cow, cause, new Pos(41, 64, 40), new double[0]);
                hurt(cow, cause, new Pos(0, Integer.MIN_VALUE, 0), new double[0]);
            }
            hurt(cow, "VOID", new Pos(0, Integer.MIN_VALUE, 0), new double[0]);
        });
        world().getBlockAt(41, 64, 40).setType(Material.AIR);
        same(List.of("CONTACT 41 64 40 null false", "LAVA 41 64 40 null false", "BLOCK_EXPLOSION 41 64 40 STONE true", "BLOCK_EXPLOSION null null false",
                "VOID null null false"), heard);
    }

    /** What lights something is a block only when nobody has done it and nothing has blown up. */
    public static void onlyBlocksThatLightAreNamed() {
        int alice = LiveChecks.player("Alice").getEntityId();
        List<String> heard = new ArrayList<>();
        Consumer<Event> look = event -> {
            if (event instanceof BlockIgniteEvent fire) {
                Entity by = fire.getIgnitingEntity();
                heard.add(fire.getCause() + " " + (by == null ? null : by.getName()) + ' ' + (fire.getIgnitingBlock() != null));
            }
        };
        listening(look, () -> {
            for (Ignition cause : List.of(Ignition.FLINTANDSTEEL, Ignition.LAVA, Ignition.EXPLOSION)) {
                for (int by : new int[] {-1, alice}) {
                    core.fire(Events.BlockIgnite.NUMBER, out -> {
                        out.i32(0);
                        out.pos(new Pos(30, 64, 30));
                        out.u8(cause.ordinal());
                        out.i32(by);
                        out.pos(new Pos(31, 64, 30));
                    });
                }
            }
        });
        same(List.of("FLINT_AND_STEEL null true", "FLINT_AND_STEEL Alice false", "LAVA null true", "LAVA Alice false",
                "EXPLOSION null false", "EXPLOSION Alice false"), heard);
    }

    private static MemoryCore.Answer hurt(int victim, String cause, Pos block, double[] parts) {
        return core.fire(Events.EntityDamage.NUMBER, out -> {
            out.i32(victim);
            out.str(cause);
            out.i32(0);
            out.i32(-1);
            out.i32(-1);
            out.pos(block);
            out.bool(false);
            out.bool(false);
            out.f64(parts.length == 0 ? 4 : parts[0]);
            out.doubles(parts);
        });
    }

    private static String struck(int victim, double[] parts, Consumer<EntityDamageEvent> change) {
        StringBuilder seen = new StringBuilder();
        MemoryCore.Answer[] answer = new MemoryCore.Answer[1];
        Consumer<Event> look = event -> {
            if (event instanceof EntityDamageEvent hit) {
                change.accept(hit);
                seen.append(hit.getFinalDamage()).append(" of ").append(hit.getDamage()).append(", blocks ")
                        .append(hit.isApplicable(DamageModifier.BLOCKING)).append(", ");
            }
        };
        listening(look, () -> answer[0] = hurt(victim, "CONTACT", new Pos(0, Integer.MIN_VALUE, 0), parts));
        if (answer[0].has(0)) {
            seen.append(answer[0].changed().f64());
        }
        if (answer[0].has(1)) {
            seen.append(' ').append(Arrays.toString(answer[0].changed().doubles()));
        }
        return seen + (answer[0].has(0) || answer[0].has(1) ? "" : "kept");
    }
}
