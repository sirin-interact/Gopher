import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Locale;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;

public class AppSched {

    static String f(String fmt, Object... args) {
        return String.format(Locale.ROOT, fmt, args);
    }

    static final long NEVER = Long.MAX_VALUE / 4;

    static final class AppSchedJob {
        int id;
        long period;
        long next;
        boolean async;
        int throwAt = -1;
        int runs;
        long[] results = new long[64];
        int resultsCount;

        long runSync(long tick) {
            if (tick == throwAt) {
                throw new IllegalStateException("blow up at " + tick);
            }
            return id * 1000 + tick;
        }

        long runAsync(long tick) {
            if (tick == throwAt) {
                throw new ArithmeticException("async fail at " + tick);
            }
            return id * 1000 + tick * 3;
        }
    }

    static final class AppSchedScheduler {
        final List<AppSchedJob> jobs = new ArrayList<>();
        final List<String> order = new ArrayList<>();
        final ExecutorService pool;
        final long[] readyAt;
        final long[] cooldownFor;
        long tick;
        long executed;

        AppSchedScheduler(int threads, int cooldownKeys, long[] cooldowns) {
            pool = Executors.newFixedThreadPool(threads);
            readyAt = new long[cooldownKeys];
            cooldownFor = cooldowns;
        }

        int schedule(long delay, long period, boolean async) {
            AppSchedJob job = new AppSchedJob();
            job.id = jobs.size();
            job.period = period;
            job.next = tick + delay;
            job.async = async;
            jobs.add(job);
            return job.id;
        }

        void cancel(int id) {
            jobs.get(id).next = NEVER;
        }

        // Runs every job due this tick, joining the async ones before the
        // tick ends so the recorded order depends only on the schedule.
        void runTick() {
            List<Future<Long>> futures = new ArrayList<>();
            List<AppSchedJob> due = new ArrayList<>();
            for (AppSchedJob job : jobs) {
                if (job.next <= tick) {
                    due.add(job);
                }
            }
            for (AppSchedJob job : due) {
                if (job.async) {
                    AppSchedJob target = job;
                    futures.add(pool.submit(() -> target.runAsync(tick)));
                } else {
                    try {
                        job.runSync(tick);
                        order.add(job.id + "@" + tick);
                        job.runs++;
                        executed++;
                    } catch (RuntimeException e) {
                        order.add("fail@" + job.id + "@" + tick + " "
                                + e.getClass().getSimpleName() + " " + e.getMessage());
                    }
                }
                job.next = job.period > 0 ? tick + job.period : NEVER;
            }
            for (int k = 0; k < futures.size(); k++) {
                AppSchedJob job = due.get(k);
                try {
                    long value = futures.get(k).get();
                    if (job.resultsCount < job.results.length) {
                        job.results[job.resultsCount] = value;
                    }
                    job.resultsCount++;
                    order.add(job.id + "@" + tick + "*");
                    job.runs++;
                    executed++;
                } catch (Exception e) {
                    Throwable cause = e.getCause() == null ? e : e.getCause();
                    order.add("afail@" + job.id + "@" + tick + " "
                            + cause.getClass().getSimpleName() + " " + cause.getMessage());
                }
            }
        }

        // Cooldowns keyed by slot: accepted when the tick is at least the
        // ready tick, then the slot arms again for cooldownFor ticks.
        boolean acquire(int key) {
            if (tick < readyAt[key]) {
                return false;
            }
            readyAt[key] = tick + cooldownFor[key];
            return true;
        }

        long remaining(int key) {
            return Math.max(0, readyAt[key] - tick);
        }

        void shutdown() {
            pool.shutdown();
        }
    }

    static final class AppSchedOverdrawn extends RuntimeException {
        AppSchedOverdrawn(long wanted, long had) {
            super(f("wanted %d but only %d held", wanted, had));
        }
    }

    static final class AppSchedBank {
        long balance;
        long sum;
        int entries;
        final List<long[]> savepoints = new ArrayList<>();

        AppSchedBank(long start) {
            balance = start;
        }

        void begin() {
            savepoints.add(new long[] { balance, sum, entries });
        }

        void credit(long amount) {
            balance += amount;
            sum += amount;
            entries++;
        }

        void debit(long amount) {
            if (amount > balance) {
                throw new AppSchedOverdrawn(amount, balance);
            }
            balance -= amount;
            sum -= amount;
            entries++;
        }

        void commit() {
            savepoints.remove(savepoints.size() - 1);
        }

        void rollback() {
            long[] save = savepoints.remove(savepoints.size() - 1);
            balance = save[0];
            sum = save[1];
            entries = (int) save[2];
        }
    }

    static void fill(AppSchedScheduler sched) {
        sched.schedule(0, 0, false);
        sched.schedule(3, 0, false);
        sched.schedule(1, 2, false);
        sched.schedule(0, 3, false);
        sched.schedule(2, 5, false);
        sched.schedule(1, 4, true);
        sched.schedule(4, 6, true);
        sched.schedule(2, 7, true);
        sched.schedule(5, 4, false);
        int cancelled = sched.schedule(0, 1, false);
        sched.cancel(cancelled);
        sched.jobs.get(7).throwAt = 5;
        sched.jobs.get(8).throwAt = 6;
    }

