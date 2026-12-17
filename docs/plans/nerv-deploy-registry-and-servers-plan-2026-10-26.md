# Plan: `nerv deploy` publishes the release without deploying to servers

Requested by a consumer repository, against nerv 5.1.0.

## Goal

`nerv deploy` must do the release and nothing else:

1. Push the release commit, the tag and the channel note.
2. Publish the artifacts the release generated, when there are any (for example, the images declared in `release.projects[].images`, pushed to their registry).
3. Create the git host release (GitHub).

Rolling the new version out to the consumer's servers is a **separate process**, run by a different tool. It must not be part of `nerv deploy`. Today it has to be, because publishing the artifacts is only reachable through a server target.

## Problem

- Artifact publishing lives only in a target's `publish` operation. The only shipped target that pushes images (`deploy-ssh-compose`) also runs `deploy` and `verify` against a server.
- With no target configured, the steps are `push` and `release`. The images built by `nerv release` stay in the artifact (`outputs/*.tar`) and never reach the registry.
- `deploy-bash` can publish through `publish_script`, but it requires a `script` for `deploy`. A consumer that wants no deploy has to commit a no-op script just to fill the slot.
- The host release runs after every target's `verify`. A server failure therefore also blocks the GitHub release, even though the tag and the image are already public.

### Observed on 2026-10-26

Targets were `deploy-ssh-compose` only because that was the way to get the image into GHCR. Result of `nerv deploy --artifact .nerv/artifacts/<project>/1.2.1 --yes --json`:

| Step | Status |
|---|---|
| push | done (branch, tag `v1.2.1`, note) |
| publish:production | done |
| deploy:production | failed, on a server the consumer never meant nerv to touch |
| verify:production, release | not-run: the GitHub release was never created |

## Proposed change

### 1. A core `publish` step, independent of targets (recommended)

Publishing the release's artifacts is part of the release, not of a deployment environment, so it belongs in `nerv deploy` itself.

**Steps:** `verify-artifact`, `clone`, `commit`, `tag`, `notes`, `push`, **`publish`**, `deploy:<target>`/`verify:<target>` (only when targets exist), `release`.

**`publish`, for images:** for each `outputs/*.tar` of the manifest, run `docker load -i <tar>`. Then, for each entry of the manifest's `images` (version, channel and `latest` tags, as recorded by `nerv release`), run `docker push <image>`.

- Nothing to publish: the artifact has no `images` and no other publishable outputs, so the step is `skipped`.
- Reruns: re-pushing an image tag that is already in the registry with the same digest is a no-op. Reruns stay safe.

**Preflight:** when the artifact has images, require `docker` and check that each image's registry has credentials in the docker config. Fail before anything is pushed, with an actionable message such as `run docker login ghcr.io`.

**Configuration:** none required. An optional switch keeps today's behavior for anyone who publishes from a target:

```yaml
deploy:
  host: github
  publish: true        # default true: push the artifact's images in the core publish step
  targets: []          # optional; server rollout may live outside nerv
```

When `publish: true` is set together with a target that also publishes, the core step pushes once. The target's `publish` should then be skipped, or documented as redundant.

**Other artifact types:** NuGet and npm packages in `outputs/` would follow the same pattern later, per output type. They are out of scope for the first version; images are enough for this consumer.

### 2. Alternative: a publish-only target provider (`deploy-registry`)

Use this only if the core step is not wanted.

- `publish`: the same `docker load` and `docker push` steps as `deploy-ssh-compose`.
- `deploy` and `verify`: `not_implemented`, reported as `skipped`.
- `requires: [docker]`, with no config keys.

It works, but it models "publish the release" as a deployment environment. That is the confusion this plan wants to remove, so option 1 is preferred.

### 3. Release ordering

Create the git host release right after `push` and `publish`, before or independently of any target's `deploy` and `verify`. The tag and the artifacts are public at that point. A failing server target must not leave the release missing.

## Tests to add in nerv

- **Artifact with images, no targets:**
  - The steps are `push`, `publish` (done) and `release` (done).
  - `docker load` runs once per tar, and `docker push` once per manifest image: version, channel or `latest`.
- **Artifact without images:** `publish` is `skipped` and `release` is done.
- **Dry run:** `publish` is shown as `dry-run`, and no `docker` command runs.
- **Preflight:**
  - Missing `docker` is refused when the artifact has images, and passes when it has none.
  - A registry without credentials is refused before `push`.
- **Rerun after a failure past `publish`:** already-pushed tags and images are skipped or reused, and the run resumes.
- **`publish: false`:** the core step is skipped and today's target-based publishing still works.
- **Ordering:** a failing `deploy:<target>` still leaves `release` done.

## Acceptance for the consumer

With this configuration:

```yaml
deploy:
  host: github
```

`/deploy:run` on a `main` artifact must:

- push the release commit, the tag and the note;
- push `ghcr.io/<org>/<image>:<version>` and `:latest`;
- create the GitHub release;
- connect to no server.

The rollout to the servers is then done with the consumer's own tool.
