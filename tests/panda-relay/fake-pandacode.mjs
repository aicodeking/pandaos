// A stand-in for `pandacode serve` against a PandaOS relay (tests/panda-relay.nix).
// The real AppImage cannot be built in the Nix sandbox with relay pairing yet, so
// this speaks the same relay contract PandaCode does:
//   serve --device-json [--device-name N]               print this computer as the relay's
//                                                         admin `sign-in-host` takes it (key and id
//                                                         saved on first use) and exit
//   serve --sign-in --relay-token-file F                  the {token, account} `sign-in-host`
//                                                         printed: check GET /v1/devices lists this
//                                                         device under this key, then host
//   serve --sign-in --device-name N --pair-code-file F   POST /v1/auth/code, then host
//   serve                                                 host with the saved token
//   serve --sign-out | --full-access | --no-full-access  save and exit
//   serve --devices [--json]                              the device grants (below)
//   serve --grant ID view|control|full [--json]           grant a device that asked this host
//   serve --revoke ID [--json]                            take the grant back: pending again
//   serve --test-ask ID                                   fake only: device ID (looked up at the
//                                                         relay) opens this host, so it is recorded
//                                                         as pending (or again pending: new key)
// Test knob: while $HOME/.fake-pandacode-fail-sign-in exists, `--sign-in --relay-token-file` fails
// (exit 1) before it saves anything, so the earlier sign-in stays.
// Unknown flags and stray words are usage errors (exit 2), never a fallthrough to hosting.
// Grants live where and as PandaCode keeps them (connect-grants.json in its data dir, 0600,
// {"devices": {ID: {scope, fingerprint, name, offer?}}}), so `panda-connect revoke --block`,
// which writes that file itself, is checked against them; with PandaCode's output shapes and
// exit codes (0 done, 1 refused, 2 usage), see docs/headless.md "Device grants".
// Hosting = a WebSocket to /v1/connect?host=1 that pings every 20 s. State is
// $HOME/.fake-pandacode.json (0600), the device $HOME/.fake-pandacode-device.json
// (0600, a real X25519 key). Prints the same lines module.nix matches on, and refuses what PandaCode
// refuses (--relay-token-file with --device-name or --pair-code-file).
//
// The relay's host socket, as PandaCode does it (src-tauri/src/remote/{config,attest}.rs,
// grants/offers.rs): with PANDACODE_RELAY_SOCKET every call and the WebSocket go through that
// Unix socket, never PANDACODE_RELAY_URL's TCP port (the URL stays the relay's identity; a
// missing socket is an error, no fall back). `--sign-in --relay-token-file` through it records
// the relay as this host's own in PandaCode's remote.json (`ownRelay` {account, relay, socket,
// proofKey}, ~/.local/share/ai.pandacode.desktop) once the relay there publishes the token
// file's proofKey and answers a fresh POST /v1/relay/attest for it. While hosting through that
// socket with a fresh attestation it applies the relay's `hostGrant` Control offers (every 2 s)
// to devices it has no decision for; otherwise it applies none and says so.
import { createHash, createPrivateKey, createPublicKey, diffieHellman, generateKeyPairSync, hkdfSync, randomBytes, randomUUID, timingSafeEqual } from "node:crypto";
import { existsSync, mkdirSync, readFileSync, renameSync, rmSync, writeFileSync } from "node:fs";
import { request } from "node:http";
import { connect } from "node:net";
import { dirname, join } from "node:path";

const STATE = join(process.env.HOME ?? "/nonexistent", ".fake-pandacode.json");
const DEVICE = join(process.env.HOME ?? "/nonexistent", ".fake-pandacode-device.json");
// PandaCode's settings file on Linux (data dir ai.pandacode.desktop): ownRelay lives here.
// Fake only: while this file exists, `serve --sign-in --relay-token-file` fails (tests/panda-relay.nix).
const FAIL_SIGN_IN = join(process.env.HOME ?? "/nonexistent", ".fake-pandacode-fail-sign-in");
const REMOTE_JSON = join(process.env.HOME ?? "/nonexistent", ".local", "share", "ai.pandacode.desktop", "remote.json");
const OFFER_POLL_MS = 2_000;
// relay/selfhost/proof.ts PROOF_CONTEXT and host-attest.ts attestBinding.
const PROOF_CONTEXT = "pandaos-relay device-proof v1";
const attestBinding = (nonce) => `host-attest:${nonce}`;
const SPKI_PREFIX = Buffer.from("302a300506032b656e032100", "hex");
const PKCS8_PREFIX = Buffer.from("302e020100300506032b656e04220420", "hex");
const NOT_SIGNED_IN = "This server is not signed in to PandaCode Connect. Run: pandacode serve --sign-in";
const PING_MS = 20_000;

