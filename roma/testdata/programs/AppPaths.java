import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Locale;
import java.util.PriorityQueue;

public class AppPaths {

    static final int WALL = -1;

    static String f(String fmt, Object... args) {
        return String.format(Locale.ROOT, fmt, args);
    }

    static long mix(long x, long y, long seed) {
        long z = x * 0x9E3779B97F4A7C15L + y * 0xC2B2AE3D27D4EB4FL + seed * 0x165667B19E3779B9L;
        z = (z ^ (z >>> 30)) * 0xBF58476D1CE4E5B9L;
        z = (z ^ (z >>> 27)) * 0x94D049BB133111EBL;
        return z ^ (z >>> 31);
    }

    static final class AppPathsGrid {
        final int w;
        final int h;
        final int[] cost;

        AppPathsGrid(int w, int h, int wallMod, long seed) {
            this.w = w;
            this.h = h;
            cost = new int[w * h];
            for (int i = 0; i < cost.length; i++) {
                int x = i % w;
                int y = i / w;
                long v = mix(x, y, seed);
                long c = 1 + (v >>> 3) % 7;
                if (wallMod > 0 && v % wallMod == 0) {
                    c = WALL;
                }
                cost[i] = (int) c;
            }
        }

        boolean open(int x, int y) {
            return x >= 0 && y >= 0 && x < w && y < h && cost[y * w + x] != WALL;
        }

        int at(int x, int y) {
            return cost[y * w + x];
        }
    }

    static final class AppPathsResult {
        final long[] dist;
        final int[] parent;
        final boolean reached;

        AppPathsResult(long[] dist, int[] parent, boolean reached) {
            this.dist = dist;
            this.parent = parent;
            this.reached = reached;
        }
    }

    // A* with weight 0 is Dijkstra. The heuristic is a Manhattan distance,
    // which never overestimates because every step costs at least one.
    static AppPathsResult search(AppPathsGrid g, int sx, int sy, int tx, int ty, boolean astar) {
        int n = g.w * g.h;
        long[] dist = new long[n];
        int[] parent = new int[n];
        Arrays.fill(dist, Long.MAX_VALUE / 4);
        Arrays.fill(parent, -1);
        int si = sy * g.w + sx;
        int ti = ty * g.w + tx;
        if (!g.open(sx, sy) || !g.open(tx, ty)) {
            return new AppPathsResult(dist, parent, false);
        }
        PriorityQueue<long[]> q = new PriorityQueue<>((a, b) -> {
            if (a[0] != b[0]) {
                return Long.compare(a[0], b[0]);
            }
            return Long.compare(a[1], b[1]);
        });
        long counter = 0;
        dist[si] = 0;
        q.add(new long[] { 0, counter++, si });
        while (!q.isEmpty()) {
            long[] top = q.poll();
            int node = (int) top[2];
            if (top[0] > dist[node]) {
                continue;
            }
            if (node == ti) {
                return new AppPathsResult(dist, parent, true);
            }
            int x = node % g.w;
            int y = node / g.w;
            for (int d = 0; d < 4; d++) {
                int nx = x + (d == 0 ? 1 : d == 1 ? -1 : 0);
                int ny = y + (d == 2 ? 1 : d == 3 ? -1 : 0);
                if (!g.open(nx, ny)) {
                    continue;
                }
                int ni = ny * g.w + nx;
                long nd = dist[node] + g.at(nx, ny);
                if (nd < dist[ni]) {
                    dist[ni] = nd;
                    parent[ni] = node;
                    long est = 0;
                    if (astar) {
                        est = (long) StrictMath.abs(nx - tx) + StrictMath.abs(ny - ty);
                    }
                    q.add(new long[] { nd + est, counter++, ni });
                }
            }
        }
        return new AppPathsResult(dist, parent, false);
    }

    // Returns {steps, cost, checksum} of the path to ti, or {0,0,0} when unreached.
    static long[] pathInfo(AppPathsGrid g, AppPathsResult r, int ti) {
        if (!r.reached) {
            return new long[] { 0, 0, 0 };
        }
        List<int[]> path = new ArrayList<>();
        int node = ti;
        while (node != -1) {
            path.add(new int[] { node % g.w, node / g.w, g.at(node % g.w, node / g.w) });
            node = r.parent[node];
        }
        long steps = path.size() - 1;
        long cost = 0;
        long fnv = 0xCBF29CE484222325L;
        for (int i = path.size() - 1; i >= 0; i--) {
            int[] c = path.get(i);
            cost += c[2];
            fnv = (fnv ^ (c[0] & 0xFFL)) * 0x100000001B3L;
            fnv = (fnv ^ (c[1] & 0xFFL)) * 0x100000001B3L;
        }
        return new long[] { steps, cost, fnv };
    }

