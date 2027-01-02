// A small world of chunks with entities, block updates, random ticks, A*
// pathfinding and events, run for several hundred ticks from a seeded
// random generator the program carries itself. Every fifty ticks the world
// is checksummed again, so a lost entity or a changed block shows up.
import java.util.PriorityQueue;

public class LongSim {
    static final int CH = 16;
    static final int CX = 12;
    static final int CY = 8;
    static final int W = CX * CH;
    static final int H = CY * CH;
    static final int TICKS = 300;
    static final int MAX_ENT = 2000;
    static final int STEP_MAX = 4;
    static final int EXPAND_LIMIT = 3000;

    // xorshift64 star with a fixed seed, so every run and machine agrees.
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

    // One chunk of 16 by 16 columns, each with a block height.
    static class LongSimChunk {
        final int cx;
        final int cz;
        final int[] height = new int[CH * CH];
        long mined;

        LongSimChunk(int cx, int cz) {
            this.cx = cx;
            this.cz = cz;
        }

        int get(int x, int z) {
            return height[(z & 15) * CH + (x & 15)];
        }

        void set(int x, int z, int value) {
            height[(z & 15) * CH + (x & 15)] = value;
        }
    }

    static LongSimChunk[] chunks;

    static int heightAt(int x, int z) {
        return chunks[(z >> 4) * CX + (x >> 4)].get(x, z);
    }

    static boolean inBounds(int x, int z) {
        return x >= 0 && x < W && z >= 0 && z < H;
    }

    static boolean canStep(int fx, int fz, int tx, int tz) {
        if (!inBounds(tx, tz)) {
            return false;
        }
        return Math.abs(heightAt(tx, tz) - heightAt(fx, fz)) <= STEP_MAX;
    }

    // Entities live in parallel arrays; the free list keeps positions
    // stable, so the pool order is a deterministic iteration order.
    static int[] entId = new int[MAX_ENT];
    static int[] entX = new int[MAX_ENT];
    static int[] entZ = new int[MAX_ENT];
    static int[] entKind = new int[MAX_ENT];
    static int[] entHp = new int[MAX_ENT];
    static boolean[] entAlive = new boolean[MAX_ENT];
    static int[] freeList = new int[MAX_ENT];
    static int freeTop;
    static int aliveCount;
    static long nextEntityId;

    // Event types of the queue; spawns and despawns are deferred one tick,
    // the rest are counted and hashed where they are recorded.
    static final int EV_SPAWN = 1;
    static final int EV_DESPAWN = 2;
    static final int EV_MINE = 3;
    static final int EV_MOVE = 4;
    static final int EV_BLOCK = 5;
    static final int QCAP = 4096;
    static int[] qType = new int[QCAP];
    static int[] qEnt = new int[QCAP];
    static int[] qP1 = new int[QCAP];
    static int[] qP2 = new int[QCAP];
    static int qHead, qCount;

    static long evEventHash;
    static long evSpawns, evDespawns, evMines, evMoves, evBlocks;

    static void record(int type, int ent, int p1, int p2) {
        evEventHash = evEventHash * 31 + mix(type * 1000003L + ent * 31L + p1 * 7L + p2);
        switch (type) {
            case EV_SPAWN:
                evSpawns++;
                break;
            case EV_DESPAWN:
                evDespawns++;
                break;
            case EV_MINE:
                evMines++;
                break;
            case EV_MOVE:
                evMoves++;
                break;
            default:
                evBlocks++;
                break;
        }
        if (type == EV_SPAWN || type == EV_DESPAWN) {
            enqueue(type, ent, p1, p2);
        }
    }

    static void enqueue(int type, int ent, int p1, int p2) {
        int tail = (qHead + qCount) % QCAP;
        if (qCount == QCAP) {
            // The oldest deferred event makes room; it must not be lost
            // silently, so it is applied as if processed a tick ago.
            applyEvent(qHead);
            qHead = (qHead + 1) % QCAP;
        }
        qType[tail] = type;
        qEnt[tail] = ent;
        qP1[tail] = p1;
        qP2[tail] = p2;
        qCount++;
    }

    static void applyEvent(int slot) {
        int type = qType[slot];
        if (type == EV_SPAWN) {
            spawnAt(qP1[slot], qP2[slot], qEnt[slot] & 3);
        } else if (type == EV_DESPAWN) {
            despawn(qEnt[slot]);
        }
    }

    static void drainQueue() {
        while (qCount > 0) {
            applyEvent(qHead);
            qHead = (qHead + 1) % QCAP;
            qCount--;
        }
    }