const fail = (msg, code = 1) => {
  console.error(msg);
  process.exit(code);
};

function relayUrl() {
  const url = process.env.PANDACODE_RELAY_URL ?? "";
  if (process.env.PANDACODE_RELAY_AUTH !== "pairing" || !/^http:\/\/127\.0\.0\.1:\d+$/.test(url)) {
    fail("Remote access is not configured in this build (PANDACODE_RELAY_URL with PANDACODE_GITHUB_CLIENT_ID, or PANDACODE_RELAY_AUTH=pairing for a PandaOS relay).");
  }
  return new URL(url);
}

/** PANDACODE_RELAY_SOCKET: the relay's host socket, an absolute path of [A-Za-z0-9._/-]; else none. */
function relaySocket() {
  const socket = (process.env.PANDACODE_RELAY_SOCKET ?? "").trim();
  if (!socket) return undefined;
  if (!/^\/[A-Za-z0-9._/-]+$/.test(socket) || socket.includes("..")) fail(`PANDACODE_RELAY_SOCKET: not a plain absolute path: ${socket}`);
  return socket;
}

/** Where a call goes: the host socket when set (never the TCP port beside it), else the URL's host and port. */
const target = (url) => {
  const socket = relaySocket();
  return socket ? { socketPath: socket } : { host: url.hostname, port: url.port };
};

function call(url, method, path, { token, body } = {}) {
  return new Promise((resolve, reject) => {
    const data = body === undefined ? undefined : JSON.stringify(body);
    const headers = { host: url.host };
    if (token) headers.authorization = `Bearer ${token}`;
    if (data !== undefined) Object.assign(headers, { "content-type": "application/json", "content-length": Buffer.byteLength(data) });
    const req = request({ ...target(url), path, method, headers }, (res) => {
      let buf = "";
      res.setEncoding("utf8");
      res.on("data", (c) => (buf += c));
      res.on("end", () => {
        let parsed = null;
        try {
          parsed = buf ? JSON.parse(buf) : null;
        } catch {
          parsed = { error: buf.slice(0, 200) };
        }
        resolve({ status: res.statusCode, body: parsed });
      });
    });
    req.on("error", reject);
    req.end(data);
  });
}

const post = (url, path, body) => call(url, "POST", path, { body });
const getJson = (url, path, token) => call(url, "GET", path, { token });

/** This computer's id and X25519 key: made on first use, then kept (like PandaCode's data dir). */
function savedDevice() {
  if (existsSync(DEVICE)) return JSON.parse(readFileSync(DEVICE, "utf8"));
  const { publicKey, privateKey } = generateKeyPairSync("x25519");
  const raw = (der) => Buffer.from(der.subarray(der.length - 32)).toString("base64");
  const device = {
    id: randomUUID(),
    publicKey: raw(publicKey.export({ format: "der", type: "spki" })),
    privateKey: raw(privateKey.export({ format: "der", type: "pkcs8" })),
  };
  writeFileSync(DEVICE, JSON.stringify(device), { mode: 0o600 });
  return device;
}

/** attest.rs `verify`: the relay's proof for `nonce` from the holder of `proofKey`, in constant time. */
function verifyAttest(device, relayId, proofKey, nonce, proof) {
  if (typeof proof !== "string" || !device.privateKey || !relayId || !proofKey) return false;
  try {
    const shared = diffieHellman({
      privateKey: createPrivateKey({ key: Buffer.concat([PKCS8_PREFIX, Buffer.from(device.privateKey, "base64")]), format: "der", type: "pkcs8" }),
      publicKey: createPublicKey({ key: Buffer.concat([SPKI_PREFIX, Buffer.from(proofKey, "base64")]), format: "der", type: "spki" }),
    });
    if (shared.every((b) => b === 0)) return false;
    const info = `${PROOF_CONTEXT}|${relayId}|${device.id}|${attestBinding(nonce)}`;
    const expected = Buffer.from(Buffer.from(hkdfSync("sha256", shared, Buffer.alloc(0), info, 32)).toString("base64url"));
    const got = Buffer.from(proof);
    return got.length === expected.length && timingSafeEqual(got, expected);
  } catch {
    return false;
  }
}

