package gopher.value;

import static gopher.value.Check.same;

import com.google.gson.JsonParser;
import gopher.value.nbt.Snbt;
import gopher.value.text.BungeeTexts;
import gopher.value.text.English;
import gopher.value.text.Texts;
import java.text.MessageFormat;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.stream.Collectors;
import net.kyori.adventure.audience.Audience;
import net.kyori.adventure.identity.Identity;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.pointer.Pointers;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.TextComponent;
import net.kyori.adventure.text.TranslationArgument;
import net.kyori.adventure.text.event.ClickEvent;
import net.kyori.adventure.text.event.HoverEvent;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.format.TextColor;
import net.kyori.adventure.text.format.TextDecoration;
import net.kyori.adventure.text.minimessage.MiniMessage;
import net.kyori.adventure.text.serializer.gson.GsonComponentSerializer;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import net.kyori.adventure.translation.GlobalTranslator;
import net.kyori.adventure.translation.TranslationStore;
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

    /** Plugins add their translations to the global ones and send texts that only name them. */
    public static void readersGetTheirOwnLanguage() {
        Component text = Component.translatable("some.greeting", Component.text("Steve"));
        TranslationStore.StringBased<MessageFormat> greetings = TranslationStore.messageFormat(Key.key("some", "texts"));
        greetings.register("some.greeting", Locale.US, new MessageFormat("Hello {0}"));
        greetings.register("some.greeting", Locale.GERMANY, new MessageFormat("Hallo {0}"));
        GlobalTranslator.translator().addSource(greetings);
        try {
            for (Map.Entry<Locale, String> known : Map.of(Locale.US, "Hello Steve", Locale.GERMANY, "Hallo Steve").entrySet()) {
                Audience reader = new Audience() {
                    @Override
                    public Pointers pointers() {
                        return Pointers.builder().withStatic(Identity.LOCALE, known.getKey()).build();
                    }
                };
                same(known.getValue(), PlainTextComponentSerializer.plainText().serialize(Texts.fromBytes(Texts.toBytes(text, reader))));
            }
            same("Hello Steve", PlainTextComponentSerializer.plainText().serialize(Texts.fromBytes(Texts.toBytes(text, Audience.empty()))));
            Component official = Component.translatable("block.minecraft.stone");
            same(official, Texts.fromBytes(Texts.toBytes(official, Audience.empty())));
        } finally {
            GlobalTranslator.translator().removeSource(greetings);
        }
    }

    public static void linesOfOldTextsStandAlone() {
        same(List.of("\u00a7c\u00a7mred", "\u00a7c\u00a7mand \u00a7athen", "\u00a7a\u00a7lbold", "\u00a7a\u00a7lend"),
                Texts.linesOfLegacy("\u00a7c\u00a7mred\nand \u00a7athen\n\u00a7lbold\n\nend\n").stream().map(Texts::toLegacy).toList());
        same(List.of(Component.empty()), Texts.linesOfLegacy("\n"));
        same(List.of(Component.empty()), Texts.linesOfLegacy(""));
        same("title", Texts.toLegacy(Texts.lineOfLegacy("title\nmore")));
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

    /** Plugins compare what an item says with what they gave it. */
    public static void loreIsWhatAPluginGave() {
        for (String text : List.of("<gradient:#FFFF66:#FFD700>Level 1</gradient>", "<white>Right click: <red>boom</red></white>",
                "<!italic><green>Lightning Gem", "plain", "")) {
            Component line = MiniMessage.miniMessage().deserialize(text);
            ItemStack stone = new ItemStack(Material.STONE);
            stone.editMeta(meta -> {
                meta.lore(List.of(line));
                meta.displayName(line);
            });
            same(List.of(line), stone.getItemMeta().lore());
            same(line, stone.getItemMeta().displayName());
        }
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

    /** Items are only equal to those that another server has saved if the formats that are switched off are the same ones. */
    public static void formatsEndLikeOnOtherServers() {
        String none = "bold:0b,color:\"%s\",italic:0b,obfuscated:0b,strikethrough:0b,text:\"%s\",underlined:0b";
        Map<String, List<String>> wanted = Map.of(
                "\u00a77Spawns \u00a7ePig", List.of(none.formatted("gray", "Spawns "), "color:\"yellow\",italic:0b,text:\"Pig\""),
                "\u00a76\u00a7lOld\u00a7e new", List.of("bold:1b,color:\"gold\",italic:0b,obfuscated:0b,strikethrough:0b,text:\"Old\",underlined:0b",
                        "bold:0b,color:\"yellow\",italic:0b,text:\" new\""),
                "\u00a7f*\u00a7c\u00a7m--\u00a7f*", List.of(none.formatted("white", "*"), "color:\"red\",italic:0b,strikethrough:1b,text:\"--\"",
                        "color:\"white\",italic:0b,strikethrough:0b,text:\"*\""),
                "\u00a7x\u00a70\u00a70\u00a7f\u00a7f\u00a7d\u00a7dPvP \u00a77Bob \u00a7fis", List.of(none.formatted("#00FFDD", "PvP "),
                        none.formatted("gray", "Bob "), "color:\"white\",italic:0b,text:\"is\""));
        wanted.forEach((text, parts) -> same("{extra:[" + parts.stream().map(part -> '{' + part + '}').collect(Collectors.joining(","))
                + "],text:\"\"}", Snbt.print(Texts.toNbt(Texts.fromLegacy(text)))));
    }

    /** The address and the one that is opened, or null. */
    private static void link(String text, String shown, String opened) {
        Component part = Texts.fromLegacy(text).children().stream()
                .filter(child -> child.clickEvent() != null).findFirst().orElse(null);
        same(shown, part == null ? null : ((TextComponent) part).content());
        same(opened == null ? null : ClickEvent.openUrl(opened), part == null ? null : part.clickEvent());
        same(text, Texts.toLegacy(Texts.fromLegacy(text)));
    }

    public static void addressesBecomeLinks() {
        link("see example.com now", "example.com", "http://example.com");
        link("§aSee https://example.com/a?b=c.", "https://example.com/a?b=c", "https://example.com/a?b=c");
        link("§aplay.example.com:25565§b!", "play.example.com:25565", "http://play.example.com:25565");
        link("example.com/store, or not", "example.com/store", "http://example.com/store");
        for (String none : List.of("version 1.21.11", "costs 1,000.50", "10.0.0.1:25565", "so... this", "<name.log>", "a.b", "http://a")) {
            link(none, null, null);
        }
        same(null, Texts.fromPlainLegacy("example.com").children().getFirst().clickEvent());
    }

    /** Plugins compare what they read with what they wrote. */
    public static void codesAreReadBack() {
        for (String text : List.of("§c", "a§c", "§c§l", "§l", "§cA§cB", "§7Price: §7100", "§lA§cB§rC", "§r§f ", "x§zy", "§")) {
            ItemStack stone = new ItemStack(Material.STONE);
            stone.editMeta(meta -> {
                meta.setDisplayName(text);
                meta.setLore(List.of(text));
            });
            String wanted = text.replace("§r§f", "§f");
            same(wanted, stone.getItemMeta().getDisplayName());
            same(List.of(wanted), stone.getItemMeta().getLore());
        }
        same("", Texts.toLegacy(Texts.fromLegacy("§r")));
        same("§cOne §ltwo§c three", Texts.toLegacy(MiniMessage.miniMessage().deserialize("<red>One <bold>two</bold> three")));
    }

    public static void textsOfTheGameAreEnglish() {
        English.from(() -> List.of("death.attack.player", "%1$s was slain by %2$s", "chat.sum", "%s of %s, 100%% %s"));
        Component death = Component.translatable("death.attack.player", Component.text("Bob"), Component.text("Alice", NamedTextColor.RED))
                .append(Component.text("!"));
        same("Bob was slain by Alice!", PlainTextComponentSerializer.plainText().serialize(death));
        same("Bob was slain by §cAlice§r!", LegacyComponentSerializer.legacySection().serialize(death));
        same("Bob was slain by Alice!", Texts.toLegacy(death));
        same("1 of 2, 100% %s", Texts.toLegacy(Component.translatable("chat.sum", Component.text(1), Component.text(2))));
        same("of.a.plugin", Texts.toLegacy(Component.translatable("of.a.plugin")));
        same("Known", Texts.toLegacy(Component.translatable("of.a.plugin", "Known")));
        English.from(List::of);
    }

    public static void namesAndLoreHaveOneLineEach() {
        ItemStack stone = new ItemStack(Material.STONE);
        stone.editMeta(meta -> {
            meta.setDisplayName("§6Name\nand more");
            meta.setLore(List.of("a\nb", ""));
        });
        same("§6Name", stone.getItemMeta().getDisplayName());
        same(List.of("a", ""), stone.getItemMeta().getLore());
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
