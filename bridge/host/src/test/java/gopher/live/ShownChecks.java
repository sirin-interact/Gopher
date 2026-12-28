package gopher.live;

import static gopher.live.LiveChecks.core;
import static gopher.live.LiveChecks.player;
import static gopher.live.LiveChecks.world;
import static gopher.value.Check.fails;
import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.same;

import java.awt.image.BufferedImage;
import java.net.URI;
import java.util.List;
import java.util.UUID;
import net.kyori.adventure.resource.ResourcePackInfo;
import net.kyori.adventure.resource.ResourcePackRequest;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.DyeColor;
import org.bukkit.EntityEffect;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.Statistic;
import org.bukkit.block.Sign;
import org.bukkit.block.sign.Side;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.ItemStack;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;

/** What a single client is shown or asked for, and numbers of players who are away. */
@SuppressWarnings("deprecation")
final class ShownChecks {
    private static final String URL = "https://example.com/pack.zip";
    private static final byte[] HASH = new byte[20];

    private ShownChecks() {}

    /** The lines that were sent while something ran. */
    private static List<String> sent(Runnable action) {
        int before = core.sent().size();
        action.run();
        return core.sent().subList(before, core.sent().size());
    }

    public static void resourcePacksAreOffered() {
        Player alice = player("Alice");
        String zeros = "0".repeat(40);
        same(List.of("Alice pack gone all", "Alice pack " + URL + "  false null"), sent(() -> alice.setResourcePack(URL)));
        same(List.of("Alice pack gone all", "Alice pack " + URL + " " + zeros + " true Take it"),
                sent(() -> alice.setResourcePack(URL, HASH, Component.text("Take it"), true)));
        UUID id = new UUID(1, 2);
        same(List.of("Alice pack " + URL + " " + zeros + " false please"),
                sent(() -> alice.addResourcePack(id, URL, HASH, "please", false)));
        same(List.of("Alice pack gone " + id), sent(() -> alice.removeResourcePack(id)));
        same(List.of("Alice pack gone all"), sent(alice::clearResourcePacks));
        ResourcePackInfo info = ResourcePackInfo.resourcePackInfo(id, URI.create(URL), zeros);
        same(List.of("Alice pack " + URL + " " + zeros + " true null"),
                sent(() -> alice.sendResourcePacks(ResourcePackRequest.resourcePackRequest().packs(info).required(true).build())));
        fails(IllegalArgumentException.class, () -> alice.setResourcePack(URL, new byte[3]));
    }

    public static void signsAreShown() {
        Player alice = player("Alice");
        Location at = new Location(world(), 50, 70, 50);
        String line = sent(() -> alice.sendSignChange(at, new String[] {"one", "two", null, ""}, DyeColor.RED)).getFirst();
        holds(line.contains("minecraft:sign") && line.contains("one") && line.contains("red"), line);
        holds(sent(() -> alice.sendSignChange(at, List.of(Component.text("a"), Component.empty(), Component.empty(),
                Component.empty()), DyeColor.BLACK, true)).getFirst().contains("has_glowing_text:1b"), "it glows");
        fails(IllegalArgumentException.class, () -> alice.sendSignChange(at, new String[] {"one"}));
    }

    public static void playersWriteOnSigns() {
        needsPack();
        Player alice = player("Alice");
        Location at = new Location(world(), 50, 70, 50);
        at.getBlock().setType(Material.OAK_SIGN);
        Sign sign = (Sign) at.getBlock().getState();
        fails(IllegalArgumentException.class, () -> alice.openSign(sign, Side.BACK));
        sign.getSide(Side.FRONT).setLine(0, "hi");
        sign.update();
        holds(sent(() -> alice.openSign(sign, Side.BACK)).getFirst().endsWith("false"), "the back");
        holds(sent(() -> alice.sendBlockUpdate(at, sign)).getFirst().contains("hi"), "its lines");
        at.getBlock().setType(Material.AIR);
    }