/** The relay at the host socket proves it holds `proofKey` (POST /v1/relay/attest, a fresh nonce). */
async function attested(url, token, device, relayId, proofKey) {
  if (!relaySocket()) return false;
  const nonce = randomBytes(32).toString("base64url");
  const res = await call(url, "POST", "/v1/relay/attest", { token, body: { nonce } }).catch(() => null);
  return res?.status === 200 && verifyAttest(device, relayId, proofKey, nonce, res.body?.proof);
}

/** PandaCode's remote.json, `ownRelay` set or cleared (other fields kept), 0600. */
function saveOwnRelay(ownRelay) {
  let settings = {};
  try {
    settings = JSON.parse(readFileSync(REMOTE_JSON, "utf8"));
  } catch {
    settings = {};
  }
  const { ownRelay: _old, ...rest } = settings;
  mkdirSync(dirname(REMOTE_JSON), { recursive: true, mode: 0o700 });
  const tmp = `${REMOTE_JSON}.tmp`;
  writeFileSync(tmp, JSON.stringify(ownRelay ? { ...rest, ownRelay } : rest), { mode: 0o600 });
  renameSync(tmp, REMOTE_JSON);
}

function ownRelay() {
  try {
    return JSON.parse(readFileSync(REMOTE_JSON, "utf8")).ownRelay ?? null;
  } catch {
    return null;
  }
}

function deviceJson(name) {
  const { id, publicKey } = savedDevice();
  console.log(JSON.stringify({ id, name: name?.trim() || "fake", platform: "linux", publicKey }));
}

async function signInWithToken(tokenFile) {
  const url = relayUrl();
  const reply = JSON.parse(readFileSync(tokenFile, "utf8").trim());
  // Test knob: fail like a sign-in the relay refuses, before anything is saved.
  if (existsSync(FAIL_SIGN_IN)) fail(`Sign-in failed: ${FAIL_SIGN_IN} exists (test knob).`);
  if (reply.ok === false) fail(`Sign-in failed: The token file holds a refusal from the relay: ${reply.error}`);
  if (typeof reply.token !== "string" || typeof reply.account?.login !== "string") fail("Sign-in failed: The token file is not the JSON that `sign-in-host` printed.");
  if (!existsSync(DEVICE)) fail("Sign-in failed: This computer has no relay key yet. Run `pandacode serve --device-json` first.");
  const saved = savedDevice();
  const res = await getJson(url, "/v1/devices", reply.token);
  if (res.status !== 200) fail(`Sign-in failed: HTTP ${res.status} ${JSON.stringify(res.body)}`);
  const listed = res.body.devices.find((d) => d.id === saved.id);
  if (!listed) fail("Sign-in failed: The relay does not list this computer.");
  if (listed.publicKey !== saved.publicKey) fail("Sign-in failed: The relay has another key for this device.");
  const device = { id: saved.id, name: listed.name, platform: "linux", publicKey: saved.publicKey };
  // host_enroll.rs: through the host socket, the relay there must publish the token file's
  // proofKey and answer for it; only then is it recorded as this host's own relay.
  const socket = relaySocket();
  let own = null;
  if (socket) {
    const proofKey = reply.relay?.proofKey;
    const relayId = typeof reply.account.id === "string" && reply.account.id.startsWith("local:") ? reply.account.id.slice(6) : "";
    const info = await getJson(url, "/v1/relay", reply.token);
    if (typeof info.body?.proofKey !== "string") fail("Sign-in failed: The relay at the host socket publishes no proofKey: update pandaos-relay.");
    if (typeof proofKey === "string" && proofKey !== info.body.proofKey) fail("Sign-in failed: The relay at the host socket is not the one that signed this token in (its proofKey differs).");
    if (!(await attested(url, reply.token, saved, relayId, info.body.proofKey))) fail("Sign-in failed: The relay at the host socket did not prove its key.");
    own = { account: reply.account.id, relay: url.origin, socket, proofKey: info.body.proofKey };
  } else {
    console.log("Note: enrolled over TCP, so this host never applies the Control grants SSH approvals offer. Set PANDACODE_RELAY_SOCKET (pandaos-relay --host-socket) and sign in again.");
  }
  const state = { relay: url.origin, token: reply.token, account: reply.account, device };
  writeFileSync(STATE, JSON.stringify(state), { mode: 0o600 });
  saveOwnRelay(own);
  console.log(`Signed in as ${reply.account.login} — this server is now hosting for your devices.`);
  return state;
}

