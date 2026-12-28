package gopher.helper;

import java.util.concurrent.CompletableFuture;
import java.util.function.Supplier;

/** Stands between the game and its chunk files. The class that {@link Storage} makes calls it. */
public interface Source {
    /** Returns a future of an optional tag. */
    CompletableFuture<Object> load(Object storage, Object position);

    CompletableFuture<Object> scan(Object storage, Object position, Object visitor);

    CompletableFuture<Object> store(Object storage, Object position, Supplier<?> tag);
}
