## Download

| System | File |
|---|---|
| Linux on x86-64 | `gopher-linux-amd64` |
| Linux on arm64 | `gopher-linux-arm64` |
| Windows on x86-64 | `gopher-windows-amd64.exe` |
| macOS on Apple silicon | `gopher-darwin-arm64` |

One file is the whole server, for Minecraft 1.21.11, 26.1.2, 26.2, 26.3 and 26.4.1. Put it into an empty folder or into that of your Paper server, and start it. [Getting started](https://github.com/sirin-interact/Gopher/blob/@VERSION@/docs/getting-started.md) has every step, also for systemd, Docker and Pterodactyl.

`gopher update` replaces an older version by the newest one. Then run `gopher provision` in the folder of the server before you restart it: it downloads what the new version needs while the old one still runs. `NOTICES.txt` has the licenses of the software inside, and `gh attestation verify <file> --repo sirin-interact/Gopher` proves that a file was built from this repository.
