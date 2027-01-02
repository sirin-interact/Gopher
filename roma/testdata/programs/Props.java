import java.io.*;
import java.util.*;

/** Properties, system properties, resource bundles and the service loader. */
public class Props {
    interface Service {
        String name();
    }

    public static void main(String[] args) {
        build();
        parse();
        store();
        system();
        bundles();
        services();
    }

    static String quote(String value) {
        return value == null ? "<null>" : "[" + value + "]";
    }

    static List<String> names(Properties properties) {
        List<String> names = new ArrayList<>(properties.stringPropertyNames());
        Collections.sort(names);
        return names;
    }

    static void show(Properties properties) {
        List<String> names = names(properties);
        System.out.println("count: " + names.size());
        for (String name : names) {
            System.out.println("prop " + quote(name) + " = " + quote(properties.getProperty(name)));
        }
    }

    static void build() {
        Properties defaults = new Properties();
        defaults.setProperty("greeting", "hello");
        defaults.setProperty("onlyDefault", "from defaults");
        Properties properties = new Properties(defaults);
        properties.setProperty("greeting", "hallo");
        properties.setProperty("empty", "");
        properties.setProperty("spaces", "  padded  ");
        properties.setProperty("unicode", "é汉€");
        System.out.println("default lookup: " + properties.getProperty("greeting"));
        System.out.println("parent only: " + properties.getProperty("onlyDefault"));
        System.out.println("default itself: " + defaults.getProperty("greeting"));
        System.out.println("parent count: " + defaults.size());
        System.out.println("own count: " + properties.size());
        System.out.println("inherited key visible: " + (properties.get("onlyDefault") != null));
        System.out.println("local keys: " + properties.propertyNames().hasMoreElements());
        System.out.println("missing: " + quote(properties.getProperty("absent")) + " " + properties.contains("absent"));
        System.out.println("with default: " + properties.getProperty("absent", "fallback"));
        System.out.println("raw get: " + quote((String) properties.get("greeting")));
        System.out.println("enum names: " + names(properties));
        try {
            properties.put(null, "x");
            System.out.println("null key: accepted");
        } catch (NullPointerException e) {
            System.out.println("null key: " + e.getClass().getSimpleName() + " " + (e.getMessage() == null));
        }
        try {
            properties.put("nullish", null);
            System.out.println("null value: accepted");
        } catch (NullPointerException e) {
            System.out.println("null value: " + e.getClass().getSimpleName());
        }
        properties.put("number", Integer.valueOf(42));
        System.out.println("as text: " + properties.getProperty("number") + " as object: " + properties.get("number").getClass().getSimpleName());
        System.out.println("string names skip it: " + names(properties).contains("number") + " keys see it: " + properties.containsKey("number"));
        Properties copy = (Properties) properties.clone();
        System.out.println("clone equal: " + copy.equals(properties) + " " + properties.equals(defaults));
        copy.setProperty("greeting", "changed");
        System.out.println("clone independent: " + copy.getProperty("greeting") + " " + properties.getProperty("greeting"));
        Properties replaced = new Properties();
        System.out.println("empty: " + replaced.size() + " " + replaced.isEmpty() + " " + names(replaced).size());
        replaced.putAll(properties);
        System.out.println("merged: " + replaced.size() + " " + replaced.equals(properties));
        Properties withoutParent = new Properties(null);
        withoutParent.setProperty("greeting", "solo");
        System.out.println("no parent: " + withoutParent.getProperty("greeting") + " " + (withoutParent.get("onlyDefault") == null));
        System.out.println("remove: " + properties.remove("empty") + " " + properties.containsKey("empty"));
        show(replaced);
    }

    static void parse() {
        String text = "# a comment\n"
                + "! another comment\n"
                + "\n"
                + "   \n"
                + "plain=first\n"
                + "colon:value\n"
                + "spaced = value with spaces \n"
                + "escaped=a\\=b\\:c\\\\d\n"
                + "newline=a\\nb\n"
                + "tab=a\\tb\n"
                + "continuation=start\\\n"
                + "  and more\n"
                + "escaped newline=part one\\\n"
                + "part two\n"
                + "=orphan value\n"
                + "noseparator\n"
                + "unicode=\\u00e9\\u6f22\n"
                + "trailing=keep\\\\\n"
                + "leading=   x\n"
                + "equals=in=a\n";
        Properties properties = new Properties();
        try {
            properties.load(new StringReader(text));
        } catch (IOException e) {
            System.out.println("parse: " + e.getClass().getSimpleName() + " " + e.getMessage());
        }
        show(properties);
        for (String name : names(properties)) {
            System.out.println("length " + name + ": " + properties.getProperty(name).length());
        }
        Properties empty = new Properties();
        try {
            empty.load(new StringReader(""));
            System.out.println("empty input: " + empty.size());
        } catch (IOException e) {
            System.out.println("empty input: " + e.getClass().getSimpleName());
        }
        Properties bad = new Properties();
        try {
            bad.load(new StringReader("key=\\uZZZZ\n"));
            System.out.println("bad escape: " + names(bad));
        } catch (IllegalArgumentException | IOException e) {
            System.out.println("bad escape: " + e.getClass().getSimpleName());
        }
        try {
            bad.load(new StringReader("key=\\u12\n"));
            System.out.println("short escape: " + names(bad));
        } catch (IllegalArgumentException | IOException e) {
            System.out.println("short escape: " + e.getClass().getSimpleName());
        }
        Properties latin = new Properties();
        try {
            latin.load(new InputStreamReader(new ByteArrayInputStream(new byte[] {(byte) 0xE9, (byte) '=', (byte) 'x', (byte) '\n'})));
        } catch (IOException e) {
            System.out.println("latin: " + e.getClass().getSimpleName());
        }
        System.out.println("reader load: " + names(latin) + " " + quote(latin.getProperty("é")));
    }