    public static void main(String[] args) {
        long[] cooldowns = { 3, 2, 5, 1, 4 };
        AppSchedScheduler sched = new AppSchedScheduler(2, cooldowns.length, cooldowns);

        fill(sched);

        for (int tick = 0; tick <= 14; tick++) {
            sched.tick = tick;
            int before = sched.order.size();
            sched.runTick();
            int ran = sched.order.size() - before;
            long asyncDone = 0;
            for (AppSchedJob job : sched.jobs) {
                if (job.async) {
                    long seen = 0;
                    for (int k = 0; k < job.resultsCount && k < job.results.length; k++) {
                        seen += job.results[k];
                    }
                    asyncDone += seen;
                }
            }
            System.out.println(f("tick.%d.ran: %d", tick, ran));
            System.out.println(f("tick.%d.total: %d", tick, sched.executed));
            System.out.println(f("tick.%d.asyncSum: %d", tick, asyncDone));
        }
        sched.shutdown();

        for (AppSchedJob job : sched.jobs) {
            long hash = 0;
            for (int k = 0; k < job.resultsCount; k++) {
                hash = hash * 31 + job.results[k];
            }
            System.out.println(f("job.%d.runs: %d", job.id, job.runs));
            System.out.println(f("job.%d.results: %d", job.id, job.resultsCount));
            System.out.println(f("job.%d.hash: %d", job.id, hash));
        }

        // The order list must follow the schedule: sync entries in id order,
        // async entries appended only after their tick joined.
        for (int k = 0; k < sched.order.size() && k < 60; k++) {
            System.out.println(f("order.%d: %s", k, sched.order.get(k)));
        }
        System.out.println("order.size: " + sched.order.size());

        // Cooldowns, one attempt per tick on slot 0 and slot 2.
        long accepted = 0;
        long rejected = 0;
        for (int tick = 20; tick <= 39; tick++) {
            sched.tick = tick;
            if (sched.acquire(0)) {
                accepted++;
                System.out.println(f("cool.a.%d: accepted", tick));
            } else {
                rejected++;
                System.out.println(f("cool.a.%d: held %d", tick, sched.remaining(0)));
            }
            if (tick % 3 == 0) {
                boolean hit = sched.acquire(2);
                System.out.println(f("cool.b.%d: %s rem %d", tick, hit, sched.remaining(2)));
            }
        }
        System.out.println("cool.accepted: " + accepted);
        System.out.println("cool.rejected: " + rejected);

        AppSchedBank bank = new AppSchedBank(100);
        System.out.println("bank.start: " + bank.balance);
        bank.begin();
        bank.credit(50);
        bank.debit(30);
        bank.commit();
        System.out.println("bank.afterCommit: " + bank.balance);
        bank.begin();
        bank.credit(5);
        try {
            bank.debit(500);
            System.out.println("bank.overdrawn: none");
        } catch (AppSchedOverdrawn e) {
            System.out.println("bank.overdrawn.class: " + e.getClass().getSimpleName());
            System.out.println("bank.overdrawn.message: " + e.getMessage());
        }
        bank.rollback();
        System.out.println("bank.afterRollback: " + bank.balance);
        bank.begin();
        bank.credit(10);
        bank.begin();
        bank.credit(5);
        bank.debit(2);
        bank.commit();
        bank.rollback();
        System.out.println("bank.nestedRollback: " + bank.balance);
        bank.begin();
        bank.debit(120);
        bank.credit(1);
        bank.commit();
        System.out.println("bank.exact: " + bank.balance);
        try {
            bank.debit(2);
            System.out.println("bank.oneTooMany: none");
        } catch (AppSchedOverdrawn e) {
            System.out.println("bank.oneTooMany.class: " + e.getClass().getSimpleName());
        }
        System.out.println("bank.entries: " + bank.entries);
        System.out.println("bank.savepointsLeft: " + bank.savepoints.size());

        // Determinism: the whole schedule replayed a second time must give
        // the same order list, because async results are joined each tick.
        AppSchedScheduler again = new AppSchedScheduler(2, cooldowns.length, cooldowns);
        fill(again);
        for (int tick = 0; tick <= 14; tick++) {
            again.tick = tick;
            again.runTick();
        }
        again.shutdown();
        System.out.println("replay.sameOrder: " + again.order.equals(sched.order));
        System.out.println("replay.entries: " + again.order.size());

        long[] junk = { Long.MIN_VALUE, 0, 1, -1 };
        System.out.println("stats.min: " + Arrays.stream(junk).min().getAsLong());
        System.out.println("stats.max: " + Arrays.stream(junk).max().getAsLong());
        System.out.println("stats.hash: " + f("%08x", Arrays.hashCode(junk)));
        System.out.println("summary.executed: " + sched.executed);
        System.out.println("summary.done: 1");
    }
}