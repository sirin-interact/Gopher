package snoop;

import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.reflect.Constructor;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.lang.reflect.Proxy;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.Properties;
import java.util.Random;
import java.util.Set;
import java.util.UUID;
import java.util.function.Consumer;
import java.util.stream.Stream;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import org.bukkit.Bukkit;
import org.bukkit.ChatColor;
import org.bukkit.Color;
import org.bukkit.HeightMap;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.OfflinePlayer;
import org.bukkit.Particle;
import org.bukkit.Sound;
import org.bukkit.World;
import org.bukkit.WorldCreator;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.block.Biome;
import org.bukkit.block.Block;
import org.bukkit.block.Skull;
import org.bukkit.block.BlockState;
import org.bukkit.block.BlockFace;
import org.bukkit.block.Container;
import org.bukkit.block.data.BlockData;
import org.bukkit.command.CommandSender;
import org.bukkit.command.ProxiedCommandSender;
import org.bukkit.command.SimpleCommandMap;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.Item;
import org.bukkit.entity.Player;
import org.bukkit.entity.TextDisplay;
import org.bukkit.event.entity.CreatureSpawnEvent;
import org.bukkit.generator.BlockPopulator;
import org.bukkit.generator.ChunkGenerator;
import org.bukkit.generator.LimitedRegion;
import org.bukkit.generator.WorldInfo;
import org.bukkit.inventory.EquipmentSlotGroup;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.MenuType;
import org.bukkit.inventory.Merchant;
import org.bukkit.inventory.MerchantRecipe;
import org.bukkit.inventory.PlayerInventory;
import org.bukkit.inventory.meta.Damageable;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.MapMeta;
import org.bukkit.inventory.meta.SkullMeta;
import org.bukkit.loot.LootTable;
import org.bukkit.map.MapCanvas;
import org.bukkit.map.MapCursor;
import org.bukkit.map.MapRenderer;
import org.bukkit.map.MapView;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.util.Transformation;
import org.joml.Quaternionf;
import org.joml.Vector3f;

/** Uses one of everything that plugins look for behind the API. Every version of the game has it under the same names. */
final class Rummage {
    private static final String CRAFT = "org.bukkit.craftbukkit.";
    private static final String MAPS = "net.minecraft.world.level.saveddata.maps.";

    private final Player player;
    private final Consumer<String> complaints;
    private MapView map;

    Rummage(Player player, Consumer<String> complaints) {
        this.player = player;
        this.complaints = complaints;
    }

    private static boolean fits(Class<?>[] types, Object[] arguments) {
        boolean fits = types.length == arguments.length;
        for (int i = 0; fits && i < types.length; i++) {
            fits = arguments[i] == null || MethodType.methodType(types[i]).wrap().returnType().isInstance(arguments[i]);
        }
        return fits;
    }

    static Object make(String type, Object... arguments) throws ReflectiveOperationException {
        for (Constructor<?> constructor : Class.forName(type).getConstructors()) {
            if (fits(constructor.getParameterTypes(), arguments)) {
                return constructor.newInstance(arguments);
            }
        }
        throw new NoSuchMethodException("new " + type);
    }

    static Object invoke(Object target, String name, Object... arguments) throws ReflectiveOperationException {
        boolean isStatic = target instanceof String;
        Class<?> type = isStatic ? Class.forName((String) target) : target.getClass();
        for (Method method : type.getMethods()) {
            if (method.getName().equals(name) && Modifier.isStatic(method.getModifiers()) == isStatic
                    && fits(method.getParameterTypes(), arguments)) {
                method.setAccessible(true);
                return method.invoke(isStatic ? null : target, arguments);
            }
        }
        throw new NoSuchMethodException(type.getName() + '.' + name);
    }

    private void expect(String what, Object expected, Object found) {
        if (!expected.equals(found)) {
            complaints.accept(what + " is " + found + ", not " + expected);
        }
    }

    private void expectText(String what, String part, Object found) {
        if (!String.valueOf(found).contains(part)) {
            complaints.accept(what + " is " + found + " without " + part);
        }
    }

    /** Leaves gold in the chest, which the caller finds there later. */
    void run(Block chest) throws ReflectiveOperationException {
        blocks(chest);
        constants();
        particles(chest);
        places(chest);
        texts();
        people();
        shortcuts(chest);
        maps();
        note();
        additions(chest);
        heads();
        copies(chest);
        libraries(chest);
        land();
    }

    /** Few libraries name these, but many plugins bring such a library along. */
    private void libraries(Block chest) throws ReflectiveOperationException {
        Merchant shop = Bukkit.createMerchant(Component.text("Shop"));
        MerchantRecipe offer = new MerchantRecipe(new ItemStack(Material.DIAMOND, 3), 7);
        offer.addIngredient(new ItemStack(Material.EMERALD, 5));
        shop.setRecipes(List.of(offer));
        List<?> offers = (List<?>) invoke(Class.forName(CRAFT + "inventory.CraftMerchant").getMethod("getMerchant").invoke(shop), "getOffers");
        expect("The offers", 1, offers.size());
        expectText("The offer", "diamond", invoke(offers.getFirst(), "getResult"));

        CommandSender console = Bukkit.getConsoleSender();
        Object source = invoke(CRAFT + "command.VanillaCommandWrapper", "getListener", console);
        ProxiedCommandSender proxied = (ProxiedCommandSender) make(CRAFT + "command.ProxiedNativeCommandSender", source, console, player);
        expect("Who runs the command", player, proxied.getCallee());
        expect("Who gave it", console, proxied.audience());
        expect("Whether it may run", true, proxied.hasPermission("snoop.anything"));
        expect("The source of the command", source, invoke(proxied, "getHandle"));
        Method commands = Class.forName(CRAFT + "CraftServer").getMethod("getCommandMap");
        expect("The type of the commands", SimpleCommandMap.class, commands.getReturnType());
        expect("The commands of the server", Bukkit.getCommandMap(), commands.invoke(Bukkit.getServer()));

        NamespacedKey dungeon = NamespacedKey.minecraft("chests/simple_dungeon");
        Object table = invoke(CRAFT + "CraftLootTable", "minecraftToBukkit", invoke(CRAFT + "util.CraftNamespacedKey", "toMinecraft", dungeon));
        expect("The loot", dungeon, ((LootTable) table).getKey());

        Object level = invoke(chest.getWorld(), "getHandle");
        Object chunk = invoke(level, "getChunkIfLoaded", chest.getX() >> 4, chest.getZ() >> 4);
        make("net.minecraft.network.protocol.game.ClientboundLevelChunkWithLightPacket", chunk, invoke(level, "getLightEngine"), null, null, false);
        Object apple = invoke(CRAFT + "inventory.CraftItemStack", "asNMSCopy", new ItemStack(Material.GOLDEN_APPLE));
        Object drop = make("net.minecraft.world.entity.item.ItemEntity", level, chest.getX() + 0.5, chest.getY() + 1.0, chest.getZ() + 0.5, apple);
        invoke(level, "addFreshEntityWithPassengers", drop, CreatureSpawnEvent.SpawnReason.CUSTOM);
        Item dropped = (Item) invoke(drop, "getBukkitEntity");
        expect("Whether the apple is there", true, dropped.isValid());
        Object here = invoke(invoke(level, "moonrise$getEntityLookup"), "getChunk", chest.getX() >> 4, chest.getZ() >> 4);
        expect("Whether nobody is in the chunk", false, invoke(here, "isEmpty"));
        expect("Whether the apple is in the chunk", true, ((List<?>) invoke(here, "getAllEntities")).contains(drop));
        expect("Whether the apple is in the chunk, too", true,
                List.of((Object[]) invoke(level, "getChunkEntities", chest.getX() >> 4, chest.getZ() >> 4)).contains(dropped));
        expect("A chunk that is not there", true, invoke(invoke(level, "moonrise$getEntityLookup"), "getChunk", 9999, 9999) == null);
        expect("The range of new mobs", (byte) 8, SnoopPlugin.field(SnoopPlugin.field(level, "spigotConfig"), "mobSpawnRange"));
        dropped.remove();
        if (Bukkit.getMinecraftVersion().equals("1.21.11")) {
            expectText("The copy of an apple", "golden_apple", invoke("net.minecraft.world.item.ItemStack", "fromBukkitCopy", new ItemStack(Material.GOLDEN_APPLE)));
            expect("Whether the level is behind a block", true, Stream.of(chest.getClass().getMethods()).anyMatch(method ->
                    method.getName().equals("getHandle") && method.getReturnType().getSimpleName().equals("LevelAccessor")));
        }
    }