    static void store() {
        Properties properties = new Properties();
        properties.setProperty("alpha", "one");
        properties.setProperty("beta", "two\nlines\tand\\back");
        properties.setProperty("gamma", "");
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        try {
            properties.store(out, "a fixed comment");
        } catch (IOException e) {
            System.out.println("store: " + e.getClass().getSimpleName());
        }
        String stored = new String(out.toByteArray(), java.nio.charset.StandardCharsets.ISO_8859_1);
        int kept = 0;
        for (String line : stored.split("\n")) {
            if (line.startsWith("#")) continue;
            kept++;
            System.out.println("stored line: " + line);
        }
        System.out.println("stored lines kept: " + kept);
        Properties reloaded = new Properties();
        try {
            reloaded.load(new StringReader(stored));
        } catch (IOException e) {
            System.out.println("reload: " + e.getClass().getSimpleName());
        }
        System.out.println("round trip equal: " + reloaded.equals(properties));
        System.out.println("round trip beta: " + quote(reloaded.getProperty("beta")));
        ByteArrayOutputStream xml = new ByteArrayOutputStream();
        try {
            properties.storeToXML(xml, "xml comment");
        } catch (IOException e) {
            System.out.println("storeToXML: " + e.getClass().getSimpleName());
        }
        System.out.println("xml: " + new String(xml.toByteArray(), java.nio.charset.StandardCharsets.UTF_8).replace("\n", "|"));
        Properties fromXml = new Properties();
        try {
            fromXml.loadFromXML(new ByteArrayInputStream(xml.toByteArray()));
        } catch (IOException e) {
            System.out.println("loadFromXML: " + e.getClass().getSimpleName());
        }
        System.out.println("xml round trip: " + fromXml.equals(properties));
        try {
            properties.store(new ByteArrayOutputStream(), null);
            System.out.println("store without comment: done");
        } catch (IOException e) {
            System.out.println("store without comment: " + e.getClass().getSimpleName());
        }
        Properties unencodable = new Properties();
        unencodable.put("odd", Character.valueOf('汉'));
        try {
            unencodable.store(new ByteArrayOutputStream(), null);
            System.out.println("store odd value: done");
        } catch (ClassCastException | IllegalArgumentException | IOException e) {
            System.out.println("store odd value: " + e.getClass().getSimpleName());
        }
    }

    static void system() {
        System.out.println("before: " + System.getProperty("roma.prop.test"));
        System.setProperty("roma.prop.test", "first");
        System.out.println("after set: " + System.getProperty("roma.prop.test"));
        System.out.println("default lookup: " + System.getProperty("roma.prop.other", "fallback"));
        System.setProperty("roma.prop.test", "second");
        System.out.println("overwritten: " + System.getProperty("roma.prop.test"));
        System.out.println("previous: " + System.clearProperty("roma.prop.test"));
        System.out.println("cleared: " + System.getProperty("roma.prop.test"));
        System.out.println("clear missing: " + System.clearProperty("roma.prop.missing"));
        System.out.println("in table: " + System.getProperties().containsKey("roma.prop.missing"));
        System.setProperty("roma.prop.list", "a");
        Properties table = System.getProperties();
        System.out.println("visible in table: " + table.getProperty("roma.prop.list"));
        System.out.println("names sorted: " + sortedContains(table));
        table.setProperty("roma.prop.direct", "direct");
        System.out.println("direct write visible: " + System.getProperty("roma.prop.direct"));
        try {
            System.setProperty("roma.prop.null", null);
            System.out.println("null value: accepted");
        } catch (NullPointerException e) {
            System.out.println("null value: " + e.getClass().getSimpleName());
        }
        System.out.println("separator length: " + System.getProperty("line.separator").length());
        System.out.println("file separator: " + System.getProperty("file.separator").length());
        System.out.println("path count: " + System.getProperty("path.separator", "").split(java.util.regex.Pattern.quote(System.getProperty("path.separator", ""))).length);
        System.out.println("java vendor set: " + (System.getProperty("java.vendor") != null));
        System.out.println("user dir absolute: " + new File(System.getProperty("user.dir")).isAbsolute());
        System.out.println("tmp dir writable: " + new File(System.getProperty("java.io.tmpdir")).isDirectory());
        System.out.println("empty value: " + quote(emptySystem()));
        System.out.println("cleanup: " + System.clearProperty("roma.prop.list") + " " + System.clearProperty("roma.prop.direct"));
    }

