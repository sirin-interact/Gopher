package gopher.live.entity;

import gopher.value.data.Forms;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import java.util.AbstractSet;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Iterator;
import java.util.List;
import java.util.Objects;
import java.util.UUID;

/** Those with whom a being collides although it does not with others, or the other way round. The core has them, so each change counts at once. */
final class Exemptions extends AbstractSet<UUID> {
    private static final String EXEMPT = "exempt";
    private static final int PARTS = 4;

    private final HostEntity of;

    Exemptions(HostEntity of) {
        this.of = of;
    }

    private List<UUID> all() {
        List<UUID> all = new ArrayList<>();
        if (of.field(EXEMPT) instanceof int[] parts) {
            for (int i = 0; i < parts.length; i += PARTS) {
                all.add(Forms.uuid(Arrays.copyOfRange(parts, i, i + PARTS)));
            }
        }
        return all;
    }

    private boolean change(UUID who, boolean on) {
        return of.did(EXEMPT, Compound.builder().put("who", Forms.stored(who)).put("on", Nbt.flag(on)).build());
    }

    @Override
    public int size() {
        return all().size();
    }

    @Override
    public boolean contains(Object who) {
        return all().contains(who);
    }

    @Override
    public boolean add(UUID who) {
        return change(Objects.requireNonNull(who), true);
    }

    @Override
    public boolean remove(Object who) {
        return who instanceof UUID id && change(id, false);
    }

    @Override
    public Iterator<UUID> iterator() {
        Iterator<UUID> all = all().iterator();
        return new Iterator<>() {
            private UUID last;

            @Override
            public boolean hasNext() {
                return all.hasNext();
            }

            @Override
            public UUID next() {
                last = all.next();
                return last;
            }

            @Override
            public void remove() {
                all.remove();
                change(last, false);
            }
        };
    }
}