    /** What a copy of a chest has inside, in both forms. */
    private void copies(Block chest) throws ReflectiveOperationException {
        Container copy = (Container) chest.getState();
        expect("Whether the copy holds something", true, Class.forName(CRAFT + "block.CraftBlockEntityState").isInstance(copy));
        invoke(invoke(copy, "getSnapshot"), "setItem", 7, invoke(CRAFT + "inventory.CraftItemStack", "asNMSCopy", new ItemStack(Material.APPLE, 2)));
        expect("What the chest has so far", true, ((Container) chest.getState()).getInventory().getItem(7) == null);
        copy.update();
        expect("What is in the chest now", new ItemStack(Material.APPLE, 2), ((Container) chest.getState()).getInventory().getItem(7));
        expect("Whether a stone holds something", false, Class.forName(CRAFT + "block.CraftBlockEntityState").isInstance(
                chest.getRelative(0, -1, 0).getState()));
    }

    /** Populators may work with the level and the chunks behind the region. */
    private void land() {
        World dug = new WorldCreator("dug").generator(new ChunkGenerator() {
            @Override
            public List<BlockPopulator> getDefaultPopulators(World world) {
                return List.of(new BlockPopulator() {
                    @Override
                    public void populate(WorldInfo world, Random random, int x, int z, LimitedRegion region) {
                        try {
                            dig(region, x, z);
                        } catch (ReflectiveOperationException e) {
                            throw new IllegalStateException(e);
                        }
                    }
                });
            }
        }).createWorld();
        expect("The deep block", Material.STONE, dug.getBlockAt(3, 5, 3).getType());
        expect("The biome of the land", Biome.DESERT, dug.getBlockAt(5, 9, 5).getBiome());
        expect("The chest in the land", new ItemStack(Material.APPLE, 2),
                ((Container) dug.getBlockAt(4, 5, 4).getState()).getInventory().getItem(1));
        Bukkit.unloadWorld(dug, false);
    }

    private static void dig(LimitedRegion region, int x, int z) throws ReflectiveOperationException {
        Object level = invoke(region, "getHandle");
        Class<?> places = Class.forName("net.minecraft.core.BlockPos");
        Object deep = places.getConstructor(int.class, int.class, int.class).newInstance((x << 4) + 3, 5, (z << 4) + 3);
        invoke(level, "setBlock", deep, invoke(Material.STONE.createBlockData(), "getState"), 2);
        Object chunk = invoke(level, "getChunk", x, z);
        Object place = places.getConstructor(int.class, int.class, int.class).newInstance((x << 4) + 4, 5, (z << 4) + 4);
        invoke(chunk, "setBlockState", place, invoke(Material.CHEST.createBlockData(), "getState"), 0);
        invoke(invoke(chunk, "getBlockEntity", place), "setItem", 1,
                invoke(CRAFT + "inventory.CraftItemStack", "asNMSCopy", new ItemStack(Material.APPLE, 2)));
        for (int i = 0; i < 16; i++) {
            invoke(chunk, i % 2 == 0 ? "setBiome" : "setNoiseBiome", i & 3, 2, i >> 2, invoke(CRAFT + "block.CraftBiome", "bukkitToMinecraftHolder", Biome.DESERT));
        }
    }

    /** Members that the official classes lack, but not those of a real server. */
    private void additions(Block chest) throws ReflectiveOperationException {
        Object level = invoke(chest.getWorld(), "getHandle");
        Class<?> accessor = Class.forName("net.minecraft.world.level.LevelAccessor");
        expect("The level behind", level, accessor.getMethod("getMinecraftWorld").invoke(level));
        expect("The server of the level", Bukkit.getServer(), invoke(level, "getCraftServer"));
        Object levels = invoke(invoke(level, "getServer"), "getAllLevels");
        expect("The first of all levels", level, ((Iterable<?>) levels).iterator().next());
        expect("The level by its key", level, invoke(invoke(level, "getServer"), "getLevel", invoke(level, "dimension")));
        expectText("The kind of the level", "overworld", invoke(level, "getTypeKey"));
        Object position = invoke(chest, "getPosition");
        Object state = invoke(level, "getBlockStateIfLoaded", position);
        expect("The data of the block", chest.getBlockData(), invoke(state, "asBlockData"));
        Object block = invoke(level, "getBlockIfLoaded", position);
        expect("Whether it is itself", true, invoke(state, "is", block));
        expect("The fluid of the block", true, invoke(invoke(level, "getFluidIfLoaded", position), "isEmpty"));
        Object chunk = invoke(level, "getChunk", chest.getX() >> 4, chest.getZ() >> 4);
        expect("The place of the chunk", chest.getX() >> 4, chunk.getClass().getField("locX").get(chunk));
        invoke(chunk, "setBiome", chest.getX() >> 2, chest.getY() >> 2, chest.getZ() >> 2,
                invoke(CRAFT + "block.CraftBiome", "bukkitToMinecraftHolder", Biome.SAVANNA));
        expectText("The biome", "savanna", invoke(level, "getUncachedNoiseBiome", chest.getX() >> 2, chest.getY() >> 2, chest.getZ() >> 2));
        expect("The slots of armour", EquipmentSlotGroup.ARMOR, invoke(CRAFT + "CraftEquipmentSlot", "getSlotGroup",
                invoke(CRAFT + "CraftEquipmentSlot", "getNMSGroup", EquipmentSlotGroup.ARMOR)));
        Class<?> server = Class.forName("net.minecraft.server.MinecraftServer");
        expect("The tick", Bukkit.getCurrentTick(), server.getField("currentTick").get(null));
        Object numbers = Class.forName(CRAFT + "util.CraftMagicNumbers").getField("INSTANCE").get(null);
        expect("The version of the data", Bukkit.getUnsafe().getDataVersion(), invoke(numbers, "getDataVersion"));
        if (List.of("1.21.11", "26.1.2", "26.2").contains(Bukkit.getMinecraftVersion())) { // later ones only have CraftItemStack
            ItemStack apples = new ItemStack(Material.APPLE, 3);
            Object official = invoke("net.minecraft.world.item.ItemStack", "fromBukkitCopy", apples);
            for (String way : new String[] {"asBukkitCopy", "asBukkitMirror", "getBukkitStack"}) {
                expect("The item by " + way, apples, invoke(official, way));
            }
        }
        if (List.of("1.21.11", "26.1.2").contains(Bukkit.getMinecraftVersion())) { // later ones read items in another way
            Object saved = invoke("net.minecraft.nbt.TagParser", "parseCompoundFully", "{id:\"minecraft:apple\",count:3,DataVersion:"
                    + Bukkit.getUnsafe().getDataVersion() + "}");
            expect("The item that was saved", new ItemStack(Material.APPLE, 3),
                    numbers.getClass().getDeclaredMethod("deserializeItem", saved.getClass()).invoke(numbers, saved));
        }

        recipe(level);
        display(chest.getLocation());
        Object relit = invoke(invoke(level, "getChunkSource"), "getLightEngine");
        expect("The chunks with new light", 1, invoke(relit, "starlight$serverRelightChunks", List.of(invoke(chunk, "getPos")), null, null));

        Object stack = invoke(CRAFT + "inventory.CraftItemStack", "asNMSCopy", new ItemStack(Material.IRON_SWORD));
        invoke(stack, "setItem", invoke(CRAFT + "util.CraftMagicNumbers", "getItem", Material.GOLDEN_SWORD));
        invoke(stack, "hurtAndBreak", 3, level, null, (java.util.function.Consumer<Object>) broken -> {});
        ItemStack sword = (ItemStack) invoke(CRAFT + "inventory.CraftItemStack", "asBukkitCopy", stack);
        expect("The changed sword", Material.GOLDEN_SWORD, sword.getType());
        expect("The use of the sword", 3, ((org.bukkit.inventory.meta.Damageable) sword.getItemMeta()).getDamage());

        Item apple = chest.getWorld().dropItem(chest.getLocation().add(0, 3, 0), new ItemStack(Material.APPLE));
        expect("The life of an item", 6000, SnoopPlugin.field(invoke(apple, "getHandle"), "despawnRate"));
        apple.remove();
        Object handle = invoke(player, "getHandle");
        expect("The time without another hit", 20, handle.getClass().getField("invulnerableDuration").get(handle));
        Object effect = invoke(CRAFT + "potion.CraftPotionUtil", "fromBukkit", new PotionEffect(PotionEffectType.LUCK, 100, 1));
        invoke(handle, "addEffect", effect, org.bukkit.event.entity.EntityPotionEffectEvent.Cause.PLUGIN);
        expect("Whether there is luck", true, player.hasPotionEffect(PotionEffectType.LUCK));
        player.removePotionEffect(PotionEffectType.LUCK);
        expect("Whether there is more than one value", true, ((List<?>) invoke(invoke(handle, "getEntityData"), "packAll")).size() > 5);
        Object board = invoke(Bukkit.getScoreboardManager().getMainScoreboard(), "getHandle");
        expect("The board", board, invoke(Bukkit.getScoreboardManager().getMainScoreboard(), "getHandle"));
        Object entry = ((List<?>) invoke(invoke("net.minecraft.network.protocol.game.ClientboundPlayerInfoUpdatePacket",
                "createSinglePlayerInitializing", handle, false), "entries")).getFirst();
        expect("Whether the player is listed", false, invoke(entry, "listed"));
    }