    public static void clientsSeeWhatIsNotThere() {
        Player alice = player("Alice");
        Player bob = player("Bob");
        Location at = new Location(world(), 1, 2, 3);
        int her = alice.getEntityId();
        int him = bob.getEntityId();
        same(List.of("Alice crack " + him + " Pos[x=1, y=2, z=3] 5"), sent(() -> alice.sendBlockDamage(at, 0.5F, bob)));
        same(List.of("Alice crack 9 Pos[x=1, y=2, z=3] -1"), sent(() -> alice.sendBlockDamage(at, 0, 9)));
        same(List.of("Alice gear " + him + " [5] 1"),
                sent(() -> alice.sendEquipmentChange(bob, EquipmentSlot.HEAD, new ItemStack(Material.STONE))));
        same(List.of("Alice health 3.0 4 5.0"), sent(() -> alice.sendHealthUpdate(3, 4, 5)));
        same(List.of("Alice level 0.5 6"), sent(() -> alice.sendExperienceChange(0.5F, 6)));
        holds(sent(() -> alice.sendPotionEffectChange(bob, new PotionEffect(PotionEffectType.SPEED, 60, 1, false, true, true)))
                .getFirst().endsWith(" 60 1 6"), "faster");
        holds(sent(() -> alice.sendPotionEffectChangeRemove(bob, PotionEffectType.SPEED)).getFirst().endsWith(" 0 0 0"), "slower");
        same(List.of("Alice status " + her + " 28"), sent(() -> alice.sendOpLevel((byte) 4)));
        same(List.of("Alice status " + him + " 35"), sent(() -> alice.sendEntityEffect(EntityEffect.TOTEM_RESURRECT, bob)));
        same(List.of("Alice happens 4 1.0"), sent(alice::showWinScreen));
        fails(IllegalArgumentException.class, () -> alice.sendBlockDamage(at, 2, 9));
        fails(IllegalArgumentException.class, () -> alice.sendExperienceChange(2, 1));
    }

    public static void titlesOfWindowsChange() {
        Player alice = player("Alice");
        Inventory chest = Bukkit.createInventory(null, 9, "Page 1");
        InventoryView view = alice.openInventory(chest);
        view.setTitle("Page 2");
        same("Page 2", view.getTitle());
        same("Page 2", alice.getOpenInventory().getTitle());
        same(chest, alice.getOpenInventory().getTopInventory());
        holds(!alice.setWindowProperty(InventoryView.Property.BURN_TIME, 5), "no furnace");
        alice.closeInventory();
        fails(IllegalArgumentException.class, () -> alice.getOpenInventory().setTitle("mine"));
        fails(IllegalArgumentException.class, () -> view.setTitle("closed"));
    }

    public static void theServerHasAPicture() throws Exception {
        same(null, Bukkit.getServerIcon());
        String data = Bukkit.loadServerIcon(new BufferedImage(64, 64, BufferedImage.TYPE_INT_ARGB)).getData();
        holds(data.startsWith("data:image/png;base64,iVBOR"), data);
        fails(IllegalArgumentException.class, () -> {
            try {
                Bukkit.loadServerIcon(new BufferedImage(5, 64, BufferedImage.TYPE_INT_ARGB));
            } catch (Exception e) {
                throw e instanceof RuntimeException known ? known : new IllegalStateException(e);
            }
        });
    }

    public static void commandsCanAnswerAPlugin() {
        List<Component> heard = new java.util.ArrayList<>();
        CommandSender sender = Bukkit.createCommandSender(heard::add);
        sender.sendMessage("§cred");
        sender.sendMessage(Component.text("plain"));
        same(2, heard.size());
        holds(sender.isOp() && sender.hasPermission("anything"), "all rights");
    }

    public static void numbersOfThoseWhoAreAwayChange() {
        UUID gone = UUID.nameUUIDFromBytes("gone".getBytes());
        core.wasHere(gone, "Gone");
        var player = Bukkit.getOfflinePlayer(gone);
        same(0, player.getStatistic(Statistic.JUMP));
        player.setStatistic(Statistic.JUMP, 5);
        player.incrementStatistic(Statistic.JUMP, 3);
        player.decrementStatistic(Statistic.JUMP);
        same(7, player.getStatistic(Statistic.JUMP));
        player.incrementStatistic(Statistic.MINE_BLOCK, Material.STONE);
        same(1, player.getStatistic(Statistic.MINE_BLOCK, Material.STONE));
        same(null, player.getLastDeathLocation());
        fails(IllegalArgumentException.class, () -> player.decrementStatistic(Statistic.JUMP, 8));
    }
}
