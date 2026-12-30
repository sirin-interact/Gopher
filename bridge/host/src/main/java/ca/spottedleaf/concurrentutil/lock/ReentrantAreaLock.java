package ca.spottedleaf.concurrentutil.lock;

import java.util.concurrent.locks.ReentrantLock;

/** Plugins take it while they look for a chunk. The core has locks of its own, so here one is enough for everything. */
public final class ReentrantAreaLock {
    private final Node node = new Node();

    public Node lock(int x, int z) {
        node.lock.lock();
        return node;
    }

    public void unlock(Node taken) {
        taken.lock.unlock();
    }

    public static final class Node {
        private final ReentrantLock lock = new ReentrantLock();

        private Node() {}
    }
}
