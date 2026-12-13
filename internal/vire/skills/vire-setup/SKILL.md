---
name: vire-setup
description: Establish reusable Vire defaults when asked to configure a project.
---
<!-- Installed by Vire -->

Run `vire init` if needed. Init targets existing `.agents/` and `.claude/` directories at the repo root. Read `vire schema config`, the repository docs and manifests, existing test fixtures, and the project's run commands. Propose a `.vire/config.json` with the base, user-visible path patterns, and reproducible test startup, seed, roles, viewports, locales, clock, masks, and sweep scenarios where applicable. A project can derive its capture image from Vire's image and add its own dependencies. Configure commands as executable followed by arguments. Use per-OS overrides when genuinely needed.

For recurring setups use a named profile. Read `vire capture profiles --branch BRANCH` after `vire diff`. Keep shareable JSON in `.vire/capture-profiles/NAME.json` or machine-local JSON in `.vire/reviews/.profiles/NAME.json`. Give each profile a short `description` of supported tasks and a `setup` matching `vire schema capture-setup`. Use `reference` (full commit ID) and `inputs` (repository-relative glob list) together to check fixed dependencies on both sides. Include all manifests, patches, toolchain files and lockfiles used to build the image. Pin the image by content ID locally. Generate any client from the exact schema or guard the schema too. Keep test cases and verdicts outside profiles. Publish with `vire capture plan --branch BRANCH --profile NAME` and let Vire apply approval rules.

For slow offline checkouts that build deterministic files, opt in with `cacheBuild:true`. The checkout command still extracts the exact source and validates prerequisites. If `VIRE_BUILD_INPUT` is set, restore only the declared build outputs from this read-only file inside the sandbox. Otherwise build normally and optionally write one bundle up to 128 MiB to `VIRE_BUILD_OUTPUT` when set. Never include credentials, test data, database contents, sessions or results. Keep normal capture without a cache working. Confirm that repeated fresh runs produce the same evidence.

For a single review, follow “Work out how to capture the app” in the review skill and pass the proposed setup through `vire capture plan --setup`. A project config is optional for that workflow.

Set `visualPaths` for sources that can materially change screens, including templates, styles, and relevant component paths. Keep API schemas and migrations in `visiblePaths`. A project with no graphical surfaces can set `visualPaths: []`.

For a UI review, look for a route or component preview with synthetic data before falling back to the diff. Reuse an existing preview, browser fixture, or a harness that mounts the real component from each revision. Keep fixtures consistent across the comparison and say which services are mocked. Serve the app’s normal public assets in the capture environment and list essential web fonts in `webFonts` using CSS font shorthand.

Ask the project owner to confirm the proposal before writing or running project setup. Use synthetic data, environment variable names for secrets, and a disposable database file or directory under `VIRE_DATA_DIR`. The app and its commands see `VIRE_PORT` and `VIRE_CLOCK`. An app can point side effects at local catchers. The reviewer owns `.vire/config.local.json` and decides in Vire whether to allow an individual plan or automatic sandbox runs for the repository. If a role needs 2FA, use a configured test-account secret or a test-only switch. Ask the reviewer if neither exists.

When authorized to prepare test resources outside Vire’s capture sandbox, open the saved review and register resources from its linked Git worktree. Add `--working` for a working-tree review.

- Run `vire resource prepare --kind scratch --label "Test database"` before writing scratch data. Put test files under the returned `path`.
- For a dedicated local Docker container or volume, use `--kind docker-container` or `--kind docker-volume`. Create it with the returned `name`, `label` (pass it to Docker with `--label`), and `host` (pass it to Docker with `--host`). Use the resources only for this review worktree.
- Call `vire resource ready --id ID` once test setup is done and the resource can safely be cleaned later. If creation stopped before producing a resource, call `vire resource cancel --id ID`.
- On macOS and Linux, start a foreground server with `vire resource run --label "Test app"`, passing a JSON array with the executable and arguments on stdin. The command keeps running with the server, and Vire can stop its process group during cleanup. The process receives its own `VIRE_DATA_DIR`.
- List resources with `vire resource list`. Use `--kind manual` for test resources that require separate cleanup, such as a standalone database. Give each a descriptive label. Use `vire resource finish --id ID` after cleaning up a manual resource.

Keep product maps in `.vire/flows/*.json`. Use `vire schema flow`, one small map per product area, stable node IDs, and nested maps for larger areas. Keep the skills, any installed hook, project config, and maps in Git. Ignore local settings and reviews.