async function signIn(name, codeFile) {
  const url = relayUrl();
  if (!codeFile) fail("Sign-in failed: This PandaOS relay signs servers in with a code: pass --pair-code-file <file>.");
  const code = readFileSync(codeFile, "utf8").trim();
  const device = { id: randomUUID(), name, platform: "linux", publicKey: randomBytes(32).toString("base64") };
  const res = await post(url, "/v1/auth/code", { code, device });
  if (res.status !== 200) fail(`Sign-in failed: HTTP ${res.status} ${JSON.stringify(res.body)}`);
  const state = { relay: url.origin, token: res.body.token, account: res.body.account, device };
  writeFileSync(STATE, JSON.stringify(state), { mode: 0o600 });
  console.log(`Signed in as ${res.body.account.login} — this server is now hosting for your devices.`);
  return state;
}

// A minimal WebSocket client: Node's global WebSocket cannot send an Authorization header.
function host(state) {
  const url = new URL(state.relay);
  const socket = relaySocket();
  if (socket && !existsSync(socket)) fail(`serve: the relay's host socket ${socket} is missing (is panda-relay running?)`);
  const sock = socket ? connect(socket) : connect(Number(url.port), url.hostname);
  const key = randomBytes(16).toString("base64");
  let upgraded = false;
  let buf = Buffer.alloc(0);
  const frame = (text) => {
    const payload = Buffer.from(text);
    const mask = randomBytes(4);
    const masked = Buffer.from(payload.map((b, i) => b ^ mask[i % 4]));
    return Buffer.concat([Buffer.from([0x81, 0x80 | payload.length]), mask, masked]);
  };
  sock.on("connect", () => {
    sock.write(
      `GET /v1/connect?host=1 HTTP/1.1\r\nHost: ${url.host}\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n` +
        `Sec-WebSocket-Key: ${key}\r\nSec-WebSocket-Version: 13\r\nAuthorization: Bearer ${state.token}\r\n\r\n`,
    );
  });
  sock.on("data", (chunk) => {
    buf = Buffer.concat([buf, chunk]);
    if (!upgraded) {
      const end = buf.indexOf("\r\n\r\n");
      if (end < 0) return;
      const head = buf.subarray(0, end).toString();
      if (!head.startsWith("HTTP/1.1 101")) {
        if (/^HTTP\/1\.1 401/.test(head)) fail(NOT_SIGNED_IN);
        fail(`serve: relay refused the connection: ${head.split("\r\n")[0]}`);
      }
      upgraded = true;
      buf = buf.subarray(end + 4);
      console.log(`serve: hosting on ${state.relay}${socket ? ` through ${socket}` : ""} as ${state.device.name} (${state.device.id})`);
      sock.write(frame("ping"));
      setInterval(() => sock.write(frame("ping")), PING_MS);
      void watchOffers(url, state);
    }
    // Server frames are unmasked; a close frame (opcode 8) carries its code.
    while (buf.length >= 2) {
      const len = buf[1] & 0x7f;
      const off = len === 126 ? 4 : len === 127 ? 10 : 2;
      const size = len === 126 ? buf.readUInt16BE(2) : len === 127 ? Number(buf.readBigUInt64BE(2)) : len;
      if (buf.length < off + size) return;
      const opcode = buf[0] & 0x0f;
      const payload = buf.subarray(off, off + size);
      buf = buf.subarray(off + size);
      if (opcode === 8) {
        const code = payload.length >= 2 ? payload.readUInt16BE(0) : 1005;
        if (code === 4001) fail(NOT_SIGNED_IN);
        fail(`serve: relay closed the connection (${code})`);
      }
    }
  });
  sock.on("error", (err) => fail(`serve: ${err.message}`));
  sock.on("close", () => fail("serve: connection to the relay closed"));
}

/**
 * grants/offers.rs `trusted` + `apply_offers`: only with an ownRelay recorded at this relay and
 * account, through the socket recorded then, after this connection's relay proved the recorded key.
 */
