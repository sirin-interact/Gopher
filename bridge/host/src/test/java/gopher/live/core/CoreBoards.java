package gopher.live.core;

import gopher.gen.Err;
import gopher.gen.In;
import gopher.gen.Objective;
import gopher.gen.ObjectivePart;
import gopher.gen.OpException;
import gopher.gen.Out;
import gopher.gen.Score;
import gopher.gen.ScorePart;
import gopher.gen.Team;
import gopher.gen.TeamPart;
import gopher.value.text.Texts;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeSet;
import net.kyori.adventure.text.Component;

/** The scoreboards of the core in memory. */
final class CoreBoards {
    private static final int SLOTS = 19;

    private static final class Board {
        private final Map<String, Objective> objectives = new LinkedHashMap<>();
        private final Map<String, Map<String, Score>> scores = new LinkedHashMap<>();
        private final Map<String, Team> teams = new LinkedHashMap<>();
        private final Map<String, List<String>> members = new LinkedHashMap<>();
        private final String[] slots = new String[SLOTS];

        Board() {
            Arrays.fill(slots, "");
        }
    }

    private final Map<Integer, Board> boards = new LinkedHashMap<>(Map.of(0, new Board()));
    /** What each player sees. */
    final Map<Integer, Integer> seen = new LinkedHashMap<>();
    private int last;

    int count() {
        return boards.size();
    }

    private Board board(In in) {
        Board board = boards.get(in.i32());
        if (board == null) {
            throw new OpException(Err.GONE, "no such board");
        }
        return board;
    }

    private static <T> T known(Map<String, T> all, String name) {
        T found = all.get(name);
        if (found == null) {
            throw new OpException(Err.GONE, "nothing called " + name);
        }
        return found;
    }

    private static boolean has(int what, Enum<?> part) {
        return (what & 1 << part.ordinal()) != 0;
    }

    private static Objective readObjective(In in) {
        return new Objective(in.str(), in.str(), in.bytes(), in.bool(), in.bool(), in.opt(In::bytes));
    }

    private static void write(Out out, Objective o) {
        out.str(o.name());
        out.str(o.criterion());
        out.bytes(o.title());
        out.bool(o.hearts());
        out.bool(o.updates());
        out.opt(o.format(), Out::bytes);
    }

    private static Score readScore(In in) {
        return new Score(in.str(), in.str(), in.i32(), in.bool(), in.opt(In::bytes), in.opt(In::bytes));
    }

    private static void write(Out out, Score s) {
        out.str(s.owner());
        out.str(s.objective());
        out.i32(s.value());
        out.bool(s.open());
        out.opt(s.shown(), Out::bytes);
        out.opt(s.format(), Out::bytes);
    }

    private static Team readTeam(In in) {
        return new Team(in.str(), in.bytes(), in.bytes(), in.bytes(), in.i8(), in.u8(), in.u8(), in.u8(), in.u8());
    }

    private static void write(Out out, Team t) {
        out.str(t.name());
        out.bytes(t.title());
        out.bytes(t.prefix());
        out.bytes(t.suffix());
        out.i8(t.color());
        out.u8(t.options());
        out.u8(t.tags());
        out.u8(t.deaths());
        out.u8(t.collision());
    }

    void run(int op, In in, Out out) {
        switch (op) {
            case 400 -> {
                boards.put(++last, new Board());
                out.i32(last);
                return;
            }
            case 401 -> {
                boards.remove(in.i32());
                return;
            }
            case 421 -> {
                int player = in.i32();
                int board = in.i32();
                if (!boards.containsKey(board)) {
                    throw new OpException(Err.GONE, "no such board");
                }
                seen.put(player, board);
                return;
            }
            default -> { }
        }
        run(op, board(in), in, out);
    }

