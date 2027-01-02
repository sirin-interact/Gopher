// Four hand written structures over int keys: a red-black tree, a skip
// list, a treap and a trie, plus a persistent binary search tree whose old
// versions are kept. Every batch of operations is compared with a TreeMap or
// a sorted key set, so a wrong rotation or link shows up in a checksum.
import java.util.Map;
import java.util.TreeMap;

public class LongTree {
    static final long SEQ0 = 0xCBF29CE484222325L;

    static long rngState = 0x243F6A8885A308D3L;

    static long nextLong() {
        rngState ^= rngState << 13;
        rngState ^= rngState >>> 7;
        rngState ^= rngState << 17;
        return rngState;
    }

    static int nextInt(int bound) {
        return (int) ((nextLong() >>> 11) % bound);
    }

    static void ii(String label, long value) {
        System.out.println(label + ": " + value);
    }

    static void bl(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static long mix(long h, int key, int val) {
        h = h * 1000003 + key;
        h = h * 31 + val;
        h ^= h >>> 29;
        return h;
    }

    static long tmHash(TreeMap<Integer, Integer> tm) {
        long h = SEQ0;
        for (Map.Entry<Integer, Integer> e : tm.entrySet()) {
            h = mix(h, e.getKey(), e.getValue());
        }
        return h;
    }

    static void rbRound(RbTree rb, TreeMap<Integer, Integer> tm, int batch) {
        long h = rb.hash();
        long t = tmHash(tm);
        ii("tree.rb.batch" + batch, tm.size());
        ii("tree.rb.seq" + batch, h);
        ii("tree.rb.treeMap" + batch, t);
        bl("tree.rb.equal" + batch, h == t && rb.size() == tm.size());
    }

    // A red-black tree following Sedgewick's left leaning insert and delete.
    static class RbTree {
        static class Node {
            int key;
            int val;
            Node left;
            Node right;
            boolean red;

            Node(int k, int v) {
                key = k;
                val = v;
            }
        }

        Node root;

        static boolean isRed(Node x) {
            return x != null && x.red;
        }

        static Node rotLeft(Node h) {
            Node x = h.right;
            h.right = x.left;
            x.left = h;
            x.red = h.red;
            h.red = true;
            return x;
        }

        static Node rotRight(Node h) {
            Node x = h.left;
            h.left = x.right;
            x.right = h;
            x.red = h.red;
            h.red = true;
            return x;
        }

        static void flip(Node h) {
            h.red = !h.red;
            h.left.red = !h.left.red;
            h.right.red = !h.right.red;
        }

        Node put(Node h, int k, int v) {
            if (h == null) {
                Node n = new Node(k, v);
                n.red = true;
                return n;
            }
            int c = Integer.compare(k, h.key);
            if (c == 0) {
                h.val = v;
                return h;
            }
            if (c < 0) h.left = put(h.left, k, v); else h.right = put(h.right, k, v);
            if (isRed(h.right) && !isRed(h.left)) h = rotLeft(h);
            if (isRed(h.left) && isRed(h.left.left)) h = rotRight(h);
            if (isRed(h.left) && isRed(h.right)) flip(h);
            return h;
        }

        void put(int k, int v) {
            root = put(root, k, v);
            if (root != null) root.red = false;
        }

        static Node moveRedLeft(Node h) {
            flip(h);
            if (isRed(h.right.left)) {
                h.right = rotRight(h.right);
                h = rotLeft(h);
                flip(h);
            }
            return h;
        }

        static Node moveRedRight(Node h) {
            flip(h);
            if (isRed(h.left.left)) {
                h = rotRight(h);
                flip(h);
            }
            return h;
        }

        static Node balance(Node h) {
            if (isRed(h.right)) h = rotLeft(h);
            if (isRed(h.left) && isRed(h.left.left)) h = rotRight(h);
            if (isRed(h.left) && isRed(h.right)) flip(h);
            return h;
        }

        static Node min(Node h) {
            return h.left == null ? h : min(h.left);
        }

        static Node deleteMin(Node h) {
            if (h.left == null) return null;
            if (!isRed(h.left) && !isRed(h.left.left)) h = moveRedLeft(h);
            h.left = deleteMin(h.left);
            return balance(h);
        }

        Node del(Node h, int k) {
            if (k < h.key) {
                if (!isRed(h.left) && !isRed(h.left.left)) h = moveRedLeft(h);
                h.left = del(h.left, k);
            } else {
                if (isRed(h.left)) h = rotRight(h);
                if (k == h.key && h.right == null) return null;
                if (!isRed(h.right) && !isRed(h.right.left)) h = moveRedRight(h);
                if (k == h.key) {
                    Node x = min(h.right);
                    h.key = x.key;
                    h.val = x.val;
                    h.right = deleteMin(h.right);
                } else {
                    h.right = del(h.right, k);
                }
            }
            return balance(h);
        }

        void remove(int k) {
            if (root == null || !contains(k)) return;
            root = del(root, k);
            if (root != null) root.red = false;
        }

        boolean contains(int k) {
            Node x = root;
            while (x != null) {
                int c = Integer.compare(k, x.key);
                if (c == 0) return true;
                x = c < 0 ? x.left : x.right;
            }
            return false;
        }

        int get(int k) {
            Node x = root;
            while (x != null) {
                int c = Integer.compare(k, x.key);
                if (c == 0) return x.val;
                x = c < 0 ? x.left : x.right;
            }
            return Integer.MIN_VALUE;
        }

        long hash() {
            long[] h = {SEQ0};
            walk(root, h);
            return h[0];
        }

        static void walk(Node x, long[] h) {
            if (x == null) return;
            walk(x.left, h);
            h[0] = mix(h[0], x.key, x.val);
            walk(x.right, h);
        }

        int size() {
            return count(root);
        }

        static int count(Node h) {
            return h == null ? 0 : 1 + count(h.left) + count(h.right);
        }

        int height() {
            return depth(root);
        }

        static int depth(Node h) {
            return h == null ? 0 : 1 + Math.max(depth(h.left), depth(h.right));
        }
    }

    // A skip list with a fixed seeded level generator; every insert and
    // delete relinks the top levels, which a bad compiler hides easily.
    static class SkipList {
        static final int MAXL = 12;

        static class Node {
            int key;
            int val;
            Node[] next;

            Node(int k, int v, int lv) {
                key = k;
                val = v;
                next = new Node[lv];
            }
        }

        Node head = new Node(0, 0, MAXL);
        int level = 1;
        int maxLevel = 1;

        static int coinLevel() {
            int lv = 1;
            while (lv < MAXL && nextInt(2) == 0) lv++;
            return lv;
        }

        void put(int k, int v) {
            Node[] update = new Node[MAXL];
            Node x = head;
            for (int i = level - 1; i >= 0; i--) {
                while (x.next[i] != null && x.next[i].key < k) x = x.next[i];
                update[i] = x;
            }
            Node found = x.next[0];
            if (found != null && found.key == k) {
                found.val = v;
                return;
            }
            int lv = coinLevel();
            if (lv > level) {
                for (int i = level; i < lv; i++) update[i] = head;
                level = lv;
                if (lv > maxLevel) maxLevel = lv;
            }
            Node n = new Node(k, v, lv);
            for (int i = 0; i < lv; i++) {
                n.next[i] = update[i].next[i];
                update[i].next[i] = n;
            }
        }

        void remove(int k) {
            Node[] update = new Node[MAXL];
            Node x = head;
            for (int i = level - 1; i >= 0; i--) {
                while (x.next[i] != null && x.next[i].key < k) x = x.next[i];
                update[i] = x;
            }
            Node n = x.next[0];
            if (n == null || n.key != k) return;
            for (int i = 0; i < level; i++) {
                if (update[i].next[i] != n) break;
                update[i].next[i] = n.next[i];
            }
            while (level > 1 && head.next[level - 1] == null) level--;
        }

        boolean contains(int k) {
            Node x = head.next[0];
            while (x != null && x.key < k) x = x.next[0];
            return x != null && x.key == k;
        }

        long hash() {
            long h = SEQ0;
            for (Node x = head.next[0]; x != null; x = x.next[0]) h = mix(h, x.key, x.val);
            return h;
        }

        int size() {
            int n = 0;
            for (Node x = head.next[0]; x != null; x = x.next[0]) n++;
            return n;
        }
    }

    // A treap: a binary search tree ordered by key with random priorities
    // on top of it. Deletes rotate the target key down to a leaf.
    static class Treap {
        static class Node {
            int key;
            int val;
            int prio;
            Node left;
            Node right;

            Node(int k, int v, int p) {
                key = k;
                val = v;
                prio = p;
            }
        }

        Node root;

        static int priority(int k) {
            long h = k * 0x9E3779B97F4A7C15L + 0xD6E8FEB86659FD93L;
            h ^= h >>> 33;
            h *= 0xFF51AFD7ED558CCDL;
            h ^= h >>> 33;
            return (int) (h >>> 32);
        }

        static Node rotLeft(Node h) {
            Node x = h.right;
            h.right = x.left;
            x.left = h;
            return x;
        }

        static Node rotRight(Node h) {
            Node x = h.left;
            h.left = x.right;
            x.right = h;
            return x;
        }

        Node put(Node t, int k, int v) {
            if (t == null) return new Node(k, v, priority(k));
            if (k == t.key) {
                t.val = v;
                return t;
            }
            if (k < t.key) {
                t.left = put(t.left, k, v);
                if (t.left.prio > t.prio) t = rotRight(t);
            } else {
                t.right = put(t.right, k, v);
                if (t.right.prio > t.prio) t = rotLeft(t);
            }
            return t;
        }

        void put(int k, int v) {
            root = put(root, k, v);
        }

        Node del(Node t, int k) {
            if (t == null) return null;
            if (k < t.key) {
                t.left = del(t.left, k);
            } else if (k > t.key) {
                t.right = del(t.right, k);
            } else if (t.left == null) {
                return t.right;
            } else if (t.right == null) {
                return t.left;
            } else if (t.left.prio > t.right.prio) {
                t = rotRight(t);
                t.right = del(t.right, k);
            } else {
                t = rotLeft(t);
                t.left = del(t.left, k);
            }
            return t;
        }

        void remove(int k) {
            root = del(root, k);
        }

        long hash() {
            long[] h = {SEQ0};
            walk(root, h);
            return h[0];
        }

        static void walk(Node x, long[] h) {
            if (x == null) return;
            walk(x.left, h);
            h[0] = mix(h[0], x.key, x.val);
            walk(x.right, h);
        }

        int size() {
            return count(root);
        }

        static int count(Node t) {
            return t == null ? 0 : 1 + count(t.left) + count(t.right);
        }
    }

    // A binary trie over the low 31 bits of the keys. Deletes prune empty
    // nodes, so a missed prune shows up in the size and the hash.
    static class Trie {
        static class Node {
            Node[] kids = new Node[2];
            int count;
            boolean term;
        }

        Node root = new Node();

        void put(int key) {
            Node n = root;
            n.count++;
            for (int b = 30; b >= 0; b--) {
                int i = (key >>> b) & 1;
                if (n.kids[i] == null) n.kids[i] = new Node();
                n = n.kids[i];
                n.count++;
            }
            n.term = true;
        }

        boolean contains(int key) {
            Node n = root;
            for (int b = 30; b >= 0 && n != null; b--) n = n.kids[(key >>> b) & 1];
            return n != null && n.term;
        }

        void remove(int key) {
            if (!contains(key)) return;
            del(root, key, 30);
            if (root.count == 0) root = new Node();
        }

        static boolean del(Node n, int key, int b) {
            if (n == null) return false;
            n.count--;
            if (b < 0) {
                boolean gone = n.term;
                n.term = false;
                return gone;
            }
            int i = (key >>> b) & 1;
            boolean gone = del(n.kids[i], key, b - 1);
            if (n.kids[i] != null && n.kids[i].count == 0) n.kids[i] = null;
            return gone;
        }

        long hash() {
            long[] h = {SEQ0};
            walk(root, 0, 30, h);
            return h[0];
        }

        static void walk(Node n, int key, int b, long[] h) {
            if (n == null) return;
            if (b < 0) {
                if (n.term) h[0] = mix(h[0], key, 1);
                return;
            }
            walk(n.kids[0], key, b - 1, h);
            walk(n.kids[1], key | (1 << b), b - 1, h);
        }

        int size() {
            return count(root, 30);
        }

        static int count(Node n, int b) {
            if (n == null) return 0;
            if (b < 0) return n.term ? 1 : 0;
            return count(n.kids[0], b - 1) + count(n.kids[1], b - 1);
        }
    }

    // A persistent binary search tree: put copies every node on the path,
    // so earlier roots stay usable as they were.
    static class PTree {
        static class Node {
            final int key;
            final int val;
            Node left;
            Node right;

            Node(int k, int v) {
                key = k;
                val = v;
            }
        }

        Node root;

        void put(int k, int v) {
            root = put(root, k, v);
        }

        Node put(Node t, int k, int v) {
            if (t == null) return new Node(k, v);
            int c = Integer.compare(k, t.key);
            if (c == 0) {
                Node n = new Node(k, v);
                n.left = t.left;
                n.right = t.right;
                return n;
            }
            if (c < 0) {
                Node n = new Node(t.key, t.val);
                n.left = put(t.left, k, v);
                n.right = t.right;
                return n;
            }
            Node n = new Node(t.key, t.val);
            n.left = t.left;
            n.right = put(t.right, k, v);
            return n;
        }

        long hash() {
            long[] h = {SEQ0};
            walk(root, h);
            return h[0];
        }

        static void walk(Node t, long[] h) {
            if (t == null) return;
            walk(t.left, h);
            h[0] = mix(h[0], t.key, t.val);
            walk(t.right, h);
        }

        int size() {
            return count(root);
        }

        static int count(Node t) {
            return t == null ? 0 : 1 + count(t.left) + count(t.right);
        }
    }

    static void batches() {
        RbTree rb = new RbTree();
        SkipList skip = new SkipList();
        Treap treap = new Treap();
        Trie trie = new Trie();
        PTree pers = new PTree();
        TreeMap<Integer, Integer> tm = new TreeMap<>();
        TreeMap<Integer, Integer> keys = new TreeMap<>();
        PTree.Node[] versions = new PTree.Node[7];
        for (int batch = 1; batch <= 6; batch++) {
            for (int op = 0; op < 2000; op++) {
                int key = nextInt(20000);
                int val = nextInt(1000000);
                int act = nextInt(4);
                if (act == 0 || act == 2) {
                    rb.put(key, val);
                    skip.put(key, val);
                    treap.put(key, val);
                    trie.put(key);
                    pers.put(key, val);
                    tm.put(key, val);
                    keys.put(key, 1);
                } else {
                    rb.remove(key);
                    skip.remove(key);
                    treap.remove(key);
                    trie.remove(key);
                    tm.remove(key);
                    keys.remove(key);
                }
            }
            long rh = rb.hash();
            long th = tmHash(tm);
            ii("tree.rb.batch" + batch, tm.size());
            ii("tree.rb.seq" + batch, rh);
            ii("tree.rb.treeMap" + batch, th);
            bl("tree.rb.equal" + batch, rh == th && rb.size() == tm.size());
            long sh = skip.hash();
            ii("tree.skip.seq" + batch, sh);
            bl("tree.skip.equal" + batch, sh == th && skip.size() == tm.size());
            long ph = treap.hash();
            ii("tree.treap.seq" + batch, ph);
            bl("tree.treap.equal" + batch, ph == th && treap.size() == tm.size());
            long kh = tmHash(keys);
            ii("tree.trie.keys" + batch, keys.size());
            bl("tree.trie.equal" + batch, trie.hash() == kh && trie.size() == keys.size());
            versions[batch] = pers.root;
        }
        // Every kept version must still hold exactly its own keys.
        for (int v = 1; v <= 6; v++) {
            PTree.Node old = versions[v];
            ii("tree.persist.v" + v, PTree.count(old));
            ii("tree.persist.hash" + v, pHash(old));
        }
        ii("tree.rb.height", rb.height());
        ii("tree.skip.maxLevel", skip.maxLevel);
    }

    static long pHash(PTree.Node n) {
        long[] h = {SEQ0};
        PTree.walk(n, h);
        return h[0];
    }

    static void edges() {
        RbTree empty = new RbTree();
        bl("tree.empty.hashIsStart", empty.hash() == SEQ0);
        bl("tree.empty.sizeIsZero", empty.size() == 0);
        empty.remove(5);
        bl("tree.empty.removeMissing", empty.size() == 0);
        RbTree rb = new RbTree();
        rb.put(5, 1);
        rb.put(5, 2);
        ii("tree.rb.replaceVal", rb.get(5));
        bl("tree.rb.replaceSize", rb.size() == 1);
        rb.put(-7, 9);
        rb.put(0, 4);
        rb.remove(-1000);
        bl("tree.rb.missingRemoveKeeps", rb.size() == 2);
        SkipList skip = new SkipList();
        for (int i = 0; i < 50; i++) skip.put(i, i * 3);
        for (int i = 0; i < 50; i += 2) skip.remove(i);
        bl("tree.skip.evenGone", !skip.contains(0) && skip.contains(1) && skip.size() == 25);
        skip.remove(9999);
        bl("tree.skip.missingRemove", skip.size() == 25);
        Treap treap = new Treap();
        treap.put(3, 30);
        treap.put(1, 10);
        treap.put(2, 20);
        treap.remove(1);
        treap.remove(3);
        treap.remove(2);
        bl("tree.treap.drained", treap.root == null && treap.hash() == SEQ0);
        Trie trie = new Trie();
        trie.put(0);
        trie.put(1);
        trie.remove(0);
        trie.remove(1);
        bl("tree.trie.pruned", trie.root.count == 0);
    }

    public static void main(String[] args) {
        batches();
        edges();
    }
}