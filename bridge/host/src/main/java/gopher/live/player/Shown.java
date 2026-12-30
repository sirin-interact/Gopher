package gopher.live.player;

import gopher.gen.Item;
import gopher.live.Live;
import gopher.live.Registries;
import gopher.live.entity.Entities;
import gopher.live.world.state.BlockStates;
import gopher.live.world.state.HostBlockState;
import gopher.value.item.Stacks;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.nbt.NbtWriter;
import gopher.value.text.Texts;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.EnumMap;
import java.util.HexFormat;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;
import net.kyori.adventure.resource.ResourcePackInfo;
import net.kyori.adventure.resource.ResourcePackRequest;
import net.kyori.adventure.text.Component;
import org.bukkit.DyeColor;
import org.bukkit.EntityEffect;
import org.bukkit.Location;
import org.bukkit.block.Sign;
import org.bukkit.block.TileState;
import org.bukkit.block.sign.Side;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;

/** What one player is shown although the world is different, and what his client is asked to do. */
public final class Shown {
    private static final int LINES = 4;
    private static final int HASH_BYTES = 20;
    static final UUID EVERY_PACK = new UUID(0, 0);
    private static final int CRACKS = 10;
    private static final int UNBROKEN = -1;
    private static final int FIRST_OPERATOR_EVENT = 24;
    private static final int MOST_OPERATOR_LEVEL = 4;
    private static final int WIN = 4;
    private static final int DEMO = 5;
    private static final int GUARDIAN = 10;
    /** In the order of the game: hands, then from the feet up. */
    private static final List<String> SLOTS = List.of("HAND", "OFF_HAND", "FEET", "LEGS", "CHEST", "HEAD", "BODY", "SADDLE");

    private Shown() {}

    // ---- resource packs ----

    private static void pack(HostPlayer self, UUID id, String url, String hash, Component prompt, boolean forced) {
        self.change(core -> core.playerPack(self.getEntityId(), id, url, hash, forced, prompt == null ? null : Texts.toBytes(prompt, self)));
    }

    private static String hex(byte[] hash) {
        if (hash != null && hash.length != HASH_BYTES) {
            throw new IllegalArgumentException("the hash of a resource pack has 20 bytes, not " + hash.length);
        }
        return hash == null ? "" : HexFormat.of().formatHex(hash);
    }

    private static UUID idOf(String url) {
        return UUID.nameUUIDFromBytes(url.getBytes(StandardCharsets.UTF_8));
    }

    public static void setResourcePack(HostPlayer self, String url, byte[] hash, String prompt, boolean forced) {
        setResourcePack(self, idOf(url), url, hash, prompt, forced);
    }

    public static void setResourcePack(HostPlayer self, String url, byte[] hash, Component prompt, boolean forced) {
        setResourcePack(self, idOf(url), url, hash, prompt, forced);
    }

    public static void setResourcePack(HostPlayer self, UUID id, String url, byte[] hash, String prompt, boolean forced) {
        setResourcePack(self, id, url, hash, prompt == null ? null : Texts.fromLegacy(prompt), forced);
    }

    /** All other packs go away. */
    public static void setResourcePack(HostPlayer self, UUID id, String url, byte[] hash, Component prompt, boolean forced) {
        String written = hex(hash);
        clearResourcePacks(self);
        pack(self, id, url, written, prompt, forced);
    }

    public static void addResourcePack(HostPlayer self, UUID id, String url, byte[] hash, String prompt, boolean forced) {
        pack(self, id, url, hex(hash), prompt == null ? null : Texts.fromLegacy(prompt), forced);
    }

    public static void removeResourcePack(HostPlayer self, UUID id) {
        pack(self, id, "", "", null, false);
    }

    public static void removeResourcePacks(HostPlayer self) {
        clearResourcePacks(self);
    }

