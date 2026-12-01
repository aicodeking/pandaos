// Drift between PandaOS's relay wiring (components/pandacode-host) and what it talks to:
// the vendored pandaos-relay bundle and, with PANDACODE_CHECKOUT, a PandaCode checkout
// (its relay/selfhost options and dist bundle, and the client's tunnel defaults).
//
//   node --test pandaos/tests/panda-relay/drift.test.mjs
//   PANDACODE_CHECKOUT=/path/to/pandacode node --test pandaos/tests/panda-relay/drift.test.mjs
//
// Always checked: the vendored bundle matches the sha256 pinned in relay.nix (and quoted
// in the docs), relay.nix's paths are the ones the PandaCode client derives
// (<socket dir>/relay-id, <socket dir>/relay-secret), and the vendored bundle's usage
// lists every serve flag relay.nix passes and every admin command PandaOS runs, every
// `panda-connect <verb>` the vendored bundle prints is one panda-connect.sh handles, and the
// host reaches the relay only through its host socket (bound to the relay unit); no approval
// page grants host access, and panda-connect.sh run with fakes (root's `approve` on a codeless
// request, the bound-code path, `revoke --block` writing a blocked host grant and its recovery advice,
// `own-relay on` adding its --user login, else the invoking sudo user, to connectUsers). With
// PANDACODE_CHECKOUT also every `panda-connect <verb>` that the relay page, the pair routes and
// PandaCode's Connect to PandaOS dialog markup print, the client's host socket default, and the
// grants file (name, shape, lock) that `revoke --block` writes.
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";

const repo = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const hostDir = join(repo, "components", "pandacode-host");
const relayNix = readFileSync(join(hostDir, "relay.nix"), "utf8");
const moduleNix = readFileSync(join(hostDir, "module.nix"), "utf8");
const connectSh = readFileSync(join(hostDir, "panda-connect.sh"), "utf8");
const vendored = join(hostDir, "pandaos-relay.mjs");
const checkout = process.env.PANDACODE_CHECKOUT?.trim() || undefined;
const NO_CHECKOUT = "PANDACODE_CHECKOUT is not set: skipping the comparison with a PandaCode checkout";

const sha256 = (path) => createHash("sha256").update(readFileSync(path)).digest("hex");

/** A `name = "value";` binding from relay.nix's let block, with ${other} bindings expanded. */
function binding(name) {
  const m = new RegExp(`^\\s*${name} = "([^"]*)";`, "m").exec(relayNix);
  assert.ok(m, `relay.nix binds ${name}`);
  return m[1].replace(/\$\{(\w+)\}/g, (_, ref) => binding(ref));
}

/** The literal `--flags` in relay.nix's serveArgs (including its lib.optionals). */
function serveFlags() {
  const start = relayNix.indexOf("serveArgs = [");
  const end = relayNix.indexOf("waitReady =", start);
  assert.ok(start >= 0 && end > start, "relay.nix has serveArgs before waitReady");
  return [...relayNix.slice(start, end).matchAll(/"(--[a-z-]+)"/g)].map((m) => m[1]);
}

/** Admin commands PandaOS sends: `relay_admin <cmd>` in panda-connect.sh, `adminCommand} <cmd>` in module.nix. */
function adminCommandsUsed() {
  const used = new Set();
  for (const m of connectSh.matchAll(/relay_admin ([a-z-]+)/g)) used.add(m[1]);
  for (const m of moduleNix.matchAll(/relayCfg\.adminCommand\} ([a-z-]+)/g)) used.add(m[1]);
  return [...used].sort();
}

/** `pandaos-relay --help` of a bundle: its options and admin commands. */
function usage(bundle) {
  const text = execFileSync(process.execPath, [bundle, "--help"], { encoding: "utf8" });
  const flags = new Set([...text.matchAll(/(?:^|\s)(--[a-z-]+)/g)].map((m) => m[1]));
  const commands = new Set([...text.matchAll(/^\s+pandaos-relay ([a-z-]+)/gm)].map((m) => m[1]));
  for (const m of text.matchAll(/^\s+pandaos-relay ([a-z-]+(?: \| [a-z-]+)+)/gm)) {
    for (const c of m[1].split(" | ")) commands.add(c);
  }
  return { text, flags, commands };
}

/** The verbs panda-connect.sh's top-level `case "$cmd" in` dispatches (aliases included). */
function handledVerbs() {
  const start = connectSh.lastIndexOf('case "$cmd" in');
  const end = connectSh.indexOf("\nesac", start);
  assert.ok(start >= 0 && end > start, 'panda-connect.sh dispatches with case "$cmd" in ... esac');
  const verbs = new Set();
  for (const m of connectSh.slice(start, end).matchAll(/^ {2}([a-z][a-z| -]*)\)/gm)) {
    for (const v of m[1].split("|")) verbs.add(v.trim());
  }
  assert.ok(verbs.size >= 10, `found only ${[...verbs].join(", ")}`);
  return verbs;
}

// Prose that names the group, not a command ("the panda-connect group").
const NOT_VERBS = new Set(["group"]);

/** Every `panda-connect <verb>` in a source text, outside // and * comment lines. */
function printedVerbs(text) {
  const code = text
    .split("\n")
    .filter((line) => !/^\s*(\/\/|\/?\*)/.test(line))
    .join("\n");
  return [...new Set([...code.matchAll(/\bpanda-connect ([a-z][a-z-]*)/g)].map((m) => m[1]))].filter((v) => !NOT_VERBS.has(v));
}

function assertHandled(label, verbs) {
  const handled = handledVerbs();
  for (const verb of verbs) assert.ok(handled.has(verb), `${label} prints \`panda-connect ${verb}\`, which panda-connect.sh does not handle`);
}