    /** Builders of heads reach into the class of the meta, because the API had no way for that once. */
    /** What a plugin gets that wants another server.properties. */
    private void settings(Object server) throws ReflectiveOperationException {
        Object usual = invoke(server.getClass().getField("settings").get(server), "getProperties");
        Properties values = new Properties((Properties) usual.getClass().getField("properties").get(usual));
        values.setProperty("enforce-secure-profile", "false");
        Object other = invoke(usual, "reload", invoke(server, "registryAccess"), values, server.getClass().getField("options").get(server));
        expect("Whether the server wants signatures", false, other.getClass().getField("enforceSecureProfile").get(other));
    }

    /** Since 26.4 the words behind arguments of the game come from such a source. */
    private void proposals(Object source) throws ReflectiveOperationException {
        if (Stream.of(source.getClass().getMethods()).noneMatch(method -> method.getName().equals("entity"))) {
            return;
        }
        expect("The entity of the source", invoke(player, "getHandle"), invoke(source, "entity"));
        Object kind = Class.forName("net.minecraft.commands.suggestions.SuggestionContext$ElementSuggestionType").getField("ELEMENTS").get(null);
        Object items = Class.forName("net.minecraft.core.registries.Registries").getField("ITEM").get(null);
        Object found = invoke(source, "suggestRegistryElements", null, items, kind,
                make("com.mojang.brigadier.suggestion.SuggestionsBuilder", "netherite_swo", 0), (java.util.function.Predicate<Object>) item -> true);
        expectText("The proposals", "minecraft:netherite_sword", ((java.util.concurrent.CompletableFuture<?>) found).join());
    }

    /** Plugins put what a display shows into packets of their own. */
    private void display(Location at) throws ReflectiveOperationException {
        TextDisplay text = at.getWorld().spawn(at, TextDisplay.class);
        text.text(Component.text("Open me"));
        text.customName(Component.text("Shop"));
        text.setLineWidth(77);
        text.setTransformation(new Transformation(new Vector3f(1, 2, 3), new Quaternionf(), new Vector3f(4, 4, 4), new Quaternionf()));
        Object data = invoke(invoke(text, "getHandle"), "getEntityData");
        expectText("What clients see of the text", "Open me", invoke(data, "getNonDefaultValues"));
        expectText("The width of the text", "77", invoke(data, "getNonDefaultValues"));
        expectText("The name of the text", "Shop", invoke(data, "getNonDefaultValues"));
        text.text(Component.text("Closed"));
        text.customName(null);
        expectText("What clients see later", "Closed", invoke(data, "packAll"));
        expect("A name that is gone", false, invoke(data, "packAll").toString().contains("Shop"));
        text.remove();
    }

    /** A recipe of the game that a plugin gives to the server. */
    private void recipe(Object level) throws ReflectiveOperationException {
        Object json = Class.forName("com.mojang.serialization.JsonOps").getField("INSTANCE").get(null);
        Object form = com.google.gson.JsonParser.parseString(
                "{\"type\": \"minecraft:crafting_shapeless\", \"ingredients\": [\"minecraft:dirt\"], \"result\": {\"id\": \"minecraft:diamond\"}}");
        Class<?> recipes = Class.forName("net.minecraft.world.item.crafting.Recipe");
        boolean divided = Stream.of(recipes.getFields()).anyMatch(field -> field.getName().equals("DIRECT_CODEC"));
        Object codec = recipes.getField(divided ? "DIRECT_CODEC" : "CODEC").get(null);
        Object read = invoke(codec, "parse", invoke(invoke(level, "registryAccess"), "createSerializationContext", json), form);
        Object key = invoke("net.minecraft.resources.ResourceKey", "create",
                Class.forName("net.minecraft.core.registries.Registries").getField("RECIPE").get(null),
                invoke("net.minecraft.resources.Identifier", "fromNamespaceAndPath", "snoop", "gems"));
        invoke(invoke(invoke(level, "getServer"), "getRecipeManager"), "addRecipe",
                make("net.minecraft.world.item.crafting.RecipeHolder", key, invoke(read, "getOrThrow")));
        NamespacedKey gems = new NamespacedKey("snoop", "gems");
        expect("What the recipe of the game makes", new ItemStack(Material.DIAMOND), Bukkit.getRecipe(gems).getResult());
        Bukkit.removeRecipe(gems);
    }