    public static void sendResourcePacks(HostPlayer self, ResourcePackRequest request) {
        if (request.replace()) {
            clearResourcePacks(self);
        }
        for (ResourcePackInfo info : request.packs()) {
            self.packs().put(info.id(), request.callback());
            pack(self, info.id(), info.uri().toString(), info.hash(), request.prompt(), request.required());
        }
    }

    public static void removeResourcePacks(HostPlayer self, UUID id, UUID... others) {
        removeResourcePack(self, id);
        for (UUID other : others) {
            removeResourcePack(self, other);
        }
    }

    public static void clearResourcePacks(HostPlayer self) {
        removeResourcePack(self, EVERY_PACK);
    }

    // ---- signs ----

    private static void tile(HostPlayer self, Location at, String kind, Compound data) {
        self.change(core -> core.playerFakeTile(self.getEntityId(), at.getBlockX(), at.getBlockY(), at.getBlockZ(), kind,
                NbtWriter.network(data)));
    }

    private static void sign(HostPlayer self, Location at, List<? extends Component> lines, DyeColor color, boolean glows) {
        if (lines != null && lines.size() < LINES) {
            throw new IllegalArgumentException("a sign has four lines, not " + lines.size());
        }
        List<Object> written = new ArrayList<>(LINES);
        for (int i = 0; i < LINES; i++) {
            Component line = lines == null ? null : lines.get(i);
            written.add(Texts.toNbt(line == null ? Component.empty() : line));
        }
        String kind = at.getWorld() == null ? null : BlockStates.entityOf(at.getBlock().getBlockData());
        tile(self, at, kind != null && kind.endsWith("sign") ? kind : "minecraft:sign",
                Compound.of("front_text", Compound.builder().put("messages", written)
                        .put("color", color.name().toLowerCase(Locale.ROOT)).put("has_glowing_text", Nbt.flag(glows)).build()));
    }

    public static void sendSignChange(HostPlayer self, Location at, List<? extends Component> lines, DyeColor color, boolean glows) {
        sign(self, at, lines, color, glows);
    }

    public static void sendSignChange(HostPlayer self, Location at, String[] lines, DyeColor color, boolean glows) {
        sign(self, at, lines == null ? null : Arrays.stream(lines).map(line -> line == null ? null : Texts.fromPlainLegacy(line)).toList(),
                color, glows);
    }

    public static void sendSignChange(HostPlayer self, Location at, String[] lines, DyeColor color) {
        sendSignChange(self, at, lines, color, false);
    }

    public static void sendSignChange(HostPlayer self, Location at, String[] lines) {
        sendSignChange(self, at, lines, DyeColor.BLACK);
    }

    public static void sendBlockUpdate(HostPlayer self, Location at, TileState state) {
        HostBlockState shown = (HostBlockState) state;
        if (shown.kindOfTile() != null) {
            tile(self, at, shown.kindOfTile(), shown.tile() == null ? Compound.EMPTY : shown.tile());
        }
    }

    public static void openSign(HostPlayer self, Sign sign, Side side) {
        if (!self.getWorld().equals(sign.getWorld())) {
            throw new IllegalArgumentException("the sign is in another world than " + self.getName());
        }
        self.change(core -> {
            if (!core.playerEditSign(self.getEntityId(), sign.getX(), sign.getY(), sign.getZ(), side == Side.FRONT)) {
                throw new IllegalArgumentException("there is no sign at " + sign.getLocation());
            }
        });
    }

    // ---- the player and others ----

    private static void crack(HostPlayer self, Location at, float progress, int source) {
        if (!(progress >= 0 && progress <= 1)) {
            throw new IllegalArgumentException("a block cannot be broken by " + progress);
        }
        byte stage = (byte) (progress == 0 ? UNBROKEN : Math.min((int) (progress * CRACKS), CRACKS - 1));
        self.change(core -> core.playerCrack(self.getEntityId(), source, at.getBlockX(), at.getBlockY(), at.getBlockZ(), stage));
    }