async function watchOffers(url, state) {
  const own = ownRelay();
  const socket = relaySocket();
  const why = !own?.socket || !own?.proofKey
    ? "no own relay recorded through the host socket (enrolled over TCP or before the socket)"
    : own.socket !== socket ? `connected ${socket ? `through ${socket}` : "over TCP"}, not through ${own.socket}`
    : own.account !== state.account.id || own.relay !== url.origin ? "signed in to another relay or account than the recorded one"
    : !(await attested(url, state.token, savedDevice(), own.account.replace(/^local:/, ""), own.proofKey)) ? "the relay did not prove the recorded key"
    : null;
  if (why) return console.log(`serve: not applying grant offers: ${why}`);
  console.log("serve: relay attested; applying its Control grant offers");
  const tick = async () => {
    const res = await getJson(url, "/v1/devices", state.token).catch(() => null);
    if (res?.status === 200) applyOffers(res.body.devices);
  };
  await tick();
  setInterval(() => void tick(), OFFER_POLL_MS);
}

/** An offer gives Control to a device with no decision here: no entry, or pending under the same key and not this offer. */
function applyOffers(devices) {
  let list = readGrants();
  let changed = false;
  for (const d of devices) {
    const offer = d.hostGrant;
    if (!offer || offer.scope !== "control" || typeof offer.id !== "string" || typeof d.publicKey !== "string") continue;
    const fp = fingerprint(d.publicKey);
    const entry = list.find((e) => e.deviceId === d.id);
    if (entry && !(entry.scope === "pending" && entry.fingerprint === fp && entry.offer !== offer.id)) continue;
    list = [...list.filter((e) => e.deviceId !== d.id), { deviceId: d.id, name: d.name, scope: "control", fingerprint: fp, offer: offer.id }];
    changed = true;
    console.log(`serve: applied the relay's Control offer for ${d.name} (${d.id})`);
  }
  if (changed) writeGrants(list);
}

// Device grants (PandaCode docs/headless.md, "Device grants"; src-tauri/src/remote/grants.rs):
// connect-grants.json in the data dir (0600), {"devices": {ID: {scope, fingerprint, name, offer?}}}.
// Here as a list [{deviceId, scope, fingerprint, name, offer?}]; other top-level keys are kept.
const GRANTS = join(dirname(REMOTE_JSON), "connect-grants.json");
const LEVELS = ["view", "control", "full"];
const DEVICE_ID = /^[0-9A-Za-z_.:][0-9A-Za-z_.:-]{0,127}$/;

/** PandaCode's key fingerprint: SHA-256 of the raw key, first 16 bytes, lower-case hex. */
const fingerprint = (publicKey) => createHash("sha256").update(Buffer.from(publicKey, "base64")).digest().subarray(0, 16).toString("hex");

function readStore() {
  if (!existsSync(GRANTS)) return { devices: {} };
  const store = JSON.parse(readFileSync(GRANTS, "utf8"));
  const devices = store?.devices ?? {};
  if (typeof store !== "object" || Array.isArray(store) || typeof devices !== "object" || Array.isArray(devices)) {
    throw new Error(`${GRANTS} is not a grants store`);
  }
  return { ...store, devices };
}

function readGrants() {
  return Object.entries(readStore().devices).map(([deviceId, entry]) => ({ deviceId, ...entry }));
}

/** Atomic like PandaCode's store: a 0600 temp file renamed over the old one. */
function writeGrants(list) {
  const store = { ...readStore(), devices: Object.fromEntries(list.map(({ deviceId, ...entry }) => [deviceId, entry])) };
  mkdirSync(dirname(GRANTS), { recursive: true, mode: 0o700 });
  const tmp = `${GRANTS}.tmp`;
  writeFileSync(tmp, JSON.stringify(store), { mode: 0o600 });
  renameSync(tmp, GRANTS);
}

/** What `serve --devices --json` lists per device (grants/admin.rs Device). */
const listed = ({ deviceId, name, scope, fingerprint }) => ({ deviceId, name: name ?? "", scope, fingerprint: fingerprint ?? "" });

/** --json: one JSON line on stdout (refusals too, exit 1); text: a sentence, refusals on stderr. */
function grantReply(json, body, text) {
  if (json) console.log(JSON.stringify(body));
  else if (body.ok) console.log(text);
  else console.error(body.error);
  if (!body.ok) process.exit(1);
}

const noDevice = (id) => ({ ok: false, error: `This host has no device \`${id}\`. Connect to this server from that device first: it shows up as pending, then grant it.` });

