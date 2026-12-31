package gopher.value.meta;

import gopher.boot.HostContext;
import gopher.synth.HostObject;
import gopher.value.nbt.Compound;
import gopher.value.text.BungeeTexts;
import gopher.value.text.Texts;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.function.UnaryOperator;
import net.kyori.adventure.inventory.Book;
import net.kyori.adventure.text.Component;
import net.md_5.bungee.api.chat.BaseComponent;
import org.bukkit.inventory.meta.BookMeta;

/** Books, written and unwritten. Page numbers start at 1. Pages of an unwritten book are plain strings. */
public final class BookMetas {
    static final String WRITTEN_BOOK = "minecraft:written_book";
    private static final String WRITABLE = "writable_book_content";
    private static final String WRITTEN = "written_book_content";
    private static final int MAX_TITLE = 32;

    private BookMetas() {}

    private static boolean isWritten(HostMeta meta) {
        return meta.kind().name().equals(WRITTEN_BOOK);
    }

    private static List<Object> stored(HostMeta meta) {
        List<Object> pages = new ArrayList<>();
        meta.base(isWritten(meta) ? WRITTEN : WRITABLE).list("pages").forEach(page ->
                pages.add(page instanceof Compound both && both.has("raw") ? both.get("raw") : page));
        return pages;
    }

    static void write(HostMeta meta, List<Object> pages) {
        List<Object> stored = pages.stream().map(page -> (Object) Compound.of("raw", page)).toList();
        if (isWritten(meta)) {
            meta.edit(WRITTEN, base -> signed(base).with("pages", stored));
        } else {
            meta.set(WRITABLE, stored.isEmpty() ? null : Compound.of("pages", stored));
        }
    }

    /** The game does not accept a written book without a title and an author. */
    private static Compound signed(Compound book) {
        Compound titled = book.has("title") ? book : book.with("title", Compound.of("raw", ""));
        return titled.has("author") ? titled : titled.with("author", "");
    }

    /** What an unwritten book says about itself is lost, because its item has no place for it. */
    private static void sign(HostMeta meta, UnaryOperator<Compound> change) {
        if (isWritten(meta)) {
            meta.edit(WRITTEN, base -> signed(change.apply(base)));
        }
    }

    private static Object page(String text, HostMeta meta) {
        return isWritten(meta) ? HostMeta.legacy(text == null ? "" : text) : text == null ? "" : text;
    }

    private static Object page(Component text, HostMeta meta) {
        return isWritten(meta) ? Texts.toNbt(text) : Texts.toLegacy(text);
    }

    private static Component text(Object page, HostMeta meta) {
        return isWritten(meta) ? Texts.fromNbt(page) : Component.text((String) page);
    }

    private static String legacy(Object page, HostMeta meta) {
        return isWritten(meta) ? Texts.toLegacy(Texts.fromNbt(page)) : (String) page;
    }

    private static void requirePage(List<Object> pages, int number) {
        if (number < 1 || number > pages.size()) {
            throw new IllegalArgumentException("the book has " + pages.size() + " pages and no page " + number);
        }
    }

    private static Object stored(HostMeta meta, int number) {
        List<Object> pages = stored(meta);
        requirePage(pages, number);
        return pages.get(number - 1);
    }

    private static void replace(HostMeta meta, int number, Object page) {
        List<Object> pages = stored(meta);
        requirePage(pages, number);
        pages.set(number - 1, page);
        write(meta, pages);
    }

    public static final class Traits {
        private Traits() {}

        public static boolean hasTitle(HostMeta self) {
            return !getTitle(self).isEmpty();
        }

        public static String getTitle(HostMeta self) {
            return self.base(WRITTEN).get("title") instanceof Compound title ? title.string("raw") : "";
        }

        public static boolean setTitle(HostMeta self, String title) {
            if (title != null && title.length() > MAX_TITLE) {
                return false;
            }
            sign(self, base -> base.with("title", Compound.of("raw", title == null ? "" : title)));
            return true;
        }

        public static boolean hasAuthor(HostMeta self) {
            return !getAuthor(self).isEmpty();
        }

        public static String getAuthor(HostMeta self) {
            return self.base(WRITTEN).string("author") instanceof String author ? author : "";
        }

        public static void setAuthor(HostMeta self, String author) {
            sign(self, base -> base.with("author", author == null ? "" : author));
        }

        public static boolean hasGeneration(HostMeta self) {
            return self.base(WRITTEN).has("generation");
        }

        public static BookMeta.Generation getGeneration(HostMeta self) {
            return hasGeneration(self)
                    ? BookMeta.Generation.values()[self.base(WRITTEN).integer("generation", 0)] : null;
        }

        public static void setGeneration(HostMeta self, BookMeta.Generation generation) {
            sign(self, base -> generation == null
                    ? base.without("generation") : base.with("generation", generation.ordinal()));
        }