    static boolean sortedContains(Properties table) {
        List<String> names = new ArrayList<>(table.stringPropertyNames());
        Collections.sort(names);
        return names.contains("roma.prop.list") && Collections.binarySearch(names, "roma.prop.list") >= 0;
    }

    static String emptySystem() {
        System.setProperty("roma.prop.empty", "");
        String value = System.getProperty("roma.prop.empty");
        System.clearProperty("roma.prop.empty");
        return value;
    }

    static void bundles() {
        try {
            ResourceBundle bundle = ResourceBundle.getBundle("Props", Locale.ROOT);
            List<String> keys = new ArrayList<>(bundle.keySet());
            Collections.sort(keys);
            System.out.println("bundle: " + bundle.getBaseBundleName() + " " + keys.size());
            for (String key : keys) System.out.println("bundle " + key + " = " + quote(bundle.getString(key)));
        } catch (MissingResourceException e) {
            System.out.println("bundle: " + e.getClass().getSimpleName() + " " + bundleMissing(e));
        }
        PropsBundle list = new PropsBundle();
        System.out.println("list bundle: " + sorted(list) + " locale " + (list.getLocale() == null));
        for (String key : sorted(list)) {
            System.out.println("list bundle " + key + " = " + quote(list.getString(key)) + " raw " + quote((String) list.getObject(key)));
        }
        PropsChildBundle child = new PropsChildBundle(list);
        System.out.println("child keys: " + sorted(child) + " inherited " + quote(child.getString("alpha")));
        System.out.println("child own: " + quote(child.getString("gamma")) + " missing " + childMissing(child));
        try {
            PropertyResourceBundle fromReader = new PropertyResourceBundle(new StringReader("x = one\ny=two\n  spaced = three \n"));
            System.out.println("reader bundle: " + sorted(fromReader) + " x " + quote(fromReader.getString("x")));
            System.out.println("reader spaced: " + quote(fromReader.getString("spaced")));
            System.out.println("reader contains: " + fromReader.containsKey("x") + " " + fromReader.containsKey("absent"));
            System.out.println("reader value of: " + quote((String) fromReader.getObject("y")));
            System.out.println("reader missing: " + childMissing(fromReader));
        } catch (IOException e) {
            System.out.println("reader bundle: " + e.getClass().getSimpleName());
        }
    }

    static List<String> sorted(ResourceBundle bundle) {
        Set<String> found = bundle.keySet();
        List<String> keys = new ArrayList<>(found);
        Collections.sort(keys);
        return keys;
    }

    static String childMissing(ResourceBundle bundle) {
        try {
            return quote(bundle.getString("absent"));
        } catch (MissingResourceException e) {
            return e.getClass().getSimpleName();
        }
    }

    static class PropsBundle extends ListResourceBundle {
        @Override
        protected Object[][] getContents() {
            return new Object[][] {{"alpha", "one"}, {"beta", "two"}};
        }
    }

    static class PropsChildBundle extends PropsBundle {
        PropsChildBundle(ResourceBundle parent) {
            setParent(parent);
        }

        @Override
        protected Object[][] getContents() {
            return new Object[][] {{"gamma", "three"}};
        }
    }

    static String bundleMissing(MissingResourceException e) {
        String key = e.getKey();
        return key == null ? "no key" : "key " + key;
    }

    static String childFirst() {
        try {
            ResourceBundle bundle = ResourceBundle.getBundle("Props", Locale.forLanguageTag("de"), Props.class.getClassLoader());
            return bundle.getLocale().getLanguage();
        } catch (MissingResourceException e) {
            return e.getClass().getSimpleName();
        }
    }

    static String explicitLocale() {
        try {
            ResourceBundle parent = ResourceBundle.getBundle("Props", Locale.ROOT);
            return parent.getLocale().getLanguage() + " " + parent.getBaseBundleName();
        } catch (MissingResourceException e) {
            return e.getClass().getSimpleName();
        }
    }

    static void services() {
        ServiceLoader<Service> loader = ServiceLoader.load(Service.class);
        Iterator<Service> iterator = loader.iterator();
        System.out.println("services: " + iterator.hasNext());
        int count = 0;
        for (Service service : loader) count++;
        System.out.println("service count: " + count);
        System.out.println("stream count: " + loader.stream().count());
        loader.reload();
        System.out.println("after reload: " + loader.iterator().hasNext());
        ServiceLoader<Service> named = ServiceLoader.load(Service.class, Props.class.getClassLoader());
        System.out.println("named loader: " + named.iterator().hasNext() + " " + (named == loader));
        System.out.println("service interface: " + Service.class.getName().startsWith("Props"));
        System.out.println("service methods: " + Service.class.getDeclaredMethods().length);
    }
}