    private void heads() throws ReflectiveOperationException {
        ItemStack head = new ItemStack(Material.PLAYER_HEAD);
        ItemMeta meta = head.getItemMeta();
        Class<?> type = Class.forName("net.minecraft.world.item.component.ResolvableProfile");
        Object profile = type.getMethod("createResolved", invoke(player, "getProfile").getClass()).invoke(null, invoke(player, "getProfile"));
        Method method = meta.getClass().getDeclaredMethod("setProfile", type);
        method.setAccessible(true);
        method.invoke(meta, profile);
        expect("The owner of the head", player.getName(), ((SkullMeta) meta).getOwner());
        ItemMeta other = head.getItemMeta();
        Field field = other.getClass().getDeclaredField("profile");
        field.setAccessible(true);
        expect("Whether the head has nobody", true, field.get(other) == null);
        field.set(other, profile);
        head.setItemMeta(other);
        expect("The owner of the other head", player.getName(), ((SkullMeta) head.getItemMeta()).getOwner());
        expectText("The profile of the head", player.getName(), invoke(field.get(head.getItemMeta()), "partialProfile"));
        Class<?> official = Class.forName(CRAFT + "inventory.CraftMetaSkull");
        expect("The class of heads", official, meta.getClass());
        MethodHandles.Lookup lookup = MethodHandles.lookup();
        MethodHandle reader = lookup.unreflectGetter(field).asType(MethodType.methodType(Object.class, ItemMeta.class));
        ItemMeta third = head.getItemMeta();
        try {
            expectText("The profile by a handle", player.getName(), invoke(reader.invokeExact(third), "partialProfile"));
            lookup.unreflect(method).invoke(third, null);
        } catch (Throwable e) {
            throw new IllegalStateException(e);
        }
        expect("Whether the owner was taken away", true, ((SkullMeta) third).getOwner() == null);
        Block place = player.getLocation().getBlock().getRelative(0, 3, 0);
        place.setType(Material.PLAYER_HEAD);
        BlockState skull = place.getState();
        Field inBlock = Class.forName(CRAFT + "block.CraftSkull").getDeclaredField("profile");
        inBlock.setAccessible(true);
        inBlock.set(skull, profile);
        skull.update(true);
        expect("The owner of the head that stands", player.getName(), ((Skull) place.getState()).getOwner());
        expectText("The profile of the head that stands", player.getName(), invoke(inBlock.get(place.getState()), "partialProfile"));
        place.setType(Material.AIR);
    }

    /** Sends a message that the game does not know. */
    private void note() throws ReflectiveOperationException {
        Object id = invoke(CRAFT + "util.CraftNamespacedKey", "toMinecraft", new NamespacedKey("snoop", "note"));
        Class<?> message = Class.forName("net.minecraft.network.protocol.common.custom.DiscardedPayload");
        Object payload = message.getConstructor(id.getClass(), byte[].class).newInstance(id, "a note".getBytes(StandardCharsets.UTF_8));
        Class<?> packet = Class.forName("net.minecraft.network.protocol.common.ClientboundCustomPayloadPacket");
        Object listener = SnoopPlugin.field(invoke(player, "getHandle"), "connection");
        invoke(listener, "send", packet.getConstructors()[0].newInstance(payload));
    }

    private void blocks(Block chest) throws ReflectiveOperationException {
        chest.setType(Material.CHEST);
        ((Container) chest.getState()).getInventory().addItem(new ItemStack(Material.DIAMOND, 2));
        Object level = invoke(chest.getWorld(), "getHandle");
        Object position = invoke(chest, "getPosition");
        Object state = invoke(level, "getBlockState", position);
        expectText("The block", "chest", state);
        expect("The lack of a fluid", true, invoke(invoke(level, "getFluidState", position), "isEmpty"));
        expect("The chunk of the block", true, invoke(level, "isLoaded", position));
        Object registries = invoke(CRAFT + "CraftRegistry", "getMinecraftRegistry");
        Object tile = invoke(level, "getBlockEntity", position);
        expectText("The content", "minecraft:diamond", invoke(tile, "saveWithoutMetadata", registries));
        invoke(tile, "setItem", 5, invoke(CRAFT + "inventory.CraftItemStack", "asNMSCopy", new ItemStack(Material.GOLD_INGOT, 3)));
        Block above = chest.getRelative(0, 2, 0);
        invoke(level, "setBlock", invoke(above, "getPosition"), state, 3);
        expect("The block above", Material.CHEST, above.getType());
        invoke(level, "destroyBlock", invoke(above, "getPosition"), false, null, 1);
        expect("The block above", Material.AIR, above.getType());
        invoke(level, "levelEvent", null, 2001, position, 1);
        chunks(level, above, position, state);
        maps(level, chest);
        ticks(invoke(level, "getServer"));
        Object settings = invoke("io.papermc.paper.configuration.GlobalConfiguration", "get");
        expect("Whether a proxy vouches for players", Bukkit.getServerConfig().isProxyOnlineMode(),
                invoke(settings.getClass().getField("proxies").get(settings), "isProxyOnlineMode"));
    }

    /** What plugins ask for that draw maps. */
    private void maps(Object level, Block chest) throws ReflectiveOperationException {
        World world = chest.getWorld();
        int x = chest.getX() >> 4;
        int z = chest.getZ() >> 4;
        Object kind = Class.forName("net.minecraft.world.level.levelgen.Heightmap$Types").getField("WORLD_SURFACE").get(null);
        Object chunk = invoke(level, "getChunk", x, z);
        Object heights = invoke(chunk, "getOrCreateHeightmapUnprimed", kind);
        for (Block block : List.of(chest, world.getBlockAt(x << 4, 0, z << 4), world.getBlockAt((x << 4) + 15, 0, (z << 4) + 15))) {
            expect("The free height", world.getHighestBlockYAt(block.getX(), block.getZ(), HeightMap.WORLD_SURFACE) + 1,
                    invoke(heights, "getFirstAvailable", block.getX() & 15, block.getZ() & 15));
        }
        world.setBiome(x << 4, 0, z << 4, Biome.DESERT);
        world.getBlockAt(x << 4, 0, z << 4).setType(Material.STONE);
        Object section = ((Object[]) invoke(chunk, "getSections"))[-world.getMinHeight() >> 4];
        expectText("The biome in the chunk", "desert", invoke(invoke(section, "getBiomes"), "get", 0, 0, 0));
        expectText("The biome in the level", "desert", invoke(level, "getUncachedNoiseBiome", x << 2, 0, z << 2));
        Object saved = invoke(invoke("net.minecraft.world.level.chunk.storage.SerializableChunkData", "copyOf", level, chunk), "write");
        expectText("The chunk in its file", "minecraft:chest", saved);
        expectText("The chunk in its file", "minecraft:desert", saved);
        expectText("The chunk in its file", "SkyLight", saved);
        Object files = invoke(level, "getChunkSource").getClass().getField("chunkMap").get(invoke(level, "getChunkSource"));
        Object place = invoke(chunk, "getPos");
        expect("The file", saved, ((java.util.concurrent.CompletableFuture<?>) invoke(files, "read", place)).join() instanceof java.util.Optional<?> file
                ? file.orElseThrow() : null);
        expect("The seed", world.getSeed(), invoke(level, "getSeed"));
        expect("The border", world.getWorldBorder().getSize(), invoke(invoke(level, "getWorldBorder"), "getSize"));
        Object data = null;
        for (Field field : level.getClass().getDeclaredFields()) {
            if (field.getName().equals("serverLevelData") && !field.getType().isInterface()) {
                field.setAccessible(true);
                data = field.get(level);
            }
        }
        expect("The spawn", world.getSpawnLocation().getBlockX(), invoke(invoke(invoke(data, "getRespawnData"), "pos"), "getX"));
        expect("The spawn of the level", world.getSpawnLocation().getBlockZ(),
                invoke(invoke(invoke(invoke(level, "getLevelData"), "getRespawnData"), "pos"), "getZ"));
        Object scheduler = invoke(level, "moonrise$getChunkTaskScheduler");
        Object holder = invoke(scheduler.getClass().getField("chunkHolderManager").get(scheduler), "getChunkHolder", x, z);
        expect("The chunk of its holder", chunk, invoke(holder, "getChunkIfPresentUnchecked", new Object[] {null}));
        expect("The place of the data", player.getPersistentDataContainer(),
                Class.forName(CRAFT + "entity.CraftPlayer").getMethod("getPersistentDataContainer").invoke(player));
        Object access = SnoopPlugin.field(invoke(level, "getServer"), "storageSource");
        expect("The folder", world.getWorldFolder().toPath(), invoke(access, "getDimensionPath", invoke(level, "dimension")));
    }

