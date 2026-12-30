package ca.spottedleaf.concurrentutil.util;

/** How urgent a plugin finds a chunk. The server decides that by itself. */
public enum Priority {
    COMPLETING, BLOCKING, HIGHEST, HIGHER, HIGH, NORMAL, LOW, LOWER, LOWEST, IDLE
}
