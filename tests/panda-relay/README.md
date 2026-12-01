# panda-relay VM test fixtures

Used by `tests/panda-relay.nix` (`checks.x86_64-linux.panda-relay`).

The relay is the module's default bundle, `components/pandacode-host/pandaos-relay.mjs`
(vendored from PandaCode's `relay/`, `npm run build:selfhost`; relay 1.0.0, sha256
`05c2d496a5bb6f03b4111d5b17f442d75937a1d144c59c0952fa121b07160495`), so the test runs exactly
what `services.pandacode-host.relay = "self"` ships, including `--secret-file
/run/panda-relay/relay-secret`.

- `fake-pandacode.mjs`: a stand-in for `pandacode serve` that speaks the relay
  contract: `--device-json [--device-name N]` (prints the device the admin
  socket's `sign-in-host` takes, id and key kept in `~/.fake-pandacode-device.json`),
  `--sign-in --relay-token-file F` (checks `GET /v1/devices` lists that device
  under that key, refuses `--device-name` and `--pair-code-file` with it, as
  PandaCode does), `--sign-in --pair-code-file F` (`POST /v1/auth/code`), and
  the host WebSocket with pings. Device grants are real state, in PandaCode's
  own file and shape (`~/.local/share/ai.pandacode.desktop/connect-grants.json`,
  0600, `{"devices": {ID: {scope, fingerprint, name, offer?}}}`, so
  `panda-connect revoke --block`, which writes a blocked entry there itself, is
  checked against it) with PandaCode's output and exit codes: `--devices
  [--json]`, `--grant ID view|control|full [--json]` (refused for a device with
  no key on record), `--revoke ID [--json]` (back to pending, a blocked device
  too); a blocked device stays blocked whatever its key; `--test-ask ID` (fake only) plays
  the device opening the host, so the host records it as pending (again, with
  a new key). While `~/.fake-pandacode-fail-sign-in` exists (a test knob),
  `--sign-in --relay-token-file` fails before saving anything, so the earlier
  sign-in stays. Unknown flags and stray words exit 2 instead of hosting. The
  pinned PandaCode AppImage predates `--device-json` and `--relay-token-file`.
  Like PandaCode, with `PANDACODE_RELAY_SOCKET` every call and the WebSocket go
  through the relay's host socket (a missing socket is an error, never a TCP
  fall back); its device key is a real X25519 key, so a token-file sign-in
  there checks the relay publishes the token's `relay.proofKey` and answers
  `POST /v1/relay/attest` for it, and records `ownRelay` {account, relay,
  socket, proofKey} in `~/.local/share/ai.pandacode.desktop/remote.json`.
  Hosting through that socket after a fresh attestation, it applies the
  relay's `hostGrant` Control offers (every 2 s) to devices it has no decision
  for (never a blocked one), logging `serve: relay attested` / `applied the relay's Control offer`;
  otherwise `serve: not applying grant offers: <why>`.
- `pair-client.mjs`: a PandaCode device plus the owner's browser: starts a
  pairing (`--secret=S` sends the relay's connect secret, as PandaCode does
  after reading `/run/panda-relay/relay-secret` over SSH; use the `=` form, a
  base64url secret may start with `-`), loads the `/connect`
  page, submits it (with a code from `panda-connect pair`, or without one
  when the page is codeless) with its CSRF token and cookie, and polls
  `/v1/auth/pair`. `--socket PATH` talks to a Unix socket (tunnel or proxy),
  `--xff ADDR` / `--xfp PROTO` send `X-Forwarded-For` / `X-Forwarded-Proto`,
  `--device-id UUID` reuses a device id (a new start replaces that client's
  earlier request, under the 3-pending-per-client cap), `--peek` stops after
  reading the page ("Requested from", "Relay ID", whether its cookie is
  `Secure`, whether it names `panda-connect approve <request-id>` (`approveHint`),
  the root command `sudo panda-connect approve <request-id> --grant control`
  (`rootHint`), and whether it still offers a grant button (`grantButton`, it
  must not)). `--forge-grant` submits the old *Approve and grant Control*
  (`action=approve-grant`), which must only sign the device in; the JSON line
  carries `deviceId` and `/v1/auth/pair`'s `hostGrant`. `--request-file F
  --code-file F` is the bound-code path: once the page is loaded it writes the
  request id to the first file and waits for the code `panda-connect approve
  <id>` printed in the second. `--request-file F --await-root` is root's
  path: it writes the request id, submits nothing and polls `/v1/auth/pair`
  until `sudo panda-connect approve <id> --grant control` approved it. Prints one JSON line (with the page's `error`
  line after a refused submit); a refused start prints `{"start": <status>,
  "approved": false, "error"}`.
- `impostor.mjs` (inline in `panda-relay.nix`): what a local user could run on
  `127.0.0.1:8790` while the relay is down: logs every request and answers with
  a Control offer. The test checks the host never contacts it.
- `drift.test.mjs` (`node --test tests/panda-relay/drift.test.mjs`; no VM):
  the vendored bundle's sha256 against the pin in `relay.nix` (and the one
  quoted above and in `docs/agents.md`), the tunnel socket and the
  `relay-id`/`relay-secret` names against what the PandaCode client derives,
  `relay.nix`'s serve flags and the admin commands PandaOS runs against
  the vendored bundle's `--help`, and the host socket wiring (path, group,
  `PANDACODE_RELAY_SOCKET` in the host's environment, the enrollment keeping
  `relay`, `pandacode-host` bound to `panda-relay`), that the page grants
  nothing itself, and `panda-connect.sh` run with fakes: `approve` on a
  codeless request goes to the relay's admin `approve --grant control|none`
  (on any other it mints a bound code and then grants), `revoke --block`
  writes a blocked entry into `connect-grants.json` (and refuses a file that is
  no grants store), plain `revoke` leaves a blocked device blocked. With `PANDACODE_CHECKOUT=/path/to/pandacode`
  it also compares them with that checkout's `relay/selfhost/options.ts`,
  `src-tauri/src/remote/config.rs` (tunnel and host socket defaults),
  `src-tauri/src/headless.rs`, `src-tauri/src/remote/grants.rs` (the grants file
  name, shape and lock that `revoke --block` writes) and built `relay/selfhost/dist/pandaos-relay.mjs`;
  without it those parts are skipped. CI (`.github/workflows/unit-checks.yml`,
  job `panda-relay`) checks out the PandaCode commit pinned in
  `pandacode-rev` (one line, a 40-hex sha; anything else fails the job),
  builds its bundle (`npm ci && npm run build:selfhost` in `relay/`) and runs
  it with `PANDACODE_CHECKOUT` and `PANDACODE_REQUIRE_BUNDLE=1` (a missing
  bundle fails instead of skipping). After re-vendoring, pin the commit the
  bundle was built from.
