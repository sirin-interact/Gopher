package gopher.live;

import static gopher.value.Check.same;

import gopher.boot.HostContext;
import gopher.live.entity.EntityKinds;
import gopher.live.entity.Properties;
import gopher.live.inventory.Inventories;
import gopher.live.inventory.SlotNames;
import gopher.live.world.state.BlockStates;
import gopher.live.world.state.TileProperties;
import gopher.synth.MethodRef;
import gopher.synth.Synthesizer;
import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStreamReader;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassModel;
import java.lang.classfile.instruction.InvokeDynamicInstruction;
import java.lang.constant.ClassDesc;
import java.lang.constant.MethodTypeDesc;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.Arrays;
import java.util.Collection;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import org.bukkit.Bukkit;
import org.bukkit.OfflinePlayer;
import org.bukkit.World;
import org.bukkit.boss.BarColor;
import org.bukkit.boss.BarStyle;
import org.bukkit.entity.Player;
import org.bukkit.event.inventory.InventoryType;

/** Which methods of the live objects are left to the answer for methods that nobody has written. */
final class CoverageChecks {
    private static final Set<String> SEEN = new HashSet<>();

    private static final String NEEDED = "/gopher/live/needed-methods.txt";
    /** Scoreboards are not part of the core yet. */
    private static final Set<String> OPEN =
            Set.of("org/bukkit/Server.getScoreboardManager()Lorg/bukkit/scoreboard/ScoreboardManager;");

    private CoverageChecks() {}

    /** All others are left to the answer for methods that nobody has written. */
    public static void methodsThatManyPluginsCallAreWritten() throws ReflectiveOperationException, IOException {
        Collection<String> missing = missing();
        Files.write(HostContext.current().serverFolder().resolve("unwritten.txt"), missing);
        Set<String> needed = new TreeSet<>(missing);
        try (BufferedReader lines = new BufferedReader(new InputStreamReader(
                CoverageChecks.class.getResourceAsStream(NEEDED), StandardCharsets.UTF_8))) {
            needed.retainAll(lines.lines().toList());
        }
        same(OPEN, needed);
    }

    /** Owner, name and descriptor of every method that has no body of ours. */
    private static Collection<String> missing() throws ReflectiveOperationException {
        Set<String> missing = new TreeSet<>();
        Synthesizer synthesizer = HostContext.current().synthesizer();
        World world = Bukkit.getWorlds().getFirst();
        Player player = LiveChecks.player("Alice");
        OfflinePlayer stranger = Live.players().unknown(player.getUniqueId(), "Somebody");
        for (Object object : List.of(Bukkit.getServer(), Bukkit.getUnsafe(), world, world.getChunkAt(0, 0), world.getBlockAt(0, 0, 0),
                world.getWorldBorder(), world.getChunkAt(0, 0).getChunkSnapshot(), player, stranger,
                player.getInventory(), player.getOpenInventory(), Bukkit.getBanList(org.bukkit.BanList.Type.IP),
                Bukkit.getBanList(org.bukkit.BanList.Type.PROFILE), Bukkit.createBossBar("", BarColor.RED, BarStyle.SOLID),
                world.getBlockAt(0, 0, 0).getState())) {
            collect(object.getClass(), missing);
        }
        EntityKinds.classes(synthesizer).forEach(type -> collect(type, missing));
        BlockStates.classes().forEach(type -> collect(type, missing));
        for (InventoryType type : InventoryType.values()) {
            collect(Inventories.classFor(type), missing);
        }
        return missing;
    }

    private static void collect(Class<?> type, Set<String> missing) {
        for (Class<?> each = type; each != null; each = each.getSuperclass()) {
            if (!HostContext.current().loader().generates(each.getName()) || !SEEN.add(each.getName())) {
                continue;
            }
            ClassModel model = ClassFile.of().parse(HostContext.current().loader().classFile(each.getName()));
            model.methods().forEach(method -> method.code().ifPresent(code -> code.forEach(instruction -> {
                if (instruction instanceof InvokeDynamicInstruction call) {
                    boolean generic = call.bootstrapMethod().methodName().equals("generic");
                    String owner = (String) call.bootstrapArgs().get(generic ? 1 : 0);
                    String name = method.methodName().stringValue();
                    if (!generic || !covered(owner, name, method.methodTypeSymbol())) {
                        missing.add(owner.replace('.', '/') + "." + name + method.methodType().stringValue());
                    }
                }
            })));
        }
    }

    private static boolean covered(String owner, String name, MethodTypeDesc type) {
        MethodRef method = new MethodRef(owner, name, MethodType.methodType(
                typeOf(type.returnType()), Arrays.stream(type.parameterArray()).map(CoverageChecks::typeOf).toList()));
        return Properties.covers(method) || TileProperties.covers(method) || SlotNames.covers(method);
    }

    private static Class<?> typeOf(ClassDesc type) {
        try {
            return type.resolveConstantDesc(MethodHandles.privateLookupIn(CoverageChecks.class, MethodHandles.lookup()));
        } catch (ReflectiveOperationException e) {
            return Object.class;
        }
    }
}
