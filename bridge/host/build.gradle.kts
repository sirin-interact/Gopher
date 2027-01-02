import java.net.HttpURLConnection
import java.net.URI
import java.security.MessageDigest
import java.util.HexFormat
import org.gradle.api.tasks.testing.logging.TestExceptionFormat

val paperApis = linkedMapOf(
    "26.4.1" to "26.4.1.build.91-beta",
    "26.3" to "26.3.build.278-stable",
    "26.2" to "26.2.build.135-stable",
    "26.1.2" to "26.1.2.build.74-stable",
    "1.21.11" to "1.21.11-R0.1-20261212.192922-92",
)
val currentApi = paperApis.keys.first()

// What plugins expect on the class path of a server although paper-api does not depend on it.
val serverLibraries = listOf(
    "io.netty:netty-codec-http:4.2.19.Final",
    "io.netty:netty-handler:4.2.19.Final",
    "io.netty:netty-transport-native-epoll:4.2.19.Final:linux-x86_64",
    "io.netty:netty-transport-native-epoll:4.2.19.Final:linux-aarch_64",
    "io.netty:netty-transport-native-kqueue:4.2.19.Final:osx-x86_64",
    "io.netty:netty-transport-native-kqueue:4.2.19.Final:osx-aarch_64",
    "org.apache.logging.log4j:log4j-core:2.26.0",
    "org.apache.logging.log4j:log4j-slf4j2-impl:2.26.0",
    "commons-lang:commons-lang:2.6",
    "org.apache.commons:commons-lang3:3.22.0",
    "commons-io:commons-io:2.22.0",
    "com.googlecode.json-simple:json-simple:1.1.1",
    "org.xerial:sqlite-jdbc:3.55.0.0",
    "com.mysql:mysql-connector-j:26.10.0",
    "io.leangen.geantyref:geantyref:1.3.16",
    "net.kyori:ansi:1.1.1",
    "org.ow2.asm:asm-commons:9.11.1",
)

/** Those that differ between the versions. */
fun ownLibraries(version: String) = listOfNotNull(
    "net.kyori:adventure-text-serializer-ansi:" + if (version == "1.21.11" || version.startsWith("26.1")) "4.26.1" else "5.2.0",
    "org.spongepowered:configurate-yaml:4.2.0".takeUnless { version.startsWith("26.4") },
)

fun runtimeName(version: String) = "server" + version.replace(".", "_")

for ((version, artifact) in paperApis) {
    configurations.create(runtimeName(version)) {
        isTransitive = true
        exclude("junit")
        exclude("org.hamcrest")
        attributes.attribute(Usage.USAGE_ATTRIBUTE, objects.named(Usage.JAVA_RUNTIME))
    }
    dependencies.add(runtimeName(version), "io.papermc.paper:paper-api:$artifact")
    (serverLibraries + ownLibraries(version)).forEach { dependencies.add(runtimeName(version), it) }
}

sourceSets.main {
    java.srcDir("src/gen/java")
}

configurations.testImplementation {
    extendsFrom(configurations[runtimeName(currentApi)])
}

dependencies {
    compileOnly("io.papermc.paper:paper-api:${paperApis[currentApi]}")
    compileOnly("org.apache.logging.log4j:log4j-core:2.26.0")
    compileOnly("io.netty:netty-transport:4.2.19.Final")
    compileOnly("org.apache.maven.resolver:maven-resolver-api:1.9.18")
    compileOnly("org.apache.httpcomponents:httpclient:4.5.14")

    testImplementation(platform("org.junit:junit-bom:6.1.3"))
    testImplementation("org.junit.jupiter:junit-jupiter")
    testRuntimeOnly("org.junit.platform:junit-platform-launcher")
}

tasks.compileJava {
    // sun.misc.Signal has no replacement, and its warning cannot be switched off in the source.
    options.compilerArgs.add("-XDignore.symbol.file")
}

tasks.jar {
    archiveFileName = "gopher-host.jar"
    manifest.attributes("Main-Class" to "gopher.boot.launch.Launcher")
}

val testPlugins = mapOf(
    "plain" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "paper" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "rules" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "rude" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "stage" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "gallery" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "scholar" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "easel" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "patient" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "porter" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "witness" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "grotto" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "ear" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "eye" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "mason" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "owl" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "doorman" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "usher" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "snoop" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "tickets" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "lurker" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "clerk" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "herder" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "janitor" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "gauge" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "bazaar" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "juggler" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "tinker" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "founder" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "herald" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "scribe" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "surveyor" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "stranger" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "wrecker" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "sceptic" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "ranger" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "tattler" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "keeper" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "steward" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "planter" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "zookeeper" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "digger" to "io.papermc.paper:paper-api:${paperApis["1.21.11"]}",
    "old" to "com.destroystokyo.paper:paper-api:1.12.2-R0.1-20190714.184133-413",
    "middle" to "com.destroystokyo.paper:paper-api:1.16.5-R0.1-20211218.082619-371",
)