function listDevices(json) {
  // Pending first, as PandaCode lists them.
  const list = [...readGrants()].map(listed).sort((a, b) => (a.scope === "pending" ? 0 : 1) - (b.scope === "pending" ? 0 : 1));
  if (json) return grantReply(true, { ok: true, devices: list });
  if (list.length === 0) return console.log("No devices have asked this host for access yet.");
  console.log("DEVICE ID                             ACCESS   KEY                  NAME");
  for (const d of list) {
    // A device blocked before it ever asked has no key on record.
    const key = d.fingerprint ? d.fingerprint.slice(0, 16).match(/.{4}/g).join(" ") : "-";
    console.log(`${d.deviceId.padEnd(36)}  ${d.scope.padEnd(7)}  ${key.padEnd(19)}  ${d.name}`);
  }
}

/** --grant ID LEVEL (level any case) or --revoke ID (back to pending). */
function changeGrant(id, scope, json) {
  const list = readGrants();
  const entry = list.find((d) => d.deviceId === id);
  if (!entry) return grantReply(json, noDevice(id));
  // grants/admin.rs: a grant binds to a key, so a device with none on record cannot be granted.
  if (scope !== "pending" && !entry.fingerprint) {
    return grantReply(json, { ok: false, error: `Device \`${id}\` has no key on record, so it cannot be granted. Connect to this server from that device again.` });
  }
  const previous = entry.scope;
  // Revoking a pending device changes nothing; a blocked one becomes pending (grants/admin.rs).
  const next = scope === "pending" && previous === "pending" ? previous : scope;
  const changed = next !== previous;
  if (changed) writeGrants(list.map((d) => (d.deviceId === id ? { ...d, scope: next } : d)));
  const body = { ok: true, deviceId: id, name: entry.name, scope: next, previous, changed, fingerprint: entry.fingerprint };
  const text =
    scope === "pending"
      ? `Took back ${entry.name} (${id})'s access (was ${previous}): it is ${next} until it is granted again.`
      : `Granted ${entry.name} (${id}) ${next} access (was ${previous}). A running pandacode serve applies this on the device's next request.`;
  grantReply(json, body, text);
}

/**
 * Fake only: device ID opens this host (its first request), as the real host records it: looked
 * up at the relay with the host token, then pending if new or if its key changed.
 */
async function testAsk(id) {
  const state = JSON.parse(readFileSync(STATE, "utf8"));
  const res = await getJson(new URL(state.relay), "/v1/devices", state.token);
  if (res.status !== 200) fail(`test-ask: HTTP ${res.status} ${JSON.stringify(res.body)}`);
  const at = res.body.devices.find((d) => d.id === id);
  if (!at) fail(`test-ask: the relay does not list device ${id}`);
  const fp = fingerprint(at.publicKey);
  const list = readGrants();
  const entry = list.find((d) => d.deviceId === id);
  // Blocked holds whatever the key (grants.rs scope_of); a known key keeps its entry.
  if (entry?.scope === "blocked" || entry?.fingerprint === fp) return console.log(JSON.stringify(entry));
  const asked = { deviceId: id, name: at.name, scope: "pending", fingerprint: fp };
  writeGrants([...list.filter((d) => d.deviceId !== id), asked]);
  console.log(JSON.stringify(asked));
}

function grantCommand(cmd, values, json) {
  if (cmd === "--devices") return listDevices(json);
  const [id, level] = values;
  if (!DEVICE_ID.test(id) || id.startsWith("-")) usageError(`error: invalid device id '${id}'`);
  if (cmd === "--test-ask") return testAsk(id);
  if (cmd === "--revoke") return changeGrant(id, "pending", json);
  const scope = level.toLowerCase();
  if (!LEVELS.includes(scope)) usageError(`error: invalid level '${level}': view, control or full (use --revoke for pending)`);
  return changeGrant(id, scope, json);
}

// Flags this fake knows: boolean ones, and how many values the others take. Anything
// else (or a stray word) is a usage error, exit 2, never a fallthrough to hosting.
const BOOLEAN_FLAGS = new Set(["--sign-in", "--sign-out", "--full-access", "--no-full-access", "--device-json", "--devices", "--json", "--help"]);
const VALUE_FLAGS = new Map([["--device-name", 1], ["--pair-code-file", 1], ["--relay-token-file", 1], ["--grant", 2], ["--revoke", 1], ["--test-ask", 1]]);
const GRANT_COMMANDS = ["--devices", "--grant", "--revoke", "--test-ask"];