    private void ticks(Object server) throws ReflectiveOperationException {
        expect("The number of averages", 3, ((double[]) server.getClass().getField("recentTps").get(server)).length);
        Object times = server.getClass().getField("tickTimes5s").get(server);
        Object report = invoke(times, "generateTickReport", null, System.nanoTime(), 50_000_000L);
        long[] raw = (long[]) invoke(invoke(report, "timePerTickData"), "rawData");
        expect("The newest tick", Bukkit.getTickTimes()[0], raw[0]);
    }

    /** Many plugins read and change whole areas this way, because it is faster on other servers. */
    private void chunks(Object level, Block above, Object position, Object state) throws ReflectiveOperationException {
        int x = above.getX() >> 4;
        int z = above.getZ() >> 4;
        Object chunk = invoke(level, "getChunk", x, z);
        expect("The chunk", chunk, invoke(invoke(level, "getChunkSource"), "getChunkNow", x, z));
        expect("A chunk far away", true, invoke(invoke(level, "getChunkSource"), "getChunkNow", x + 5000, z) == null);
        expect("Whether beings live at the chest", true, invoke(level, "isPositionEntityTicking", position));
        for (String question : List.of("areEntitiesLoaded", "isPositionTickingWithEntitiesLoaded", "shouldTickBlocksAt")) {
            expect(question + " here", true, invoke(level, question, x & 0xffffffffL | (long) z << 32));
            expect(question + " far away", false, invoke(level, question, x + 5000 & 0xffffffffL | (long) z << 32));
        }
        for (String question : List.of("areEntitiesActuallyLoadedAndTicking", "canSpawnEntitiesInChunk")) {
            expect(question + " here", true, invoke(level, question, make("net.minecraft.world.level.ChunkPos", x, z)));
        }
        double inside = 0.4;
        for (Block block : List.of(above, above.getRelative(0, -2, 0))) {
            Object box = make("net.minecraft.world.phys.AABB", block.getX() + inside, block.getY() + inside, block.getZ() + inside,
                    block.getX() + 1 - inside, block.getY() + 1 - inside, block.getZ() + 1 - inside);
            expect("Room in " + block.getType(), block.isPassable(), invoke(level, "noCollision", box));
        }
        expect("The block in the chunk", state, invoke(chunk, "getBlockState", position));
        expectText("The content in the chunk", "Chest", invoke(chunk, "getBlockEntity", position));
        expect("The number of contents", above.getChunk().getTileEntities().length, ((Map<?, ?>) invoke(chunk, "getBlockEntities")).size());
        Object place = invoke(above, "getPosition");
        Object air = invoke(chunk, "getBlockState", place);
        expect("What was there", air, invoke(chunk, "setBlockState", place, state, 0));
        expect("The block above", Material.CHEST, above.getType());
        int index = (int) invoke(chunk, "getSectionIndex", above.getY());
        Object section = ((Object[]) invoke(chunk, "getSections"))[index];
        int[] in = {above.getX() & 15, above.getY() & 15, above.getZ() & 15};
        expect("The block in the section", state, invoke(section, "getBlockState", in[0], in[1], in[2]));
        expect("The empty section", false, invoke(section, "hasOnlyAir"));
        invoke(section, "setBlockState", in[0], in[1], in[2], air);
        expect("The block above", Material.AIR, above.getType());
        above.setType(Material.STONE);
        section = invoke(chunk, "getSection", index);
        expectText("The stone in the section", "stone", invoke(section, "getBlockState", in[0], in[1], in[2]));
        Object heights = Enum.valueOf(Class.forName("net.minecraft.world.level.levelgen.Heightmap$Types").asSubclass(Enum.class), "WORLD_SURFACE");
        expect("The height of the chunk", above.getY(), invoke(chunk, "getHeight", heights, in[0], in[2]));
        expect("The height of the level", above.getY() + 1, invoke(level, "getHeight", heights, above.getX(), above.getZ()));
        invoke(invoke(level, "getChunkSource"), "blockChanged", place);
        above.setType(Material.AIR);
        sections(chunk, above.getRelative(0, 5, 0));
    }

    /** The sections of a chunk are copies, and right in the line after each change all the same. */
    private void sections(Object chunk, Block free) throws ReflectiveOperationException {
        int index = (int) invoke(chunk, "getSectionIndex", free.getY());
        int[] in = {free.getX() & 15, free.getY() & 15, free.getZ() & 15};
        for (int i = 0; i < 6; i++) {
            Material kind = i % 2 == 0 ? Material.GLASS : Material.DIRT;
            free.setType(kind, i < 3);
            Object section = invoke(chunk, "getSection", index);
            Object state = invoke(section, "getBlockState", in[0], in[1], in[2]);
            expect("The block in the section", kind, ((BlockData) invoke(state, "asBlockData")).getMaterial());
            invoke(section, "setBlockState", in[0], in[1], in[2], invoke(Material.STONE.createBlockData(), "getState"));
            expect("The block of the section", Material.STONE, free.getType());
            for (int look = 0; look < 3; look++) { // there is nothing left to do at the last one, so that it makes no copy
                expectText("The new block in the section", "stone", invoke(invoke(chunk, "getSection", index), "getBlockState", in[0], in[1], in[2]));
            }
        }
        free.setType(Material.AIR);
    }

    private void constants() throws ReflectiveOperationException {
        String numbers = CRAFT + "util.CraftMagicNumbers";
        expect("The material", Material.STONE, invoke(numbers, "getMaterial", invoke(numbers, "getItem", Material.STONE)));
        expect("The material", Material.STONE, invoke(numbers, "getMaterial", invoke(numbers, "getBlock", Material.STONE)));
        String attributes = CRAFT + "attribute.CraftAttribute";
        expect("The attribute", Attribute.MAX_HEALTH, invoke(attributes, "minecraftHolderToBukkit",
                invoke(attributes, "bukkitToMinecraftHolder", Attribute.MAX_HEALTH)));
        String enchantments = CRAFT + "enchantments.CraftEnchantment";
        expect("The enchantment", Enchantment.SHARPNESS, invoke(enchantments, "minecraftHolderToBukkit",
                invoke(enchantments, "bukkitToMinecraftHolder", Enchantment.SHARPNESS)));
        PotionEffect speed = new PotionEffect(PotionEffectType.SPEED, 100, 1);
        String potions = CRAFT + "potion.CraftPotionUtil";
        expect("The effect", speed, invoke(potions, "toBukkit", invoke(potions, "fromBukkit", speed)));
        NamespacedKey key = new NamespacedKey("snoop", "key");
        String keys = CRAFT + "util.CraftNamespacedKey";
        expect("The key", key, invoke(keys, "fromMinecraft", invoke(keys, "toMinecraft", key)));
        both("CraftSound", Sound.ENTITY_CAT_AMBIENT);
        both("entity.CraftEntityType", EntityType.ZOMBIE);
        both("potion.CraftPotionEffectType", PotionEffectType.SPEED);
        String kinds = CRAFT + "entity.CraftEntityType";
        expectText("The kind", "zombie", invoke(kinds, "bukkitToMinecraft", EntityType.ZOMBIE));
        expect("The kind of an item", Material.STICK, invoke(CRAFT + "inventory.CraftItemType", "minecraftToBukkit",
                invoke(CRAFT + "util.CraftMagicNumbers", "getItem", Material.STICK)));
        expect("The window", invoke(CRAFT + "inventory.CraftMenuType", "bukkitToMinecraft", MenuType.GENERIC_9X4),
                invoke(CRAFT + "inventory.CraftContainer", "getNotchInventoryType", Bukkit.createInventory(null, 36)));
        ItemStack sword = new ItemStack(Material.DIAMOND_SWORD);
        sword.addEnchantment(Enchantment.SHARPNESS, 3);
        sword.editMeta(meta -> meta.getPersistentDataContainer().set(key, PersistentDataType.INTEGER, 7));
        String stacks = CRAFT + "inventory.CraftItemStack";
        expect("The sword", sword, invoke(stacks, "asBukkitCopy", invoke(stacks, "asNMSCopy", sword)));
        Class<?> type = Class.forName(stacks);
        expect("The other sword", sword, type.getDeclaredConstructor(ItemStack.class).newInstance(sword));
        Field form = type.getDeclaredField("handle");
        form.setAccessible(true);
        expect("The sword inside", sword, invoke(stacks, "asBukkitCopy",
                read(MethodHandles.lookup().unreflectGetter(form), invoke(stacks, "asCraftCopy", sword))));
    }