    static final class AppPathsFlood {
        final int w;
        final int h;
        final boolean[] open;
        final int[] region;
        int count;

        AppPathsFlood(boolean[] open, int w, int h) {
            this.open = open;
            this.w = w;
            this.h = h;
            region = new int[w * h];
            Arrays.fill(region, -1);
        }

        // Fills the open region containing (sx, sy) with a new id.
        int fill(int sx, int sy) {
            if (!open[sy * w + sx] || region[sy * w + sx] != -1) {
                return -1;
            }
            int id = count++;
            int[] stack = new int[w * h];
            int sp = 0;
            stack[sp++] = sy * w + sx;
            region[sy * w + sx] = id;
            while (sp > 0) {
                int node = stack[--sp];
                int x = node % w;
                int y = node / w;
                for (int d = 0; d < 4; d++) {
                    int nx = x + (d == 0 ? 1 : d == 1 ? -1 : 0);
                    int ny = y + (d == 2 ? 1 : d == 3 ? -1 : 0);
                    if (nx < 0 || ny < 0 || nx >= w || ny >= h) {
                        continue;
                    }
                    int ni = ny * w + nx;
                    if (open[ni] && region[ni] == -1) {
                        region[ni] = id;
                        stack[sp++] = ni;
                    }
                }
            }
            return id;
        }

        long regionChecksum(int id) {
            long fnv = 0xCBF29CE484222325L;
            long size = 0;
            for (int i = 0; i < region.length; i++) {
                if (region[i] == id) {
                    size++;
                    fnv = (fnv ^ (i & 0xFFL)) * 0x100000001B3L;
                    fnv = (fnv ^ ((i >>> 8) & 0xFFL)) * 0x100000001B3L;
                }
            }
            return size * 0x100000001B3L + fnv + size;
        }
    }

    static final class AppPathsDs {
        final int[] parent;
        final byte[] rank;
        int components;

        AppPathsDs(int n) {
            parent = new int[n];
            rank = new byte[n];
            for (int i = 0; i < n; i++) {
                parent[i] = i;
            }
            components = n;
        }

        int find(int x) {
            int r = x;
            while (parent[r] != r) {
                r = parent[r];
            }
            while (parent[x] != r) {
                int next = parent[x];
                parent[x] = r;
                x = next;
            }
            return r;
        }

        boolean union(int a, int b) {
            int ra = find(a);
            int rb = find(b);
            if (ra == rb) {
                return false;
            }
            if (rank[ra] < rank[rb]) {
                int t = ra;
                ra = rb;
                rb = t;
            }
            parent[rb] = ra;
            if (rank[ra] == rank[rb]) {
                rank[ra]++;
            }
            components--;
            return true;
        }
    }

    static void printSearch(String label, AppPathsGrid g, int sx, int sy, int tx, int ty) {
        AppPathsResult dr = search(g, sx, sy, tx, ty, false);
        AppPathsResult ar = search(g, sx, sy, tx, ty, true);
        long[] dp = pathInfo(g, dr, ty * g.w + tx);
        long[] ap = pathInfo(g, ar, ty * g.w + tx);
        System.out.println(label + ".reached: " + dr.reached);
        System.out.println(label + ".dijkstra: " + dp[0] + " " + dp[1] + " " + dp[2]);
        System.out.println(label + ".astar: " + ap[0] + " " + ap[1] + " " + ap[2]);
        System.out.println(label + ".sameCost: " + (dr.reached == ar.reached && dp[1] == ap[1]));
    }