val testPluginJars = testPlugins.map { (name, api) ->
    val sources = sourceSets.create("${name}Plugin") {
        java.setSrcDirs(listOf("src/testPlugins/$name/java"))
        resources.setSrcDirs(listOf("src/testPlugins/$name/resources"))
    }
    dependencies.add(sources.compileOnlyConfigurationName, api)
    tasks.named<JavaCompile>(sources.compileJavaTaskName) {
        options.compilerArgs = listOf("-Xlint:none")
        options.release = if (name == "old" || name == "middle") 8 else 21
    }
    tasks.register<Jar>("${name}PluginJar") {
        from(sources.output) { exclude("net/minecraft/**", "org/bukkit/craftbukkit/**") }
        archiveFileName = "$name.jar"
        destinationDirectory = layout.buildDirectory.dir("testPlugins")
    }
}

dependencies {
    "paperPluginCompileOnly"(sourceSets["plainPlugin"].output)
    "janitorPluginCompileOnly"("org.apache.logging.log4j:log4j-core:2.26.0")
    "snoopPluginCompileOnly"("io.netty:netty-transport:4.2.19.Final")
    "ticketsPluginCompileOnly"("io.netty:netty-transport:4.2.19.Final")
    "lurkerPluginCompileOnly"("io.netty:netty-transport:4.2.19.Final")
}

/** Lists the class path of one server version, which is too long for a command line. */
abstract class ListClasspath : DefaultTask() {
    @get:Classpath
    abstract val classpath: ConfigurableFileCollection

    @get:OutputFile
    abstract val list: RegularFileProperty

    @TaskAction
    fun write() = list.get().asFile.writeText(classpath.files.joinToString("\n"))
}

val classpathLists = paperApis.keys.map { version ->
    tasks.register<ListClasspath>("list${runtimeName(version)}") {
        classpath.from(configurations[runtimeName(version)])
        list = layout.buildDirectory.file("classpaths/$version.txt")
    }
}

tasks.test {
    useJUnitPlatform()
    testLogging.exceptionFormat = TestExceptionFormat.FULL
    maxHeapSize = "768m"
    dependsOn(testPluginJars)
    inputs.files(classpathLists)
    inputs.property("packs", providers.environmentVariable("GOPHER_PACKS").orElse(""))
    inputs.property("plugins", providers.environmentVariable("GOPHER_PLUGINS").orElse(""))
    systemProperty("gopher.test.versions", paperApis.keys.joinToString(","))
    systemProperty("gopher.test.build", layout.buildDirectory.get().asFile.path)
    systemProperty("gopher.test.host", (sourceSets.main.get().output + sourceSets.test.get().output).asPath)
    systemProperty("gopher.test.starts", providers.gradleProperty("starts").getOrElse("20"))
    systemProperty("junit.jupiter.execution.parallel.enabled", "true")
    systemProperty("junit.jupiter.execution.parallel.mode.default", "same_thread")
    systemProperty("junit.jupiter.execution.parallel.config.strategy", "fixed")
    systemProperty("junit.jupiter.execution.parallel.config.fixed.parallelism", "3")
}

/** Writes the lists of jars that the launcher fetches. Run it after changing a version above. */
abstract class WriteClasspaths : DefaultTask() {
    @get:Internal
    abstract val repositories: ListProperty<String>

    @get:Internal
    abstract val classpaths: MapProperty<String, Map<String, File>>

    @get:OutputDirectory
    abstract val folder: DirectoryProperty

    @TaskAction
    fun write() {
        classpaths.get().forEach { (version, jars) ->
            val lines = jars.toSortedMap().map { (path, file) ->
                val hash = MessageDigest.getInstance("SHA-256").digest(file.readBytes())
                "${HexFormat.of().formatHex(hash)} ${file.length()} $path ${repositoryOf(path)}"
            }
            folder.get().file("$version.txt").asFile.writeText(lines.joinToString("\n", postfix = "\n"))
        }
    }

    private fun repositoryOf(path: String) = repositories.get().first { repository ->
        val connection = URI(repository + path).toURL().openConnection() as HttpURLConnection
        connection.requestMethod = "HEAD"
        connection.setRequestProperty("User-Agent", "Gopher")
        connection.responseCode == 200
    }
}

fun mavenPath(artifact: ResolvedArtifactResult): String {
    val id = artifact.id.componentIdentifier as ModuleComponentIdentifier
    val folder = id.version.replace(Regex("\\d{8}\\.\\d{6}-\\d+$"), "SNAPSHOT")
    return "${id.group.replace('.', '/')}/${id.module}/$folder/${artifact.file.name}"
}

tasks.register<WriteClasspaths>("writeClasspaths") {
    repositories = listOf("https://repo.maven.apache.org/maven2/", "https://repo.papermc.io/repository/maven-public/")
    folder = file("src/main/resources/gopher/classpath")
    for (version in paperApis.keys) {
        classpaths.put(version, configurations.named(runtimeName(version)).flatMap { configuration ->
            configuration.incoming.artifacts.resolvedArtifacts.map { artifacts ->
                artifacts.associate { mavenPath(it) to it.file }
            }
        })
    }
}
