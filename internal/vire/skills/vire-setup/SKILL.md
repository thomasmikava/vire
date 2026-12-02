---
name: vire-setup
description: Set up Vire in this repository when asked to configure it or when a branch review has no Vire project config.
---
<!-- Installed by Vire -->

Run `vire init` if needed. Read `vire schema config`, the repository docs and manifests, existing test fixtures, and the project's run commands. Propose a `.vire/config.json` with the base, user-visible path patterns, and reproducible test startup, seed, roles, viewports, locales, clock, masks, and sweep scenarios where applicable. A project can derive its capture image from Vire's image and add its own dependencies. Configure commands as executable followed by arguments. Use per-OS overrides when genuinely needed.

Ask the project owner to confirm the proposal before writing or running project setup. Use synthetic data, environment variable names for secrets, and a disposable database file or directory under `VIRE_DATA_DIR`. The app and its commands see `VIRE_PORT` and `VIRE_CLOCK`. An app can point side effects at local catchers. The reviewer owns `.vire/config.local.json` and must approve the capture plan with Vire. If a role needs 2FA, use a configured test-account secret or a test-only switch. Ask the reviewer if neither exists.

Keep product maps in `.vire/flows/*.json`. Use `vire schema flow`, one small map per product area, stable node IDs, and nested maps for larger areas. Keep the skills, hook, project config, and maps in Git. Ignore local settings and reviews.