    private static void run(int op, Board b, In in, Out out) {
        switch (op) {
            case 402 -> out.list(List.copyOf(b.objectives.values()), CoreBoards::write);
            case 403 -> out.opt(b.objectives.get(in.str()), CoreBoards::write);
            case 404 -> {
                Objective fresh = readObjective(in);
                boolean added = b.objectives.putIfAbsent(fresh.name(), fresh) == null;
                if (added) {
                    b.scores.put(fresh.name(), new LinkedHashMap<>());
                }
                out.bool(added);
            }
            case 405 -> {
                Objective wish = readObjective(in);
                int what = in.u8();
                Objective now = known(b.objectives, wish.name());
                b.objectives.put(now.name(), new Objective(now.name(), now.criterion(),
                        has(what, ObjectivePart.TITLE) ? wish.title() : now.title(),
                        has(what, ObjectivePart.HEARTS) ? wish.hearts() : now.hearts(),
                        has(what, ObjectivePart.UPDATES) ? wish.updates() : now.updates(),
                        has(what, ObjectivePart.FORMAT) ? wish.format() : now.format()));
            }
            case 406 -> {
                String name = in.str();
                known(b.objectives, name);
                b.objectives.remove(name);
                b.scores.remove(name);
                Arrays.setAll(b.slots, slot -> b.slots[slot].equals(name) ? "" : b.slots[slot]);
            }
            case 407 -> {
                int slot = in.u8();
                String name = in.str();
                if (!name.isEmpty()) {
                    known(b.objectives, name);
                }
                b.slots[slot] = name;
            }
            case 408 -> out.list(List.of(b.slots), Out::str);
            case 409 -> {
                TreeSet<String> owners = new TreeSet<>();
                b.scores.values().forEach(scores -> owners.addAll(scores.keySet()));
                out.list(List.copyOf(owners), Out::str);
            }
            case 411 -> out.opt(known(b.scores, in.str()).get(in.str()), CoreBoards::write);
            case 423 -> {
                String owner = in.str();
                out.i32(b.objectives.size());
                for (String objective : b.objectives.keySet()) {
                    out.str(objective);
                    out.opt(b.scores.get(objective).get(owner), CoreBoards::write);
                }
            }
            case 412 -> {
                Score wish = readScore(in);
                int what = in.u8();
                Map<String, Score> scores = known(b.scores, wish.objective());
                Score now = scores.getOrDefault(wish.owner(), new Score(wish.owner(), wish.objective(), 0, false, null, null));
                scores.put(wish.owner(), new Score(now.owner(), now.objective(),
                        has(what, ScorePart.VALUE) ? wish.value() : now.value(),
                        has(what, ScorePart.OPEN) ? wish.open() : now.open(),
                        has(what, ScorePart.SHOWN) ? wish.shown() : now.shown(),
                        has(what, ScorePart.FORMAT) ? wish.format() : now.format()));
            }
            case 413 -> {
                String objective = in.str();
                String owner = in.str();
                if (objective.isEmpty()) {
                    b.scores.values().forEach(scores -> scores.remove(owner));
                } else {
                    known(b.scores, objective).remove(owner);
                }
            }
            case 414 -> out.list(List.copyOf(b.teams.keySet()), Out::str);
            case 415 -> out.opt(b.teams.get(in.str()), CoreBoards::write);
            case 416 -> {
                String owner = in.str();
                out.opt(b.teams.keySet().stream().filter(team -> b.members.get(team).contains(owner)).findFirst().orElse(null), Out::str);
            }
            case 422 -> out.list(b.members.getOrDefault(in.str(), List.of()), Out::str);
            case 417 -> {
                String name = in.str();
                byte[] nothing = Texts.toBytes(Component.empty());
                b.members.putIfAbsent(name, List.of());
                out.bool(b.teams.putIfAbsent(name, new Team(name, Texts.toBytes(Component.text(name)), nothing, nothing,
                        (byte) -1, 3, 0, 0, 0)) == null);
            }
            case 418 -> {
                Team wish = readTeam(in);
                int what = in.u8();
                Team now = known(b.teams, wish.name());
                b.teams.put(now.name(), new Team(now.name(),
                        has(what, TeamPart.TITLE) ? wish.title() : now.title(),
                        has(what, TeamPart.PREFIX) ? wish.prefix() : now.prefix(),
                        has(what, TeamPart.SUFFIX) ? wish.suffix() : now.suffix(),
                        has(what, TeamPart.COLOR) ? wish.color() : now.color(),
                        has(what, TeamPart.OPTIONS) ? wish.options() : now.options(),
                        has(what, TeamPart.TAGS) ? wish.tags() : now.tags(),
                        has(what, TeamPart.DEATHS) ? wish.deaths() : now.deaths(),
                        has(what, TeamPart.COLLISION) ? wish.collision() : now.collision()));
            }
            case 419 -> {
                String name = in.str();
                known(b.teams, name);
                b.teams.remove(name);
                b.members.remove(name);
            }
            case 420 -> {
                String name = in.str();
                List<String> add = in.list(In::str);
                List<String> del = in.list(In::str);
                known(b.teams, name);
                int changed = 0;
                for (String team : b.teams.keySet()) {
                    List<String> members = new ArrayList<>(b.members.get(team));
                    boolean own = team.equals(name);
                    if (own) {
                        changed += (int) del.stream().filter(members::remove).count();
                        for (String entry : add) {
                            if (!members.contains(entry)) {
                                members.add(entry);
                                changed++;
                            }
                        }
                    } else {
                        members.removeAll(add);
                    }
                    b.members.put(team, members);
                }
                out.i32(changed);
            }
            default -> throw new OpException(Err.UNSUPPORTED, "op " + op);
        }
    }
}
