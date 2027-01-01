// Futures: CompletableFuture chains, failure handling, allOf, anyOf and
// timeouts that must fire.
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.concurrent.CancellationException;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CompletionException;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;

public class Futures {
    static final int ALL_PARTS = 20;
    static final int PIPELINE_STEPS = 12;

    static void p(String label, Object value) {
        System.out.println(label + ": " + value);
    }

    static void pf(String label, long value) {
        System.out.println(String.format(Locale.ROOT, "%s: %d", label, value));
    }

    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + t.getMessage());
    }

    public static void main(String[] args) throws Exception {
        chains();
        failures();
        allOfAll();
        anyOfDone();
        timeouts();
        cancelling();
        formatting();
    }

    static void chains() throws InterruptedException, ExecutionException {
        CompletableFuture<Long> base = CompletableFuture.completedFuture(21L);
        CompletableFuture<Long> doubled = base.thenApply(v -> v * 2);
        CompletableFuture<Long> plusOne = doubled.thenApply(v -> v + 1);
        pf("chain.first", plusOne.join());
        CompletableFuture<Long> composed = CompletableFuture.completedFuture(5L)
                .thenCompose(v -> CompletableFuture.completedFuture(v * 3));
        pf("chain.compose", composed.join());
        CompletableFuture<Long> supplied = CompletableFuture.supplyAsync(() -> 20L)
                .thenApply(v -> v * 2)
                .thenApply(v -> v + 5);
        pf("chain.supply", supplied.join());
        CompletableFuture<Long> combined = CompletableFuture.completedFuture(3L)
                .thenCombine(CompletableFuture.completedFuture(4L), (a, b) -> a + b);
        pf("chain.combine", combined.join());

        List<Long> seen = new ArrayList<>();
        CompletableFuture<Long> watched = CompletableFuture.completedFuture(9L)
                .thenApply(v -> v * v)
                .whenComplete((v, e) -> seen.add(v));
        pf("chain.watch", watched.join());
        pf("chain.watched.size", seen.size());
        p("chain.watch.flag", watched.isDone() && !watched.isCompletedExceptionally());

        List<CompletableFuture<Long>> stages = new ArrayList<>();
        CompletableFuture<Long> step = CompletableFuture.completedFuture(1L);
        for (int k = 1; k <= PIPELINE_STEPS; k++) {
            final int level = k;
            step = step.thenApply(v -> v * 2 + level);
            stages.add(step);
        }
        step.join();
        for (int k = 0; k < stages.size(); k++) {
            pf("chain.step." + k, stages.get(k).join());
        }

        List<Long> accepted = new ArrayList<>();
        CompletableFuture.completedFuture(2L)
                .thenAcceptBoth(CompletableFuture.completedFuture(3L),
                        (a, b) -> accepted.add(a * b))
                .join();
        pf("chain.acceptBoth", accepted.get(0));

        p("chain.done", plusOne.isDone() && supplied.isDone() && combined.isDone());
        p("chain.flags", !plusOne.isCompletedExceptionally() && !plusOne.isCancelled());
        p("chain.get.equals.join",
                plusOne.get().longValue() == plusOne.join().longValue());
        p("chain.base.done", base.isDone());
    }

    static void failures() throws InterruptedException {
        CompletableFuture<Long> failing = CompletableFuture.completedFuture(1L)
                .thenApply(v -> {
                    throw new ArithmeticException("/ by zero");
                });
        p("fail.done", failing.isDone());
        p("fail.flag", failing.isCompletedExceptionally());
        try {
            failing.join();
            p("fail.joined", false);
        } catch (CompletionException e) {
            err("fail.cause", e.getCause());
        }
        try {
            failing.get();
            p("fail.get", false);
        } catch (ExecutionException e) {
            err("fail.get.cause", e.getCause());
        }
        pf("fail.recovered", failing.exceptionally(t -> -1L).join());
        p("fail.handled", failing.handle((v, t) ->
                v == null ? "handled:" + t.getClass().getSimpleName() : "value").join());

        CompletableFuture<Long> noted = new CompletableFuture<>();
        noted.completeExceptionally(new IllegalStateException("cf boom"));
        p("noted.flag", noted.isCompletedExceptionally());
        try {
            noted.join();
            p("noted.joined", false);
        } catch (CompletionException e) {
            err("noted.cause", e.getCause());
        }
        try {
            noted.get();
            p("noted.get", false);
        } catch (ExecutionException e) {
            err("noted.get.cause", e.getCause());
        }
        p("noted.recovered", noted.exceptionally(t -> 7L).join());
    }

    static void allOfAll() {
        List<CompletableFuture<Long>> parts = new ArrayList<>();
        for (int k = 1; k <= ALL_PARTS; k++) {
            parts.add(CompletableFuture.completedFuture((long) k * k));
        }
        CompletableFuture<Void> joined =
                CompletableFuture.allOf(parts.toArray(new CompletableFuture<?>[0]));
        p("all.done", joined.isDone());
        p("all.count", parts.size());
        long sum = 0;
        for (int k = 0; k < parts.size(); k++) {
            long value = parts.get(k).join();
            pf("all.value." + k, value);
            sum += value;
        }
        pf("all.sum", sum);
        p("all.empty", CompletableFuture.allOf().isDone());

        CompletableFuture<Long> bad = new CompletableFuture<>();
        bad.completeExceptionally(new IllegalStateException("member boom"));
        CompletableFuture<Void> mixed = CompletableFuture.allOf(
                CompletableFuture.completedFuture(1L), bad);
        p("all.mixed.done", mixed.isDone());
        try {
            mixed.join();
            p("all.mixed.survived", false);
        } catch (CompletionException e) {
            err("all.mixed.cause", e.getCause());
        }
    }

    static void anyOfDone() {
        CompletableFuture<Long> a = CompletableFuture.completedFuture(11L);
        CompletableFuture<Long> b = CompletableFuture.completedFuture(22L);
        CompletableFuture<Long> c = CompletableFuture.completedFuture(33L);
        CompletableFuture<Object> every = CompletableFuture.anyOf(a, b, c);
        p("any.all.flag", every.isDone());
        pf("any.all.value", ((Number) every.join()).longValue());

        CompletableFuture<Long> late = new CompletableFuture<>();
        CompletableFuture<Object> firstWins = CompletableFuture.anyOf(a, late);
        p("any.pending", !firstWins.isDone());
        late.complete(44L);
        p("any.first.flag", firstWins.isDone());
        p("any.first", ((Number) firstWins.join()).longValue());
        pf("any.single", ((Number) CompletableFuture.anyOf(c).join()).longValue());

        CompletableFuture<Long> laterSecond = new CompletableFuture<>();
        CompletableFuture<Object> laterWins = CompletableFuture.anyOf(laterSecond, a);
        laterSecond.complete(55L);
        p("any.later.flag", laterWins.isDone());
        // a completed long before laterSecond, so a is the earliest.
        pf("any.later", ((Number) laterWins.join()).longValue());
    }

    static void timeouts() throws Exception {
        CompletableFuture<Long> never = new CompletableFuture<>();
        try {
            never.get(30, TimeUnit.MILLISECONDS);
            p("timeout.get.value", false);
        } catch (TimeoutException e) {
            p("timeout.get", e.getClass().getName());
        }
        p("timeout.get.done", !never.isDone());
        never.cancel(true);
        p("timeout.cancelled", never.isCancelled());

        CompletableFuture<Long> orTimeout = new CompletableFuture<>();
        orTimeout.orTimeout(30, TimeUnit.MILLISECONDS);
        try {
            orTimeout.join();
            p("timeout.or.value", false);
        } catch (CompletionException e) {
            err("timeout.or.cause", e.getCause());
        }
        p("timeout.or.flag", orTimeout.isCompletedExceptionally());

        CompletableFuture<String> fallback = new CompletableFuture<>();
        fallback.completeOnTimeout("fallback", 30, TimeUnit.MILLISECONDS);
        p("timeout.complete.value", fallback.join());
        p("timeout.complete.flag", !fallback.isCompletedExceptionally());

        CompletableFuture<Long> early = CompletableFuture.completedFuture(7L);
        early.orTimeout(30, TimeUnit.MILLISECONDS);
        pf("timeout.early", early.join());

        CompletableFuture<Long> quick = CompletableFuture.completedFuture(5L);
        pf("timeout.quick.get", quick.get(1, TimeUnit.SECONDS));
    }

    static void cancelling() {
        CompletableFuture<Long> cancelled = new CompletableFuture<>();
        p("cancel.request", cancelled.cancel(true));
        p("cancel.flags", cancelled.isCancelled() && cancelled.isDone());
        try {
            cancelled.join();
            p("cancel.joined", false);
        } catch (CancellationException e) {
            p("cancel.joined", e.getClass().getName());
        }
        CompletableFuture<Long> dependent = cancelled.thenApply(v -> v + 1);
        p("cancel.dependent", dependent.isCancelled());
    }

    static void formatting() {
        p("format.label", String.format(Locale.ROOT, "%s-%d", "sum", 42));
        p("format.upper", "future".toUpperCase(Locale.ROOT));
    }
}