    static int spawnAt(int x, int z, int kind) {
        if (freeTop == 0 || aliveCount >= MAX_ENT) {
            return -1;
        }
        int slot = freeList[--freeTop];
        entAlive[slot] = true;
        entId[slot] = (int) (nextEntityId++ & 0x7FFFFFFF);
        entX[slot] = x;
        entZ[slot] = z;
        entKind[slot] = kind;
        entHp[slot] = 40 + randInt(60);
        aliveCount++;
        return slot;
    }

    static void despawn(int slot) {
        if (!entAlive[slot]) {
            return;
        }
        entAlive[slot] = false;
        aliveCount--;
        freeList[freeTop++] = slot;
    }

    // A* over the height field: four directions, cost one per step plus the
    // height change, cells with a change over STEP_MAX are walls.
    static int[] asG = new int[W * H];
    static int[] asParent = new int[W * H];
    static boolean[] asClosed = new boolean[W * H];
    static long asExpansions, asPathCells, asPathHash;
    static long asFound;
    static boolean[] asTouched;
    static int[] asTouchedList = new int[W * H];
    static int asTouchedCount;

    static int cellHash(int x, int z) {
        return x * H + z;
    }

    static boolean aStar(int sx, int sz, int tx, int tz) {
        PriorityQueue<long[]> open = new PriorityQueue<>(256,
                (a, b) -> Long.compare(a[0], b[0]));
        asTouchedCount = 0;
        asExpansions = 0;
        int start = cellHash(sx, sz);
        int goal = cellHash(tx, tz);
        asG[start] = 0;
        asParent[start] = -1;
        open.add(new long[] {Math.abs(tx - sx) + Math.abs(tz - sz), start});
        while (!open.isEmpty()) {
            long[] e = open.poll();
            int cell = (int) e[1];
            if (asClosed[cell]) {
                continue;
            }
            asClosed[cell] = true;
            asTouched[asTouchedList[asTouchedCount++] = cell] = true;
            asExpansions++;
            if (cell == goal) {
                asFound = 1;
                return true;
            }
            if (asExpansions > EXPAND_LIMIT) {
                return false;
            }
            int cx = cell / H;
            int cz = cell % H;
            long g = asG[cell];
            int[] dxs = {1, -1, 0, 0};
            int[] dzs = {0, 0, 1, -1};
            for (int d = 0; d < 4; d++) {
                int nx = cx + dxs[d];
                int nz = cz + dzs[d];
                if (!inBounds(nx, nz)) {
                    continue;
                }
                int dh = heightAt(nx, nz) - heightAt(cx, cz);
                if (dh < 0) {
                    dh = -dh;
                }
                if (dh > STEP_MAX) {
                    continue;
                }
                int ncell = cellHash(nx, nz);
                long ng = g + 1 + dh;
                if (asClosed[ncell]) {
                    continue;
                }
                if (!asTouched[ncell] || ng < asG[ncell]) {
                    asTouched[ncell] = true;
                    asG[ncell] = (int) ng;
                    asParent[ncell] = cell;
                    open.add(new long[] {ng + Math.abs(tx - nx) + Math.abs(tz - nz), ncell});
                }
            }
        }
        return false;
    }

    static long aStarClear(int sx, int sz, int tx, int tz) {
        asFound = 0;
        boolean found = aStar(sx, sz, tx, tz);
        long cells = 0;
        long h = 11;
        if (found) {
            int cell = cellHash(tx, tz);
            while (cell != -1) {
                cells++;
                h = mix(h + cell * 131L);
                cell = asParent[cell];
            }
        }
        asPathCells += cells;
        asPathHash = mix(asPathHash + h + asExpansions);
        for (int i = 0; i < asTouchedCount; i++) {
            asClosed[asTouchedList[i]] = false;
            asTouched[asTouchedList[i]] = false;
        }
        return found ? cells : -1;
    }

    static long asRuns;
    static long asFoundTotal;

    static long pathfinder(int sx, int sz, int tx, int tz) {
        asRuns++;
        long len = aStarClear(sx, sz, tx, tz);
        asFoundTotal += asFound;
        return len;
    }

    static long terrainSum;
    static long terrainHash;

    static void scanTerrain() {
        long sum = 0;
        long h = 3;
        for (int z = 0; z < H; z++) {
            for (int x = 0; x < W; x++) {
                int v = heightAt(x, z);
                sum += v;
                h = mix(h + x * 31L + z);
            }
        }
        terrainSum = sum;
        terrainHash = h;
    }