        public static boolean hasPages(HostMeta self) {
            return getPageCount(self) > 0;
        }

        public static int getPageCount(HostMeta self) {
            return stored(self).size();
        }

        public static String getPage(HostMeta self, int number) {
            return legacy(stored(self, number), self);
        }

        public static void setPage(HostMeta self, int number, String page) {
            replace(self, number, BookMetas.page(page, self));
        }

        public static List<String> getPages(HostMeta self) {
            return stored(self).stream().map(page -> legacy(page, self)).toList();
        }

        public static void setPages(HostMeta self, List<String> pages) {
            write(self, pages.stream().map(page -> BookMetas.page(page, self)).toList());
        }

        public static void setPages(HostMeta self, String... pages) {
            setPages(self, List.of(pages));
        }

        public static void addPage(HostMeta self, String... pages) {
            List<Object> all = stored(self);
            for (String page : pages) {
                all.add(BookMetas.page(page, self));
            }
            write(self, all);
        }

        public static Component title(HostMeta self) {
            return hasTitle(self) ? Texts.fromLegacy(getTitle(self)) : null;
        }

        public static HostMeta title(HostMeta self, Component title) {
            setTitle(self, title == null ? null : Texts.toLegacy(title));
            return self;
        }

        public static Component author(HostMeta self) {
            return hasAuthor(self) ? Texts.fromLegacy(getAuthor(self)) : null;
        }

        public static HostMeta author(HostMeta self, Component author) {
            setAuthor(self, author == null ? null : Texts.toLegacy(author));
            return self;
        }

        public static Component page(HostMeta self, int number) {
            return text(stored(self, number), self);
        }

        public static void page(HostMeta self, int number, Component page) {
            replace(self, number, BookMetas.page(page, self));
        }

        public static void addPages(HostMeta self, Component... pages) {
            List<Object> all = stored(self);
            for (Component page : pages) {
                all.add(BookMetas.page(page, self));
            }
            write(self, all);
        }

        public static List<Component> pages(HostMeta self) {
            return stored(self).stream().map(page -> text(page, self)).toList();
        }

        public static HostMeta pages(HostMeta self, List<Component> pages) {
            write(self, pages.stream().map(page -> BookMetas.page(page, self)).toList());
            return self;
        }

        public static HostMeta pages(HostMeta self, Component... pages) {
            return pages(self, List.of(pages));
        }

        public static Book asBook(HostMeta self) {
            return Book.book(titled(title(self)), titled(author(self)), pages(self));
        }

        private static Component titled(Component text) {
            return text == null ? Component.empty() : text;
        }

        public static BookMeta.Spigot spigot(HostMeta self) {
            return new BungeePages(self);
        }

        /** Exists up to 26.1.2, where this kind of meta is a book of Adventure. */
        public static Object toBuilder(HostMeta self) {
            return HostContext.current().synthesizer().create("org.bukkit.inventory.meta.BookMeta$BookMetaBuilder",
                    self.clone(), Builder.class.getName());
        }
    }

    public static final class Builder {
        private Builder() {}

        private static HostMeta meta(Object self) {
            return HostObject.stateOf(self);
        }

        public static Object title(Object self, Component title) {
            Traits.title(meta(self), title);
            return self;
        }

        public static Object author(Object self, Component author) {
            Traits.author(meta(self), author);
            return self;
        }

        public static Object addPage(Object self, Component page) {
            Traits.addPages(meta(self), page);
            return self;
        }

        public static Object pages(Object self, Component... pages) {
            Traits.addPages(meta(self), pages);
            return self;
        }

        public static Object pages(Object self, Collection<Component> pages) {
            Traits.addPages(meta(self), pages.toArray(Component[]::new));
            return self;
        }

        public static Object build(Object self) {
            return meta(self).clone();
        }
    }

    public static final class BungeePages extends BookMeta.Spigot {
        private final HostMeta meta;

        BungeePages(HostMeta meta) {
            this.meta = meta;
        }

        @Override
        public BaseComponent[] getPage(int number) {
            return BungeeTexts.toBungee(Traits.page(meta, number));
        }

        @Override
        public void setPage(int number, BaseComponent... page) {
            Traits.page(meta, number, page == null ? Component.empty() : BungeeTexts.fromBungee(page));
        }

        @Override
        public List<BaseComponent[]> getPages() {
            return Traits.pages(meta).stream().map(BungeeTexts::toBungee).toList();
        }

        @Override
        public void setPages(List<BaseComponent[]> pages) {
            Traits.pages(meta, pages.stream().map(BungeeTexts::fromBungee).toList());
        }

        @Override
        public void setPages(BaseComponent[]... pages) {
            setPages(List.of(pages));
        }

        @Override
        public void addPage(BaseComponent[]... pages) {
            for (BaseComponent[] page : pages) {
                Traits.addPages(meta, BungeeTexts.fromBungee(page));
            }
        }
    }
}