    private static Object read(MethodHandle getter, Object target) {
        try {
            return getter.invoke(target);
        } catch (Throwable e) {
            throw new IllegalStateException(e);
        }
    }

    private void particles(Block at) throws ReflectiveOperationException {
        String particles = CRAFT + "CraftParticle";
        Object dust = invoke(particles, "createParticleParam", Particle.DUST, new Particle.DustOptions(Color.RED, 2));
        expect("The particle", Particle.DUST, invoke(particles, "minecraftToBukkit", invoke(dust, "getType")));
        Object reached = invoke(invoke(at.getWorld(), "getHandle"), "sendParticles", dust, true, true,
                player.getX(), player.getY(), player.getZ(), 5, 0.1, 0.1, 0.1, 0.0);
        expect("That somebody sees particles", true, (int) reached > 0);
    }

    private void both(String converter, Object constant) throws ReflectiveOperationException {
        Object official = invoke(CRAFT + converter, "bukkitToMinecraft", constant);
        expect("There and back", constant, invoke(CRAFT + converter, "minecraftToBukkit", official));
        Object holder = invoke(CRAFT + converter, "bukkitToMinecraftHolder", constant);
        expect("The held one", official, invoke(holder, "value"));
    }

    private void places(Block block) throws ReflectiveOperationException {
        String locations = CRAFT + "util.CraftLocation";
        Location at = block.getLocation().add(0.5, 0.25, 0.75);
        Object level = invoke(block.getWorld(), "getHandle");
        Object exact = invoke(locations, "toVec3", at);
        expect("The place", at, invoke(locations, "toBukkit", exact, block.getWorld()));
        expect("The place", at, invoke(locations, "toBukkit", exact, level));
        expect("The block at the place", invoke(block, "getPosition"), invoke(locations, "toBlockPosition", at));
        expect("The place in all worlds", block.getLocation(), invoke(locations, "fromGlobalPos", invoke(locations, "toGlobalPos", at)));
        expect("The vector", at.toVector(), invoke(CRAFT + "util.CraftVector", "toBukkit", exact));
        String blocks = CRAFT + "block.CraftBlock";
        expect("The same block", block, invoke(blocks, "at", level, invoke(block, "getPosition")));
        expect("The state", invoke(block.getState(), "getHandle"), invoke(block, "getNMS"));
        expect("The place of the state", invoke(block, "getPosition"), invoke(block.getState(), "getPosition"));
        expect("The block of the state", block, Class.forName(CRAFT + "block.CraftBlockState").getMethod("getBlock").invoke(block.getState()));
        expect("The side", BlockFace.EAST, invoke(blocks, "notchToBlockFace", invoke(blocks, "blockFaceToNotch", BlockFace.EAST)));
    }

    private void texts() throws ReflectiveOperationException {
        String messages = CRAFT + "util.CraftChatMessage";
        Object[] lines = (Object[]) invoke(messages, "fromString", "\u00a7aHello\nworld");
        expect("The number of lines", 2, lines.length);
        expect("The number of texts", 1, ((Object[]) invoke(messages, "fromString", "\u00a7aHello\nworld", true)).length);
        expectText("The text", "Hello", invoke(messages, "fromComponent", lines[0]));
        expectText("The text", "Hello", invoke(messages, "toJSON", invoke(messages, "fromJSON", "{\"text\":\"Hello\"}")));
        expectText("The text", "Hello", invoke(messages, "fromJSONOrString", "Hello"));
        expectText("The text", "Hello", invoke(messages, "fromComponent", invoke(messages, "fromJSONOrString", "{\"text\":\"Hello\"}")));
        expect("The colour", ChatColor.RED, invoke(messages, "getColor", invoke(messages, "getColor", ChatColor.RED)));
        expectText("The colour", "red", invoke("io.papermc.paper.adventure.PaperAdventure", "asVanilla", NamedTextColor.RED)
                .toString().toLowerCase(java.util.Locale.ROOT).replace("\u00a7c", "red"));
    }

    private static Object fieldOf(Object target, String name) throws ReflectiveOperationException {
        Field field = target.getClass().getDeclaredField(name);
        field.setAccessible(true);
        return field.get(target);
    }