    static long posHash() {
        long h = 7;
        for (int slot = 0; slot < MAX_ENT; slot++) {
            if (entAlive[slot]) {
                h = mix(h + entId[slot] * 31L + entX[slot] * W + entZ[slot]);
            }
        }
        return h;
    }

    // Picks a deterministic alive entity by walking the pool.
    static int entityByIndex(int index) {
        if (aliveCount == 0) {
            return -1;
        }
        int seen = 0;
        for (int slot = 0; slot < MAX_ENT; slot++) {
            if (entAlive[slot]) {
                if (seen == index) {
                    return slot;
                }
                seen++;
            }
        }
        return -1;
    }

    static void tick(int t) {
        drainQueue();
        for (int slot = 0; slot < MAX_ENT; slot++) {
            if (!entAlive[slot]) {
                continue;
            }
            int x = entX[slot];
            int z = entZ[slot];
            if (randInt(100) < 40) {
                int dx = randInt(3) - 1;
                int dz = randInt(3) - 1;
                if ((dx != 0 || dz != 0) && canStep(x, z, x + dx, z + dz)) {
                    entX[slot] = x + dx;
                    entZ[slot] = z + dz;
                    record(EV_MOVE, slot, x + dx, z + dz);
                }
            }
            if (entKind[slot] == 1 && t % 10 == 0) {
                int h = heightAt(x, z) + randInt(3) - 1;
                if (h < 0) {
                    h = 0;
                }
                if (h > 30) {
                    h = 30;
                }
                int old = heightAt(x, z);
                if (h != old) {
                    chunks[(z >> 4) * CX + (x >> 4)].set(x, z, h);
                    chunks[(z >> 4) * CX + (x >> 4)].mined++;
                    record(EV_MINE, slot, x, h);
                    record(EV_BLOCK, (z >> 4) * CX + (x >> 4), old, h);
                }
            }
            if (t % 20 == 0) {
                entHp[slot]--;
                if (entHp[slot] <= 0) {
                    record(EV_DESPAWN, slot, 0, 0);
                }
            }
            if (randInt(4) == 0) {
                record(EV_SPAWN, randInt(3), randInt(W), randInt(H));
            }
        }
        if (t % 5 == 0) {
            int from = entityByIndex(randInt(aliveCount));
            int to = entityByIndex(randInt(aliveCount));
            int sx = from < 0 ? 0 : entX[from];
            int sz = from < 0 ? 0 : entZ[from];
            int tx = to < 0 ? W - 1 : (entX[to] + 7) % W;
            int tz = to < 0 ? H - 1 : (entZ[to] + 5) % H;
            if (from >= 0 && to >= 0) {
                pathfinder(sx, sz, entX[to], entZ[to]);
            } else {
                pathfinder(sx, sz, tx, tz);
            }
        }
    }

