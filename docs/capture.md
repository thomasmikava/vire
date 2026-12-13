# Reuse a capture setup

Use a profile when the same app, fixtures and services work for several reviews. The agent still writes scenarios for each change. The profile supplies only the setup.

After `vire diff`, list profiles and inspect the one that fits. Vire reports problems such as a missing local image or changed dependencies. Once the scenarios are recorded, publish the plan and run it.

```sh
vire capture profiles --branch feature/checkout
vire capture plan --branch feature/checkout --profile shop
vire capture --branch feature/checkout --wait
```

The plan keeps a copy of the selected setup and its input checks. Normal approval rules apply. Select the profile again to pick up edits. Use `vire capture plan --setup` with a JSON object on stdin to replace the setup for just this review. An empty object restores the project defaults.

Pick a setup that supports all affected apps before starting a long build. Changing the setup or image requires fresh results from every scenario. Adding a scenario to an unchanged setup only runs the pending cases. When one action has several consequences, capture them in the same run and link the evidence to each relevant item. Keep the claims separate.

## Make a profile

Save `shop.json` in `.vire/capture-profiles/` for the team or `.vire/reviews/.profiles/` for this machine. Use a different name for each profile. The `setup` fields follow `vire schema capture-setup`.

Keep reusable offline startup and synthetic fixture definitions separate from review scenarios. Check startup on both revisions before saving a local recipe. Leave out results, snapshots of live data, credentials and approvals. Each review plans its own assertions and gathers new evidence.

```json
{
  "description": "Shop app with synthetic orders and a local mail catcher",
  "setup": {
    "start": {"args": ["node", "app.mjs"]},
    "ready": "/health",
    "prepare": [{"args": ["node", "seed.mjs"]}]
  }
}
```

If an image includes preinstalled dependencies, pin `setup.captureImage` to the local image ID. Add both of these top-level fields.

- Set `reference` to the full Git commit ID used to prepare the image.
- Set `inputs` to repository-relative patterns such as `["**/package.json", "yarn.lock", ".yarn/**", "patches/**", ".node-version"]`. Include every file that affects the prebuilt dependencies. Generate clients from the checked-out schema each time or include the schema in the inputs.

Vire compares those paths with the merge base and head, including a saved working snapshot. If either side differs, refresh the dependencies or use a one-off setup that handles each side separately. Vire can only check the inputs you list.

## Change test data while a page is open

Use a `fixture` step for a synthetic event from outside the current page, such as another person publishing a draft. Keep the event in the scenario so it can change without rebuilding the app. The step waits for the command to finish before the browser continues.

```json
{
  "id": "published",
  "kind": "web",
  "title": "A reader refreshes the list after publication",
  "route": "/library",
  "writes": true,
  "steps": [
    {"action": "wait", "target": "main"},
    {"action": "fixture", "args": ["node", "fixtures/publish.mjs"]},
    {"action": "click", "target": "#refresh"},
    {"action": "wait", "target": "[data-loaded]"},
    {"action": "shot", "title": "List after refresh"}
  ]
}
```

The fixture runs in the same sandbox as the app with the scenario’s `VIRE_DATA_DIR` and `VIRE_PORT`. Use a current worker and isolated data with no host environment, outside services or account overrides. Vire shows the arguments in the plan, so keep them free of secrets. Any change to them changes the plan. A nonzero exit fails the attempt.

Apply the same input on both sides. Exercise the real application behavior being compared. Don’t write the expected result, change app code or inject browser content. Report the simulated event separately from what the app actually showed.

## Reuse a slow build

For a deterministic build in a custom `checkout` command, set `cacheBuild` to `true` in the setup. Use a current Vire capture image. The command always extracts `VIRE_SOURCE_ARCHIVE` and checks prerequisites. It can then follow this pattern inside the sandbox.

```sh
if [ -n "${VIRE_BUILD_INPUT:-}" ]; then
  tar -xzf "$VIRE_BUILD_INPUT"
else
  ./build.sh
  if [ -n "${VIRE_BUILD_OUTPUT:-}" ]; then
    tar -czf "$VIRE_BUILD_OUTPUT" dist/
  fi
fi
```

Keep only build products in the bundle. Exclude credentials, accounts, sessions, databases and results. Vire requires isolated data without passed environment variables, external services or account overrides. Each review stores at most one bundle per side, up to 128 MiB each. A hit requires the same Git commit, archive contents, local image ID and effective configuration. The runner gets a read-only file after a checksum check. A missing or damaged bundle causes a fresh build.

## Diagnose a retry

Run `vire capture status --branch feature/checkout` to see the current run and up to five recent runs. Check why a scenario ran, which revision failed, the step, exit code and timings in milliseconds. The two sides run concurrently. Use `durationMs` for elapsed time. Older runner images may lack attempt details.

If a browser wait times out in an isolated run, the current status may point to a private preview with form fields and configured masks hidden. The next run clears it. Use the preview to diagnose the state. Only a successful capture can verify a claim.

When an isolated checkout exits with code 137, its process may have been killed under memory pressure. Vire gives that checkout one more attempt after both sides finish. The side’s `firstCheckout` records the original exit code and checkout time. This retry only applies before any tests ran on that side. The original deadline still applies.

Fix the cause and run `vire capture` again for pending scenarios. Add `--rerun` to repeat all scenarios with fresh data. Both paths can reuse a matching build and still run each selected check twice per applicable side.