    /** Members that other servers have on top of the official ones, which plugins take for granted. */
    private void shortcuts(Block block) throws ReflectiveOperationException {
        Object level = invoke(block.getWorld(), "getHandle");
        Object handle = invoke(player, "getHandle");
        Object position = invoke(block, "getPosition");
        Object state = invoke(level, "getBlockState", position);
        expect("The yaw", player.getLocation().getYaw(), invoke(handle, "getBukkitYaw"));
        expect("The level of itself", level, invoke(level, "getMinecraftWorld"));
        expect("The server of the level", Bukkit.getServer(), invoke(level, "getCraftServer"));
        expect("The state of a loaded block", state, invoke(level, "getBlockStateIfLoaded", position));
        expect("The data of the state", block.getBlockData(), invoke(state, "asBlockData"));
        expect("Whether it is itself", true, invoke(state, "is", invoke(state, "getBlock")));
        Object chunk = invoke(level, "getChunkIfLoaded", position);
        expect("The place of the chunk", block.getX() >> 4, chunk.getClass().getField("locX").get(chunk));
        for (String kind : new String[] {"ChunkAccess", "LevelChunk"}) {
            Class<?> type = Class.forName("net.minecraft.world.level.chunk." + kind);
            expect("The same chunk as " + kind, true, Arrays.stream(level.getClass().getMethods())
                    .anyMatch(method -> method.getName().equals("getChunkIfLoadedImmediately") && method.getReturnType() == type));
        }
        Object ranges = level.getClass().getField("spigotConfig").get(level);
        expect("The view distance", block.getWorld().getViewDistance(), ranges.getClass().getField("viewDistance").get(ranges));
        expect("The range of the player", ranges.getClass().getField("playerTrackingRange").get(ranges),
                invoke("org.spigotmc.TrackingRange", "getEntityTrackingRange", handle, 32));
        invoke("org.spigotmc.AsyncCatcher", "catchOp", "looking around");
        expect("The thread", true, invoke("ca.spottedleaf.moonrise.common.util.TickThread", "isTickThreadFor", level, position));
        Object sword = invoke(CRAFT + "inventory.CraftItemStack", "asNMSCopy", new ItemStack(Material.DIAMOND_SWORD));
        sword.getClass().getMethod("hurtAndBreak", int.class, level.getClass(), Class.forName("net.minecraft.world.entity.LivingEntity"),
                Consumer.class).invoke(sword, 5, level, null, (Consumer<Object>) broken -> { });
        expect("The damage", 5, invoke(sword, "getDamageValue"));
        invoke(sword, "setItem", invoke(CRAFT + "util.CraftMagicNumbers", "getItem", Material.DIAMOND_AXE));
        expectText("The other tool", "diamond_axe", sword);
        expect("The values of an entity", true, ((List<?>) invoke(invoke(handle, "getEntityData"), "packAll")).size() > 5);
        String info = "net.minecraft.network.protocol.game.ClientboundPlayerInfoUpdatePacket";
        Object entry = ((List<?>) invoke(invoke(info, "updateListed", player.getUniqueId(), true), "entries")).getFirst();
        expect("Whether the player is listed", true, invoke(entry, "listed"));
        entry = ((List<?>) invoke(invoke(info, "createSinglePlayerInitializing", handle, false), "entries")).getFirst();
        expect("The profile in the list", invoke(player, "getProfile"), invoke(entry, "profile"));
        expect("Whether the player is hidden", false, invoke(entry, "listed"));
        Class<?> profiles = Class.forName("com.destroystokyo.paper.profile.CraftPlayerProfile");
        Object account = invoke(player, "getProfile");
        expect("The profile", player.getName(), invoke(profiles.getConstructor(account.getClass()).newInstance(account), "getName"));
        expect("The account", account, invoke(profiles.getName(), "asAuthlib", player.getPlayerProfile()));
        Object people = invoke(invoke(invoke(level, "getServer"), "services"), "nameToIdCache");
        expect("Somebody who was here", player.getUniqueId(), invoke(invoke(people, "getIfCached", player.getName()), "id"));
        expect("Whether nobody was here", true, invoke(people, "getIfCached", "Nobody_9") == null);
        Object bank = make("net.minecraft.server.players.NameAndId", new UUID(1, 2), "town-rome");
        OfflinePlayer town = (OfflinePlayer) Class.forName(CRAFT + "CraftOfflinePlayer")
                .getDeclaredConstructor(Class.forName(CRAFT + "CraftServer"), bank.getClass()).newInstance(Bukkit.getServer(), bank);
        expect("The account of a town", "town-rome " + new UUID(1, 2), town.getName() + ' ' + town.getUniqueId());
        Object session = invoke(invoke(invoke(level, "getServer"), "services"), "sessionService");
        expect("The textures of an account without any", true, invoke(session, "getPackedTextures", account) == null);
        boolean isThere = false;
        for (Object each : (Iterable<?>) invoke(player.getWorld(), "getNMSEntities")) {
            isThere |= each == handle;
        }
        expect("Whether the player is among all entities", true, isThere);
        Object map = Bukkit.getCommandMap();
        expect("The commands", Bukkit.getCommandMap().getKnownCommands(), map.getClass().getDeclaredMethod("getKnownCommands").invoke(map));
        Object kind = invoke(CRAFT + "inventory.CraftMenuType", "bukkitToMinecraft", MenuType.ANVIL);
        Object view = invoke(invoke(kind, "create", 1234, invoke(handle, "getInventory")), "getBukkitView");
        expect("The window of an anvil", CRAFT + "inventory.view.CraftAnvilView", view.getClass().getName());
        enchanting(handle);
        AttributeModifier modifier = new AttributeModifier(new NamespacedKey("snoop", "more"), 2, AttributeModifier.Operation.ADD_SCALAR);
        String attributes = CRAFT + "attribute.CraftAttributeInstance";
        expect("The modifier", modifier, invoke(attributes, "convert", invoke(attributes, "convert", modifier)));
    }

    /** Plugins let the menu of an enchanting table find offers of their own. */
    private void enchanting(Object handle) throws ReflectiveOperationException {
        player.setEnchantmentSeed(4321);
        InventoryView table = MenuType.ENCHANTMENT.create(player, Component.text("Table"));
        Field container = Class.forName(CRAFT + "inventory.CraftInventoryView").getDeclaredField("container");
        container.setAccessible(true);
        expectText("The menu in the field of a view", "Enchantment", container.get(table).getClass().getSimpleName());
        player.openInventory(table);
        InventoryView open = player.getOpenInventory();
        Class<?> views = Class.forName(CRAFT + "inventory.CraftInventoryView");
        expect("Whether the view of a table is one of all views", true, views.isInstance(open));
        Object menu = views.getMethod("getHandle").invoke(open);
        expect("The menu behind the view", handle.getClass().getField("containerMenu").get(handle), menu);
        expect("The seed of the table", 4321, invoke(menu, "getEnchantmentSeed"));
        player.closeInventory();
        expect("The menu of the own items", handle.getClass().getField("inventoryMenu").get(handle),
                views.getMethod("getHandle").invoke(player.getOpenInventory()));
    }

    /** Gives an open window of the API another title with a packet, like many libraries for menus. */
    static void retitle(Player player) throws ReflectiveOperationException {
        Inventory shown = Bukkit.createInventory(null, 27, "First");
        shown.setItem(3, new ItemStack(Material.DIAMOND));
        player.openInventory(shown);
        Object handle = invoke(player, "getHandle");
        Object menu = handle.getClass().getField("containerMenu").get(handle);
        Object title = invoke(CRAFT + "util.CraftChatMessage", "fromStringOrNull", "Second");
        Object kind = invoke(menu, "getType");
        Object packet = Class.forName("net.minecraft.network.protocol.game.ClientboundOpenScreenPacket").getConstructors()[0]
                .newInstance(menu.getClass().getField("containerId").get(menu), kind, title);
        invoke(SnoopPlugin.field(handle, "connection"), "send", packet);
        invoke(menu, "sendAllDataToRemote");
    }

    /** Opens a window of the official server, as libraries for menus do. */
    static void open(Player player, ItemStack first) throws ReflectiveOperationException {
        Object items = make("net.minecraft.world.SimpleContainer", 27);
        invoke(items, "setItem", 0, invoke(CRAFT + "inventory.CraftItemStack", "asNMSCopy", first));
        Class<?> maker = Class.forName("net.minecraft.world.inventory.MenuConstructor");
        Object chest = Proxy.newProxyInstance(maker.getClassLoader(), new Class<?>[] {maker}, (proxy, method, arguments) ->
                invoke("net.minecraft.world.inventory.ChestMenu", "threeRows", arguments[0], arguments[1], items));
        Object title = invoke(CRAFT + "util.CraftChatMessage", "fromStringOrNull", "Treasure");
        invoke(invoke(player, "getHandle"), "openMenu", make("net.minecraft.world.SimpleMenuProvider", chest, title));
    }

    /** Makes a map under a number of its own and hands it to the player. */
    private void maps() throws ReflectiveOperationException {
        Object level = invoke(player.getWorld(), "getHandle");
        Object store = invoke(invoke(invoke(level, "getServer"), "overworld"), "getDataStorage");
        Object index = invoke(store, "computeIfAbsent", Class.forName(MAPS + "MapIndex").getField("TYPE").get(null));
        int number = (int) fieldOf(index, "lastMapId") + 5;
        Object saved = invoke(MAPS + "MapItemSavedData", "createFresh", 0.0, 0.0, (byte) 3, false, false, invoke(level, "dimension"));
        invoke(level, "setMapData", Class.forName(MAPS + "MapId").getConstructor(int.class).newInstance(number), saved);
        map = Bukkit.getMap(number);
        expect("The scale of the map", MapView.Scale.FAR, map.getScale());
        expect("The official map", saved, fieldOf(map, "worldMap"));
        expect("The next number", number + 1, Bukkit.createMap(player.getWorld()).getId());
        map.addRenderer(new MapRenderer() {
            @Override
            public void render(MapView view, MapCanvas canvas, Player somebody) {
                canvas.setPixel(3, 0, (byte) 9);
            }
        });
        Object picture = invoke(map, "render", player);
        expect("The pixel", (byte) 9, ((byte[]) fieldOf(picture, "buffer"))[3]);
        expect("The marks", List.of(), fieldOf(picture, "cursors"));
        String marks = CRAFT + "map.CraftMapCursor$CraftType";
        expect("The mark", MapCursor.Type.RED_X, invoke(marks, "minecraftHolderToBukkit",
                invoke(marks, "bukkitToMinecraftHolder", MapCursor.Type.RED_X)));
        ItemStack item = new ItemStack(Material.FILLED_MAP);
        item.editMeta(MapMeta.class, meta -> meta.setMapView(map));
        player.getInventory().setItemInOffHand(item);
    }

