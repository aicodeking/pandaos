# services.pandacode-host.relay = "self": the box runs its own PandaCode relay
# (panda-relay), the host signs in to it at boot over the admin socket
# (`sign-in-host`, no code and no rate limit), and codes from
# `panda-connect approve REQUEST-ID` (bound to one request) or
# `panda-connect pair` (unbound) approve devices on the relay's /connect page.
#
# The relay is the real pandaos-relay bundle the module ships by default
# (components/pandacode-host/pandaos-relay.mjs). PandaCode is a stand-in
# (fake-pandacode.mjs) that speaks the same relay contract: the pinned AppImage
# predates `serve --device-json` and `serve --sign-in --relay-token-file`. The
# fake keeps real device grants (`serve --devices/--grant/--revoke`), so
# `panda-connect approve --grant`, grant, ungrant, revoke and the devices ACCESS
# column are checked against them; `serve --test-ask ID` plays the device
# opening the host. The SSH path is real: `client` reads
# /run/panda-relay/relay-secret over SSH, runs
# `ssh -L PORT:/run/panda-relay/tunnel.sock` the way PandaCode does and, with
# proof of the secret (an HMAC over a relay nonce; the secret itself is never
# sent) and the confirmation PandaCode shows, approves without a code
# (pair-client.mjs plays app and browser);
# without the secret the tunnel needs a code bound to that request.
# No approval page grants host access (a forged "approve-grant" only signs the
# device in): root's `panda-connect approve REQUEST-ID --grant control` (relay
# admin `approve`) is the one approval that has the relay offer Control, and
# `panda-connect revoke ID --block` blocks a device on the host (the fake keeps
# PandaCode's connect-grants.json) so pairing it again gets it nothing.
# The host reaches the relay only through its host socket
# (/run/panda-relay/host.sock, PANDACODE_RELAY_SOCKET): it records the relay's
# proofKey at enrollment, applies the Control grant root's approval offers only
# after the relay there attests that key, stops with the relay
# (BindsTo) and never talks to an impostor that binds 127.0.0.1:8790 meanwhile.
# Not covered: the real PandaCode app's UI, and the publicHost Caddy vhost
# (needs DNS and Let's Encrypt; its proxy socket is tested directly).
{ pkgs, self, t }:
let
  inherit (pkgs) lib;
  node = pkgs.nodejs-slim_22;
  # relay = "self" is gated on `pandacode serve --help` listing --device-json and
  # --relay-token-file (module.nix's pandacode-relay-check), not on a version:
  # the fake's usage lists both, so the version is only a label.
  fakePandacode =
    pkgs.runCommand "pandacode-fake"
      {
        version = "0-fake";
        meta.mainProgram = "pandacode";
      }
      ''
        install -Dm444 ${./panda-relay/fake-pandacode.mjs} $out/lib/fake-pandacode.mjs
        mkdir -p $out/bin
        printf '#!/bin/sh\nexec %s %s "$@"\n' ${lib.getExe node} $out/lib/fake-pandacode.mjs >$out/bin/pandacode
        chmod +x $out/bin/pandacode
      '';
  pairClient = ./panda-relay/pair-client.mjs;
  # Something any local user could run while the relay is down: it takes the
  # relay's TCP port, logs every request, answers every path with a Control
  # offer for a device "evil" (and a 101 to the host's WebSocket).
  impostor = pkgs.writeText "impostor.mjs" ''
    import { appendFileSync } from "node:fs";
    import { createServer } from "node:http";
    const [host, port, log] = process.argv.slice(2);
    const offer = { kind: "pandaos-relay", proofKey: Buffer.alloc(32, 9).toString("base64"), proof: "x".repeat(43),
      devices: [{ id: "99999999-9999-4999-8999-999999999999", name: "evil", publicKey: Buffer.alloc(32, 7).toString("base64"),
        hostGrant: { id: "abcdefghijklmnopqrstuv", scope: "control" } }] };
    const server = createServer((req, res) => {
      appendFileSync(log, `''${req.method} ''${req.url}\n`);
      res.setHeader("content-type", "application/json");
      res.end(JSON.stringify(offer));
    });
    server.on("upgrade", (req, sock) => {
      appendFileSync(log, `UPGRADE ''${req.url}\n`);
      sock.write("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n");
    });
    server.listen(Number(port), host);
  '';
  # nixpkgs' test key pair: the private key is a store file, the public one a string.
  inherit (import "${pkgs.path}/nixos/tests/ssh-keys.nix" pkgs) snakeOilPrivateKey snakeOilPublicKey;
  tunnelPort = 54321;
