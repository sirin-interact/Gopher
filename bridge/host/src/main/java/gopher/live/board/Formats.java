package gopher.live.board;

import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtReader;
import gopher.value.nbt.NbtWriter;
import gopher.value.text.Texts;
import io.papermc.paper.scoreboard.numbers.FixedFormat;
import io.papermc.paper.scoreboard.numbers.NumberFormat;
import io.papermc.paper.scoreboard.numbers.StyledFormat;
import net.kyori.adventure.text.Component;

/** Formats of numbers in the form of files. */
final class Formats {
    private static final String TYPE = "type";
    private static final String VALUE = "value";
    private static final String TEXT = "text";

    private Formats() {}

    static byte[] toWire(NumberFormat format) {
        return format == null ? null : NbtWriter.network(switch (format) {
            case FixedFormat fixed -> Compound.builder().put(TYPE, "minecraft:fixed")
                    .put(VALUE, Texts.toNbt(fixed.component())).build();
            case StyledFormat styled -> look(styled).with(TYPE, "minecraft:styled");
            default -> Compound.of(TYPE, "minecraft:blank");
        });
    }

    private static Compound look(StyledFormat styled) {
        return Texts.toNbt(Component.text("", styled.style())) instanceof Compound text ? text.without(TEXT) : Compound.EMPTY;
    }

    static NumberFormat toJava(byte[] wire) {
        if (wire == null || !(NbtReader.network(wire) instanceof Compound format) || format.string(TYPE) == null) {
            return null;
        }
        return switch (format.string(TYPE).replace("minecraft:", "")) {
            case "fixed" -> NumberFormat.fixed(Texts.fromNbt(format.get(VALUE)));
            case "styled" -> NumberFormat.styled(Texts.fromNbt(format.without(TYPE).with(TEXT, "")).style());
            default -> NumberFormat.blank();
        };
    }
}