const usageError = (msg) => fail(`${msg}\n${USAGE}`, 2);
const USAGE =
  "Usage: pandacode serve [--sign-in [--device-name <name>] [--pair-code-file <file> | --relay-token-file <file>]] " +
  "[--device-json [--device-name <name>]] [--devices | --grant <device-id> <level> | --revoke <device-id> | --test-ask <device-id>] [--json] " +
  "(fake, tests/panda-relay)";

/** argv after `serve` -> Map of flag -> true | [values]; exits 2 on anything unknown. */
function parseFlags(rest) {
  const flags = new Map();
  for (let i = 0; i < rest.length; i++) {
    const arg = rest[i];
    if (flags.has(arg)) usageError(`error: ${arg} given twice`);
    if (BOOLEAN_FLAGS.has(arg)) {
      flags.set(arg, true);
      continue;
    }
    const arity = VALUE_FLAGS.get(arg);
    if (arity === undefined) usageError(`error: unexpected argument '${arg}'`);
    const values = rest.slice(i + 1, i + 1 + arity);
    if (values.length < arity) usageError(`error: ${arg} needs ${arity === 1 ? "a value" : `${arity} values`}`);
    flags.set(arg, values);
    i += arity;
  }
  return flags;
}

async function main(argv) {
  const [cmd, ...rest] = argv;
  if (cmd !== "serve") usageError(`error: unknown command '${cmd ?? ""}'`);
  const flags = parseFlags(rest);
  if (flags.has("--help")) {
    console.log(USAGE);
    process.exit(2);
  }
  const value = (name) => flags.get(name)?.[0];
  const grantCmds = GRANT_COMMANDS.filter((f) => flags.has(f));
  if (grantCmds.length > 0) {
    // PandaCode: one of them per run, no flag but --json.
    if (grantCmds.length > 1) usageError(`error: choose one of ${GRANT_COMMANDS.join(", ")}`);
    const others = [...flags.keys()].filter((f) => f !== grantCmds[0] && f !== "--json");
    if (others.length > 0) usageError(`error: ${grantCmds[0]} takes no flag but --json (got ${others.join(", ")})`);
    return grantCommand(grantCmds[0], flags.get(grantCmds[0]), flags.has("--json"));
  }
  if (flags.has("--json")) usageError("error: --json works only with --devices, --grant and --revoke");
  if (flags.has("--full-access") || flags.has("--no-full-access")) {
    if (flags.size > 1) usageError("error: --full-access/--no-full-access take no other flag");
    console.log(`Full access for remote tasks is ${flags.has("--full-access") ? "on" : "off"}.`);
    return;
  }
  if (flags.has("--sign-out")) {
    if (flags.size > 1) usageError("error: --sign-out takes no other flag");
    rmSync(STATE, { force: true });
    saveOwnRelay(null);
    console.log("Signed out of PandaCode Connect.");
    return;
  }
  if (flags.has("--device-json")) {
    const others = [...flags.keys()].filter((f) => f !== "--device-json" && f !== "--device-name");
    if (others.length > 0) usageError(`error: --device-json takes only --device-name (got ${others.join(", ")})`);
    return deviceJson(value("--device-name"));
  }
  if (flags.has("--relay-token-file")) {
    if (!flags.has("--sign-in")) fail("--relay-token-file only works with --sign-in.", 2);
    if (flags.has("--pair-code-file")) fail("Choose one: --pair-code-file or --relay-token-file.", 2);
    if (flags.has("--device-name")) fail("--device-name does not apply with --relay-token-file: the name was set when the token was made (--device-json --device-name).", 2);
    return host(await signInWithToken(value("--relay-token-file")));
  }
  if (flags.has("--sign-in")) return host(await signIn(value("--device-name") ?? "fake", value("--pair-code-file")));
  if (flags.size > 0) usageError(`error: ${[...flags.keys()].join(", ")} needs --sign-in`);
  relayUrl();
  let state;
  try {
    state = JSON.parse(readFileSync(STATE, "utf8"));
  } catch {
    fail(NOT_SIGNED_IN);
  }
  host(state);
}

main(process.argv.slice(2)).catch((err) => fail(`Sign-in failed: ${err.message}`));
