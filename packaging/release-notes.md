This is an early version. Do not use it for a world you care about yet.

| System | File |
|---|---|
| Linux on x86-64 | `gopher-linux-amd64` |
| Linux on arm64 | `gopher-linux-arm64` |
| Windows on x86-64 | `gopher-windows-amd64.exe` |
| macOS on Apple silicon, not supported yet | `gopher-darwin-arm64` |

One file is the whole server. Start it in a terminal in an empty folder, on Linux and macOS after `chmod +x`. The first start only creates `eula.txt` and ends.

Gopher needs Java 25. The [instructions](https://github.com/sirin-interact/Gopher/blob/@VERSION@/packaging/README.md) cover the first start, the folder of a Paper server, systemd, Docker and Pterodactyl.

`gh attestation verify <file> --repo sirin-interact/Gopher` proves that a file was built from [these commits](https://github.com/sirin-interact/Gopher/commits/@VERSION@). `NOTICES.txt` has the licenses of the software inside.
