// What a PandaCode device plus the owner's browser do on "Connect to PandaOS"
// (tests/panda-relay.nix): POST /v1/pair/start (with a proof of the relay's
// connect secret when given: never the secret itself), load /connect, submit the form (with the code from
// `panda-connect pair`, or none when the page is codeless) with the page's CSRF
// token, then exchange the verifier at /v1/auth/pair. A codeless page needs the
// confirmation the codeless start returned (PandaCode shows it in its Connect
// to PandaOS dialog; the owner types it on the page): submitted as
// `confirmation`, the way relay/selfhost/pair-routes.ts `connectSubmit` reads it.
// Prints one JSON line: {"start", "nonce", "approved", "status", "poll", "from",
// "codeless", "startCodeless", "relayId", "secureCookie", "approveHint", "rootHint",
// "grantButton", "requestId", "deviceId", "hostGrant", "error", "page"}; "nonce" is POST /v1/pair/nonce's status (null
// without --secret or with --plain-secret). A refused start prints
// {"start": <status>, "nonce", "approved": false, "error"} and exits 0.
//
// Usage: node pair-client.mjs BASE_URL [CODE] [--socket PATH] [--secret S]
//                             [--xff ADDR] [--xfp PROTO] [--device-id UUID] [--peek]
//                             [--request-file F (--code-file F | --await-root)] [--forge-grant]
//   BASE_URL  what the browser sees, e.g. http://127.0.0.1:8790 (Host and Origin)
//   CODE      the pairing code; leave it out to approve without one
//   --socket  connect to this Unix socket instead of BASE_URL's host and port
//   --secret  the connect secret (/run/panda-relay/relay-secret). Proven the way
//             PandaCode does over SSH: POST /v1/pair/nonce, then POST
//             /v1/pair/start with secretProof {nonce, mac}, mac =
//             base64url(HMAC-SHA256(secret, "pandaos-relay connect-secret v1|NONCE|CHALLENGE"))
//   --plain-secret  send the secret as-is ({"secret": S}, what an old
//             PandaCode did): the relay must refuse it
//   --xff     send X-Forwarded-For: ADDR with every request (a client spoofing
//             it, or a reverse proxy setting it)
//   --xfp     send X-Forwarded-Proto: PROTO with every request
//   --device-id  use this device id (a UUID) instead of a random one: a new
//             start from the same client for the same device replaces its
//             earlier request, so repeated checks stay under the relay's
//             3-pending-per-client cap
//   --peek    start a request and load the page, but do not submit the form
//   --forge-grant  submit the old "Approve and grant Control" (action
//             approve-grant) instead of "Approve": no page grants host access
//             any more, so the relay must approve without a Control offer
//   --request-file / --code-file  for a code bound to this request: once the
//             page is loaded, write the request id to --request-file, wait (up
//             to 2 minutes) for --code-file (`panda-connect approve <id>`'s
//             code) and submit that code
//   --request-file / --await-root  root approves instead of the page: write
//             the request id to --request-file, submit nothing and poll
//             /v1/auth/pair (up to 2 minutes) until `sudo panda-connect approve
//             <id> --grant control` (relay admin `approve`) approved it
import { createHash, createHmac, randomBytes, randomUUID } from "node:crypto";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { setTimeout as sleep } from "node:timers/promises";
import { request } from "node:http";
import { parseArgs } from "node:util";

