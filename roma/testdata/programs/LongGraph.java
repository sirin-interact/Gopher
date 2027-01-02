// Graphs of 50000 node objects whose edges are torn down and rebuilt in
// rounds, then read again by a breadth first search, an iterative Tarjan
// over the strongly connected components, a union find over the node ids
// and a Dijkstra with a PriorityQueue. All order comes from a fixed seed.
import java.util.Arrays;
import java.util.Comparator;
import java.util.PriorityQueue;

public class LongGraph {
    static final int N = 50000;
    static final int ROUNDS = 20;

    // xorshift64 star with a fixed seed, so every run agrees.
    static long rnd;

    static long nextRand() {
        rnd ^= rnd >>> 12;
        rnd ^= rnd << 25;
        rnd ^= rnd >>> 27;
        return rnd * 0x2545F4914F6CDD1DL;
    }

    static int randInt(int bound) {
        return (int) Long.remainderUnsigned(nextRand(), bound);
    }

    static long mix(long z) {
        z = (z ^ (z >>> 30)) * 0xBF58476D1CE4E5B9L;
        z = (z ^ (z >>> 27)) * 0x94D049BB133111EBL;
        return z ^ (z >>> 31);
    }

    static void ii(String label, long value) {
        System.out.println(label + ": " + value);
    }

    // One node with its own edge arrays.
    static class LongGraphNode {
        final int id;
        long info;
        int[] to = new int[4];
        int[] w = new int[4];
        int n;

        LongGraphNode(int id) {
            this.id = id;
        }

        void grow() {
            to = Arrays.copyOf(to, n * 2);
            w = Arrays.copyOf(w, n * 2);
        }

        void add(int target, int weight) {
            if (n == to.length) {
                grow();
            }
            to[n] = target;
            w[n] = weight;
            n++;
            info += target * 31L + weight;
        }

        // Removes the edge at position pos by swapping in the last one, which
        // changes order but not the edge set.
        void removeAt(int pos) {
            int last = --n;
            info -= (long) to[pos] * 31 + w[pos];
            to[pos] = to[last];
            w[pos] = w[last];
            to[last] = 0;
            w[last] = 0;
        }
    }

    static long edgeCount(LongGraphNode[] g) {
        long total = 0;
        for (LongGraphNode node : g) {
            total += node.n;
        }
        return total;
    }

    static long infoSum(LongGraphNode[] g) {
        long sum = 0;
        for (LongGraphNode node : g) {
            sum += node.info;
        }
        return sum;
    }

    // Breadth first search over the node objects. Order of visiting depends
    // on the edge order, so the result also catches a changed edge list.
    static int[] bfsQueue;
    static int[] bfsStamp;
    static int bfsCount;

    static void bfs(LongGraphNode[] g, int root, int stamp) {
        int head = 0;
        int tail = 0;
        bfsQueue[tail++] = root;
        bfsStamp[root] = stamp;
        while (head < tail) {
            int v = bfsQueue[head++];
            LongGraphNode node = g[v];
            for (int i = 0; i < node.n; i++) {
                int u = node.to[i];
                if (bfsStamp[u] != stamp) {
                    bfsStamp[u] = stamp;
                    bfsQueue[tail++] = u;
                }
            }
        }
        bfsCount = tail;
    }

    static void reportBfs(LongGraphNode[] g, int root, int stamp, String label) {
        bfs(g, root, stamp);
        long reach = 0;
        long h = 7;
        for (int pos = 0; pos < bfsCount; pos++) {
            int v = bfsQueue[pos];
            reach++;
            h = mix(h + v * 131L + pos);
        }
        // Recompute reach over the stamp array so both views must agree.
        long stampReach = 0;
        long stampHash = 7;
        for (int i = 0; i < N; i++) {
            if (bfsStamp[i] == stamp) {
                stampReach++;
                stampHash = mix(stampHash + i);
            }
        }
        ii(label + ".reach", reach);
        ii(label + ".orderHash", h);
        ii(label + ".stampReach", stampReach);
        ii(label + ".stampHash", stampHash);
        ii(label + ".agree", reach == stampReach ? 1 : 0);
    }

    // Tarjan over an explicit stack: recursion would run 50000 frames deep.
    static int[] tIdx, tLow, tStk, tComp, tFrameNode, tFrameIter;
    static boolean[] tOnStack;
    static int tStkTop, tCompCount, tOrder;
    static int tLargestComp, tSmallestComp, tSingletons;

