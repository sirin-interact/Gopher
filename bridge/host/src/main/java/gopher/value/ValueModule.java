package gopher.value;

import gopher.boot.HostContext;
import gopher.boot.HostModule;
import gopher.boot.HostServer;
import gopher.synth.ClassSpec;
import gopher.value.attribute.AttributeValues;
import gopher.value.data.Factories;
import gopher.value.data.RegistryValues;
import gopher.value.item.HostItemFactory;
import gopher.value.meta.MetaComponents;
import gopher.value.meta.Metas;
import gopher.value.persistent.DataContainer;
import gopher.value.profile.Profiles;
import gopher.value.registry.BlockTypeTraits;
import gopher.value.registry.ElementKinds;
import gopher.value.registry.ItemTypeTraits;
import gopher.value.text.Texts;

/** Registers, items, blocks and everything else that plugins handle as plain values. */
public final class ValueModule implements HostModule {
    static final String ITEM_FACTORY = "org.bukkit.craftbukkit.inventory.CraftItemFactory";

    @Override
    public void install(HostContext context) {
        Values.install(context);
        context.serverBase(ValueServer.class.getName());
        context.movedMethods(UnsafeMethods.class.getName());
        context.synthesizer().register(ClassSpec.named(ITEM_FACTORY).extending(HostItemFactory.class.getName()));
        context.provider(Texts.Conversions.SERVICE, Texts.Conversions.class.getName());
        context.provider(LegacySections.SERVICE, LegacySections.class.getName());
        context.provider(PlainTexts.SERVICE, PlainTexts.class.getName());
        context.provider(MiniMessages.SERVICE, MiniMessages.class.getName());
        context.elementTraits("item", ItemTypeTraits.class.getName());
        context.elementTraits("block", BlockTypeTraits.class.getName());
        ElementKinds.install(context);
        Factories.install(context);
        RegistryValues.install(context);
        DataContainer.install(context);
        AttributeValues.install(context);
        Profiles.install(context);
        MetaComponents.install(context);
    }

    /** Files with items may be read as soon as plugins load. */
    @Override
    public void started(HostServer server) {
        Metas.registerSerialization();
        MetaComponents.registerSerialization();
        Profiles.registerSerialization();
    }
}