const { values: opts, positionals } = parseArgs({
  allowPositionals: true,
  options: {
    socket: { type: "string" },
    secret: { type: "string" },
    "plain-secret": { type: "boolean" },
    xff: { type: "string" },
    xfp: { type: "string" },
    "device-id": { type: "string" },
    peek: { type: "boolean" },
    "forge-grant": { type: "boolean" },
    "await-root": { type: "boolean" },
    "request-file": { type: "string" },
    "code-file": { type: "string" },
  },
});
const [base, code] = positionals;
const root = opts["await-root"] === true;
const bound = opts["request-file"] !== undefined && !root;
const fileMode = opts["code-file"] !== undefined || root;
if (!base || positionals.length > 2 || (opts["request-file"] !== undefined) !== fileMode || (opts["code-file"] !== undefined && root) || (fileMode && positionals.length > 1)) {
  console.error("usage: pair-client.mjs BASE_URL [CODE] [--socket PATH] [--secret S [--plain-secret]] [--xff ADDR] [--xfp PROTO] [--device-id UUID] [--peek] [--request-file F (--code-file F | --await-root)] [--forge-grant]");
  process.exit(2);
}

/** The code `panda-connect approve` printed, once the test wrote it to --code-file. */
async function boundCode(requestId) {
  writeFileSync(opts["request-file"], `${requestId}\n`);
  for (let i = 0; i < 240; i++) {
    if (existsSync(opts["code-file"])) {
      const text = readFileSync(opts["code-file"], "utf8").trim();
      if (text) return text;
    }
    await sleep(500);
  }
  throw new Error(`no code in ${opts["code-file"]} after 2 minutes`);
}
const origin = new URL(base);

/** One HTTP request over TCP or the Unix socket; resolves to { status, headers, text }. */
function send(method, path, headers = {}, body) {
  const target = opts.socket ? { socketPath: opts.socket } : { host: origin.hostname, port: origin.port };
  const all = {
    host: origin.host,
    ...(opts.xff ? { "x-forwarded-for": opts.xff } : {}),
    ...(opts.xfp ? { "x-forwarded-proto": opts.xfp } : {}),
    ...headers,
  };
  if (body !== undefined) all["content-length"] = Buffer.byteLength(body);
  return new Promise((resolve, reject) => {
    const req = request({ ...target, method, path, headers: all }, (res) => {
      let text = "";
      res.setEncoding("utf8");
      res.on("data", (c) => (text += c));
      res.on("end", () => resolve({ status: res.statusCode, headers: res.headers, text }));
    });
    req.on("error", reject);
    req.end(body);
  });
}

// The relay answers 415 to a JSON POST without Content-Type: application/json.
const json = async (path, value) => {
  const res = await send("POST", path, { "content-type": "application/json" }, JSON.stringify(value));
  return { status: res.status, body: JSON.parse(res.text) };
};

const visible = (html) =>
  html.replace(/<style>[\s\S]*?<\/style>/g, "").replace(/<[^>]+>/g, " ").replace(/\s+/g, " ").trim();

const verifier = randomBytes(48).toString("base64url");
const challenge = createHash("sha256").update(verifier).digest("base64url");
const device = { id: opts["device-id"] ?? randomUUID(), name: "ci-laptop", platform: "macos", publicKey: randomBytes(32).toString("base64") };

/**
 * What PandaCode sends for the connect secret: an HMAC over a fresh relay nonce
 * and this challenge. Off the tunnel the relay issues no nonce (404); the proof
 * then uses a made-up one, which the relay must ignore there anyway.
 */
async function secretField() {
  if (opts.secret === undefined) return { nonce: null, field: {} };
  if (opts["plain-secret"]) return { nonce: null, field: { secret: opts.secret } };
  const issued = await json("/v1/pair/nonce", {});
  const nonce = issued.status === 200 && typeof issued.body?.nonce === "string" ? issued.body.nonce : randomBytes(40).toString("base64url");
  const mac = createHmac("sha256", Buffer.from(opts.secret, "utf8"))
    .update(`pandaos-relay connect-secret v1|${nonce}|${challenge}`)
    .digest("base64url");
  return { nonce: issued.status, field: { secretProof: { nonce, mac } } };
}

const secret = await secretField();
const started = await json("/v1/pair/start", { device, challenge, ...secret.field });
if (started.status !== 200) {
  console.log(JSON.stringify({ start: started.status, nonce: secret.nonce, approved: false, error: started.body?.error ?? null }));
  process.exit(0);
}
const { requestId } = started.body;

