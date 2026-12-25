# Faster CI

**Why:** a run took 4.5 to 7 minutes, and a merge waits for it again before it
deploys. The `server` job set the total: `internal/service` has 606 tests that
run one after another (191–294 s of a 265–410 s job).

**Goal:** about 3 to 3.5 minutes with every check still running.

**Approaches**

1. **Split `internal/service` over four jobs, each with its own Postgres
   (chosen).** No test changes. Locally all 606 tests passed this way.
2. `t.Parallel()`: the tests share a database and `platform_settings`, so it
   risks flaky tests.
3. Drop `-race` on pull requests: races would be found only after merging.

**Design**

- `scripts/ci/test-shard.sh` deals tests out by their place in the binary's
  list. It fails unless the shards hold each test exactly once and each test in
  the shard reported a result.
- `server` keeps the other packages, lint, vet, govulncheck, the build and the
  script tests. `lighthouse` leaves `web`, and takes the build with it.
- A new commit cancels the older run of the same pull request, never one on
  `main`: those deploy.
- The Go, Chromium, linter and Docker caches are saved on `main` only. npm's is
  still saved by a pull request that changes the lockfile.

**Left out:** Postgres without fsync (no difference locally), and skipping jobs
by changed path (web tests read server files). Requiring the checks in the
`main` ruleset is a separate step.
