package gopher.live.core;

import gopher.gen.Err;
import gopher.gen.In;
import gopher.gen.Out;
import gopher.value.text.Texts;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;
import net.kyori.adventure.text.Component;

/** The part of the fake core for advancements and recipe books. Every advancement has the criteria one and two. */
final class CoreFeats {
    private static final List<String> CRITERIA = List.of("one", "two");
    private static final long THEN = 1_700_000_000_000L;

    private final MemoryCore core;
    private final Map<String, String> parents = new LinkedHashMap<>(Map.of("gopher:first", ""));
    private final Map<String, Set<String>> met = new HashMap<>();
    private final Map<Integer, Set<String>> recipes = new HashMap<>();
    private int page;

    CoreFeats(MemoryCore core) {
        this.core = core;
    }

    void run(int op, In in, Out out) {
        switch (op) {
            case 660 -> {
                String name = in.str();
                out.opt(parents.containsKey(name) ? name : null, this::describe);
            }
            case 661 -> out.list(List.copyOf(parents.keySet()), Out::str);
            case 662 -> in.list(file -> {
                String name = file.str();
                if (!file.str().startsWith("{") || parents.containsKey(name)) {
                    throw MemoryCore.error(Err.ARGUMENT, name);
                }
                return parents.put(name, "gopher:first");
            });
            case 663 -> out.bool(parents.remove(in.str()) != null);
            case 664 -> {
                Set<String> done = met(in);
                out.bool(done.size() == CRITERIA.size());
                out.list(CRITERIA, (o, criterion) -> o.i64(done.contains(criterion) ? THEN : 0));
            }
            case 665 -> {
                Set<String> done = met(in);
                String criterion = in.str();
                out.bool(CRITERIA.contains(criterion) && (in.bool() ? done.add(criterion) : done.remove(criterion)));
            }
            case 666 -> out.list(List.copyOf(known(in)), Out::str);
            case 667 -> out.bool(known(in).contains(in.str()));
            case 668 -> {
                Set<String> known = known(in);
                List<String> names = in.list(In::str);
                boolean on = in.bool();
                out.i32((int) names.stream().filter(name -> on ? known.add(name) : known.remove(name)).count());
            }
            case 669 -> {
                in.i32();
                out.i32(page);
            }
            case 670 -> {
                in.i32();
                page = in.i32();
            }
            default -> throw MemoryCore.error(Err.UNSUPPORTED, "op " + op);
        }
    }

    private Set<String> known(In in) {
        return recipes.computeIfAbsent(core.entity(in.i32()).id, player -> new TreeSet<>());
    }

    private Set<String> met(In in) {
        return met.computeIfAbsent(core.entity(in.i32()).id + in.str(), name -> new TreeSet<>());
    }

    private void describe(Out out, String name) {
        out.str(name);
        out.str(parents.get(name));
        out.list(parents.keySet().stream().filter(child -> parents.get(child).equals(name)).toList(), Out::str);
        out.list(CRITERIA, Out::str);
        out.list(CRITERIA, (o, criterion) -> o.list(List.of(criterion), Out::str));
        out.bytes(Texts.toBytes(Component.text(name)));
        out.opt(null, (o, look) -> { });
    }
}