    static void tarjan(LongGraphNode[] g) {
        tIdx = new int[N];
        tLow = new int[N];
        tStk = new int[N];
        tComp = new int[N];
        tOnStack = new boolean[N];
        tFrameNode = new int[N];
        tFrameIter = new int[N];
        Arrays.fill(tIdx, -1);
        Arrays.fill(tComp, -1);
        tStkTop = 0;
        tCompCount = 0;
        tOrder = 0;
        for (int root = 0; root < N; root++) {
            if (tIdx[root] != -1) {
                continue;
            }
            int fsp = 0;
            tFrameNode[0] = root;
            tFrameIter[0] = 0;
            while (fsp >= 0) {
                int v = tFrameNode[fsp];
                if (tFrameIter[fsp] == 0) {
                    tIdx[v] = tLow[v] = tOrder++;
                    tStk[tStkTop++] = v;
                    tOnStack[v] = true;
                }
                LongGraphNode node = g[v];
                if (tFrameIter[fsp] < node.n) {
                    int w = node.to[tFrameIter[fsp]];
                    tFrameIter[fsp]++;
                    if (tIdx[w] == -1) {
                        fsp++;
                        tFrameNode[fsp] = w;
                        tFrameIter[fsp] = 0;
                    } else if (tOnStack[w] && tIdx[w] < tLow[v]) {
                        tLow[v] = tIdx[w];
                    }
                } else {
                    if (tLow[v] == tIdx[v]) {
                        int size = 0;
                        int w;
                        do {
                            w = tStk[--tStkTop];
                            tOnStack[w] = false;
                            tComp[w] = tCompCount;
                            size++;
                        } while (w != v);
                        if (size > tLargestComp) {
                            tLargestComp = size;
                        }
                        if (tSmallestComp == 0 || size < tSmallestComp) {
                            tSmallestComp = size;
                        }
                        if (size == 1) {
                            tSingletons++;
                        }
                        tCompCount++;
                    }
                    fsp--;
                    if (fsp >= 0) {
                        int parent = tFrameNode[fsp];
                        if (tLow[v] < tLow[parent]) {
                            tLow[parent] = tLow[v];
                        }
                    }
                }
            }
        }
    }

    static long tarjanHash(LongGraphNode[] g) {
        long h = 3;
        for (int v = 0; v < N; v++) {
            h = mix(h + v * 17L + tComp[v]);
        }
        long sums = 0;
        for (int v = 0; v < N; v++) {
            sums += tComp[v];
        }
        return h * 31 + sums;
    }

    // Union find over the node ids with its own arrays and stamps.
    static int[] dsuParent, dsuSize, dsuComp;

    static int dsuFind(int x) {
        int root = x;
        while (dsuParent[root] != root) {
            root = dsuParent[root];
        }
        while (dsuParent[x] != root) {
            int next = dsuParent[x];
            dsuParent[x] = root;
            x = next;
        }
        return root;
    }

    static long[] dsuRun(LongGraphNode[] g, long seed, int unions) {
        rnd = seed;
        dsuParent = new int[N];
        dsuSize = new int[N];
        dsuComp = new int[N];
        for (int i = 0; i < N; i++) {
            dsuParent[i] = i;
            dsuSize[i] = 1;
        }
        long merged = 0;
        long noops = 0;
        long self = 0;
        long h = 5;
        for (int u = 0; u < unions; u++) {
            int a = randInt(N);
            int b = randInt(N);
            if (a == b) {
                self++;
                continue;
            }
            int ra = dsuFind(a);
            int rb = dsuFind(b);
            if (ra == rb) {
                noops++;
                continue;
            }
            if (dsuSize[ra] < dsuSize[rb]) {
                int t = ra;
                ra = rb;
                rb = t;
            }
            dsuParent[rb] = ra;
            dsuSize[ra] += dsuSize[rb];
            merged++;
            h = mix(h + ra * 31L + rb);
        }
        long comps = 0;
        for (int i = 0; i < N; i++) {
            if (dsuFind(i) == i) {
                comps++;
            }
        }
        // dsuComp holds the representative of every node after full find.
        for (int i = 0; i < N; i++) {
            dsuComp[i] = dsuFind(i);
        }
        long repSum = 0;
        for (int i = 0; i < N; i++) {
            repSum += dsuComp[i];
        }
        long[] out = new long[7];
        out[0] = merged;
        out[1] = noops;
        out[2] = self;
        out[3] = h;
        out[4] = comps;
        out[5] = repSum;
        out[6] = dsuSize[dsuComp[0]];
        return out;
    }

    // Dijkstra on the graph as it stands, with a PriorityQueue.
    static long[] dist;
    static long[] distStamp;
    static int distEpoch;

    static void dijkstra(LongGraphNode[] g, int root) {
        distEpoch++;
        PriorityQueue<long[]> pq = new PriorityQueue<>(1024,
                Comparator.comparingLong(e -> e[0]));
        Arrays.fill(dist, Long.MIN_VALUE);
        dist[root] = 0;
        pq.add(new long[] {0, root});
        while (!pq.isEmpty()) {
            long[] e = pq.poll();
            int v = (int) e[1];
            // Entries pushed before a shorter one are stale; the stamp is
            // already set for v because the entry exists.
            if (e[0] > dist[v]) {
                continue;
            }
            LongGraphNode node = g[v];
            for (int i = 0; i < node.n; i++) {
                int u = node.to[i];
                long nd = e[0] + node.w[i];
                if (distStamp[u] != distEpoch || nd < dist[u]) {
                    dist[u] = nd;
                    distStamp[u] = distEpoch;
                    pq.add(new long[] {nd, u});
                }
            }
        }
    }

