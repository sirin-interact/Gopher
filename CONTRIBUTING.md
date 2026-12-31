# Contributing

Small fixes can go straight into a pull request. For anything larger, open an issue first, so that nobody works on the same thing.

- Never copy or translate code of Minecraft, Paper, Spigot or CraftBukkit, and do not look into their decompiled sources for a change here. Learn how something behaves from the game, its data files or the wiki. We cannot take changes that were made in another way.
- A fix comes with a test that fails without it.
- Subjects of commits follow [Conventional Commits](https://www.conventionalcommits.org) and have less than 72 characters. The release notes are made of them, so write what an owner notices: `fix(redstone): let observers see comparators`.

Building needs Go 1.26 and JDK 25:

```sh
go vet ./...
go test ./...
cd bridge && ./gradlew build
packaging/build.sh dev
```

After a change of `bridge.idl`, `bridge/helper` or `bridge/extractor` run `go generate ./...` and commit the result.

For changes to packets or the plugin pipeline, [packetcheck](tools/packetcheck/README.md) checks which scenarios actually ran
and compares the observations of two builds. The public checks run without game files.

Tests that need files of Minecraft are skipped unless `GOPHER_MOJANG` names a folder with `<version>/server.jar` from Mojang. For 1.21.11 it also needs `server_mappings.txt`. CI does not have them, so run `go test ./cmd/gopher` with them when you change how the server behaves.
