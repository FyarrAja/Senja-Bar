# Build Senja Bar

Windows x64, Go 1.23+, and Rust stable with the MSVC toolchain (WebView2 is required only for the legacy CSS comparison):

```powershell
go test ./...
cargo test --manifest-path rust/senja-update-protocol/Cargo.toml --locked
cargo test --manifest-path rust/senja-engine-core/Cargo.toml --locked
cargo test --manifest-path rust/senja-updater/Cargo.toml --locked
.\build.ps1
.\scripts\package-release.ps1 -Version 1.3.4
```

`package-release.ps1` generates executable metadata, validates dependency hashes, and writes Senja-Bar.exe, the portable ZIP and SHA256SUMS.txt under dist/. Tagged GitHub builds publish these assets plus the matching TranslucentTB source archive.

For a local DeepFilterNet3 microphone build, run `./build.ps1 -BuildDeepFilter` from PowerShell. The helper pins upstream DeepFilterNet v0.5.6 to commit `978576aa8400552a4ce9730838c635aa30db5e61`, verifies the model hash, builds Senja's Rust PCM bridge, and copies the DLL, model and licenses beside `Senja.exe`. A plain `./build.ps1` reuses local AI assets already in `native/bin`. This is a local test path; the release packaging script still produces the established RNNoise package until the AI build is validated for release. On the Mic page, **AI** selects DeepFilterNet3 and **Lite** selects RNNoise. The active processor is reported by the microphone worker.

The checked-in `native/bin/SenjaNoise.dll` is required for microphone processing; packaging validates its SHA-256 against `docs/RNNOISE-DEPENDENCY.json`. No virtual microphone is installed. To rebuild from included source/model data with Zig 0.15.2:

```powershell
.\scripts\build-neural-audio.ps1 -ZigExe C:\tools\zig\zig.exe
```

If rebuilding changes the hash, review the binary and update the dependency manifest before packaging. Version, provenance and license are in `native/rnnoise/README.md`. Set `SENJA_NEURAL_DLL` to the absolute DLL path to enable native model integration tests; hardware tests remain explicit opt-ins. `build.ps1` copies the DLL and license beside the engine.

The legacy internal source directory is `cmd/samar`. The engine is Go/Win32; the on-demand menu is GDI+ with per-pixel alpha. The updater is now built from `rust/senja-updater` as `Senja-Update.exe`; `cmd/updater` remains the Go behavior reference during migration. `Assets/menu.css` overrides the embedded CSS only on the legacy WebView2 path. Packaging initializes that override from the canonical `cmd/samar/ui/menu.css`.

To regenerate executable resources use `scripts/generate-resources.ps1`. To regenerate icons use Node.js with sharp and `node scripts/build-icons.cjs`.

`Senja.exe --native-preview` opens the native panel with simulated settings. `--native-check` uses its controls against the running engine; `--native-menu` exercises the actual tray positioning and dismissal path. `--css-preview` and `--css-check` retain the older WebView2 comparison. `--material-preview --background-only` opens a controlled multicolor surface; append `--light` for a bright contrast test. The browser gallery is a design reference, not proof of native backdrop behavior.
