package gopher.live;

import gopher.gen.SenderBlock;
import gopher.synth.HostObject;
import gopher.value.text.Texts;
import net.kyori.adventure.text.Component;
import org.bukkit.block.Block;

/** A command block that runs its command. Everything else is as for senders from outside. */
public final class MachineTraits {
    /** What it was when the command began. */
    record Machine(int id, Block block, Component name) {
        static Machine of(int id, SenderBlock about) {
            return new Machine(id, Live.worlds().byId(about.w()).getBlockAt(
                    about.block().x(), about.block().y(), about.block().z()), Texts.fromBytes(about.name()));
        }
    }

    private MachineTraits() {}

    public static Block getBlock(Object self) {
        return HostObject.<Machine>stateOf(self).block();
    }

    public static Component name(Object self) {
        return HostObject.<Machine>stateOf(self).name();
    }

    public static String getName(Object self) {
        return Texts.toLegacy(name(self));
    }

    public static void setOp(Object self, boolean value) {
        throw new UnsupportedOperationException("a command block is always an operator");
    }
}
