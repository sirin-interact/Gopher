package gopher.value.block;

import gopher.boot.pack.Pack;
import gopher.value.Columns;
import gopher.value.nbt.Compound;
import java.util.List;

/** The fluid in each state of a block, in the form in which the core tells about one in a world. */
public final class FluidStates {
    private final int[] ofState;
    private final Compound[] fluids;

    public FluidStates(Pack pack) {
        ofState = new Columns(pack.tables().table("state")).ints("fluid");
        Columns table = new Columns(pack.tables().table("fluid_state"));
        List<String> names = pack.keys("fluid");
        int[] kind = table.ints("fluid");
        int[] amount = table.ints("amount");
        int[] source = table.ints("source");
        int[] falling = table.ints("falling");
        fluids = new Compound[table.rows()];
        for (int i = 0; i < fluids.length; i++) {
            fluids[i] = Compound.builder().put("id", i).put("type", names.get(kind[i])).put("level", amount[i])
                    .put("source", (byte) source[i]).put("falling", (byte) falling[i]).build();
        }
    }

    public Compound in(int state) {
        int number = state < ofState.length ? ofState[state] : 0;
        return number < fluids.length ? fluids[number] : Compound.EMPTY;
    }
}