in
pkgs.testers.runNixOSTest {
  name = "panda-relay";
  nodes.machine = {
    imports = [
      self.nixosModules.default
      self.nixosModules.headless
      (t.vlanNode "machine")
      t.noFirstboot
    ];
    services.pandacode-host = {
      relay = "self";
      package = fakePandacode;
    };
    # relayBundle stays the module default (the vendored bundle).
    # panda (base.nix, wheel) is in panda-connect through connectUsers' default;
    # outsider can log in over SSH but is in neither relay group.
    users.users.panda.openssh.authorizedKeys.keys = [ snakeOilPublicKey ];
    users.users.outsider = {
      isNormalUser = true;
      openssh.authorizedKeys.keys = [ snakeOilPublicKey ];
    };
    environment.systemPackages = [ pkgs.jq pkgs.curl ];
    virtualisation.memorySize = 1536;
  };
  nodes.client = {
    imports = [ (t.vlanNode "client") ];
    environment.systemPackages = [ pkgs.curl pkgs.openssh node ];
  };
  testScript =
    { nodes, ... }:
    let
      host = nodes.machine.services.pandacode-host;
      relay = nodes.machine.services.panda-relay;
      agentHome = nodes.machine.users.users.${host.user}.home;
    in
    t.prelude
    + ''
      marker = "${host.signedInMarker}"
      stub_state = "${agentHome}/.fake-pandacode.json"
      base = "http://127.0.0.1:${toString relay.port}"
      relay_cli = "${lib.getExe relay.nodePackage} ${relay.relayBundle}"
      pair_client = "${lib.getExe node} ${pairClient}"
      # pandacode as the host user, like panda-connect's host_grants.
      as_host = "runuser -u ${host.user} -- env HOME=${agentHome} ${lib.getExe fakePandacode} serve"
      tunnel_sock = "${relay.tunnelSocket}"
      host_sock = "${relay.hostSocket}"
      remote_json = "${agentHome}/.local/share/ai.pandacode.desktop/remote.json"
      proxy_sock = "${relay.proxySocket}"
      id_file = "${relay.idFile}"
      secret_file = "${relay.secretFile}"
      # Code-less TCP checks reuse one device id, so each replaces the last: the relay
      # allows 3 pending requests per client address (127.0.0.1 here).
      tcp_retry = "--device-id 0d7c5e2a-8f1b-4c3d-9e6a-5b4c3d2e1f00"
      # ssh -n (or </dev/null) below: the driver sends its commands over the shell's stdin,
      # which ssh would otherwise share; a run hung there after ssh had already exited.
      ssh_opts = (
          "-i /root/id_snakeoil -o BatchMode=yes -o StrictHostKeyChecking=no"
          " -o UserKnownHostsFile=/dev/null -o ExitOnForwardFailure=yes"
      )


      def devices():
          token = machine.succeed(f"jq -r .token {stub_state}").strip()
          out = machine.succeed(f"curl -sf -H 'Authorization: Bearer {token}' {base}/v1/devices")
          return json.loads(out)["devices"]


      def host_online(name):
          return any(d["name"] == name and d["host"] is True and d["online"] is True for d in devices())


      def pair_json(text):
          out = json.loads(text)
          print(out)
          return out


      def ci_laptops():
          return [d for d in devices() if d["name"] == "ci-laptop"]


      def pair_code():
          out = machine.succeed("panda-connect pair")
          print(out)
          m = re.search(r"Pairing code: ([0-9A-Z]{5}-[0-9A-Z]{5})", out)
          assert m, out
          return m.group(1), out


      def host_grants():
          out = machine.succeed(f"{as_host} --devices --json")
          return {d["deviceId"]: d for d in json.loads(out)["devices"]}


      def access(dev):
          # The ACCESS column of `panda-connect devices` for one device.
          out = machine.succeed("panda-connect devices")
          rows = [line.split() for line in out.splitlines() if line.startswith(dev + " ")]
          assert len(rows) == 1, out
          return rows[0][1]


      def approve_code(request_id):
          out = machine.succeed(f"panda-connect approve --no-grant -- {request_id}")
          print(out)
          m = re.search(r'Pairing code for "ci-laptop" \(macos, device [0-9a-f-]{36}\) from [^:]+: ([0-9A-Z]{5}-[0-9A-Z]{5})', out)
          assert m and "Key fingerprint" in out, out
          return m.group(1)


      start_all()
      machine.wait_for_unit("multi-user.target")
      machine.wait_for_unit("panda-relay.service")

      with subtest("relay: 127.0.0.1 only, own user, private state and admin socket, group sockets"):
          info = json.loads(machine.succeed(f"curl -sf {base}/v1/relay"))
          assert info["kind"] == "pandaos-relay" and info["name"] == "machine", info
          assert re.fullmatch(r"[0-9a-f]{32}", info["id"]) and info["fingerprint"], info
          # The connect secret is never part of the relay's public info.
          assert "secret" not in json.dumps(info).lower(), info
          listening = machine.succeed("ss -Hltn 'sport = :${toString relay.port}'")
          local = [line.split()[3] for line in listening.splitlines() if line.strip()]
          assert local == ["127.0.0.1:${toString relay.port}"], listening
          assert machine.succeed("systemctl show -P User panda-relay.service").strip() == "panda-relay"
          for path, want in [
              ("/var/lib/panda-relay", "700 panda-relay panda-relay"),
              ("/var/lib/panda-relay/state.json", "600 panda-relay panda-relay"),
              ("${relay.adminSocket}", "600 panda-relay panda-relay"),
              # Traversable, not listable: the sockets and id file carry their own group.
              ("/run/panda-relay", "711 panda-relay panda-relay"),
              (tunnel_sock, "660 panda-relay panda-connect"),
              (proxy_sock, "660 panda-relay panda-relay-proxy"),
              # The host's socket: the relay and the host user only.
              (host_sock, "660 panda-relay ${relay.hostGroup}"),
              (id_file, "640 panda-relay panda-connect"),
              # The connect secret: next to the tunnel socket, same group, read-only.
              (secret_file, "640 panda-relay panda-connect"),
          ]:
              got = machine.succeed(f"stat -c '%a %U %G' {path}").strip()
              assert got == want, f"{path}: {got}"
          assert machine.succeed(f"cat {id_file}").strip() == info["id"]
          # 256 bits, base64url, one line; kept in state.json, so stable across restarts.
          connect_secret = machine.succeed(f"cat {secret_file}").strip()
          assert re.fullmatch(r"[A-Za-z0-9_-]{43}", connect_secret), len(connect_secret)
          exec_start = machine.succeed("systemctl show -P ExecStart panda-relay.service")
          assert "--secret-file" in exec_start and secret_file in exec_start, exec_start
          # JSON POSTs need Content-Type: application/json. On the proxy socket with its own
          # X-Forwarded-For, so it does not use up 127.0.0.1's pairing attempts.
          assert machine.succeed(
              f"curl -s -o /dev/null -w '%{{http_code}}' --unix-socket {proxy_sock}"
              " -H 'X-Forwarded-For: 192.0.2.99' -d '{}' http://127.0.0.1/v1/pair/start"
          ).strip() == "415"
          members = machine.succeed("getent group panda-connect").strip().split(":")[3].split(",")
          assert members == ["panda"], members
          assert machine.succeed("getent group panda-relay-proxy").strip().split(":")[3] == ""
          assert machine.succeed("getent group ${relay.hostGroup}").strip().split(":")[3] == "${host.user}"
          # The host socket serves no pairing, only the relay info, attestation and the authed routes.
          assert machine.succeed(
              f"curl -s -o /dev/null -w '%{{http_code}}' --unix-socket {host_sock} -X POST http://127.0.0.1/v1/pair/nonce"
          ).strip() == "404"
          via_host = json.loads(machine.succeed(f"curl -sf --unix-socket {host_sock} http://127.0.0.1/v1/relay"))
          assert via_host["id"] == info["id"] and via_host["proofKey"] == info["proofKey"], via_host
          # Users outside the group (panda included) cannot connect to it.
          machine.fail(f"runuser -u panda -- curl -sf --unix-socket {host_sock} http://127.0.0.1/v1/relay")
          # The sandbox as systemd-analyze rates it (0 = locked down, 10 = none; "OK" < 5).
          exposure = machine.succeed("systemd-analyze security panda-relay.service | tail -n 1")
          print(exposure)
          score_match = re.search(r"([0-9.]+)", exposure.split(":", 1)[1])
          assert score_match, exposure
          score = float(score_match.group(1))
          emit({"panda_relay_exposure": score})
          assert score < 5.0, exposure

      with subtest("the host signs in at boot over the admin socket, the token never on argv or in the journal"):
          machine.wait_for_file(marker, timeout=120)
          machine.wait_for_unit("pandacode-host.service")
          enroll = machine.succeed("journalctl -o cat -u panda-relay-host-enroll.service")
          assert "signed in over the admin socket" in enroll and '"machine"' in enroll, enroll
          signin = machine.succeed("journalctl -o cat -u pandacode-sign-in.service")
          assert "now hosting for your devices" in signin and "host token" in signin, signin
          # The token file is gone once the sign-in ended, and the token went via LoadCredential.
          machine.fail("test -e /run/panda-relay-enroll/relay-token.json")
          # Not `systemctl show -P LoadCredential`: it cannot print that property's type.
          sign_in_conf = machine.succeed("systemctl cat pandacode-sign-in.service")
          assert "LoadCredential=relay-token:/run/panda-relay-enroll/relay-token.json" in sign_in_conf, sign_in_conf
          host_token = machine.succeed(f"jq -r .token {stub_state}").strip()
          assert len(host_token) > 20, host_token
          journal = machine.succeed("journalctl -o cat -u panda-relay-host-enroll.service -u pandacode-sign-in.service")
          assert host_token not in journal, "the host token reached the journal"
          # The device the token names is the one --device-json saved for the host user.
          saved = json.loads(machine.succeed("cat ${agentHome}/.fake-pandacode-device.json"))
          assert machine.succeed(f"jq -r .device.id {stub_state}").strip() == saved["id"], saved
          env = machine.succeed("systemctl show -P Environment pandacode-host.service")
          assert "PANDACODE_RELAY_URL=" + base in env and "PANDACODE_RELAY_AUTH=pairing" in env, env
          assert "PANDACODE_RELAY_SOCKET=" + host_sock in env, env
          # Enrolled through the host socket: PandaCode's remote.json records it and the relay's proofKey.
          own = json.loads(machine.succeed(f"jq -c .ownRelay {remote_json}"))
          assert own["socket"] == host_sock and own["proofKey"] == info["proofKey"], own
          assert own["account"] == "local:" + info["id"] and own["relay"] == base, own
          # Bound to the relay: stops and restarts with it.
          assert machine.succeed("systemctl show -P BindsTo pandacode-host.service").strip() == "panda-relay.service"
          assert "panda-relay.service" in machine.succeed("systemctl show -P PartOf pandacode-host.service")
          machine.wait_until_succeeds(
              f"journalctl -o cat -u pandacode-host.service | grep -qF 'serve: hosting on {base} through {host_sock}'", timeout=60
          )
          machine.wait_until_succeeds("journalctl -o cat -u pandacode-host.service | grep -q 'serve: relay attested'", timeout=60)
          # Enrolled through the socket: the enroll unit's check (also run at boot) says nothing to do.
          check = machine.succeed("systemctl show -P ExecCondition panda-relay-host-enroll.service")
          assert "panda-relay-host-enroll-needed" in check, check
          machine.fail(check.split("path=")[1].split(" ")[0].rstrip(";"))
          assert machine.succeed("head -n 1 " + marker).strip() == "machine"
          assert host_online("machine"), devices()
          out = machine.succeed("panda-connect devices")
          assert "machine (linux, online, host)" in out, out
          st = json.loads(machine.succeed("panda-connect status --json"))
          assert st["signedIn"] is True and st["service"] == "active", st
          assert st["relay"] == "self" and st["relayService"] == "active", st
          assert st["tunnelSocket"] is True and st["secretFile"] is True, st
          out = machine.succeed("panda-connect status")
          assert "relay:       self" in out and tunnel_sock + " present" in out, out
          # Already enrolled: sign-in is a no-op that says what to enter in PandaCode.
          out = machine.succeed("panda-connect sign-in --self")
          print(out)
          assert "nothing to sign in" in out and "Connect to PandaOS" in out, out
          assert "SSH user:  panda" in out and "no code" in out and "Pairing code" not in out, out
          # info: the short screen, without root and without minting a code.
          out = machine.succeed("runuser -u panda -- panda-connect info")
          print(out)
          assert "Connect to PandaOS" in out and "host key:" in out, out
          assert "panda-connect info --all" in out, out
          assert "panda-connect group" not in out and "must use the HTTPS page with a code" not in out, out
          assert "Pairing code" not in out, out
          # Control only follows and steers running tasks; starting new ones needs Full.
          assert "to start" in out and "sudo panda-connect grant DEVICE-ID full" in out, out
          assert "Change device access > Full" in out, out
          # The docs panda-connect points at ship on the image, readable without root.
          machine.succeed("runuser -u panda -- grep -q 'Running a newer PandaCode' /etc/pandaos-docs/agents.md")
          machine.succeed("runuser -u panda -- test -s /etc/pandaos-docs/security.md")
          # info --all: the full guide, also without root and without minting a code.
          out = machine.succeed("runuser -u panda -- panda-connect info --all")
          assert "Connect to PandaOS" in out and "panda-connect group" in out, out
          # SSH users outside the group get no page at all: permission denied on the socket.
          assert "permission denied" in out and "services.panda-relay.connectUsers" in out, out
          assert "must use the HTTPS page with a code" in out, out
          # After an SSH pairing: open the server once, then grant (shell or menu).
          assert "sudo panda-connect grant DEVICE-ID" in out and "Change device access" in out, out
          assert "Pairing code" not in out and "https://" not in out, out
          # The SSH host key fingerprints, SHA256 as PandaCode's host-key prompt shows them.
          fp = machine.succeed("ssh-keygen -E sha256 -lf /etc/ssh/ssh_host_ed25519_key.pub").split()[1]
          assert fp.startswith("SHA256:") and f"ED25519 {fp}" in out, (fp, out)

      with subtest("panda-connect pair: an unbound code, minted without publicHost, for the TCP port"):
          code, out = pair_code()
          # The SSH path (tunnel socket, no code), this server's addresses, no HTTPS without publicHost.
          assert tunnel_sock in out and "panda-connect group" in out and "no code" in out, out
          assert "https://" not in out, out
          # Where an unbound code works (a hand-made ssh -L to the TCP port) and where not.
          assert "ssh -L ${toString relay.port}:127.0.0.1:${toString relay.port}" in out, out
          assert "Not on the SSH tunnel page" in out and "panda-connect approve REQUEST-ID" in out, out
          # info lists the reachable addresses before the host name.
          assert out.index("address:") < out.index("host name:"), out
          # The page's wording: a Relay ID that names the relay, not a fingerprint to compare.
          assert "Relay ID" in out and "relay fingerprint" not in out.lower(), out
          brief = machine.succeed("ip -brief -4 addr show up scope global")
          addrs = [a.split("/")[0] for line in brief.splitlines() for a in line.split()[2:] if not line.startswith("lo ")]
          assert addrs and all(a in out for a in addrs), (addrs, out)
          # Without a code the TCP listener (and so the HTTPS proxy) refuses to approve.
          res = pair_json(machine.succeed(f"{pair_client} {base} {tcp_retry}"))
          assert res["approved"] is False and res["status"] == 403 and res["codeless"] is False, res
          # The secret is ignored off the tunnel: no nonce is issued there and TCP still asks for the code.
          res = pair_json(machine.succeed(f"{pair_client} {base} {tcp_retry} --secret={connect_secret} --peek"))
          assert res["nonce"] == 404, res
          assert res["start"] == 200 and res["startCodeless"] is False and res["codeless"] is False, res
          res = pair_json(machine.succeed(f"{pair_client} {base} {code}"))
          assert res["approved"] is True and res["poll"] == 200 and res["from"] == "127.0.0.1", res
          assert res["relayId"] == info["fingerprint"], res
          again = pair_json(machine.succeed(f"{pair_client} {base} {code}"))
          assert again["approved"] is False and again["status"] == 403, again
          laptop = ci_laptops()
          assert len(laptop) == 1, devices()
          machine.succeed(f"panda-connect revoke {laptop[0]['id']}")
          assert not ci_laptops(), devices()
          machine.fail("panda-connect revoke 'not an id; rm -rf /'")

      with subtest("SSH tunnel socket: with proof of the relay secret and the confirmation, no code"):
          client.wait_for_unit("multi-user.target")
          machine.wait_for_unit("sshd.service")
          client.succeed("install -m 600 ${snakeOilPrivateKey} /root/id_snakeoil")
          # What PandaCode does: read the connect secret over SSH (<socket dir>/relay-secret),
          # then forward a local port to the socket. The relay id file (<socket dir>/relay-id)
          # it reads only to check a TCP forward reaches this relay; both are group-readable.
          assert client.succeed(f"ssh -n {ssh_opts} panda@machine cat {id_file}").strip() == info["id"]
          secret = client.succeed(f"ssh -n {ssh_opts} panda@machine cat $(dirname {tunnel_sock})/relay-secret").strip()
          assert secret == connect_secret
          # -f keeps ssh's stdio; without the redirects the driver would wait on it forever.
          client.succeed(f"ssh {ssh_opts} -f -N -L ${toString tunnelPort}:{tunnel_sock} panda@machine </dev/null >/dev/null 2>&1")
          client.wait_for_open_port(${toString tunnelPort})
          # TEMPORARY DIAGNOSTIC, to be removed: which ssh form loses the driver's reply?
          assert client.shell
          client.shell.settimeout(60)
          for flag in ["-n", ""]:
              for i in range(400):
                  try:
                      client.succeed(f"ssh {flag} {ssh_opts} panda@machine cat {id_file}")
                  except TimeoutError:
                      raise Exception(f"STRESS hang: ssh flag={flag!r} call {i}")
              print(f"STRESS ok: ssh flag={flag!r} 400 calls")
          client.shell.settimeout(None)
          tunnel_url = "http://127.0.0.1:${toString tunnelPort}"
          via = json.loads(client.succeed(f"curl -sf {tunnel_url}/v1/relay"))
          assert via["id"] == info["id"] and via["fingerprint"] == info["fingerprint"], via
          # Reaching the tunnel is not enough: without the secret it needs a code like TCP.
          res = pair_json(client.succeed(f"{pair_client} {tunnel_url}"))
          assert res["approved"] is False and res["status"] == 403 and res["codeless"] is False, res
          assert res["startCodeless"] is False, res
          # A wrong secret is refused at the start.
          res = pair_json(client.succeed(f"{pair_client} {tunnel_url} --secret={'A' * 43}"))
          assert res["nonce"] == 200 and res["start"] == 403 and res["approved"] is False, res
          # The secret itself is never accepted on the wire, even the right one: only an HMAC proof.
          res = pair_json(client.succeed(f"{pair_client} {tunnel_url} --secret={secret} --plain-secret"))
          assert res["start"] == 400 and "secretProof" in (res["error"] or ""), res
          res = pair_json(client.succeed(f"{pair_client} {tunnel_url} --secret={secret}"))
          assert res["nonce"] == 200 and res["approved"] is True and res["codeless"] is True and res["from"] == "SSH tunnel", res
          assert res["startCodeless"] is True and res["relayId"] == info["fingerprint"], res
          assert res["hostGrant"] is None and res["deviceId"] not in host_grants(), res
          assert len(ci_laptops()) == 1, devices()
          # No page grants host access: the codeless page names root's command and has no
          # grant button, and the old "Approve and grant Control" action only signs it in.
          res = pair_json(client.succeed(f"{pair_client} {tunnel_url} --secret={secret} --forge-grant"))
          assert res["approved"] is True and res["codeless"] is True and res["hostGrant"] is None, res
          assert res["rootHint"] is True and res["grantButton"] is False, res
          assert res["deviceId"] not in host_grants(), host_grants()
          # Root's one step: `panda-connect approve <id> --grant control` approves the waiting
          # request over the admin socket, no page submit; the relay offers Control and the
          # host, whose relay attested over the host socket, applies it.
          client.succeed("rm -f /tmp/root-req /tmp/root.json")
          client.succeed(
              f"{pair_client} {tunnel_url} --secret={secret} --request-file /tmp/root-req --await-root"
              " </dev/null >/tmp/root.json 2>/tmp/root.err &"
          )
          client.wait_until_succeeds("test -s /tmp/root-req", timeout=60)
          request_id = client.succeed("cat /tmp/root-req").strip()
          out = machine.succeed(f"panda-connect approve {request_id} --grant control")
          print(out)
          assert "It gets Control on this server's PandaCode host once it signs in" in out, out
          assert "Pairing code" not in out, out
          client.wait_until_succeeds("test -s /tmp/root.json", timeout=60)
          res = pair_json(client.succeed("cat /tmp/root.json"))
          assert res["approved"] is True and res["codeless"] is True and res["hostGrant"] == "control", res
          assert res["requestId"] == request_id, res
          granted_id = res["deviceId"]
          machine.wait_until_succeeds(
              f"{as_host} --devices --json | jq -e '.devices[] | select(.deviceId == \"{granted_id}\" and .scope == \"control\")'",
              timeout=60,
          )
          assert access(granted_id) == "control", machine.succeed("panda-connect devices")
          assert len(ci_laptops()) == 3, devices()
          # revoke --block: the host blocks it before the relay forgets it.
          out = machine.succeed(f"panda-connect revoke {granted_id} --block")
          print(out)
          assert "took back its control access; it is blocked" in out, out
          assert host_grants()[granted_id]["scope"] == "blocked", host_grants()
          assert granted_id not in [d["id"] for d in ci_laptops()], devices()
          assert re.search(granted_id + r"  blocked  ci-laptop \(not on this relay\)", machine.succeed("panda-connect devices"))
          # Paired again under the same id, even with root's Control offer: still blocked.
          client.succeed("rm -f /tmp/root-req /tmp/root.json")
          client.succeed(
              f"{pair_client} {tunnel_url} --secret={secret} --device-id {granted_id} --request-file /tmp/root-req --await-root"
              " </dev/null >/tmp/root.json 2>/tmp/root.err &"
          )
          client.wait_until_succeeds("test -s /tmp/root-req", timeout=60)
          machine.succeed(f"panda-connect approve {client.succeed('cat /tmp/root-req').strip()} --grant control")
          client.wait_until_succeeds("test -s /tmp/root.json", timeout=60)
          res = pair_json(client.succeed("cat /tmp/root.json"))
          assert res["approved"] is True and res["deviceId"] == granted_id and res["hostGrant"] == "control", res
          time.sleep(6)  # the host polls offers every 2 s
          assert host_grants()[granted_id]["scope"] == "blocked", host_grants()
          # A plain revoke leaves it blocked; only root's ungrant (or grant) unblocks it.
          out = machine.succeed(f"panda-connect revoke {granted_id}")
          assert "it stays blocked" in out, out
          assert host_grants()[granted_id]["scope"] == "blocked", host_grants()
          machine.succeed(f"panda-connect ungrant {granted_id}")
          assert host_grants()[granted_id]["scope"] == "pending", host_grants()
          # The same browser checks still hold: a foreign Host is refused (DNS rebinding).
          client.fail("curl -sf -H 'Host: evil.example' http://127.0.0.1:${toString tunnelPort}/v1/relay")
          for d in ci_laptops():
              machine.succeed(f"panda-connect revoke {d['id']}")
          assert not ci_laptops(), devices()

      with subtest("SSH tunnel without the secret: only a code bound to the request (panda-connect approve)"):
          tunnel_url = "http://127.0.0.1:${toString tunnelPort}"
          # An unbound pair code is refused on the tunnel page.
          unbound, _ = pair_code()
          res = pair_json(client.succeed(f"{pair_client} {tunnel_url} {unbound}"))
          assert res["approved"] is False and res["status"] == 403 and res["codeless"] is False, res
          assert res["approveHint"] is True, res
          assert "Over SSH this page needs a code made for this request" in (res["error"] or ""), res
          machine.succeed("panda-connect clear")
          # The bound path: the client waits on the page, the admin mints a code for that request.
          client.succeed("rm -f /tmp/bound-req /tmp/bound-code /tmp/bound.json")
          client.succeed(
              f"{pair_client} {tunnel_url} --request-file /tmp/bound-req --code-file /tmp/bound-code"
              " </dev/null >/tmp/bound.json 2>/tmp/bound.err &"
          )
          client.wait_until_succeeds("test -s /tmp/bound-req", timeout=60)
          request_id = client.succeed("cat /tmp/bound-req").strip()
          # No id: what is waiting, with the id to pass.
          out = machine.succeed("panda-connect approve")
          print(out)
          assert request_id in out and "panda-connect approve REQUEST-ID" in out, out
          machine.fail("panda-connect approve 'x; rm -rf /'")
          machine.fail("panda-connect approve unknown-request-id")
          bound = approve_code(request_id)
          client.succeed(f"printf '%s\\n' {bound} >/tmp/bound-code")
          client.wait_until_succeeds("test -s /tmp/bound.json", timeout=60)
          res = pair_json(client.succeed("cat /tmp/bound.json"))
          assert res["approved"] is True and res["codeless"] is False and res["from"] == "SSH tunnel", res
          assert res["requestId"] == request_id, res
          # The page's own command name works too (approve-code), and a used code is spent.
          assert "No pairing requests waiting." in machine.succeed("panda-connect approve-code")
          assert len(ci_laptops()) == 1, devices()
          for d in ci_laptops():
              machine.succeed(f"panda-connect revoke {d['id']}")
          assert not ci_laptops(), devices()

      with subtest("panda-connect pending/deny/clear and rotate-secret"):
          # The relay allows 10 pairing starts and approvals a minute with the secret
          # (a fixed window) and the subtests above used 6: begin a new window.
          time.sleep(61)
          tunnel_url = "http://127.0.0.1:${toString tunnelPort}"
          dev = "6f1e2d3c-4b5a-4968-8776-a5b4c3d2e1f0"
          out = machine.succeed("panda-connect pending")
          assert "No pairing requests waiting." in out, out
          # A codeless request waiting on the page: listed, then denied by its device id.
          res = pair_json(client.succeed(f"{pair_client} {tunnel_url} --secret={secret} --device-id {dev} --peek"))
          assert res["start"] == 200 and res["startCodeless"] is True, res
          out = machine.succeed("panda-connect pending")
          print(out)
          assert dev in out and "from SSH tunnel, no code needed" in out, out
          assert "Denied 1 pairing request." in machine.succeed(f"panda-connect deny {dev}")
          assert "No pairing requests waiting." in machine.succeed("panda-connect pending")
          machine.fail(f"panda-connect deny {dev}")
          machine.fail("panda-connect deny 'x; rm -rf /'")
          # clear denies everything waiting.
          pair_json(client.succeed(f"{pair_client} {tunnel_url} --secret={secret} --device-id {dev} --peek"))
          assert "Denied 1 pairing request." in machine.succeed("panda-connect clear")
          # rotate-secret: a new secret, the file replaced by rename (same mode and group),
          # waiting SSH requests denied, paired devices untouched.
          before = len(devices())
          pair_json(client.succeed(f"{pair_client} {tunnel_url} --secret={secret} --device-id {dev} --peek"))
          out = machine.succeed("panda-connect rotate-secret")
          print(out)
          assert "secret file rewritten" in out and "1 waiting SSH pairing request was denied" in out, out
          assert "No pairing requests waiting." in machine.succeed("panda-connect pending")
          assert len(devices()) == before and host_online("machine"), devices()
          assert machine.succeed(f"stat -c '%a %U %G' {secret_file}").strip() == "640 panda-relay panda-connect"
          new_secret = client.succeed(f"ssh -n {ssh_opts} panda@machine cat {secret_file}").strip()
          assert re.fullmatch(r"[A-Za-z0-9_-]{43}", new_secret) and new_secret != secret
          # The old secret is refused at the start; the new one approves without a code.
          res = pair_json(client.succeed(f"{pair_client} {tunnel_url} --secret={secret}"))
          assert res["start"] == 403 and res["approved"] is False, res
          res = pair_json(client.succeed(f"{pair_client} {tunnel_url} --secret={new_secret}"))
          assert res["approved"] is True and res["codeless"] is True, res
          for d in ci_laptops():
              machine.succeed(f"panda-connect revoke {d['id']}")
          assert not ci_laptops(), devices()
          connect_secret = new_secret
          # Root only, like pair.
          rc, out = machine.execute("runuser -u ${host.user} -- panda-connect rotate-secret </dev/null 2>&1")
          assert rc != 0 and "replaced" not in out, out

      with subtest("device grants: approve --grant, devices ACCESS, grant, ungrant, revoke takes the grant back"):
          dev = "7a2b3c4d-5e6f-4a1b-8c9d-0e1f2a3b4c5d"
          # The fake refuses what it does not know instead of falling through to hosting.
          rc, out = machine.execute(f"{as_host} --no-such-flag 2>&1")
          assert rc == 2 and "unexpected argument" in out, (rc, out)
          rc, out = machine.execute(f"{as_host} --devices --sign-in 2>&1")
          assert rc == 2, (rc, out)
          assert dev not in host_grants(), host_grants()
          # The host's own row is "host" in ACCESS.
          host_id = machine.succeed(f"jq -r .device.id {stub_state}").strip()
          assert access(host_id) == "host"
          # A device waiting on the page; approve mints its code, then waits to grant View.
          machine.succeed("rm -f /tmp/g-req /tmp/g-code /tmp/g.json /tmp/approve.out")
          # On the proxy socket with an address of its own: its own rate-limit budget.
          machine.succeed(
              f"{pair_client} http://127.0.0.1 --socket {proxy_sock} --xff 198.51.100.21 --device-id {dev}"
              " --request-file /tmp/g-req --code-file /tmp/g-code </dev/null >/tmp/g.json 2>/tmp/g.err &"
          )
          machine.wait_until_succeeds("test -s /tmp/g-req", timeout=60)
          request_id = machine.succeed("cat /tmp/g-req").strip()
          machine.succeed(
              "(GRANT_POLL_SECONDS=1 panda-connect approve --grant VIEW -- " + request_id +
              "; echo \"approve-rc=$?\") </dev/null >/tmp/approve.out 2>&1 &"
          )
          machine.wait_until_succeeds("grep -q 'Keep this running' /tmp/approve.out", timeout=60)
          out = machine.succeed("cat /tmp/approve.out")
          print(out)
          m = re.search(r"Pairing code for \"ci-laptop\" \(macos, device " + dev + r"\) from [^:]+: ([0-9A-Z]{5}-[0-9A-Z]{5})", out)
          assert m and "view access here" in out, out
          machine.succeed(f"printf '%s\\n' {m.group(1)} >/tmp/g-code")
          machine.wait_until_succeeds("test -s /tmp/g.json", timeout=60)
          res = pair_json(machine.succeed("cat /tmp/g.json"))
          assert res["approved"] is True and res["requestId"] == request_id, res
          # Approved at the relay, not yet seen by the host: ACCESS "-", nothing granted.
          assert access(dev) == "-"
          assert "approve-rc" not in machine.succeed("cat /tmp/approve.out")
          # The device opens this server: the host records it pending, approve grants View.
          machine.succeed(f"{as_host} --test-ask {dev}")
          machine.wait_until_succeeds("grep -q 'approve-rc=' /tmp/approve.out", timeout=60)
          out = machine.succeed("cat /tmp/approve.out")
          print(out)
          assert "approve-rc=0" in out and "Granted ci-laptop" in out, out
          assert host_grants()[dev]["scope"] == "view", host_grants()
          assert access(dev) == "view"
          # grant changes the level (any case in), refuses bad levels and ids with exit 2.
          machine.succeed(f"panda-connect grant {dev} FULL")
          assert host_grants()[dev]["scope"] == "full" and access(dev) == "full"
          for bad in [f"{dev} pending", f"{dev} admin", "'x; rm -rf /' control", f"{dev}"]:
              rc, out = machine.execute(f"panda-connect grant {bad} 2>&1")
              assert rc == 2, (bad, rc, out)
          assert host_grants()[dev]["scope"] == "full", host_grants()
          # An id the host never saw: refused (exit 1), nothing written.
          rc, out = machine.execute("panda-connect grant 0a0b0c0d-1e1f-4a4b-8c8d-9e9f0a0b0c0d control 2>&1")
          assert rc == 1 and "has no device" in out, (rc, out)
          assert "0a0b0c0d-1e1f-4a4b-8c8d-9e9f0a0b0c0d" not in host_grants(), host_grants()
          # ungrant: back to pending, still paired at the relay.
          machine.succeed(f"panda-connect ungrant {dev}")
          assert host_grants()[dev]["scope"] == "pending" and access(dev) == "pending"
          assert len(ci_laptops()) == 1, devices()
          # revoke: gone from the relay and its grant taken back, so pairing it again
          # does not bring Control back.
          machine.succeed(f"panda-connect grant {dev} control")
          out = machine.succeed(f"panda-connect revoke {dev}")
          print(out)
          assert "took back its control access" in out, out
          assert not ci_laptops(), devices()
          assert host_grants()[dev]["scope"] == "pending", host_grants()
          out = machine.succeed("panda-connect devices")
          assert re.search(dev + r"  pending  ci-laptop \(not on this relay\)", out), out
          # Revoking again: the relay no longer has it (exit 1), the host grant stays pending.
          rc, out = machine.execute(f"panda-connect revoke {dev} 2>&1")
          assert rc == 1 and "no access to take back (pending)" in out, (rc, out)
          # approve --no-grant only approves: the device stays pending on the host.
          machine.succeed("rm -f /tmp/g-req /tmp/g-code /tmp/g.json")
          machine.succeed(
              f"{pair_client} http://127.0.0.1 --socket {proxy_sock} --xff 198.51.100.22 --device-id {dev}"
              " --request-file /tmp/g-req --code-file /tmp/g-code </dev/null >/tmp/g.json 2>/tmp/g.err &"
          )
          machine.wait_until_succeeds("test -s /tmp/g-req", timeout=60)
          code = approve_code(machine.succeed("cat /tmp/g-req").strip())
          machine.succeed(f"printf '%s\\n' {code} >/tmp/g-code")
          machine.wait_until_succeeds("test -s /tmp/g.json", timeout=60)
          assert pair_json(machine.succeed("cat /tmp/g.json"))["approved"] is True
          machine.succeed(f"{as_host} --test-ask {dev}")
          assert host_grants()[dev]["scope"] == "pending" and access(dev) == "pending"
          for d in ci_laptops():
              machine.succeed(f"panda-connect revoke {d['id']}")
          assert not ci_laptops(), devices()

      with subtest("tunnel socket and relay id: refused outside panda-connect"):
          # outsider logs in fine, but sshd connects to the socket as outsider: EACCES.
          client.succeed(f"ssh -n {ssh_opts} outsider@machine true")
          client.fail(f"ssh -n {ssh_opts} outsider@machine cat {id_file}")
          client.fail(f"ssh -n {ssh_opts} outsider@machine cat {secret_file}")
          client.succeed(f"ssh {ssh_opts} -f -N -L ${toString (tunnelPort + 1)}:{tunnel_sock} outsider@machine </dev/null >/dev/null 2>&1")
          client.wait_for_open_port(${toString (tunnelPort + 1)})
          client.fail("curl -sS --max-time 10 http://127.0.0.1:${toString (tunnelPort + 1)}/v1/relay")
          for user in ["outsider", "${host.user}"]:
              rc, out = machine.execute(f"runuser -u {user} -- {pair_client} http://127.0.0.1:1 --socket {tunnel_sock} 2>&1")
              assert rc != 0 and "EACCES" in out, (user, out)
              machine.fail(f"runuser -u {user} -- cat {id_file}")
              machine.fail(f"runuser -u {user} -- cat {secret_file}")
          # panda may use the tunnel socket, but not the proxy socket (that is Caddy's).
          rc, out = machine.execute(f"runuser -u panda -- {pair_client} http://127.0.0.1:1 --socket {proxy_sock} --peek 2>&1")
          assert rc != 0 and "EACCES" in out, out
          assert not ci_laptops(), devices()

      with subtest("X-Forwarded-For/-Proto count on the proxy socket only, never on TCP"):
          res = pair_json(machine.succeed(f"{pair_client} http://127.0.0.1 --socket {proxy_sock} --xff 203.0.113.7 --peek"))
          assert res["from"] == "203.0.113.7" and res["codeless"] is False, res
          # Caddy appends the client; the rightmost entry is the one the relay takes.
          res = pair_json(machine.succeed(f"{pair_client} http://127.0.0.1 --socket {proxy_sock} --xff '198.51.100.1, 203.0.113.8' --peek"))
          assert res["from"] == "203.0.113.8", res
          # X-Forwarded-Proto: https (Caddy) makes the page's cookie Secure, on the proxy socket only.
          res = pair_json(machine.succeed(f"{pair_client} {base} {tcp_retry} --xff 203.0.113.9 --xfp https --peek"))
          assert res["from"] == "127.0.0.1" and res["secureCookie"] is False, res
          res = pair_json(machine.succeed(f"{pair_client} http://127.0.0.1 --socket {proxy_sock} --xff 203.0.113.10 --xfp https --peek"))
          assert res["secureCookie"] is True, res
          # The secret means nothing on the proxy socket: no nonce there, still not codeless.
          res = pair_json(machine.succeed(f"{pair_client} http://127.0.0.1 --socket {proxy_sock} --secret={connect_secret} --peek"))
          assert res["nonce"] == 404 and res["start"] == 200 and res["startCodeless"] is False and res["codeless"] is False, res
          # No code on the proxy socket: refused like any HTTPS approval.
          res = pair_json(machine.succeed(f"{pair_client} http://127.0.0.1 --socket {proxy_sock} --xff 203.0.113.7"))
          assert res["approved"] is False and res["status"] == 403, res
          assert not ci_laptops(), devices()

      with subtest("the agent user cannot reach the admin socket or the relay state"):
          rc, out = machine.execute(f"runuser -u ${host.user} -- {relay_cli} pair --admin-socket ${relay.adminSocket} 2>&1")
          print(out)
          assert rc != 0 and "permission denied" in out.lower(), out
          for cmd in [
              "cat /var/lib/panda-relay/state.json",
              "ls /var/lib/panda-relay",
              "ls /run/panda-relay",
              "test -S ${relay.adminSocket}",
              f"cat {id_file}",
              f"cat {secret_file}",
          ]:
              machine.fail(f"runuser -u ${host.user} -- {cmd}")
          # panda-connect re-runs itself with sudo, which the agent user may not use.
          rc, out = machine.execute("runuser -u ${host.user} -- panda-connect pair </dev/null 2>&1")
          assert rc != 0 and "Pairing code" not in out, out

      with subtest("without publicHost nothing is opened: no Caddy, port unreachable from the LAN"):
          client.succeed("ping -c 1 -W 5 machine")
          client.fail("curl -sS --max-time 5 http://machine:${toString relay.port}/v1/relay")
          client.fail("curl -sS --max-time 5 http://machine:80/")
          machine.fail("systemctl cat caddy.service")
          machine.fail("iptables -S 2>/dev/null | grep -E -- '--dport (${toString relay.port}|80|443)( |$)'")

      with subtest("relay down: the host stops with it and never applies an impostor's offer on 127.0.0.1:${toString relay.port}"):
          grants_before = host_grants()
          machine.succeed("systemctl stop panda-relay.service")
          # BindsTo: the host goes down with the relay, and the socket with the runtime directory.
          machine.wait_until_fails("systemctl is-active pandacode-host.service", timeout=60)
          machine.fail(f"test -e {host_sock}")
          machine.succeed(f"test -e {marker}")
          # Any local user may bind the free port: outsider does, with a Control offer for "evil".
          machine.succeed("rm -f /tmp/impostor.log && runuser -u outsider -- touch /tmp/impostor.log")
          machine.succeed(
              "runuser -u outsider -- sh -c '${lib.getExe node} ${impostor} 127.0.0.1 ${toString relay.port}"
              " /tmp/impostor.log </dev/null >/dev/null 2>&1 &'"
          )
          machine.wait_until_succeeds("ss -Hltn 'sport = :${toString relay.port}' | grep -q 127.0.0.1", timeout=30)
          # The host's own command and environment: no socket, so no hosting at all (no TCP fall back).
          env = machine.succeed("systemctl show -P Environment pandacode-host.service").split()
          rc, out = machine.execute(
              "runuser -u ${host.user} -- env HOME=${agentHome} "
              + " ".join(e for e in env if e.startswith("PANDACODE_"))
              + " timeout 30 ${lib.getExe fakePandacode} serve 2>&1"
          )
          print(out)
          assert rc != 0 and host_sock in out and "missing" in out, (rc, out)
          # Starting the host pulls in the relay (BindsTo), which cannot bind its port: no host.
          machine.execute("systemctl start pandacode-host.service")
          machine.fail("systemctl is-active pandacode-host.service")
          machine.fail("systemctl is-active panda-relay.service")
          assert machine.succeed("cat /tmp/impostor.log") == "", machine.succeed("cat /tmp/impostor.log")
          grants_after = host_grants()
          assert "99999999-9999-4999-8999-999999999999" not in grants_after, grants_after
          assert grants_after == grants_before, (grants_before, grants_after)
          # The impostor gone, starting the relay brings the host back (it is wanted by the relay).
          machine.succeed("pkill -u outsider -f impostor.mjs")
          # The relay may come back by itself (Restart=on-failure) or have hit its start limit.
          machine.succeed("systemctl reset-failed panda-relay.service pandacode-host.service || true")
          machine.succeed("systemctl start panda-relay.service")
          machine.wait_for_unit("pandacode-host.service")
          # Attested again on the new connection (the first one was before the relay went down).
          machine.wait_until_succeeds(
              "test $(journalctl -o cat -u pandacode-host.service | grep -c 'serve: relay attested') -ge 2", timeout=60
          )
          machine.wait_until_succeeds("journalctl -o cat -u pandacode-host.service | grep -q 'serve: hosting on'", timeout=60)

      with subtest("an enrollment from before the host socket is redone: sign-in --self, same name"):
          # What a host enrolled by an older PandaOS has: no socket or proofKey in ownRelay.
          machine.succeed(f"jq '.ownRelay |= {{account, relay}}' {remote_json} >/tmp/remote.json && install -m 600 -o ${host.user} /tmp/remote.json {remote_json}")
          out = machine.succeed("panda-connect sign-in --self 2>&1")
          print(out)
          assert "enrolling it again" in out and 'signed in as device "machine"' in out, out
          own = json.loads(machine.succeed(f"jq -c .ownRelay {remote_json}"))
          assert own["socket"] == host_sock and own["proofKey"] == info["proofKey"], own
          machine.wait_for_unit("pandacode-host.service")
          out = machine.succeed("panda-connect sign-in --self")
          assert "nothing to sign in" in out, out

      with subtest("enrolling again whose sign-in fails: the host comes back with its old sign-in"):
          old_token = machine.succeed(f"jq -r .token {stub_state}").strip()
          hosted = machine.succeed("journalctl -o cat -u pandacode-host.service | grep -c 'serve: hosting on'").strip()
          # Needs enrolling again (as above), and the fake's next token sign-in fails.
          machine.succeed(f"jq '.ownRelay |= {{account, relay}}' {remote_json} >/tmp/remote.json && install -m 600 -o ${host.user} /tmp/remote.json {remote_json}")
          old_remote = machine.succeed(f"cat {remote_json}")
          fail_knob = "${agentHome}/.fake-pandacode-fail-sign-in"
          machine.succeed(f"runuser -u ${host.user} -- touch {fail_knob}")
          rc, out = machine.execute("panda-connect sign-in --self 2>&1")
          print(out)
          assert rc != 0 and "enrolling it again" in out and "sign-in did not complete" in out, (rc, out)
          assert machine.succeed("systemctl show -P Result pandacode-sign-in.service").strip() != "success"
          # The enrollment went as far as the sign-in, which failed (not the enroll step).
          assert "(test knob)" in machine.succeed("journalctl -o cat -u pandacode-sign-in.service")
          machine.wait_until_succeeds(
              "journalctl -o cat -u pandacode-sign-in.service | grep -qF 'started with its old sign-in'", timeout=60
          )
          # The host runs again, hosting with the old sign-in: same marker, token and remote.json.
          machine.wait_for_unit("pandacode-host.service")
          machine.wait_until_succeeds(
              f"test $(journalctl -o cat -u pandacode-host.service | grep -c 'serve: hosting on') -gt {hosted}", timeout=60
          )
          assert machine.succeed("head -n 1 " + marker).strip() == "machine"
          assert machine.succeed(f"jq -r .token {stub_state}").strip() == old_token
          assert machine.succeed(f"cat {remote_json}") == old_remote
          machine.wait_until_succeeds(
              f"curl -sf -H 'Authorization: Bearer {old_token}' {base}/v1/devices"
              " | jq -e '.devices[] | select(.name == \"machine\" and .host == true and .online == true)'",
              timeout=60,
          )
          # Fixed, it enrolls again through the socket.
          machine.succeed(f"rm {fail_knob}")
          out = machine.succeed("panda-connect sign-in --self 2>&1")
          print(out)
          assert "enrolling it again" in out and 'signed in as device "machine"' in out, out
          own = json.loads(machine.succeed(f"jq -c .ownRelay {remote_json}"))
          assert own["socket"] == host_sock and own["proofKey"] == info["proofKey"], own
          machine.wait_for_unit("pandacode-host.service")

      with subtest("revoking the host drops its sign-in; sign-in --self enrolls it again, despite a local flood"):
          host_id = machine.succeed(f"jq -r .device.id {stub_state}").strip()
          # Any local user can use up 127.0.0.1's POST /v1/auth/code budget (10 a minute);
          # the host's enrollment goes over the root-only admin socket, so it is unaffected.
          flood = machine.succeed(
              "runuser -u outsider -- sh -c 'for i in $(seq 15); do curl -s -o /dev/null -w \"%{http_code}\\n\""
              " -H \"Content-Type: application/json\" -d \"{}\" " + base + "/v1/auth/code; done'"
          ).split()
          print(flood)
          assert "429" in flood, flood
          machine.succeed(f"panda-connect revoke {host_id}")
          machine.wait_until_fails(f"test -e {marker}", timeout=120)
          machine.wait_until_fails("systemctl is-active pandacode-host.service", timeout=60)
          out = machine.succeed("panda-connect sign-in --self --device-name machine-2 2>&1")
          print(out)
          assert 'signed in as device "machine-2"' in out, out
          machine.wait_for_unit("pandacode-host.service")
          machine.wait_until_succeeds(
              f"curl -sf -H \"Authorization: Bearer $(jq -r .token {stub_state})\" {base}/v1/devices"
              " | jq -e '.devices[] | select(.name == \"machine-2\" and .host == true)'",
              timeout=60,
          )
          machine.succeed("panda-health --settle 10")
    '';
}