    static void printFlood(String label, AppPathsGrid g, long seed) {
        boolean[] open = new boolean[g.w * g.h];
        for (int i = 0; i < open.length; i++) {
            open[i] = g.cost[i] != WALL;
        }
        AppPathsFlood flood = new AppPathsFlood(open, g.w, g.h);
        long sizeSum = 0;
        long hashSum = 0;
        for (int i = 0; i < open.length; i++) {
            int id = flood.fill(i % g.w, i / g.w);
            if (id >= 0) {
                sizeSum += flood.regionChecksum(id) & 0xFFFF;
                hashSum = (hashSum * 31 + (flood.regionChecksum(id) >>> 17)) & 0x7FFFFFFF;
            }
        }
        int openCells = 0;
        for (int i = 0; i < open.length; i++) {
            if (open[i]) {
                openCells++;
            }
        }
        System.out.println(label + ".regions: " + flood.count);
        System.out.println(label + ".openCells: " + openCells);
        System.out.println(label + ".labelled: " + (sizeSum >= 0 ? sizeSum : -sizeSum));
        System.out.println(label + ".regionHash: " + hashSum);
        System.out.println(label + ".seed: " + seed);
    }

    public static void main(String[] args) {
        int[][] shapes = { { 1, 1 }, { 2, 3 }, { 5, 5 }, { 13, 7 }, { 31, 23 } };
        int[] wallMods = { 1, 3, 4, 9 };
        for (int[] shape : shapes) {
            for (int wm : wallMods) {
                AppPathsGrid g = new AppPathsGrid(shape[0], shape[1], wm, 7L + wm);
                String label = f("grid.%dx%d.w%d", shape[0], shape[1], wm);
                printSearch(label, g, 0, 0, shape[0] - 1, shape[1] - 1);
            }
        }

        // A fully walled grid: the start itself is a wall, so nothing is reached.
        AppPathsGrid solid = new AppPathsGrid(9, 9, 1, 3);
        printSearch("solid", solid, 4, 4, 8, 8);

        // A walled target: Dijkstra and A* must both give up.
        AppPathsGrid wallTarget = new AppPathsGrid(9, 9, 2, 11);
        int tx = 8;
        int ty = 8;
        wallTarget.cost[ty * wallTarget.w + tx] = WALL;
        printSearch("wallTarget", wallTarget, 0, 0, tx, ty);

        // The start is the target: a path of one cell and zero cost.
        AppPathsGrid flat = new AppPathsGrid(6, 6, 0, 5);
        printSearch("sameCell", flat, 2, 2, 2, 2);

        // Every cell open, so the shortest path is forced and its cost is exact.
        AppPathsGrid uniform = new AppPathsGrid(40, 40, 0, 1);
        for (int i = 0; i < uniform.cost.length; i++) {
            uniform.cost[i] = 7;
        }
        printSearch("uniform", uniform, 0, 0, 39, 39);
        printSearch("uniformMid", uniform, 39, 0, 0, 39);

        // Weights at the top of the int range: the running sum needs a long.
        AppPathsGrid heavy = new AppPathsGrid(3, 3, 0, 2);
        Arrays.fill(heavy.cost, Integer.MAX_VALUE);
        printSearch("maxWeight", heavy, 0, 0, 2, 2);
        AppPathsResult heavyRes = search(heavy, 0, 0, 2, 2, false);
        System.out.println("maxWeight.distAtTarget: " + heavyRes.dist[2 * heavy.w + 2]);

        // Determinism: two runs of the same search must give the same checksums.
        AppPathsGrid det = new AppPathsGrid(23, 17, 3, 42);
        AppPathsResult d1 = search(det, 0, 0, 22, 16, true);
        AppPathsResult d2 = search(det, 0, 0, 22, 16, true);
        long[] c1 = pathInfo(det, d1, 16 * det.w + 22);
        long[] c2 = pathInfo(det, d2, 16 * det.w + 22);
        System.out.println("determinism.stable: " + (c1[2] == c2[2] && c1[1] == c2[1]));

        // Many start and end pairs on one grid.
        AppPathsGrid pairs = new AppPathsGrid(21, 15, 3, 99);
        for (int k = 0; k < 6; k++) {
            int sx = (int) ((mix(k, 1, 5) >>> 1) % pairs.w);
            int sy = (int) ((mix(k, 2, 5) >>> 1) % pairs.h);
            int ex = (int) ((mix(k, 3, 5) >>> 1) % pairs.w);
            int ey = (int) ((mix(k, 4, 5) >>> 1) % pairs.h);
            printSearch(f("pairs.k%d.%d.%d", k, sx, sy), pairs, sx, sy, ex, ey);
        }

        for (int seed = 1; seed <= 3; seed++) {
            AppPathsGrid fg = new AppPathsGrid(19, 13, seed == 2 ? 5 : 4, seed * 31L);
            printFlood(f("flood.%d.%dx%d", seed, fg.w, fg.h), fg, seed * 31L);
        }

        // Union-find on plain elements, then on grid cells, cross-checked
        // against the flood fill result.
        AppPathsDs ds = new AppPathsDs(120);
        for (int k = 0; k < 300; k++) {
            int a = (int) ((mix(k, 7, 17) >>> 1) % 120);
            int b = (int) ((mix(k, 13, 17) >>> 1) % 120);
            ds.union(a, b);
        }
        long rootHash = 0;
        long largest = 0;
        int[] sizes = new int[120];
        for (int i = 0; i < 120; i++) {
            sizes[ds.find(i)]++;
        }
        for (int i = 0; i < 120; i++) {
            if (sizes[i] > 0) {
                rootHash = (rootHash * 131 + sizes[i] * 31 + i) & 0x7FFFFFFF;
                if (sizes[i] > largest) {
                    largest = sizes[i];
                }
            }
        }
        System.out.println("uf.components: " + ds.components);
        System.out.println("uf.largest: " + largest);
        System.out.println("uf.rootHash: " + rootHash);
        System.out.println("uf.selfUnion: " + ds.union(5, 5));
        System.out.println("uf.findStable: " + (ds.find(0) == ds.find(ds.find(0))));

        AppPathsGrid gcs = new AppPathsGrid(17, 11, 3, 55);
        AppPathsDs gds = new AppPathsDs(gcs.w * gcs.h);
        boolean[] open = new boolean[gcs.w * gcs.h];
        for (int i = 0; i < open.length; i++) {
            open[i] = gcs.cost[i] != WALL;
        }
        for (int y = 0; y < gcs.h; y++) {
            for (int x = 0; x < gcs.w; x++) {
                int i = y * gcs.w + x;
                if (x + 1 < gcs.w && open[i] && open[i + 1]) {
                    gds.union(i, i + 1);
                }
                if (y + 1 < gcs.h && open[i] && open[i + gcs.w]) {
                    gds.union(i, i + gcs.w);
                }
            }
        }
        AppPathsFlood xf = new AppPathsFlood(open, gcs.w, gcs.h);
        int floodRegions = 0;
        int openCells = 0;
        for (int i = 0; i < open.length; i++) {
            if (!open[i]) {
                continue;
            }
            openCells++;
            if (xf.region[i] == -1) {
                xf.fill(i % gcs.w, i / gcs.w);
                floodRegions++;
            }
        }
        System.out.println("uf.grid.components: " + gds.components);
        System.out.println("flood.grid.regions: " + floodRegions);
        System.out.println("flood.grid.open: " + openCells);
        System.out.println("cross.match: " + (gds.components == floodRegions));

        // Formatting corners: negative zero and NaN must print like the JDK does.
        double zero = 0.0 * -1.0;
        double nan = 0.0 / 0.0;
        System.out.println("formats.negZero: " + f("%.3f", zero));
        System.out.println("formats.nan: " + f("%.3f", nan));
        System.out.println("formats.round: " + f("%.2f", -0.004));
        System.out.println("formats.bigSum: " + f("%d", 40L * 40 * 7));
        System.out.println("formats.locale: " + f("%,.1f", 1234567.891));

        int totalSteps = 0;
        long totalCost = 0;
        AppPathsGrid all = new AppPathsGrid(16, 12, 3, 123);
        for (int y = 0; y < all.h; y++) {
            for (int x = 0; x < all.w; x++) {
                if (all.cost[y * all.w + x] == WALL) {
                    continue;
                }
                for (int k = 0; k < 4; k++) {
                    int ex = (int) ((mix(x, y * 4 + k, 8) >>> 1) % all.w);
                    int ey = (int) ((mix(x * 4 + k, y, 8) >>> 1) % all.h);
                    AppPathsResult r = search(all, x, y, ex, ey, true);
                    long[] info = pathInfo(all, r, ey * all.w + ex);
                    if (r.reached) {
                        totalSteps += info[0];
                        totalCost += info[1];
                    }
                }
            }
        }
        System.out.println("summary.pairs: " + (all.w * all.h * 4));
        System.out.println("summary.steps: " + totalSteps);
        System.out.println("summary.cost: " + totalCost);
        System.out.println("summary.done: 1");
    }
}