    static void setupChecks() {
        for (int cz = 0; cz < CY; cz++) {
            for (int cx = 0; cx < CX; cx++) {
                LongSimChunk c = new LongSimChunk(cx, cz);
                for (int z = 0; z < CH; z++) {
                    for (int x = 0; x < CH; x++) {
                        c.height[z * CH + x] = (int) (mix((cx * CH + x) * 31L + (cz * CH + z)) % 9);
                    }
                }
                chunks[(cz) * CX + cx] = c;
            }
        }
        ii("sim.width", W);
        ii("sim.height", H);
        ii("sim.chunks", chunks.length);
        scanTerrain();
        ii("sim.terrainSum", terrainSum);
        ii("sim.terrainHash", terrainHash);

        // A flat corridor must give exactly the Manhattan path.
        int[] saved = new int[(30 - 10 + 1) * (12 - 8 + 1)];
        int p = 0;
        for (int z = 8; z <= 12; z++) {
            for (int x = 10; x <= 30; x++) {
                saved[p++] = heightAt(x, z);
                chunks[(z >> 4) * CX + (x >> 4)].set(x, z, 5);
            }
        }
        long flat = pathfinder(10, 10, 30, 10);
        ii("sim.flatPathCells", flat);
        ii("sim.flatExpected", 21);
        p = 0;
        for (int z = 8; z <= 12; z++) {
            for (int x = 10; x <= 30; x++) {
                chunks[(z >> 4) * CX + (x >> 4)].set(x, z, saved[p++]);
            }
        }

        // A target walled in by cliffs above STEP_MAX cannot be reached.
        int center = heightAt(5, 5);
        int[] ring = {4, 6, 5, 5, 5, 4, 5, 6};
        int[] ringOld = new int[4];
        for (int i = 0; i < 4; i++) {
            ringOld[i] = heightAt(ring[2 * i], ring[2 * i + 1]);
            chunks[(ring[2 * i + 1] >> 4) * CX + (ring[2 * i] >> 4)]
                    .set(ring[2 * i], ring[2 * i + 1], center + STEP_MAX + 6);
        }
        long walled = pathfinder(0, 0, 5, 5);
        ii("sim.walledPath", walled);
        ii("sim.walledCenter", center);
        for (int i = 0; i < 4; i++) {
            chunks[(ring[2 * i + 1] >> 4) * CX + (ring[2 * i] >> 4)]
                    .set(ring[2 * i], ring[2 * i + 1], ringOld[i]);
        }
        long restored = 0;
        for (int i = 0; i < 4; i++) {
            restored += heightAt(ring[2 * i], ring[2 * i + 1]) == ringOld[i] ? 1 : 0;
        }
        ii("sim.ringRestored", restored);

        // Block updates clamp at both ends.
        chunks[0].set(0, 0, 0);
        ii("sim.clampLow", heightAt(0, 0));
        chunks[0].set(1, 0, 30);
        int raised = heightAt(1, 0) + 5;
        chunks[0].set(1, 0, raised > 30 ? 30 : raised);
        ii("sim.clampHigh", heightAt(1, 0));

        // A deterministic first population.
        rnd = 0x9E3779B97F4A7C15L;
        nextRand();
        for (int i = 0; i < 300; i++) {
            int x = randInt(W);
            int z = randInt(H);
            int kind = randInt(3);
            int slot = spawnAt(x, z, kind);
            if (slot >= 0) {
                record(EV_SPAWN, kind, x, z);
            }
        }
        drainQueue();
        ii("sim.initialEntities", aliveCount);
        ii("sim.initialPosHash", posHash());
    }

    public static void main(String[] args) {
        chunks = new LongSimChunk[CX * CY];
        asTouched = new boolean[W * H];
        for (int i = 0; i < MAX_ENT; i++) {
            freeList[i] = i;
        }
        freeTop = MAX_ENT;
        setupChecks();
        for (int t = 1; t <= TICKS; t++) {
            tick(t);
            if (t % 50 == 0) {
                scanTerrain();
                ii("sim.tick", t);
                ii("sim.entities", aliveCount);
                ii("sim.posHash", posHash());
                ii("sim.terrainSum", terrainSum);
                ii("sim.terrainHash", terrainHash);
                ii("sim.eventHash", evEventHash);
                ii("sim.spawns", evSpawns);
                ii("sim.despawns", evDespawns);
                ii("sim.mines", evMines);
                ii("sim.moves", evMoves);
                ii("sim.blocks", evBlocks);
                ii("sim.astarRuns", asRuns);
                ii("sim.astarFound", asFoundTotal);
                ii("sim.pathCells", asPathCells);
                ii("sim.pathHash", asPathHash);
            }
        }
        long kinds0 = 0;
        long kinds1 = 0;
        long kinds2 = 0;
        long hpSum = 0;
        int minH = 1 << 30;
        int maxH = -(1 << 30);
        for (int slot = 0; slot < MAX_ENT; slot++) {
            if (entAlive[slot]) {
                switch (entKind[slot]) {
                    case 0:
                        kinds0++;
                        break;
                    case 1:
                        kinds1++;
                        break;
                    default:
                        kinds2++;
                        break;
                }
                hpSum += entHp[slot];
            }
        }
        for (LongSimChunk c : chunks) {
            for (int v : c.height) {
                if (v < minH) {
                    minH = v;
                }
                if (v > maxH) {
                    maxH = v;
                }
            }
        }
        long minedChunks = 0;
        for (LongSimChunk c : chunks) {
            minedChunks += c.mined > 0 ? 1 : 0;
        }
        ii("sim.finalKinds0", kinds0);
        ii("sim.finalKinds1", kinds1);
        ii("sim.finalKinds2", kinds2);
        ii("sim.finalHpSum", hpSum);
        ii("sim.finalMinHeight", minH);
        ii("sim.finalMaxHeight", maxH);
        ii("sim.finalMinedChunks", minedChunks);
        ii("sim.finalFreeSlots", freeTop);
        ii("sim.finalPosHash", posHash());
        ii("sim.finalEventHash", evEventHash);
        ii("sim.finalTicks", TICKS);
    }
}