    /** The stacks of the official inventory are what is in its slots, so plugins change them in place. */
    private void items(Object handle, Object inventory) throws ReflectiveOperationException {
        PlayerInventory mine = player.getInventory();
        mine.setItem(21, new ItemStack(Material.APPLE, 10));
        Object apples = invoke(inventory, "getItem", 21);
        invoke(apples, "shrink", 3);
        expect("The number of apples in the slot", 7, invoke(invoke(inventory, "getItem", 21), "getCount"));
        expect("The apples", new ItemStack(Material.APPLE, 7), mine.getItem(21));
        expect("The apples taken", 2, invoke(invoke(inventory, "removeItem", 21, 2), "getCount"));
        expect("The apples left", new ItemStack(Material.APPLE, 5), mine.getItem(21));
        invoke(apples, "shrink", 1);
        Bukkit.dispatchCommand(Bukkit.getConsoleSender(), "minecraft:give " + player.getName() + " apple");
        expect("The apples after a command", true, mine.contains(Material.APPLE, 5));
        expect("The first apples after a command", mine.getItem(21).getAmount(), invoke(invoke(inventory, "getItem", 21), "getCount"));
        mine.setItem(21, new ItemStack(Material.BREAD, 4));
        invoke(apples, "grow", 30);
        expect("The bread", new ItemStack(Material.BREAD, 4), mine.getItem(21));
        expectText("The bread in the slot", "4 minecraft:bread", invoke(inventory, "getItem", 21));
        Object helmet = Class.forName("net.minecraft.world.entity.EquipmentSlot").getField("HEAD").get(null);
        mine.setHelmet(new ItemStack(Material.IRON_HELMET));
        invoke(invoke(handle, "getItemBySlot", helmet), "setDamageValue", 7);
        expect("The damage of the helmet", 7, ((Damageable) mine.getHelmet().getItemMeta()).getDamage());
        invoke(invoke(inventory, "getItem", 39), "shrink", 1);
        expect("That the helmet is gone", true, mine.getHelmet().isEmpty());

        mine.setItem(22, new ItemStack(Material.CARROT, 10));
        mine.setItem(23, new ItemStack(Material.POTATO, 10));
        mine.setHelmet(new ItemStack(Material.PUMPKIN, 10));
        invoke(invoke(inventory, "getItem", 22), "shrink", 4);
        invoke(Class.forName(CRAFT + "inventory.CraftItemStack").getField("handle").get(mine.getItem(23)), "shrink", 4);
        invoke(invoke(handle, "getItemBySlot", helmet), "shrink", 4);
        System.gc(); // nobody has these stacks any more
    }

    /** The player has had the map for a while. */
    void look() throws ReflectiveOperationException {
        PlayerInventory mine = player.getInventory();
        expect("The carrots", new ItemStack(Material.CARROT, 6), mine.getItem(22));
        expect("The potatoes", new ItemStack(Material.POTATO, 6), mine.getItem(23));
        expect("The pumpkins", new ItemStack(Material.PUMPKIN, 6), mine.getHelmet());
        expect("Whoever holds the map", Set.of(invoke(player, "getHandle")),
                ((Map<?, ?>) fieldOf(fieldOf(map, "worldMap"), "carriedByPlayers")).keySet());
    }

    private void people() throws ReflectiveOperationException {
        Object handle = invoke(player, "getHandle");
        Object list = invoke(player.getServer(), "getHandle");
        expect("The player", handle, invoke(list, "getPlayerByName", player.getName()));
        expect("The player", handle, invoke(list, "getPlayer", player.getUniqueId()));
        expect("The player", true, ((List<?>) invoke(list, "getPlayers")).contains(handle));
        invoke(list, "getPlayerAdvancements", handle);
        invoke(list, "getPlayerStats", handle);
        player.getInventory().setItemInMainHand(new ItemStack(Material.STICK, 4));
        expectText("The hand", "4 minecraft:stick", invoke(handle, "getMainHandItem"));
        String stacks = CRAFT + "inventory.CraftItemStack";
        Object inventory = invoke(handle, "getInventory");
        Object gift = invoke(stacks, "asNMSCopy", new ItemStack(Material.EMERALD, 5));
        expect("Whether there is room", true, invoke(inventory, "add", gift));
        expect("What is left of the gift", true, invoke(gift, "isEmpty"));
        expect("The gift", true, player.getInventory().contains(Material.EMERALD, 5));
        expectText("The slot", "5 minecraft:emerald", invoke(inventory, "getItem", player.getInventory().first(Material.EMERALD)));
        invoke(inventory, "setItem", 20, invoke(stacks, "asNMSCopy", new ItemStack(Material.COAL, 2)));
        expect("The other slot", new ItemStack(Material.COAL, 2), player.getInventory().getItem(20));
        items(handle, inventory);
        expect("The name", player.getName(), invoke(invoke(player, "getProfile"), "name"));
        Object source = invoke(CRAFT + "command.VanillaCommandWrapper", "getListener", player);
        expect("Whoever runs a command", player, invoke(source, "getBukkitSender"));
        expect("What whoever runs a command cannot do", List.of(),
                Stream.of(source.getClass().getMethods()).filter(method -> Modifier.isAbstract(method.getModifiers())).toList());
        proposals(source);
        settings(invoke(player.getServer(), "getServer"));
        expect("The entity", player, invoke(handle, "getBukkitEntity"));
        expect("Whether the class of players says itself what it is", true, Arrays.asList(player.getClass().getInterfaces()).contains(Player.class));
        expect("The entity behind the official one", player, invoke(CRAFT + "entity.CraftEntity", "getEntity", player.getServer(), handle));
        long ways = Stream.of(player.getServer().getClass().getMethods()).filter(method -> method.getName().equals("getServer")).count();
        expect("The ways to the official server", 1L, ways);
        Object profile = invoke(player, "getProfile").getClass().getConstructor(UUID.class, String.class)
                .newInstance(UUID.randomUUID(), "Hans");
        Object settings = invoke("net.minecraft.server.level.ClientInformation", "createDefault");
        Object hans = make("net.minecraft.server.level.ServerPlayer", invoke(player.getServer(), "getServer"),
                invoke(player.getWorld(), "getHandle"), profile, settings);
        Object cookie = make("net.minecraft.server.network.CommonListenerCookie", profile, 5, settings, false, null, Set.of(),
                make("io.papermc.paper.util.KeepAlive"));
        expect("The delay of a character", 5, invoke(cookie, "latency"));
        Player character = (Player) invoke(hans, "getBukkitEntity");
        expect("The name of a character", "Hans", character.getName());
        expect("The character", character, invoke(hans, "getBukkitEntity"));
        expect("Whether the character is online", false, character.isOnline());
        character.setPlayerListName("nobody sees it");
        invoke(invoke(handle, "getEntityData"), "getNonDefaultValues");
    }
}
