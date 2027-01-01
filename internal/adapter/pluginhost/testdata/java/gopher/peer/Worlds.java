package gopher.peer;

import gopher.link.SharedSection;
import gopher.link.SharedWorlds;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.SplittableRandom;
import java.util.concurrent.atomic.AtomicReference;

/** Reads worlds with the classes of the plugin host itself. */
final class Worlds {
    private static final int VOLUME = 4096;
    /** Where the test only ever writes numbers that leave the same rest as their place. */
    private static final int WILD = 2048;
    private static final int WILD_END = 4080;
    private static final int REST = 13;
    private static final int BIOME_REST = 5;
    private static final int FIRST = 5;
    private static final int SECOND = 4090;
    private static final int COUNTED = 30000;
    private static SharedWorlds worlds;

    private Worlds() {}

    static synchronized SharedWorlds worlds() throws IOException {
        if (worlds == null) {
            worlds = SharedWorlds.map(System.getenv("GOPHER_WORLDS"));
        }
        return worlds;
    }

    static Object run(String[] a) throws Exception {
        return switch (a[1]) {
            case "section" -> section(number(a, 2), number(a, 3), number(a, 4), number(a, 5));
            case "has" -> worlds().has(number(a, 2), number(a, 3), number(a, 4));
            case "watch" -> watch(number(a, 2), number(a, 3), number(a, 4), number(a, 5), number(a, 6));
            case "visit" -> visit(number(a, 2), number(a, 3));
            case "time" -> time(a[2], number(a, 3), number(a, 4), number(a, 5), number(a, 6), number(a, 7));
            case "write" -> write();
            case "dumped" -> dumped();
            default -> throw new IllegalArgumentException(a[1]);
        };
    }

    /** Whether the system would write the memory of the worlds into a core dump of this process. Only Linux says so. */
    private static String dumped() throws IOException {
        worlds();
        boolean inside = false;
        for (String line : Files.readAllLines(Path.of("/proc/self/smaps"))) {
            if (line.contains("gopher-worlds")) {
                inside = true;
            } else if (inside && line.startsWith("VmFlags:")) {
                return List.of(line.split(" ")).contains("dd") ? "no" : "yes";
            }
        }
        return "not mapped";
    }

    private static int number(String[] a, int i) {
        return Integer.parseInt(a[i]);
    }

    private static long hash(long hash, int value) {
        return (hash ^ value) * 0x100000001B3L;
    }

    /** Everything that can be asked about a section, as numbers that the test can make, too. */
    private static String section(int world, int x, int y, int z) throws IOException {
        SharedSection section = worlds().section(world, x, y, z);
        char[] states = section.states();
        char[] biomes = section.biomes();
        byte[] light = section.light();
        if (states == null || biomes == null || light == null) {
            return states == null && biomes == null && light == null && section.state(0) < 0 && section.biome(0) < 0 && section.light(0) < 0
                    ? "unknown" : "some of it is unknown";
        }
        long all = 0;
        long single = 0;
        for (int i = 0; i < VOLUME; i++) {
            all = hash(all, states[states.length == 1 ? 0 : i]);
            all = hash(all, biomes[switch (biomes.length) {
                case 1 -> 0;
                case VOLUME -> i;
                default -> i >> 10 << 4 | (i >> 6 & 3) << 2 | i >> 2 & 3;
            }]);
            all = hash(all, light[light.length == 1 ? 0 : i] & 0xFF);
            single = hash(hash(hash(single, section.state(i)), section.biome(i)), section.light(i));
        }
        return all == single ? states.length + " " + biomes.length + " " + light.length + " " + Long.toHexString(all) : "single blocks differ";
    }

    private interface Check {
        /** Null when all is well, or what is wrong. */
        String look(SplittableRandom dice) throws IOException;
    }

    private static String many(int threads, int millis, Check check) throws InterruptedException {
        AtomicReference<String> wrong = new AtomicReference<>();
        long end = System.nanoTime() + millis * 1_000_000L;
        long[] looks = new long[threads];
        List<Thread> all = new ArrayList<>();
        for (int n = 0; n < threads; n++) {
            int number = n;
            all.add(Thread.ofPlatform().daemon().start(() -> {
                SplittableRandom dice = new SplittableRandom(number);
                try {
                    while (wrong.get() == null && System.nanoTime() < end) {
                        String problem = check.look(dice);
                        if (problem != null) {
                            wrong.compareAndSet(null, problem);
                        }
                        looks[number]++;
                    }
                } catch (IOException | RuntimeException e) {
                    wrong.compareAndSet(null, e.toString());
                }
            }));
        }
        long sum = 0;
        for (int n = 0; n < threads; n++) {
            all.get(n).join();
            sum += looks[n];
        }
        return wrong.get() != null ? wrong.get() : "ok " + sum;
    }