test("panda-connect.sh lists approve-code (older relay pages' spelling) in its usage and handles it", () => {
  const usageText = /usage\(\) \{\n {2}cat >&2 <<'EOF'\n([\s\S]*?)\nEOF/.exec(connectSh)?.[1];
  assert.ok(usageText, "panda-connect.sh has a usage heredoc");
  const listed = new Set([...usageText.matchAll(/panda-connect ([a-z][a-z-]*)/g)].map((m) => m[1]));
  for (const verb of handledVerbs()) assert.ok(listed.has(verb), `panda-connect.sh usage lists ${verb}`);
  assert.ok(listed.has("approve-code"));
});

test("every `panda-connect <verb>` the vendored bundle prints is handled by panda-connect.sh", () => {
  const verbs = printedVerbs(readFileSync(vendored, "utf8"));
  for (const verb of ["approve", "grant", "revoke", "deny"]) assert.ok(verbs.includes(verb), `the vendored bundle prints panda-connect ${verb}`);
  assertHandled("the vendored bundle", verbs);
});

test("with PANDACODE_CHECKOUT: every `panda-connect <verb>` the page, pair routes and dialog print is handled", (t) => {
  if (!checkout) return t.skip(NO_CHECKOUT);
  const sources = ["relay/selfhost/page.ts", "relay/selfhost/pair-routes.ts", "src/pandaos-connect-relay-markup.ts"];
  const all = new Set();
  for (const source of sources) {
    const verbs = printedVerbs(readFileSync(join(checkout, source), "utf8"));
    assert.ok(verbs.length > 0, `${source} prints some panda-connect command`);
    assertHandled(source, verbs);
    for (const v of verbs) all.add(v);
  }
  for (const verb of ["approve", "grant", "revoke", "deny"]) assert.ok(all.has(verb), `the checkout prints panda-connect ${verb}`);
});

test("the vendored bundle matches the sha256 pinned in relay.nix and quoted in the docs", () => {
  const actual = sha256(vendored);
  const pins = [...relayNix.matchAll(/\b([0-9a-f]{64})\b/g)].map((m) => m[1]);
  assert.equal(pins.length, 1, `relay.nix pins exactly one sha256, found ${pins.length}`);
  assert.equal(actual, pins[0], "update the pin in relay.nix (and the docs) after re-vendoring the bundle");
  for (const doc of ["docs/agents.md", "tests/panda-relay/README.md"]) {
    const text = readFileSync(join(repo, doc), "utf8");
    const quoted = [...text.matchAll(/\b([0-9a-f]{64})\b/g)].map((m) => m[1]);
    // The only sha256 these two quote is the bundle's: any other is a stale pin.
    assert.ok(quoted.includes(actual), `${doc} quotes the bundle's sha256 ${actual}`);
    assert.deepEqual(quoted.filter((h) => h !== actual), [], `${doc} quotes no stale bundle sha256`);
  }
});

test("relay.nix's tunnel socket, relay-id and relay-secret are where the PandaCode client looks", () => {
  const tunnel = binding("tunnelSocket");
  assert.equal(tunnel, "/run/panda-relay/tunnel.sock", "PandaCode's DEFAULT_TUNNEL_SOCKET");
  // The client reads both files beside the socket it tunnels to (config.rs `beside_socket`).
  assert.equal(binding("idFile"), `${dirname(tunnel)}/relay-id`);
  assert.equal(binding("secretFile"), `${dirname(tunnel)}/relay-secret`);
  // panda-connect gets the same paths through the module, not its own copies.
  assert.match(moduleNix, /RELAY_TUNNEL_SOCKET = relayCfg\.tunnelSocket;/);
  assert.match(moduleNix, /RELAY_SECRET_FILE = relayCfg\.secretFile;/);
  assert.match(moduleNix, /RELAY_ID_FILE = relayCfg\.idFile;/);
});

test("the host talks to its relay only through the host socket, and stops with the relay", () => {
  assert.equal(binding("hostSocket"), "/run/panda-relay/host.sock", "PandaCode's DEFAULT_HOST_SOCKET");
  assert.equal(binding("hostGroup"), "panda-relay-host");
  // The group is the relay's and the host user's only.
  assert.match(relayNix, /users\.groups\.\$\{hostGroup\}\.members = cfg\.hostUsers;/);
  assert.match(relayNix, /SupplementaryGroups = \[[^\]]*\bhostGroup\b[^\]]*\];/);
  assert.match(moduleNix, /services\.panda-relay\.hostUsers = \[ cfg\.user \];/);
  // The host, sign-in and enrollment environment: identity URL plus the socket every call goes through.
  assert.match(moduleNix, /relaySocket = relayCfg\.hostSocket;/);
  assert.match(moduleNix, /PANDACODE_RELAY_SOCKET = relaySocket;/);
  assert.match(moduleNix, /environment = \{[\s\S]*?\} \/\/ lib\.optionalAttrs selfRelay relayEnv;/);
  // Enrollment keeps sign-in-host's `relay` ({id, proofKey}): the key the host records and attests.
  assert.match(moduleNix, /\{token, account\} \+ \(if \(\.relay \| type\) == "object" then \{relay\} else \{\} end\)/);
  // pandacode-host: bound to the relay (stops and restarts with it), never only wanting it.
  const host = /systemd\.services\.pandacode-host = \{([\s\S]*?)\n {6}\};/.exec(moduleNix)?.[1];
  assert.ok(host, "module.nix defines systemd.services.pandacode-host");
  assert.match(host, /bindsTo = lib\.optional selfRelay "panda-relay\.service";/);
  assert.match(host, /partOf = lib\.optional selfRelay "panda-relay\.service";/);
  assert.match(host, /after = \[[^\]]*\] \+\+ lib\.optional selfRelay "panda-relay\.service";/);
  assert.doesNotMatch(host, /wants = [^;]*panda-relay/, "pandacode-host must bind to panda-relay, not just want it");
});

