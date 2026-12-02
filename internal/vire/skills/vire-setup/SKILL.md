---
name: vire-setup
description: Establish reusable Vire defaults when asked to configure a project.
---
<!-- Installed by Vire -->

Run `vire init` if needed. Init targets existing `.agents/` and `.claude/` directories at the repo root. Read `vire schema config`, the repository docs and manifests, existing test fixtures, and the project's run commands. Propose a `.vire/config.json` with the base, user-visible path patterns, and reproducible test startup, seed, roles, viewports, locales, clock, masks, and sweep scenarios where applicable. A project can derive its capture image from Vire's image and add its own dependencies. Configure commands as executable followed by arguments. Use per-OS overrides when genuinely needed.

For a single review, follow “Work out how to capture the app” in the review skill and pass the proposed setup through `vire capture plan --setup`. A project config is optional for that workflow.

Set `visualPaths` for sources that can materially change screens, including templates, styles, and relevant component paths. Keep API schemas and migrations in `visiblePaths`. A project with no graphical surfaces can set `visualPaths: []`.

For a UI review, look for a route or component preview with synthetic data before falling back to the diff. Reuse an existing preview, browser fixture, or a harness that mounts the real component from each revision. Keep fixtures consistent across the comparison and say which services are mocked. Serve the app’s normal public assets in the capture environment and list essential web fonts in `webFonts` using CSS font shorthand.

Ask the project owner to confirm the proposal before writing or running project setup. Use synthetic data, environment variable names for secrets, and a disposable database file or directory under `VIRE_DATA_DIR`. The app and its commands see `VIRE_PORT` and `VIRE_CLOCK`. An app can point side effects at local catchers. The reviewer owns `.vire/config.local.json` and decides in Vire whether to allow an individual plan or automatic sandbox runs for the repository. If a role needs 2FA, use a configured test-account secret or a test-only switch. Ask the reviewer if neither exists.

Keep product maps in `.vire/flows/*.json`. Use `vire schema flow`, one small map per product area, stable node IDs, and nested maps for larger areas. Keep the skills, any installed hook, project config, and maps in Git. Ignore local settings and reviews.
