package gopher.synth;

import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.reflect.Constructor;

/** Finds constructors of API classes, above all of events, whose parameters differ between versions of the API. */
public final class Constructors {
    private static final int IMPOSSIBLE = -1;

    private Constructors() {}

    /**
     * Returns a handle of exactly this type. Its parameters are, in order, all arguments that any version asks for. The
     * longest constructor that finds its own among them is used, and the rest is dropped at every call.
     */
    public static MethodHandle of(MethodType offered) {
        Constructor<?> best = null;
        int[] sources = null;
        int bestScore = IMPOSSIBLE;
        for (Constructor<?> constructor : offered.returnType().getConstructors()) {
            Class<?>[] wanted = constructor.getParameterTypes();
            int[][] scores = scores(wanted, offered);
            if (scores[0][0] == IMPOSSIBLE) {
                continue;
            }
            int score = wanted.length * (offered.parameterCount() + 1) + scores[0][0];
            if (score > bestScore) {
                best = constructor;
                bestScore = score;
                sources = sources(wanted, offered, scores);
            }
        }
        if (best == null) {
            throw new IllegalArgumentException("no constructor finds its parameters in " + offered);
        }
        return connect(best, sources, offered);
    }

    private static MethodHandle connect(Constructor<?> constructor, int[] sources, MethodType offered) {
        MethodType taken = MethodType.methodType(offered.returnType());
        for (int source : sources) {
            taken = taken.appendParameterTypes(offered.parameterType(source));
        }
        try {
            MethodHandle handle = MethodHandles.publicLookup().unreflectConstructor(constructor).asType(taken);
            return MethodHandles.permuteArguments(handle, offered, sources);
        } catch (IllegalAccessException e) {
            throw new IllegalArgumentException(constructor + " is not accessible", e);
        }
    }

    /** At [i][j], how many of the parameters from i on can have their exact type among the arguments from j on. */
    private static int[][] scores(Class<?>[] wanted, MethodType offered) {
        int[][] scores = new int[wanted.length + 1][offered.parameterCount() + 1];
        for (int i = wanted.length - 1; i >= 0; i--) {
            scores[i][offered.parameterCount()] = IMPOSSIBLE;
            for (int j = offered.parameterCount() - 1; j >= 0; j--) {
                scores[i][j] = Math.max(scores[i][j + 1], taking(wanted[i], offered.parameterType(j), scores[i + 1][j + 1]));
            }
        }
        return scores;
    }

    private static int taking(Class<?> wanted, Class<?> offered, int rest) {
        if (rest == IMPOSSIBLE || !wanted.isAssignableFrom(offered) && !offered.isAssignableFrom(wanted)) {
            return IMPOSSIBLE;
        }
        return wanted == offered ? rest + 1 : rest;
    }

    private static int[] sources(Class<?>[] wanted, MethodType offered, int[][] scores) {
        int[] sources = new int[wanted.length];
        int j = 0;
        for (int i = 0; i < wanted.length; i++) {
            while (taking(wanted[i], offered.parameterType(j), scores[i + 1][j + 1]) != scores[i][j]) {
                j++;
            }
            sources[i] = j++;
        }
        return sources;
    }
}
