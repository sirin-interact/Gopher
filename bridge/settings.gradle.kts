rootProject.name = "gopher-bridge"

rootDir.listFiles()!!
    .filter { it.resolve("build.gradle.kts").isFile }
    .sorted()
    .forEach { include(it.name) }