test("the vendored bundle takes every serve flag relay.nix passes and every admin command PandaOS runs", () => {
  const { flags, commands } = usage(vendored);
  const serve = serveFlags();
  for (const flag of ["--tunnel-socket", "--tunnel-group", "--proxy-socket", "--proxy-group", "--host-socket", "--host-group", "--id-file", "--secret-file"]) {
    assert.ok(serve.includes(flag), `relay.nix passes ${flag}`);
  }
  for (const flag of serve) assert.ok(flags.has(flag), `the vendored bundle's usage lists ${flag}`);
  const used = adminCommandsUsed();
  for (const cmd of ["approve", "approve-code", "pair", "sign-in-host", "pending", "deny", "revoke", "rotate-connect-secret"]) {
    assert.ok(used.includes(cmd), `PandaOS runs the admin command ${cmd} (found ${used.join(", ")})`);
  }
  for (const cmd of used) assert.ok(commands.has(cmd), `the vendored bundle's usage lists the admin command ${cmd}`);
});

test("with PANDACODE_CHECKOUT: the checkout's relay options and client defaults match", (t) => {
  if (!checkout) return t.skip(NO_CHECKOUT);
  const options = readFileSync(join(checkout, "relay", "selfhost", "options.ts"), "utf8");
  const parsed = /options: \{([\s\S]*?)\n {4}\},/.exec(options);
  assert.ok(parsed, "relay/selfhost/options.ts has a parseArgs options block");
  const known = new Set([...parsed[1].matchAll(/^\s+"?([a-z-]+)"?: \{ type:/gm)].map((m) => `--${m[1]}`));
  for (const flag of serveFlags()) assert.ok(known.has(flag), `relay/selfhost/options.ts parses ${flag}`);
  const admin = /ADMIN_COMMANDS = \[([\s\S]*?)\]/.exec(options);
  assert.ok(admin, "relay/selfhost/options.ts has ADMIN_COMMANDS");
  const commands = new Set([...admin[1].matchAll(/"([a-z-]+)"/g)].map((m) => m[1]));
  for (const cmd of adminCommandsUsed()) assert.ok(commands.has(cmd), `the checkout's relay has the admin command ${cmd}`);

  const config = readFileSync(join(checkout, "src-tauri", "src", "remote", "config.rs"), "utf8");
  const socket = /DEFAULT_TUNNEL_SOCKET: &str = "([^"]+)"/.exec(config)?.[1];
  assert.equal(socket, binding("tunnelSocket"), "src-tauri/src/remote/config.rs DEFAULT_TUNNEL_SOCKET");
  assert.equal(stringConst(config, "DEFAULT_HOST_SOCKET", "src-tauri/src/remote/config.rs"), binding("hostSocket"), "src-tauri/src/remote/config.rs DEFAULT_HOST_SOCKET");
  assert.ok(config.includes('"PANDACODE_RELAY_SOCKET"'), "the client reads PANDACODE_RELAY_SOCKET");
  assert.match(config, /beside_socket\("relay-id"\)/);
  assert.match(config, /beside_socket\("relay-secret"\)/);

  // The host enrollment contract module.nix relies on (src-tauri/src/headless.rs).
  const headless = readFileSync(join(checkout, "src-tauri", "src", "headless.rs"), "utf8");
  for (const flag of ["--device-json", "--relay-token-file", "--sign-in", "--device-name"]) {
    assert.ok(headless.includes(`"${flag}"`), `pandacode serve takes ${flag}`);
    assert.ok(moduleNix.includes(flag), `module.nix uses ${flag}`);
  }
});

/** The string constant `NAME` in a TypeScript (`const NAME = "..."`) or Rust (`const NAME: &str = "..."`) source. */
function stringConst(text, name, source) {
  const m = new RegExp(`\\bconst ${name}(?:: &str)? = "((?:[^"\\\\]|\\\\.)*)";`).exec(text);
  assert.ok(m, `${source} defines ${name} as a string literal`);
  return m[1];
}

test("with PANDACODE_CHECKOUT: the relay's stale-nonce error is the one the client retries on", (t) => {
  if (!checkout) return t.skip(NO_CHECKOUT);
  const routesPath = join("relay", "selfhost", "pair-routes.ts");
  const authPath = join("src-tauri", "src", "remote", "auth.rs");
  const relay = stringConst(readFileSync(join(checkout, routesPath), "utf8"), "STALE_NONCE_ERROR", routesPath);
  const client = stringConst(readFileSync(join(checkout, authPath), "utf8"), "STALE_NONCE_ERROR", authPath);
  assert.ok(relay.length > 0, `${routesPath} STALE_NONCE_ERROR is not empty`);
  // The client matches the relay's 403 text to retry once with a fresh nonce: a drift turns that retry off.
  assert.equal(client, relay, `${authPath} STALE_NONCE_ERROR must equal ${routesPath} STALE_NONCE_ERROR`);
});

test("with PANDACODE_CHECKOUT: the checkout's built bundle is the vendored one", (t) => {
  if (!checkout) return t.skip(NO_CHECKOUT);
  const dist = join(checkout, "relay", "selfhost", "dist", "pandaos-relay.mjs");
  if (!existsSync(dist)) {
    // CI builds it from the pinned commit (PANDACODE_REQUIRE_BUNDLE=1): there a missing bundle is a failure.
    assert.ok(process.env.PANDACODE_REQUIRE_BUNDLE !== "1", `${dist} is not built (npm run build:selfhost in relay/)`);
    return t.skip(`${dist} is not built (npm run build:selfhost in relay/)`);
  }
  const { flags } = usage(dist);
  for (const flag of serveFlags()) assert.ok(flags.has(flag), `the checkout's bundle lists ${flag}`);
  assert.equal(sha256(dist), sha256(vendored), "re-vendor relay/selfhost/dist/pandaos-relay.mjs and update the pin");
});

