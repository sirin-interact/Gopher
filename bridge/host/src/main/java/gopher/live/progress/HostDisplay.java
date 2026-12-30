package gopher.live.progress;

import gopher.gen.AdvancementLook;
import gopher.value.item.Stacks;
import gopher.value.text.Texts;
import io.papermc.paper.advancement.AdvancementDisplay;
import net.kyori.adventure.text.Component;
import org.bukkit.NamespacedKey;
import org.bukkit.advancement.AdvancementDisplayType;
import org.bukkit.inventory.ItemStack;

/** How clients draw an advancement, as Paper and as Bukkit describe it. */
@SuppressWarnings({"deprecation", "removal"})
public record HostDisplay(AdvancementLook look, Component name)
        implements AdvancementDisplay, org.bukkit.advancement.AdvancementDisplay {
    /** In the order of the game. */
    private static final Frame[] FRAMES = {Frame.TASK, Frame.CHALLENGE, Frame.GOAL};

    @Override
    public Frame frame() {
        return FRAMES[look.frame()];
    }

    @Override
    public Component title() {
        return Texts.fromBytes(look.title());
    }

    @Override
    public Component description() {
        return Texts.fromBytes(look.about());
    }

    @Override
    public ItemStack icon() {
        return Stacks.fromWire(look.icon());
    }

    @Override
    public boolean doesShowToast() {
        return look.toast();
    }

    @Override
    public boolean doesAnnounceToChat() {
        return look.announced();
    }

    @Override
    public boolean isHidden() {
        return look.hidden();
    }

    @Override
    public NamespacedKey backgroundPath() {
        return look.background().isEmpty() ? null : NamespacedKey.fromString(look.background());
    }

    @Override
    public Component displayName() {
        return name;
    }

    @Override
    public String getTitle() {
        return Texts.toLegacy(title());
    }

    @Override
    public String getDescription() {
        return Texts.toLegacy(description());
    }

    @Override
    public ItemStack getIcon() {
        return icon();
    }

    @Override
    public boolean shouldShowToast() {
        return look.toast();
    }

    @Override
    public boolean shouldAnnounceChat() {
        return look.announced();
    }

    @Override
    public float getX() {
        return look.x();
    }

    @Override
    public float getY() {
        return look.y();
    }

    @Override
    public AdvancementDisplayType getType() {
        return AdvancementDisplayType.valueOf(frame().name());
    }
}