    public static void main(String[] args) {
        LongGraphNode[] g = new LongGraphNode[N];
        for (int i = 0; i < N; i++) {
            g[i] = new LongGraphNode(i);
            g[i].info = i * 0x9E3779B97F4A7C15L;
        }
        rnd = 0x2545F4914F6CDD1DL;
        for (int i = 0; i < N; i++) {
            int deg = 1 + randInt(5);
            for (int d = 0; d < deg; d++) {
                int target = (int) ((i * 7919L + randInt(N)) % N);
                g[i].add(target, 1 + randInt(100));
            }
        }
        ii("build.nodes", N);
        ii("build.edges", edgeCount(g));
        ii("build.infoSum", infoSum(g));
        // Make a few back edges so the graph is not one direction only.
        for (int i = 1; i < N; i += 17) {
            g[i].add(i - 1, 1 + (i * 13) % 97);
        }
        ii("build.finalEdges", edgeCount(g));

        bfsQueue = new int[N];
        bfsStamp = new int[N];
        dist = new long[N];
        distStamp = new long[N];

        // Churn the edges and look at the graph after every round.
        long churnEdits = 0;
        for (int round = 1; round <= ROUNDS; round++) {
            int edits = 40 + round * 10;
            for (int e = 0; e < edits; e++) {
                int node = randInt(N);
                LongGraphNode gn = g[node];
                if (gn.n > 0) {
                    gn.removeAt(randInt(gn.n));
                    churnEdits++;
                }
                int target = (int) ((node * 6151L + round * 977L + randInt(N)) % N);
                gn.add(target, 1 + randInt(100));
                churnEdits++;
            }
            if (round % 5 == 0) {
                reportBfs(g, round % N, round, "round" + round);
                ii("round" + round + ".edges", edgeCount(g));
                ii("round" + round + ".infoSum", infoSum(g));
                ii("round" + round + ".edits", churnEdits);
            }
        }

        // Strongly connected components with the iterative Tarjan.
        tLargestComp = 0;
        tSmallestComp = 0;
        tSingletons = 0;
        tarjan(g);
        ii("scc.components", tCompCount);
        ii("scc.hash", tarjanHash(g));
        ii("scc.largest", tLargestComp);
        ii("scc.smallest", tSmallestComp);
        ii("scc.singletons", tSingletons);
        // The root of a big cycle must reach itself in the search too.
        reportBfs(g, 0, 1000, "sccBfs");
        reportBfs(g, N - 1, 1001, "sccBfsEnd");

        // Union find in three runs, one of them degenerate.
        long[] r1 = dsuRun(g, 0xDEADBEEFL, 200_000);
        ii("dsu.merged", r1[0]);
        ii("dsu.noops", r1[1]);
        ii("dsu.selfUnions", r1[2]);
        ii("dsu.runHash", r1[3]);
        ii("dsu.components", r1[4]);
        ii("dsu.repSum", r1[5]);
        ii("dsu.sizeOfFirst", r1[6]);
        long[] r2 = dsuRun(g, 1L, 0);
        ii("dsuEmpty.components", r2[4]);
        ii("dsuEmpty.repSum", r2[5]);
        long[] r3 = dsuRun(g, 7L, 5 * N);
        ii("dsuAll.components", r3[4]);
        ii("dsuAll.repSum", r3[5]);

        // Dijkstra from five roots on the churned graph.
        for (int k = 0; k < 5; k++) {
            int root = k * 9176 + 3;
            if (root >= N) {
                root -= N;
            }
            dijkstra(g, root);
            long reached = 0;
            long unreachable = 0;
            long sum = 0;
            long h = 9;
            long maxDist = Long.MIN_VALUE;
            for (int v = 0; v < N; v++) {
                if (distStamp[v] == distEpoch) {
                    reached++;
                    sum += dist[v];
                    h = mix(h + v * 37L + dist[v]);
                    if (dist[v] > maxDist) {
                        maxDist = dist[v];
                    }
                } else {
                    unreachable++;
                }
            }
            ii("dijkstra.root" + k, root);
            ii("dijkstra.reached" + k, reached);
            ii("dijkstra.unreachable" + k, unreachable);
            ii("dijkstra.sum" + k, sum);
            ii("dijkstra.hash" + k, h);
            ii("dijkstra.maxDist" + k, maxDist);
            ii("dijkstra.selfDist" + k, dist[root]);
        }
        ii("dijkstra.edgesFinal", edgeCount(g));
    }
}