/**
 * Runs `panda-connect own-relay on` (or ARGS) from a copy whose pandaos_dir is a temp dir
 * holding flake.nix, a local.nix that imports extra.nix and EXTRA (if not null) as extra.nix.
 * `id` says root (or FAKE_UID, with FAKE_NAME for `id -un`), uid 500 for sysacct and 1000
 * for any other named user but root; `sudo` re-runs the script as root with SUDO_USER=FAKE_NAME
 * (recording that it ran); `runuser` (step 1's
 * pandacode-relay-check) records that it ran and fails, as on a PandaCode without own-relay
 * support, unless CAPABLE; nix-instantiate and nixos-rebuild succeed (logging their arguments).
 * ENV adds to the environment (SUDO_USER, RELAY_MODE, RELAY_CONNECT_USERS ...).
 * Returns { status, stdout, stderr, etc, checked, rebuilt, sudoed, extra (extra.nix afterwards) }.
 */
function ownRelayOn(extra, { capable = false, env = {}, args = ["own-relay", "on"] } = {}) {
  const dir = mkdtempSync(join(tmpdir(), "panda-connect-own-relay-"));
  try {
    const etc = join(dir, "etc");
    const bin = join(dir, "bin");
    mkdirSync(etc);
    mkdirSync(bin);
    writeFileSync(join(etc, "flake.nix"), "{ }\n");
    writeFileSync(join(etc, "local.nix"), "{ imports = [ ./extra.nix ]; }\n");
    if (extra !== null) writeFileSync(join(etc, "extra.nix"), extra);
    const ran = join(dir, "relay-check-ran");
    const rebuilt = join(dir, "rebuilt");
    const sudoed = join(dir, "sudoed");
    writeFileSync(
      join(bin, "id"),
      '#!/bin/sh\ncase "$*" in "-u "root) echo 0 ;; -u) echo "${FAKE_UID:-0}" ;; -un) echo "${FAKE_NAME:-root}" ;; "-u "sysacct) echo 500 ;; "-u "*) echo 1000 ;; *) echo 0 ;; esac\n',
      { mode: 0o755 },
    );
    writeFileSync(join(bin, "sudo"), `#!/bin/sh\ntouch '${sudoed}'\nexec env FAKE_UID=0 SUDO_USER="$FAKE_NAME" bash "$@"\n`, { mode: 0o755 });
    writeFileSync(
      join(bin, "runuser"),
      capable ? `#!/bin/sh\ntouch '${ran}'\n` : `#!/bin/sh\ntouch '${ran}'\necho 'no own-relay support' >&2\nexit 1\n`,
      { mode: 0o755 },
    );
    writeFileSync(join(bin, "nix-instantiate"), "#!/bin/sh\nexit 0\n", { mode: 0o755 });
    writeFileSync(join(bin, "nixos-rebuild"), `#!/bin/sh\necho "$*" >>'${rebuilt}'\n`, { mode: 0o755 });
    assert.ok(connectSh.includes("\npandaos_dir=/etc/pandaos\n"), "panda-connect.sh sets pandaos_dir=/etc/pandaos");
    const script = join(dir, "panda-connect.sh");
    writeFileSync(script, connectSh.replace("\npandaos_dir=/etc/pandaos\n", `\npandaos_dir='${etc}'\n`));
    const r = spawnSync("bash", [script, ...args], {
      encoding: "utf8",
      env: {
        PATH: `${bin}:${process.env.PATH}`, RELAY_MODE: "connect", VERSION: "0.0.0", HOST_USER: "agent", HOST_HOME: dir, RELAY_CHECK: "relay-check",
        RELAY_CONNECT_GROUP: "panda-connect", ...env,
      },
    });
    const extraNix = join(etc, "extra.nix");
    return {
      status: r.status, stdout: r.stdout, stderr: r.stderr, etc, checked: existsSync(ran), rebuilt: existsSync(rebuilt), sudoed: existsSync(sudoed),
      extra: existsSync(extraNix) ? readFileSync(extraNix, "utf8") : null,
    };
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

// The module `panda-connect info` prints for a PandaCode without own-relay support.
const INFO_MODULE = `{ options, pkgs, ... }:
{
  services.pandacode-host.relay = "self";
  services.pandacode-host.package = options.services.pandacode-host.package.default.override {
    pandacodeVersion = "local";
  };
}
`;

test("own-relay on with relay = \"self\" already saved in extra.nix says to rebuild, before step 1", () => {
  const r = ownRelayOn(INFO_MODULE);
  assert.equal(r.status, 1, r.stderr);
  assert.match(r.stderr, /already sets services\.pandacode-host\.relay = "self"/);
  assert.ok(r.stderr.includes(`sudo nixos-rebuild switch --flake ${r.etc}#pandaos`), r.stderr);
  assert.equal(r.checked, false, "it does not run the step 1 check");
});

test("own-relay on still refuses a PandaCode without own-relay support otherwise", () => {
  for (const extra of [null, '{ services.pandacode-host.relay = "connect"; }\n', '{\n  # services.pandacode-host.relay = "self";\n}\n']) {
    const r = ownRelayOn(extra);
    assert.equal(r.status, 1, r.stderr);
    assert.match(r.stderr, /not turned on: the own relay needs a PandaCode build/);
    assert.doesNotMatch(r.stderr, /already sets/);
    assert.equal(r.checked, true, "step 1 ran");
  }
});

const CONNECT_USERS_LINE = (users) =>
  `  services.panda-relay.connectUsers = [ ${users.map((u) => `"${u}"`).join(" ")} ]; # panda-connect own-relay on: connect users`;

test("own-relay on adds the invoking (sudo) user to connectUsers, idempotently", () => {
  const fresh = ownRelayOn(null, { capable: true, env: { SUDO_USER: "alice" } });
  assert.equal(fresh.status, 0, fresh.stderr);
  assert.ok(fresh.extra.includes('  services.pandacode-host.relay = "self";\n' + CONNECT_USERS_LINE(["panda", "alice"]) + "\n"), fresh.extra);
  assert.match(fresh.stdout, /and alice to services\.panda-relay\.connectUsers/);
  assert.match(fresh.stdout, /alice is now a connect user/);
  assert.ok(fresh.rebuilt, "it rebuilds");

  // Run again by alice: the marked module already lists her; nothing is rewritten.
  const again = ownRelayOn(fresh.extra, { capable: true, env: { SUDO_USER: "alice" } });
  assert.equal(again.status, 0, again.stderr);
  assert.equal(again.extra, fresh.extra);
  assert.match(again.stdout, /already turns the own relay on; left as is/);

  // Another user extends the same line.
  const bob = ownRelayOn(fresh.extra, { capable: true, env: { SUDO_USER: "bob" } });
  assert.equal(bob.status, 0, bob.stderr);
  assert.ok(bob.extra.includes(CONNECT_USERS_LINE(["panda", "alice", "bob"])), bob.extra);
  assert.equal(bob.extra.split("connectUsers").length, 2, "one connectUsers line");

  // A module own-relay on wrote before it added users gets the line after relay = "self".
  const old = '# panda-connect own-relay on: this server runs its own PandaCode relay.\n{\n  services.pandacode-host.relay = "self";\n}\n';
  const upgraded = ownRelayOn(old, { capable: true, env: { SUDO_USER: "alice" } });
  assert.equal(upgraded.status, 0, upgraded.stderr);
  assert.ok(upgraded.extra.includes('relay = "self";\n' + CONNECT_USERS_LINE(["panda", "alice"]) + "\n}"), upgraded.extra);

  // A wrapped module keeps the old one imported unchanged, with the line before imports.
  const wrapped = ownRelayOn("{ networking.firewall.enable = true; }\n", { capable: true, env: { SUDO_USER: "alice" } });
  assert.equal(wrapped.status, 0, wrapped.stderr);
  assert.ok(wrapped.extra.includes(CONNECT_USERS_LINE(["panda", "alice"]) + "\n  imports = [\n    (\n{ networking.firewall.enable = true; }\n"), wrapped.extra);
});

test("own-relay on adds no one for panda (the default), root, no sudo user or an invalid name", () => {
  for (const sudoUser of ["panda", "root", "", "Bad;user", "sysacct"]) {
    const r = ownRelayOn(null, { capable: true, env: { SUDO_USER: sudoUser } });
    assert.equal(r.status, 0, r.stderr);
    assert.doesNotMatch(r.extra, /connectUsers/, sudoUser);
    // No login user resolved: a "was not added" line, which PandaCode's dialog shows as a warning.
    const warned = /^No login user to add .*a connect user was not added: .*own-relay on --user LOGIN\.$/m.test(r.stdout);
    assert.equal(warned, sudoUser !== "panda", `${sudoUser}: ${r.stdout}`);
  }
  const plain = ownRelayOn(null, { capable: true });
  assert.match(plain.stdout, /a connect user was not added/, "root with no SUDO_USER at all");
});

test("own-relay on --user LOGIN (PandaCode's SSH login) adds LOGIN, before the sudo user", () => {
  const alice = ownRelayOn(null, { capable: true, args: ["own-relay", "on", "--user", "alice"] });
  assert.equal(alice.status, 0, alice.stderr);
  assert.ok(alice.extra.includes(CONNECT_USERS_LINE(["panda", "alice"])), alice.extra);
  assert.match(alice.stdout, /alice is now a connect user/);
  assert.doesNotMatch(alice.stdout, /was not added/);

  const over = ownRelayOn(null, { capable: true, args: ["own-relay", "on", "--user", "alice"], env: { SUDO_USER: "bob" } });
  assert.equal(over.status, 0, over.stderr);
  assert.ok(over.extra.includes(CONNECT_USERS_LINE(["panda", "alice"])), over.extra);
  assert.doesNotMatch(over.extra, /"bob"/);

  // panda is a connect user by default: nothing to add, and nothing to warn about.
  const panda = ownRelayOn(null, { capable: true, args: ["own-relay", "on", "--user", "panda"] });
  assert.equal(panda.status, 0, panda.stderr);
  assert.doesNotMatch(panda.extra, /connectUsers/);
  assert.doesNotMatch(panda.stdout, /was not added/);

  // Run by a non-root user: the flag survives the sudo hop, and LOGIN still wins over SUDO_USER.
  const hop = ownRelayOn(null, { capable: true, args: ["own-relay", "on", "--user", "alice"], env: { FAKE_UID: "1000", FAKE_NAME: "carol" } });
  assert.equal(hop.status, 0, hop.stderr);
  assert.ok(hop.sudoed, "it re-ran under sudo");
  assert.ok(hop.extra.includes(CONNECT_USERS_LINE(["panda", "alice"])), hop.extra);

  // The relay already on by hand: the warning PandaCode shows names LOGIN.
  const byHand = ownRelayOn('{ services.pandacode-host.relay = "self"; }\n', {
    capable: true, args: ["own-relay", "on", "--user", "alice"], env: { RELAY_MODE: "self", RELAY_CONNECT_USERS: "panda" },
  });
  assert.equal(byHand.status, 0, byHand.stderr);
  assert.match(byHand.stdout, /alice is not a connect user and was not added: /);
});

test("own-relay on --user refuses anything but a plain, normal login name, changing nothing", () => {
  const bad = ["", "root", "Bad;user", "-x", "a b", "al$ice", "x\ny", "a".repeat(33), "sysacct", "nosuch\u0007"];
  for (const login of bad) {
    const r = ownRelayOn(null, { capable: true, args: ["own-relay", "on", "--user", login] });
    assert.equal(r.status, 2, `${JSON.stringify(login)}: ${r.stdout}${r.stderr}`);
    // One fixed line: the name itself is not echoed back.
    assert.match(r.stderr, /^panda-connect: own-relay on --user: not a login user of this server \([^\n]*\); nothing changed\.\n$/);
    assert.equal(r.extra, null);
    assert.equal(r.checked, false);
    assert.equal(r.rebuilt, false);
  }
  assert.equal(ownRelayOn(null, { capable: true, args: ["own-relay", "on", "--user", "a".repeat(32)] }).status, 0, "32 characters is fine");
  for (const args of [["on", "--user"], ["on", "--user=alice"], ["on", "--user", "alice", "x"], ["--user", "alice", "on"], ["on", "-u", "alice"]]) {
    const r = ownRelayOn(null, { capable: true, args: ["own-relay", ...args] });
    assert.equal(r.status, 2, args.join(" "));
    assert.match(r.stderr, /usage: panda-connect/);
    assert.equal(r.extra, null);
  }
});

test("own-relay on with the relay already on: adds a missing user to its marked module, else says so", () => {
  const marked = '# panda-connect own-relay on: this server runs its own PandaCode relay.\n{\n  services.pandacode-host.relay = "self";\n}\n';
  const self = { RELAY_MODE: "self", RELAY_CONNECT_USERS: "panda" };
  const add = ownRelayOn(marked, { capable: true, env: { ...self, SUDO_USER: "alice" } });
  assert.equal(add.status, 0, add.stderr);
  assert.ok(add.extra.includes(CONNECT_USERS_LINE(["panda", "alice"])), add.extra);
  assert.ok(add.rebuilt);

  const member = ownRelayOn(marked, { capable: true, env: { RELAY_MODE: "self", RELAY_CONNECT_USERS: "panda alice", SUDO_USER: "alice" } });
  assert.equal(member.status, 0, member.stderr);
  assert.match(member.stdout, /nothing to change/);
  assert.match(member.stdout, /alice is a connect user already/);
  assert.equal(member.rebuilt, false);

  const byHand = ownRelayOn('{ services.pandacode-host.relay = "self"; }\n', { capable: true, env: { ...self, SUDO_USER: "alice" } });
  // Exit 0 with "already runs its own relay": PandaCode's Connect to PandaOS dialog reads that as AlreadyOn.
  assert.equal(byHand.status, 0, byHand.stderr);
  assert.match(byHand.stdout, /already runs its own relay/);
  assert.match(byHand.stdout, /alice is not a connect user and was not added: .*add "alice" to services\.panda-relay\.connectUsers/);
  assert.equal(byHand.extra, '{ services.pandacode-host.relay = "self"; }\n', "a module it did not write is left as is");
  assert.equal(byHand.rebuilt, false);
});

test("own-relay check says whether the invoking user is a connect user", () => {
  const not = ownRelayOn(null, { capable: true, args: ["own-relay", "check"], env: { SUDO_USER: "alice" } });
  assert.match(not.stdout, /alice is not a connect user.*own-relay on, run as alice, adds alice/);
  const yes = ownRelayOn(null, { capable: true, args: ["own-relay", "check"], env: { SUDO_USER: "alice", RELAY_MODE: "self", RELAY_CONNECT_USERS: "panda alice" } });
  assert.equal(yes.status, 0);
  assert.match(yes.stdout, /alice is a connect user \(the panda-connect group\)/);
  const unsupported = ownRelayOn(null, { args: ["own-relay", "check"], env: { SUDO_USER: "panda" } });
  assert.equal(unsupported.status, 1, "exit status still says whether own-relay on can work");
  assert.match(unsupported.stdout, /panda is a connect user by default/);
});

test("revoke says how to cut a device off for good", () => {
  const start = connectSh.indexOf("\nrevoke() {");
  const body = connectSh.slice(start, connectSh.indexOf("\n}\n", start));
  assert.match(body, /SSH access/);
  assert.match(body, /panda-connect rotate-secret/);
});

// What the relay page prints for a codeless (SSH) request: no page grants host access, root's
// `sudo panda-connect approve <id> --grant control` does (relay admin `approve`).
test("the vendored page names root's approve --grant control and grants nothing itself", () => {
  const bundle = readFileSync(vendored, "utf8");
  assert.match(bundle, /var approveCommand = \(requestId\) => `sudo panda-connect approve \$\{requestId\} --grant \$\{APPROVE_GRANT\}`;/);
  assert.match(bundle, /var APPROVE_GRANT = "control";/);
  assert.doesNotMatch(bundle, /approve-grant|Approve and grant Control/, "no approval page grants host Control");
});

/**
 * Runs panda-connect.sh (as root, relay = "self") with fakes: RELAY_ADMIN logs its arguments
 * and answers `pending --json` with PENDING, `approve` with APPROVE and `approve-code` with
 * CODE; `runuser` runs the command after `--`; `pandacode serve --devices --json` lists DEVICE
 * (fingerprint ab12cd34, scope HOSTSCOPE) and every call is logged; `flock` succeeds. HOST_GRANTS_DIR is a temp
 * dir holding GRANTS (if given) as connect-grants.json. Returns { status, stdout, stderr,
 * admin: [argv lines], host: [argv lines], grants: parsed connect-grants.json or null }.
 */
function connect(args, { pending = { ok: true, requests: [] }, approve = null, code = null, grants = null, hostScope = "control", hostFingerprint = "AB12 CD34" } = {}) {
  const dir = mkdtempSync(join(tmpdir(), "panda-connect-"));
  try {
    const bin = join(dir, "bin");
    const data = join(dir, "data");
    mkdirSync(bin);
    mkdirSync(data);
    for (const [name, value] of [["pending.json", pending], ["approve.json", approve], ["code.json", code]]) {
      writeFileSync(join(dir, name), JSON.stringify(value ?? { ok: false, error: "unexpected" }));
    }
    if (grants !== null) writeFileSync(join(data, "connect-grants.json"), JSON.stringify(grants));
    const sh = (body) => ({ mode: 0o755, data: `#!/bin/sh\n${body}\n` });
    const files = {
      id: sh("echo 0"),
      flock: sh("exit 0"),
      runuser: sh('while [ "$1" != -- ]; do shift; done\nshift\nexec "$@"'),
      admin: sh(`echo "$*" >>'${dir}/admin.log'
case "$1" in
  pending) cat '${dir}/pending.json' ;;
  approve) cat '${dir}/approve.json' ;;
  approve-code) cat '${dir}/code.json' ;;
  revoke) echo Revoked. ;;
esac`),
      pandacode: sh(`echo "$*" >>'${dir}/host.log'
case "$*" in
  "serve --devices --json") echo '{"ok":true,"devices":[{"deviceId":"${DEVICE}","fingerprint":"${hostFingerprint}","scope":"${hostScope}"}]}' ;;
  "serve --grant "*) [ -n '${hostFingerprint}' ] || { echo "Device has no key on record, so it cannot be granted." >&2; exit 1; }; echo "granted $3 $4" ;;
  "serve --revoke "*) echo '{"ok":true,"changed":true,"previous":"control","scope":"pending"}' ;;
esac`),
    };
    for (const [name, { mode, data: body }] of Object.entries(files)) writeFileSync(join(bin, name), body, { mode });
    const r = spawnSync("bash", [join(hostDir, "panda-connect.sh"), ...args], {
      encoding: "utf8",
      env: {
        PATH: `${bin}:${process.env.PATH}`, RELAY_MODE: "self", RELAY_ADMIN: join(bin, "admin"), HOST_USER: "agent", HOST_HOME: dir,
        HOST_GRANTS_DIR: data, GRANT_EXTRA_SECONDS: "5", GRANT_POLL_SECONDS: "1",
      },
    });
    const lines = (name) => (existsSync(join(dir, name)) ? readFileSync(join(dir, name), "utf8").trim().split("\n") : []);
    const grantsFile = join(data, "connect-grants.json");
    return {
      status: r.status, stdout: r.stdout, stderr: r.stderr, admin: lines("admin.log"), host: lines("host.log"),
      grants: existsSync(grantsFile) ? JSON.parse(readFileSync(grantsFile, "utf8")) : null,
    };
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

const DEVICE = "6f1c2a9e-0d4b-4c51-9a77-1b2c3d4e5f60";
const REQUEST = "AbCdEfGhIjKlMnOpQrStUv";
const request = (codeless) => ({ requestId: REQUEST, name: "laptop", platform: "macos", id: DEVICE, fingerprint: "AB12 CD34", from: "ssh", codeless, expiresIn: 60 });
const approved = (granted) => ({ ok: true, request: request(true), granted });

test("approve: a codeless (SSH) request is approved by root over the admin socket, Control offered", () => {
  const r = connect(["approve", REQUEST, "--grant", "control"], { pending: { ok: true, requests: [request(true)] }, approve: approved(true) });
  assert.equal(r.status, 0, r.stderr);
  assert.deepEqual(r.admin, ["pending --json", `approve --grant control --json -- ${REQUEST}`]);
  assert.match(r.stdout, /Approved "laptop" \(macos, device 6f1c2a9e-[^)]*\) from ssh\./);
  assert.match(r.stdout, /It gets Control on this server's PandaCode host once it signs in, with nothing more to run\./);
  assert.ok(r.stdout.includes(`sudo panda-connect grant ${DEVICE} full`), r.stdout);
  assert.deepEqual(r.host, [], "Control comes from the relay offer: no host grant run");
});

test("approve: codeless --no-grant offers nothing; --grant full offers Control, then grants Full", () => {
  const none = connect(["approve", "--no-grant", "--", REQUEST], { pending: { ok: true, requests: [request(true)] }, approve: approved(false) });
  assert.equal(none.status, 0, none.stderr);
  assert.equal(none.admin[1], `approve --grant none --json -- ${REQUEST}`);
  assert.ok(none.stdout.includes(`no access on this server's PandaCode host yet: once it has opened the server, run sudo panda-connect grant ${DEVICE} control`), none.stdout);
  const full = connect(["approve", DEVICE.toUpperCase(), "--grant", "full"], { pending: { ok: true, requests: [request(true)] }, approve: approved(true) });
  assert.equal(full.status, 0, full.stderr);
  assert.equal(full.admin[1], `approve --grant control --json -- ${DEVICE.toUpperCase()}`);
  assert.deepEqual(full.host, ["serve --devices --json", `serve --grant ${DEVICE} full`]);
});

test("approve: --grant control with no enrolled host says so and fails", () => {
  const r = connect(["approve", REQUEST], { pending: { ok: true, requests: [request(true)] }, approve: approved(false) });
  assert.equal(r.status, 1);
  assert.match(r.stderr, /not enrolled with its relay, so no Control was offered/);
});

test("approve: a request that needs a code gets a code bound to it, then the grant", () => {
  const code = { ok: true, code: "ABCDE-FGHIJ", expiresIn: 600, request: request(false) };
  const r = connect(["approve", REQUEST], { pending: { ok: true, requests: [request(false)] }, code });
  assert.equal(r.status, 0, r.stderr);
  assert.deepEqual(r.admin, ["pending --json", `approve-code --json -- ${REQUEST}`]);
  assert.match(r.stdout, /Pairing code for "laptop" .*: ABCDE-FGHIJ/);
  assert.match(r.stdout, /Keep this running: once that device has opened this server in PandaCode, this grants it\ncontrol access here/);
  assert.deepEqual(r.host, ["serve --devices --json", `serve --grant ${DEVICE} control`]);
});

test("revoke --block: blocks the host grant before the relay forgets the device", () => {
  const grants = { devices: { [DEVICE]: { scope: "control", fingerprint: "ab12cd34", name: "laptop", offer: "o1" } }, adopt: true };
  const r = connect(["revoke", DEVICE.toUpperCase(), "--block"], { grants });
  assert.equal(r.status, 0, r.stderr);
  assert.deepEqual(r.admin, [`revoke ${DEVICE}`]);
  assert.deepEqual(r.grants, { devices: { [DEVICE]: { ...grants.devices[DEVICE], scope: "blocked" } }, adopt: true });
  assert.match(r.stdout, /This host: took back its control access; it is blocked\./);
  assert.ok(r.stdout.includes(`until root unblocks it: sudo panda-connect grant ${DEVICE} LEVEL`), r.stdout);
  assert.deepEqual(r.host, [], "pandacode serve cannot block: the file is written directly");

  const unseen = connect(["revoke", "--block", DEVICE]);
  assert.equal(unseen.status, 0, unseen.stderr);
  assert.deepEqual(unseen.grants, { devices: { [DEVICE]: { fingerprint: "", name: "", scope: "blocked" } } });
  // No key on record: grant cannot unblock it (grants/admin.rs), so the advice is ungrant first.
  assert.doesNotMatch(unseen.stdout, /until root unblocks it: sudo panda-connect grant/);
  assert.match(unseen.stdout, /no key on record for it, so grant cannot unblock it/);
  assert.ok(unseen.stdout.includes(`1. sudo panda-connect ungrant ${DEVICE} (back to waiting for approval)`), unseen.stdout);
  assert.ok(unseen.stdout.includes(`3. sudo panda-connect grant ${DEVICE} LEVEL`), unseen.stdout);
  assert.ok(unseen.stdout.indexOf("ungrant") < unseen.stdout.indexOf("open this server") && unseen.stdout.indexOf("open this server") < unseen.stdout.indexOf(`3. sudo`));

  const corrupt = connect(["revoke", DEVICE, "--block"], { grants: [1] });
  assert.equal(corrupt.status, 1);
  assert.deepEqual(corrupt.grants, [1], "a file that is no grants store is left as is");
  assert.deepEqual(corrupt.admin, [`revoke ${DEVICE}`], "the relay revoke is still tried");
});

test("revoke without --block takes the host grant back to pending", () => {
  const r = connect(["revoke", DEVICE]);
  assert.equal(r.status, 0, r.stderr);
  assert.deepEqual(r.host, ["serve --devices --json", `serve --revoke ${DEVICE} --json`]);
  // The relay's ids are lowercase and the host stores them as given: an uppercase id is lowercased.
  const upper = connect(["revoke", DEVICE.toUpperCase()]);
  assert.equal(upper.status, 0, upper.stderr);
  assert.deepEqual(upper.admin, [`revoke ${DEVICE}`]);
  assert.deepEqual(upper.host, ["serve --devices --json", `serve --revoke ${DEVICE} --json`]);
  assert.equal(r.grants, null);
  assert.ok(r.stdout.includes(`sudo panda-connect revoke ${DEVICE} --block`), r.stdout);
});

test("revoke without --block leaves a blocked device blocked (serve --revoke would unblock it)", () => {
  const r = connect(["revoke", DEVICE], { hostScope: "blocked" });
  assert.equal(r.status, 0, r.stderr);
  assert.deepEqual(r.host, ["serve --devices --json"]);
  assert.ok(r.stdout.includes(`This host: it stays blocked (sudo panda-connect ungrant ${DEVICE} unblocks it).`), r.stdout);
});

test("grant on a device blocked with no key on record says to ungrant, reconnect, then grant", () => {
  const r = connect(["grant", DEVICE, "control"], { hostScope: "blocked", hostFingerprint: "" });
  assert.equal(r.status, 1);
  assert.deepEqual(r.host, [`serve --grant ${DEVICE} control`, "serve --devices --json"]);
  assert.match(r.stderr, /blocked here with no key on record/);
  assert.ok(r.stderr.includes(`1. sudo panda-connect ungrant ${DEVICE}`) && r.stderr.includes(`3. sudo panda-connect grant ${DEVICE} control`), r.stderr);
  const keyed = connect(["grant", DEVICE, "control"], { hostScope: "blocked" });
  assert.equal(keyed.status, 0, keyed.stderr);
  assert.deepEqual(keyed.host, [`serve --grant ${DEVICE} control`], "a keyed blocked device is granted directly");
});

test("with PANDACODE_CHECKOUT: the host grants file revoke --block writes is PandaCode's", (t) => {
  if (!checkout) return t.skip(NO_CHECKOUT);
  const grants = readFileSync(join(checkout, "src-tauri", "src", "remote", "grants.rs"), "utf8");
  assert.equal(stringConst(grants, "FILE", "grants.rs"), "connect-grants.json");
  assert.match(grants, /#\[serde\(rename_all = "lowercase"\)\]\s*pub\(crate\) enum Scope \{[^}]*\bBlocked,/);
  assert.match(grants, /struct Entry \{\s*scope: Scope,[\s\S]*?fingerprint: String,[\s\S]*?name: String,/);
  assert.match(grants, /struct Store \{\s*#\[serde\(default\)\]\s*devices: BTreeMap<String, Entry>,/);
  assert.match(grants, /Some\(entry\) if entry\.scope == Scope::Blocked => Scope::Blocked,/, "blocked holds whatever the key");
  const store = readFileSync(join(checkout, "src-tauri", "src", "secret_store.rs"), "utf8");
  assert.ok(store.includes('format!("{}.lock", file.trim_end_matches(".json"))'), "the lock file is connect-grants.lock");
  const admin = readFileSync(join(checkout, "src-tauri", "src", "remote", "grants", "admin.rs"), "utf8");
  // If `pandacode serve` learns to block, panda-connect should use it instead of writing the file.
  assert.match(admin, /if scope == Scope::Blocked \{\s*return Err\("Blocking is not available here/);
  assert.match(connectSh, /grants_dir=\$\{HOST_GRANTS_DIR:-\$\{HOST_HOME-\}\/\.local\/share\/ai\.pandacode\.desktop\}/);
  assert.ok(connectSh.includes("exec 9>>connect-grants.lock") && connectSh.includes("flock -w 3 9"));
});