// The browser: the approval page sets a SameSite cookie bound to its CSRF token.
const page = await send("GET", `/connect?request=${requestId}`);
const csrf = /name="csrf" value="([^"]+)"/.exec(page.text)?.[1];
const setCookie = String(page.headers["set-cookie"] ?? "");
const cookie = setCookie.split(";")[0];
if (page.status !== 200 || !csrf || !cookie) throw new Error(`connect page: ${page.status} ${visible(page.text).slice(0, 200)}`);
const from = /<dt>Requested from<\/dt><dd>([^<]*)<\/dd>/.exec(page.text)?.[1] ?? null;
// The codeless page asks for the confirmation instead of a pairing code.
const codeless = page.text.includes('name="confirmation"');
// The page's "Relay ID" row: a label of GET /v1/relay's id (`fingerprint`).
const relayId = /<dt>Relay ID<\/dt><dd class="fp">([^<]*)<\/dd>/.exec(page.text)?.[1] ?? null;
const secureCookie = /;\s*Secure\b/i.test(setCookie);
// The page names the root command for exactly this request (`approve <id> --grant control`:
// a code for it on a code page, the approval with Control itself on a codeless one).
const approveHint = page.text.includes(`panda-connect approve ${requestId}`);
const rootHint = page.text.includes(`<code>sudo panda-connect approve ${requestId} --grant control</code>`);
// Whether the page still offers a button that grants host access (it must not).
const grantButton = page.text.includes("approve-grant") || page.text.includes("Approve and grant Control");

/** Root's approval over the admin socket: the poll answers 200 once it is done. */
async function rootApproved() {
  writeFileSync(opts["request-file"], `${requestId}\n`);
  // 428 while it waits (429 if this polls faster than the relay's poll budget allows).
  for (let i = 0; i < 60; i++) {
    const polled = await json("/v1/auth/pair", { requestId, verifier });
    if (polled.status !== 428 && polled.status !== 429) return polled;
    await sleep(2000);
  }
  throw new Error("not approved by root after 2 minutes");
}

let submitted = { status: 0, text: page.text };
const byRoot = root && !opts.peek ? await rootApproved() : null;
if (!opts.peek && !root) {
  const typed = bound ? await boundCode(requestId) : code;
  const confirmation = codeless && typeof started.body.confirmation === "string" ? { confirmation: started.body.confirmation } : {};
  const form = new URLSearchParams({ request: requestId, csrf, action: opts["forge-grant"] ? "approve-grant" : "approve", ...(typed ? { code: typed } : {}), ...confirmation });
  submitted = await send(
    "POST",
    "/connect",
    { "content-type": "application/x-www-form-urlencoded", origin: origin.origin, cookie },
    form.toString(),
  );
}
const approved = byRoot ? byRoot.status === 200 : submitted.status === 200 && submitted.text.includes("Device approved");
// The page's error line after a refused submit (a wrong or unbound code, say).
const pageError = /<p class="error" role="alert">([\s\S]*?)<\/p>/.exec(submitted.text)?.[1] ?? null;

// PandaCode's poll: 200 with a relay token once approved.
const polled = byRoot ?? (approved ? await json("/v1/auth/pair", { requestId, verifier }) : { status: 0, body: null });
console.log(JSON.stringify({
  start: started.status,
  nonce: secret.nonce,
  approved: approved && polled.status === 200 && typeof polled.body?.token === "string",
  status: submitted.status,
  poll: polled.status,
  from,
  codeless,
  startCodeless: started.body.codeless === true,
  relayId,
  secureCookie,
  approveHint,
  rootHint,
  grantButton,
  requestId,
  deviceId: device.id,
  // /v1/auth/pair's `hostGrant`: "control" when the approval bound a Control offer.
  hostGrant: polled.body?.hostGrant ?? null,
  error: pageError === null ? null : visible(pageError),
  page: visible(submitted.text).slice(0, 300),
}));
