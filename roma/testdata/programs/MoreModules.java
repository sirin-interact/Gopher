// The module system of the boot layer: descriptors of java.base and java.sql,
// their packages, exports and opens, the service loader for services that the
// platform itself provides, and lookups that find nothing.
import java.lang.module.Configuration;
import java.lang.module.ModuleDescriptor;
import java.lang.module.ModuleFinder;
import java.lang.module.ModuleReference;
import java.util.ArrayList;
import java.util.List;
import java.util.Optional;
import java.util.ServiceLoader;

public class MoreModules {
    static void ii(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void bl(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void str(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    static void sorted(String label, List<String> values) {
        List<String> copy = new ArrayList<>(values);
        java.util.Collections.sort(copy);
        System.out.println(label + ": " + copy.size() + " " + String.join(",", copy));
    }

    static void describe(String label, java.lang.Module m) {
        ModuleDescriptor d = m.getDescriptor();
        str(label + ".name", d.name());
        bl(label + ".named", m.isNamed());
        bl(label + ".automatic", d.isAutomatic());
        bl(label + ".open", d.isOpen());
        bl(label + ".boot", m.getLayer() == ModuleLayer.boot());
        Optional<ModuleDescriptor.Version> v = d.version();
        bl(label + ".hasVersion", v.isPresent());
        v.ifPresent(ver -> str(label + ".version", ver.toString()));
        List<String> exports = new ArrayList<>();
        for (ModuleDescriptor.Exports e : d.exports()) {
            exports.add(e.source());
            for (String target : e.targets()) exports.add(e.source() + "->" + target);
        }
        sorted(label + ".exportsTo", exports);
        List<String> opens = new ArrayList<>();
        for (ModuleDescriptor.Opens o : d.opens()) {
            opens.add(o.source());
            for (String target : o.targets()) opens.add(o.source() + "->" + target);
        }
        sorted(label + ".opensTo", opens);
        ii(label + ".packageCount", d.packages().size());
    }

    static void bootLayer() {
        ModuleLayer boot = ModuleLayer.boot();
        bl("layer.emptyExists", ModuleLayer.empty() != null);
        ii("layer.parentsOfBoot", boot.parents().size());
        bl("layer.noParent", boot.parents().isEmpty());
        Configuration config = boot.configuration();
        List<java.lang.Module> modules = new ArrayList<java.lang.Module>(boot.modules());
        int named = 0;
        int automatic = 0;
        for (java.lang.Module m : modules) {
            if (m.isNamed()) named++;
            if (m.getDescriptor().isAutomatic()) automatic++;
        }
        ii("config.modules", modules.size());
        ii("config.named", named);
        ii("config.automatic", automatic);
        java.lang.Module base = boot.findModule("java.base").orElse(null);
        bl("config.javaBaseSame", base != null && base == boot.findModule("java.base").orElse(null));
        bl("config.unknownMissing", boot.findModule("no.such.Module").isEmpty());
        bl("config.layerFindsSame", boot.findModule("java.base").orElse(null) == base);
    }

    static void descriptors() {
        ModuleFinder finder = ModuleFinder.ofSystem();
        for (String name : new String[] {"java.base", "java.sql", "jdk.unsupported", "no.such.module"}) {
            Optional<ModuleReference> ref = finder.find(name);
            bl("finder." + name, ref.isPresent());
            ref.ifPresent(r -> {
                str("finder." + name + ".found", r.descriptor().name());
                bl("finder." + name + ".open", r.descriptor().isOpen());
                bl("finder." + name + ".automatic", r.descriptor().isAutomatic());
                bl("finder." + name + ".hasVersion", r.descriptor().version().isPresent());
            });
        }
        ModuleDescriptor base = finder.find("java.base").orElseThrow().descriptor();
        ModuleDescriptor sql = finder.find("java.sql").orElseThrow().descriptor();
        str("descriptors.baseName", base.name());
        str("descriptors.sqlName", sql.name());
        bl("descriptors.baseSame", base == finder.find("java.base").orElseThrow().descriptor());
        bl("descriptors.sqlRequiresBase", sql.requires().stream().anyMatch(r -> r.name().equals("java.base")));
        ii("descriptors.sqlRequires", sql.requires().size());
        bl("descriptors.baseProvidesSomething", base.provides().size() > 0);
        ii("descriptors.baseProvides", base.provides().size());
        ii("descriptors.sqlProvides", sql.provides().size());
        ii("descriptors.baseUses", base.uses().size());
        ii("descriptors.sqlUses", sql.uses().size());
        List<String> basePackets = new ArrayList<>();
        for (String p : base.packages()) basePackets.add(p);
        sorted("descriptors.basePackages", basePackets);
        List<String> sqlPackets = new ArrayList<>();
        for (String p : sql.packages()) sqlPackets.add(p);
        sorted("descriptors.sqlPackages", sqlPackets);
        bl("descriptors.baseHasLang", base.packages().contains("java.lang"));
        bl("descriptors.sqlHasJavaxSql", sql.packages().contains("javax.sql"));
    }

    static void exportsAndOpens() {
        Configuration config = ModuleLayer.boot().configuration();
        java.lang.Module base = ModuleLayer.boot().findModule("java.base").orElseThrow();
        java.lang.Module sql = ModuleLayer.boot().findModule("java.sql").orElseThrow();
        java.lang.Module desktop = ModuleLayer.boot().findModule("java.desktop").orElseThrow();
        describe("base", base);
        describe("sql", sql);
        bl("export.sql.sqlInSql", sql.isExported("java.sql"));
        bl("export.sql.javaxSqlInSql", sql.isExported("javax.sql"));
        bl("export.base.langNotInSql", base.isExported("java.lang", sql));
        bl("export.sql.notExportedByBase", !base.isExported("java.sql"));
        bl("export.base.langInSql", base.isExported("java.lang", sql));
        ii("export.sqlModifiers", sql.getDescriptor().modifiers().size());
        bl("open.sql.sqlInDesktop", sql.isOpen("java.sql", desktop));
        bl("open.base.langInBase", base.isOpen("java.lang"));
        bl("open.base.utilInBase", base.isOpen("java.util"));
        bl("open.sql.sqlInSql", sql.isOpen("java.sql"));
        bl("open.unknownPackage", base.isOpen("no.such.pkg"));
        List<String> exported = new ArrayList<>();
        for (java.lang.Module m : boot0().modules()) {
            if (m.isExported("java.sql")) exported.add(m.getName());
        }
        sorted("export.whoSeesSql", exported);
    }

    static void services() {
        ServiceLoader<java.text.spi.NumberFormatProvider> nfp = ServiceLoader.load(java.text.spi.NumberFormatProvider.class);
        List<String> names = new ArrayList<>();
        for (java.text.spi.NumberFormatProvider p : nfp) names.add(p.getClass().getName());
        sorted("services.numberFormatProviders", names);
        ServiceLoader<java.sql.Driver> drivers = ServiceLoader.load(java.sql.Driver.class);
        List<String> driverNames = new ArrayList<>();
        for (java.sql.Driver d : drivers) driverNames.add(d.getClass().getName());
        sorted("services.drivers", driverNames);
        ServiceLoader<java.nio.charset.spi.CharsetProvider> cps = ServiceLoader.load(java.nio.charset.spi.CharsetProvider.class);
        List<String> cpNames = new ArrayList<>();
        for (java.nio.charset.spi.CharsetProvider p : cps) cpNames.add(p.getClass().getName());
        sorted("services.charsetProviders", cpNames);
        ServiceLoader<java.util.prefs.PreferencesFactory> prefs = ServiceLoader.load(java.util.prefs.PreferencesFactory.class);
        int count = 0;
        for (java.util.prefs.PreferencesFactory p : prefs) count++;
        ii("services.prefsFactories", count);
        ServiceLoader<Runnable> nothing = ServiceLoader.load(Runnable.class);
        int empty = 0;
        for (Runnable r : nothing) empty++;
        ii("services.runnableProviders", empty);
        ServiceLoader<java.text.spi.NumberFormatProvider> byLayer = ServiceLoader.load(ModuleLayer.boot(), java.text.spi.NumberFormatProvider.class);
        int byLayerCount = 0;
        for (java.text.spi.NumberFormatProvider p : byLayer) byLayerCount++;
        ii("services.byLayerCount", byLayerCount);
        ServiceLoader<java.text.spi.CollatorProvider> collators = ServiceLoader.load(java.text.spi.CollatorProvider.class);
        List<String> collatorNames = new ArrayList<>();
        for (java.text.spi.CollatorProvider p : collators) collatorNames.add(p.getClass().getName());
        sorted("services.collatorProviders", collatorNames);
    }

    static ModuleLayer boot0() {
        return ModuleLayer.boot();
    }

    static void classes() {
        str("classes.stringModule", String.class.getModule().getName());
        str("classes.datasourceModule", javax.sql.DataSource.class.getModule().getName());
        bl("classes.stringIsBase", String.class.getModule() == ModuleLayer.boot().findModule("java.base").orElseThrow());
        bl("classes.ownUnnamed", MoreModules.class.getModule() == null);
        bl("classes.readable", String.class.getModule().isNamed());
        java.lang.Module sql = ModuleLayer.boot().findModule("java.sql").orElseThrow();
        java.lang.Module base = ModuleLayer.boot().findModule("java.base").orElseThrow();
        bl("classes.sqlReadsBase", sql.canRead(base));
        bl("classes.sqlNamed", sql.isNamed());
        bl("classes.baseCanUse", base.canUse(String.class) ? false : true);
    }

    public static void main(String[] args) {
        bootLayer();
        descriptors();
        exportsAndOpens();
        services();
        classes();
    }
}