    /** Looks at one section to which the test writes all the time, by rules that every moment of it obeys. */
    private static String watch(int x, int y, int z, int threads, int millis) throws Exception {
        SharedWorlds worlds = worlds();
        ThreadLocal<SharedSection> mine = ThreadLocal.withInitial(() -> worlds.section(0, x, y, z));
        return many(threads, millis, dice -> {
            SharedSection section = mine.get();
            switch (dice.nextInt(4)) {
                case 0 -> {
                    char[] states = section.states();
                    return states == null ? null : states(states);
                }
                case 1 -> {
                    char[] biomes = section.biomes();
                    if (biomes != null) {
                        for (char biome : biomes) {
                            if (biome % REST != BIOME_REST) {
                                return "a biome is " + (int) biome;
                            }
                        }
                    }
                }
                case 2 -> {
                    byte[] light = section.light();
                    if (light != null) {
                        for (byte level : light) {
                            if (level != light[0]) {
                                return "the light is " + light[0] + " and " + level;
                            }
                        }
                    }
                }
                default -> {
                    for (int n = 0; n < 200; n++) {
                        int cell = dice.nextInt(WILD, WILD_END);
                        int state = section.state(cell);
                        if (state != SharedSection.UNKNOWN && state % REST != cell % REST) {
                            return "block " + cell + " is " + state;
                        }
                        int biome = section.biome(cell);
                        if (biome != SharedSection.UNKNOWN && biome % REST != BIOME_REST) {
                            return "a single biome is " + biome;
                        }
                    }
                }
            }
            return null;
        });
    }

    private static String states(char[] states) {
        if (states.length != VOLUME) {
            return "the section has " + states.length + " blocks";
        }
        String wrong = pattern(states, 16, WILD);
        if (wrong != null) {
            return wrong;
        }
        for (int i = WILD; i < WILD_END; i++) {
            if (states[i] % REST != i % REST) {
                return "copied block " + i + " is " + (int) states[i];
            }
        }
        int ahead = Math.floorMod(states[FIRST] - states[SECOND], COUNTED);
        return ahead > 1 ? "the second of two writes was seen before the first: " + (int) states[FIRST] + " " + (int) states[SECOND] : null;
    }

    /** The blocks count up from the first one and begin again after some. */
    private static String pattern(char[] states, int from, int to) {
        int repeat = 1;
        while (from + repeat < to && states[from + repeat] != states[from]) {
            repeat++;
        }
        for (int i = from; i < to; i++) {
            if (states[i] != states[from] + (i - from) % repeat) {
                return "block " + i + " is " + (int) states[i] + " and the first " + (int) states[from] + ", with " + repeat + " kinds";
            }
        }
        return null;
    }

    /** Looks at chunks that come and go. Each is full of its own number. */
    private static String visit(int threads, int millis) throws Exception {
        SharedWorlds worlds = worlds();
        long[] found = new long[2];
        String answer = many(threads, millis, dice -> {
            int i = dice.nextInt(40);
            SharedSection section = worlds.section(0, i % 5 * 16, 0, i / 5 * 16);
            char[] states = section.states();
            int single = section.state(0);
            char[] biomes = section.biomes();
            synchronized (found) {
                found[states == null ? 0 : 1]++;
            }
            if (states != null && states[0] != i || single != SharedSection.UNKNOWN && single != i || biomes != null && biomes[0] != i) {
                return "chunk " + i + " has the blocks of another";
            }
            return states == null || states.length == 1 ? null : pattern(states, 0, VOLUME);
        });
        return answer + " " + found[0] + " " + found[1];
    }

    private static Object time(String what, int count, int world, int x, int y, int z) throws IOException {
        SharedWorlds worlds = worlds();
        SharedSection section = worlds.section(world, x, y, z);
        long best = Long.MAX_VALUE;
        long sum = 0;
        for (int round = 0; round < 7; round++) {
            long start = System.nanoTime();
            for (int i = 0; i < count; i++) {
                sum += switch (what) {
                    case "state" -> section.state(i * 37 & VOLUME - 1);
                    case "light" -> section.light(i * 37 & VOLUME - 1);
                    case "biome" -> section.biome(i * 37 & VOLUME - 1);
                    case "states" -> section.states().length;
                    case "find" -> worlds.has(world, x, z) ? 1 : 0;
                    default -> throw new IllegalArgumentException(what);
                };
            }
            best = Math.min(best, System.nanoTime() - start);
        }
        return sum == 42 ? "" : (double) best / count;
    }

    /** Tries to get at the memory in every way that a plugin has without leaving Java. */
    private static String write() throws IOException {
        String file = System.getenv("GOPHER_WORLDS");
        worlds();
        try {
            SharedWorlds.map(file);
            return "the file is still open";
        } catch (IOException e) {
            return "closed";
        }
    }
}