    public static void sendBlockDamage(HostPlayer self, Location at, float progress, Entity source) {
        crack(self, at, progress, Entities.idOf(source));
    }

    public static void sendBlockDamage(HostPlayer self, Location at, float progress, int source) {
        crack(self, at, progress, source);
    }

    public static void sendEquipmentChange(HostPlayer self, LivingEntity wearer, EquipmentSlot slot, ItemStack item) {
        Map<EquipmentSlot, ItemStack> one = new EnumMap<>(EquipmentSlot.class);
        one.put(slot, item);
        sendEquipmentChange(self, wearer, one);
    }

    public static void sendEquipmentChange(HostPlayer self, LivingEntity wearer, Map<EquipmentSlot, ItemStack> gear) {
        List<Integer> slots = new ArrayList<>(gear.size());
        List<Item> items = new ArrayList<>(gear.size());
        gear.forEach((slot, item) -> {
            int number = SLOTS.indexOf(slot.name());
            if (number < 0) {
                throw new IllegalArgumentException("nothing is shown in the slot " + slot);
            }
            slots.add(number);
            items.add(Stacks.toWire(item == null ? Stacks.empty() : item));
        });
        if (!items.isEmpty()) {
            self.change(core -> core.playerFakeGear(self.getEntityId(), Entities.idOf(wearer), slots, items));
        }
    }

    public static void sendHealthUpdate(HostPlayer self, double health, int food, float saturation) {
        self.change(core -> core.playerFakeHealth(self.getEntityId(), (float) health, food, saturation));
    }

    public static void sendExperienceChange(HostPlayer self, float progress) {
        sendExperienceChange(self, progress, self.getLevel());
    }

    public static void sendExperienceChange(HostPlayer self, float progress, int level) {
        if (!(progress >= 0 && progress <= 1) || level < 0) {
            throw new IllegalArgumentException("there is no level " + level + " with a progress of " + progress);
        }
        self.change(core -> core.playerFakeLevel(self.getEntityId(), progress, level));
    }

    public static void sendPotionEffectChange(HostPlayer self, LivingEntity on, PotionEffect effect) {
        int flags = (effect.isAmbient() ? 1 : 0) | (effect.hasParticles() ? 2 : 0) | (effect.hasIcon() ? 4 : 0);
        self.change(core -> core.playerFakeEffect(self.getEntityId(), Entities.idOf(on), Registries.EFFECTS.of(effect.getType()),
                effect.getDuration(), effect.getAmplifier(), flags));
    }

    public static void sendPotionEffectChangeRemove(HostPlayer self, LivingEntity on, PotionEffectType type) {
        self.change(core -> core.playerFakeEffect(self.getEntityId(), Entities.idOf(on), Registries.EFFECTS.of(type), 0, 0, 0));
    }

    @SuppressWarnings("deprecation")
    public static void sendEntityEffect(HostPlayer self, EntityEffect effect, Entity on) {
        if (effect.isApplicableTo(on)) {
            self.change(core -> core.playerStatus(self.getEntityId(), Entities.idOf(on), effect.getData() & 0xFF));
        }
    }

    public static void sendOpLevel(HostPlayer self, byte level) {
        if (level < 0 || level > MOST_OPERATOR_LEVEL) {
            throw new IllegalArgumentException("operators have no level " + level);
        }
        self.change(core -> core.playerStatus(self.getEntityId(), self.getEntityId(), FIRST_OPERATOR_EVENT + level));
    }

    private static void happens(HostPlayer self, int event, float value) {
        self.change(core -> core.playerGameEvent(self.getEntityId(), event, value));
    }

    public static void showWinScreen(HostPlayer self) {
        happens(self, WIN, 1);
    }

    public static void showDemoScreen(HostPlayer self) {
        happens(self, DEMO, 0);
    }

    public static void showElderGuardian(HostPlayer self, boolean silent) {
        happens(self, GUARDIAN, silent ? 0 : 1);
    }
}
