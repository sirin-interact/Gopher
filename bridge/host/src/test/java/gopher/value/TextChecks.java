package gopher.value;

import static gopher.value.Check.same;

import com.google.gson.JsonParser;
import gopher.value.nbt.Snbt;
import gopher.value.text.BungeeTexts;
import gopher.value.text.Texts;
import java.util.List;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.TranslationArgument;
import net.kyori.adventure.text.event.ClickEvent;
import net.kyori.adventure.text.event.HoverEvent;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.format.TextColor;
import net.kyori.adventure.text.format.TextDecoration;
import net.kyori.adventure.text.serializer.gson.GsonComponentSerializer;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.bukkit.Material;
import org.bukkit.inventory.ItemStack;

/** Components, section signs and the form of both in NBT. */
final class TextChecks {
    private TextChecks() {}

    private static void roundTrip(String stored, Component text) {
        same(Snbt.print(Snbt.parse(stored)), Snbt.print(Texts.toNbt(text)));
        same(text, Texts.fromNbt(Snbt.parse(stored)));
        same(text, Texts.fromBytes(Texts.toBytes(text)));
    }

    public static void textsKeepTheirForm() {
        roundTrip("\"Blade\"", Component.text("Blade"));
        roundTrip("{text:Blade,color:gold}", Component.text("Blade", NamedTextColor.GOLD));
        roundTrip("{text:Blade,color:'#0A0B0C',bold:1b,italic:0b}", Component.text("Blade",
                TextColor.color(0x0A0B0C), TextDecoration.BOLD).decoration(TextDecoration.ITALIC, false));
        roundTrip("{translate:item.x,with:[a,{text:b,color:red},5]}", Component.translatable("item.x").arguments(List.of(
                TranslationArgument.component(Component.text("a")),
                TranslationArgument.component(Component.text("b", NamedTextColor.RED)),
                TranslationArgument.numeric(5))));
        roundTrip("{text:a,extra:[b,{text:c,color:red}]}",
                Component.text("a").append(Component.text("b")).append(Component.text("c", NamedTextColor.RED)));
        roundTrip("{keybind:key.jump}", Component.keybind("key.jump"));
        roundTrip("{score:{name:'@s',objective:kills},font:'minecraft:alt',insertion:x}",
                Component.score("@s", "kills").font(Key.key("alt")).insertion("x"));
    }

    public static void eventsHaveTheNamesOfToday() {
        roundTrip("{text:x,click_event:{action:run_command,command:'/say hi'}}",
                Component.text("x").clickEvent(ClickEvent.runCommand("/say hi")));
        roundTrip("{text:x,click_event:{action:open_url,url:'https://example.org'}}",
                Component.text("x").clickEvent(ClickEvent.openUrl("https://example.org")));
        roundTrip("{text:x,hover_event:{action:show_text,value:{text:y,color:red}}}",
                Component.text("x").hoverEvent(HoverEvent.showText(Component.text("y", NamedTextColor.RED))));
    }

    public static void shownItemsKeepTheirComponents() {
        ItemStack stack = new ItemStack(Material.STONE, 3);
        stack.editMeta(meta -> meta.customName(Component.text("Rock")));
        Component text = Component.text("x").hoverEvent(stack.asHoverEvent());
        same("{hover_event:{action:\"show_item\",components:{\"minecraft:custom_name\":\"Rock\"},count:3,"
                + "id:\"minecraft:stone\"},text:\"x\"}", Snbt.print(Texts.toNbt(text)));
        same(text, Texts.fromBytes(Texts.toBytes(text)));
        String json = GsonComponentSerializer.gson().serialize(text);
        same(JsonParser.parseString("{\"minecraft:custom_name\":\"Rock\"}"), JsonParser.parseString(json)
                .getAsJsonObject().getAsJsonObject("hover_event").get("components"));
        same(Snbt.print(Texts.toNbt(text)),
                Snbt.print(Texts.toNbt(GsonComponentSerializer.gson().deserialize(json))));
    }

    /** What a plugin sets is what it reads, and names in colour are not italic. */
    public static void sectionSignsSurvive() {
        for (String text : List.of("\u00a76Blade", "Blade", "\u00a76\u00a7lBig \u00a7cBlade", "\u00a7lBig",
                "\u00a7x\u00a71\u00a72\u00a73\u00a7A\u00a7B\u00a7CHex", "\u00a7rPlain", "a\u00a7", "50% \u00a7zoff",
                "\u00a7aA\u00a7rB", "\u00a7aA\u00a7oB\u00a7nC")) {
            same(text, Texts.toLegacy(Texts.fromLegacy(text)));
        }
        same("{extra:[{bold:0b,color:\"gold\",italic:0b,obfuscated:0b,strikethrough:0b,text:\"Blade\",underlined:0b}],"
                + "text:\"\"}", Snbt.print(Texts.toNbt(Texts.fromLegacy("\u00a76Blade"))));
        same("\u00a76ab\u00a7r c", Texts.toLegacy(Component.text().append(
                Component.text("a", NamedTextColor.GOLD).append(Component.text("b"))).append(Component.text(" c")).asComponent()));
    }

    public static void serializerOfAdventureKnowsFreeColours() {
        String text = "\u00a7x\u00a71\u00a72\u00a73\u00a7a\u00a7b\u00a7cHex";
        Component parsed = LegacyComponentSerializer.legacySection().deserialize(text);
        same(Component.text("Hex", TextColor.color(0x123abc)), parsed);
        same(text, LegacyComponentSerializer.legacySection().serialize(parsed));
    }

    public static void oldChatComponentsAreConverted() {
        Component text = Component.text("x", NamedTextColor.RED).clickEvent(ClickEvent.suggestCommand("/y"));
        same(text, BungeeTexts.fromBungee(BungeeTexts.toBungee(text)));
        same("x", BungeeTexts.toBungee(text)[0].toPlainText());
    }
}
