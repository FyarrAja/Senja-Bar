# Senja Bar

Senja is a local Windows desktop utility for taskbar appearance, protected background resource management, device diagnostics, and local microphone processing. The user wants a cohesive application with its own engines, rather than a dashboard of third-party installers.

## Product facts
- Native Win32/GDI+ interface; Duty Lamora-inspired matte slate surfaces, rounded corners, subtle geometric motifs, Senja's sunset mark, and a blue selection accent form the established identity.
- RAM management trims eligible background working sets. CPU management applies/restores EcoQoS. Neither feature promises lower committed memory, higher clocks, or guaranteed FPS.
- Foreground apps, games, security-critical processes, active audio sessions and fullscreen usage are protected by the resource policy.
- System telemetry, diagnostics, ping/DNS tests, storage analysis and standard power-plan changes are implemented in Senja through Windows APIs and the Go standard library.
- Advanced Windows servicing still uses Windows' own tools. Their origin and administrative requirements are explicit.
- The Mic engine is Senja code: noise gate, high-pass, optional bass body and peak control. The UI provides separate opt-in local self-monitoring and routing of processed audio into an already installed VB-CABLE playback endpoint. The user selects its recording endpoint in FiveM/Discord. Senja does not upload audio.
- A local AI microphone mode can use the bundled DeepFilterNet3 Rust bridge and model when those files are present; Lite uses RNNoise. Both process audio on the device. The worker reports which engine is actually active. DeepFilterNet3 is currently a local test build, not a published Senja release.
- A Senja virtual microphone driver is not implemented or signed. Do not present it as installed. The optional route uses an already installed VB-CABLE; no third-party cable installer is bundled. Real call reception and acoustic quality are not established by format-query tests.
- Legacy taskbar helper DLLs and optional CSS/WebView paths remain in the repository; the whole application is not being represented as free of all third-party code.

## Delivery
Preserve user preferences and existing uncommitted work. Public releases use the tagged GitHub workflow after the user requests publication. Do not change local startup registrations merely to publish a release.
