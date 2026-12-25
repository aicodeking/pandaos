# panda-relay: this server's own PandaCode relay (the self-hosted `pandaos-relay`
# from PandaCode's relay/selfhost), so PandaCode devices pair with this box
# directly instead of through the hosted PandaCode Connect relay.
#
# Nothing is opened in the firewall unless publicHost is set. Listeners:
#   /run/panda-relay/tunnel.sock  0660 group panda-connect. PandaCode's
#       "Connect to PandaOS" reaches it with `ssh -L LOCAL:/run/panda-relay/tunnel.sock`
#       (LOCAL a private Unix socket on macOS/Linux, a TCP port on Windows)
#       and proves the connect secret (relay-secret below: an HMAC over a nonce
#       from POST /v1/pair/nonce, never the secret itself) when it starts the
#       pairing; such a request needs no code, only the confirmation PandaCode's
#       Connect to PandaOS dialog shows, typed on the page to Approve or Deny.
#       That is not a check that a person is there: whoever holds the secret
#       gets the confirmation in the start's reply. The page only signs the
#       device in: no page grants host access, so panda-connect membership is
#       the right to sign devices in, never to grant them access on the host.
#       That takes root: `sudo panda-connect approve REQUEST-ID --grant control`
#       (admin socket) or `sudo panda-connect grant DEVICE-ID LEVEL`.
#       Without the secret the tunnel needs a code bound to that request
#       (`sudo panda-connect approve REQUEST-ID`).
#   /run/panda-relay/proxy.sock   0660 group panda-relay-proxy (Caddy, publicHost
#       only). The only listener whose X-Forwarded-For/-Proto the relay trusts.
#       HTTPS approval needs a code: `sudo panda-connect approve REQUEST-ID`
#       (bound to that request) or `sudo panda-connect pair` (unbound).
#   /run/panda-relay/host.sock    0660 group panda-relay-host (only panda-relay
#       and the PandaCode host's user, hostUsers). This server's own PandaCode host
#       talks to the relay only here (PANDACODE_RELAY_SOCKET): no pairing routes,
#       and the only place POST /v1/relay/attest answers, so the host applies the
#       Control grant root's approval offers only after the relay proved the key
#       it recorded at enrollment. The socket goes away with the relay (the
#       runtime directory is removed on stop) and only root can make
#       /run/panda-relay again.
#   127.0.0.1:<port> (TCP)         a hand-made `ssh -L PORT:127.0.0.1:PORT`
#       (approval needs a code, bound or unbound); X-Forwarded-For is ignored
#       here. The host never uses it: any local user could bind this port while
#       the relay is down. It enrolls over the admin socket (`sign-in-host`) and
#       then hosts over host.sock.
#   /run/panda-relay/relay-id     0640 group panda-connect: the relay id, an
#       informational label (also public via GET /v1/relay); it authenticates nothing.
#   /run/panda-relay/relay-secret 0640 group panda-connect: the connect secret
#       (256 bits). PandaCode reads it over SSH (<tunnel socket dir>/relay-secret)
#       proves it (secretProof) with POST /v1/pair/start on the tunnel socket.
# Codes are minted and the host is signed in over the admin socket
# (/var/lib/panda-relay/admin.sock, 0600 in the 0700 state directory: root only),
# see `panda-connect approve|pair` and docs/security.md.
{ config, lib, pkgs, utils, ... }:
let
  cfg = config.services.panda-relay;
  stateDir = "/var/lib/panda-relay";
  runtimeDir = "/run/panda-relay";
  # In the 0700 state directory, not /run/panda-relay: that one is 0711 so
  # panda-connect members and Caddy can reach their sockets.
  adminSocket = "${stateDir}/admin.sock";
  tunnelSocket = "${runtimeDir}/tunnel.sock";
  proxySocket = "${runtimeDir}/proxy.sock";
  # PandaCode's DEFAULT_HOST_SOCKET (src-tauri/src/remote/config.rs).
  hostSocket = "${runtimeDir}/host.sock";
  idFile = "${runtimeDir}/relay-id";
  # Next to the tunnel socket: PandaCode reads <socket dir>/relay-secret over SSH.
  secretFile = "${runtimeDir}/relay-secret";
  # Members may open the SSH tunnel socket and read the id and secret files
  # (codeless approval: sign-in only; host access takes root).
  connectGroup = "panda-connect";
  # Only the reverse proxy (Caddy): X-Forwarded-For/-Proto on this socket are trusted.
  proxyGroup = "panda-relay-proxy";
  # Only the relay and this server's PandaCode host user (hostUsers): the host socket.
  hostGroup = "panda-relay-host";
  listen = "127.0.0.1:${toString cfg.port}";

  # The default bundle: vendored from PandaCode's relay/ (`npm run build:selfhost`,
  # selfhost/dist/pandaos-relay.mjs, relay 1.0.0, sha256
  # 05c2d496a5bb6f03b4111d5b17f442d75937a1d144c59c0952fa121b07160495;
  # tests/panda-relay/drift.test.mjs checks the file against this pin). A PandaCode
  # release with the own relay (no published one has it yet;
  # pandacode-relay-check tells whether a build does) is to attach the same
  # file as pandaos-relay-<version>.mjs (with a .sha256); see releaseUrl to pin one instead.
  vendoredBundle = ./pandaos-relay.mjs;
  releaseUrl = version: "https://github.com/aicodeking/pandacode/releases/download/v${version}/pandaos-relay-${version}.mjs";

  node = lib.getExe cfg.nodePackage;

  # `pandaos-relay <admin command>` against this relay's admin socket (root).
  # --admin-socket first: after a `--` (panda-connect deny -- ID, for ids that
  # start with "-") every later word is a positional.
  cli = pkgs.writeShellScriptBin "panda-relay-admin" ''
    exec ${node} ${cfg.relayBundle} --admin-socket ${adminSocket} "$@"
  '';

  serveArgs = [
    "serve"
    "--listen"
    listen
    "--state-dir"
    stateDir
    "--admin-socket"
    adminSocket
    "--tunnel-socket"
    tunnelSocket
    "--tunnel-group"
    connectGroup
    "--proxy-socket"
    proxySocket
    "--proxy-group"
    proxyGroup
    "--host-socket"
    hostSocket
    "--host-group"
    hostGroup
    "--id-file"
    idFile
    # Written 0640 with the tunnel group (connectGroup), like the id file.
    "--secret-file"
    secretFile
  ]
  ++ lib.optionals (cfg.name != null) [
    "--name"
    cfg.name
  ]
  ++ lib.optionals (cfg.publicHost != null) [
    "--public-host"
    cfg.publicHost
  ];

  # Active only once every socket, the id and the secret file exist, so units ordered after this one
  # (panda-relay-host-enroll, pandacode-host) can use the admin and host sockets right away and SSH
  # clients find the tunnel.
  waitReady = pkgs.writeShellScript "panda-relay-wait" ''
    for _ in $(${pkgs.coreutils}/bin/seq 300); do
      [ -S ${adminSocket} ] && [ -S ${tunnelSocket} ] && [ -S ${proxySocket} ] && [ -S ${hostSocket} ] && [ -s ${idFile} ] && [ -s ${secretFile} ] && exit 0
      ${pkgs.coreutils}/bin/sleep 0.1
    done
    echo "panda-relay: sockets, id or secret file missing after 30 s" >&2
    exit 1
  '';
in
{
  options.services.panda-relay = {
    enable = lib.mkEnableOption ''
      this server's own PandaCode relay (pandaos-relay). Usually enabled through
      `services.pandacode-host.relay = "self"`'';
    relayBundle = lib.mkOption {
      type = lib.types.path;
      default = vendoredBundle;
      defaultText = lib.literalMD "`components/pandacode-host/pandaos-relay.mjs` (vendored)";
      example = lib.literalExpression ''
        pkgs.fetchurl {
          url = "${releaseUrl "VERSION"}";
          hash = "sha256-...";
        }'';
      description = ''
        The bundled relay (`npm run build:selfhost` in PandaCode's relay/ makes
        `selfhost/dist/pandaos-relay.mjs`; releases attach it as
        `pandaos-relay-<version>.mjs`). A local path is copied into the Nix store.
        It must support `--tunnel-socket`, `--proxy-socket`, `--host-socket`,
        `--id-file`, `--secret-file` and the admin commands `sign-in-host` and
        `approve-code` (the relay of a PandaCode build whose `serve` supports
        `--device-json`, `--relay-token-file` and `PANDACODE_RELAY_SOCKET`).
      '';
    };
    nodePackage = lib.mkOption {
      type = lib.types.package;
      default = pkgs.nodejs-slim_22;
      defaultText = lib.literalExpression "pkgs.nodejs-slim_22";
      description = "Node.js (22 or newer) that runs the bundle.";
    };
    port = lib.mkOption {
      type = lib.types.port;
      default = 8790;
      description = ''
        Port on 127.0.0.1, for a hand-made `ssh -L PORT:127.0.0.1:PORT` (whose
        approval needs a code from `panda-connect approve` or
        `panda-connect pair`). Never opened in the firewall; PandaCode tunnels
        to the tunnel socket instead, and this server's own host uses the host
        socket (${hostSocket}), never this port. Still the relay's identity URL
        (`http://127.0.0.1:PORT`) the host enrolled with.
      '';
    };
    connectUsers = lib.mkOption {
      type = lib.types.listOf lib.types.str;
      default = [ "panda" ];
      example = [ "panda" "alice" ];
      description = ''
        Users added to the `${connectGroup}` group: after an SSH login they may
        open the relay's tunnel socket (${tunnelSocket}) and read ${idFile} and
        ${secretFile}, the connect secret: a pairing started there with it needs
        no code, only the confirmation that PandaCode's Connect to PandaOS dialog
        shows (Approve and Deny both need it). Whoever holds the secret can also
        read that confirmation from the start's reply (a person or a script), so
        membership is the right to sign devices in to this relay. It is not the
        right to grant them access on this host: no approval page does that, only
        root (`sudo panda-connect approve REQUEST-ID --grant control`, or
        `sudo panda-connect grant DEVICE-ID LEVEL` once the device opened the
        server). Only list people you trust with that. Users outside the group cannot reach the SSH
        tunnel page at all (the 0660 socket refuses them: "permission denied")
        and must use the HTTPS page (publicHost) with a code from
        `sudo panda-connect approve REQUEST-ID`.
      '';
    };
    hostUsers = lib.mkOption {
      type = lib.types.listOf lib.types.str;
      default = [ ];
      example = [ "agent" ];
      description = ''
        Users added to the `${hostGroup}` group, which owns the host socket
        (${hostSocket}, 0660): this server's own PandaCode host user and nobody
        else. `services.pandacode-host.relay = "self"` sets it to that host's
        user. A member reaches the relay without pairing but needs a device
        token for anything beyond GET /v1/relay.
      '';
    };
    name = lib.mkOption {
      type = lib.types.nullOr (lib.types.strMatching "[^[:cntrl:]]{1,64}");
      default = if config.networking.hostName == "" then null else config.networking.hostName;
      defaultText = lib.literalMD "`networking.hostName`, or when that is empty (DHCP) null";
      description = ''
        Relay name shown on the pairing page and as the account in PandaCode.
        Null: the hostname the relay sees when it starts.
      '';
    };
    publicHost = lib.mkOption {
      type = lib.types.nullOr (lib.types.strMatching "[A-Za-z0-9.-]+");
      default = null;
      example = "relay.example.com";
      description = ''
        DNS name devices use to reach the relay over HTTPS. Adds a Caddy virtual
        host (Let's Encrypt certificate; opens TCP 80/443 and UDP 443) that
        proxies to ${proxySocket}, puts Caddy in `${proxyGroup}`, and lets the
        relay accept this Host header. Approval over HTTPS needs a code from
        `sudo panda-connect approve REQUEST-ID` (or an unbound one from
        `sudo panda-connect pair`). Null: reachable only over SSH (no code with
        the connect secret and the dialog's confirmation, or a code; `panda-connect pair` still mints codes
        for a hand-made `ssh -L PORT:127.0.0.1:PORT`).
      '';
    };
    adminSocket = lib.mkOption {
      type = lib.types.str;
      default = adminSocket;
      readOnly = true;
      description = "Admin Unix socket (0600 in the 0700 state directory; root uses it through panda-connect).";
    };
    tunnelSocket = lib.mkOption {
      type = lib.types.str;
      default = tunnelSocket;
      readOnly = true;
      description = "SSH tunnel socket (0660, group `${connectGroup}`): codeless approval with the connect secret.";
    };
    proxySocket = lib.mkOption {
      type = lib.types.str;
      default = proxySocket;
      readOnly = true;
      description = "Reverse-proxy socket (0660, group `${proxyGroup}`): the only place X-Forwarded-For/-Proto count.";
    };
    hostSocket = lib.mkOption {
      type = lib.types.str;
      default = hostSocket;
      readOnly = true;
      description = "This server's PandaCode host's socket (0660, group `${hostGroup}`): no pairing, `POST /v1/relay/attest`.";
    };
    hostGroup = lib.mkOption {
      type = lib.types.str;
      default = hostGroup;
      readOnly = true;
      description = "Group owning the host socket: panda-relay and hostUsers only.";
    };
    connectGroup = lib.mkOption {
      type = lib.types.str;
      default = connectGroup;
      readOnly = true;
      description = "Group whose members may use the tunnel socket and read the id and secret files (see connectUsers).";
    };
    idFile = lib.mkOption {
      type = lib.types.str;
      default = idFile;
      readOnly = true;
      description = "The relay id (0640, group `${connectGroup}`), the `id` of GET /v1/relay.";
    };
    secretFile = lib.mkOption {
      type = lib.types.str;
      default = secretFile;
      readOnly = true;
      description = ''
        The connect secret (0640, group `${connectGroup}`; 256 bits, kept in the
        relay state, stable across restarts). A pairing started on the tunnel
        socket with proof of it (an HMAC over a relay nonce) needs no code, only
        the dialog's confirmation. Never sent by the relay, nor by PandaCode.
        `panda-connect rotate-secret` replaces it and this file atomically: a new
        file (same mode and group) renamed over it, so a new inode; read it by path.
      '';
    };
    adminCommand = lib.mkOption {
      type = lib.types.package;
      default = cli;
      readOnly = true;
      internal = true;
      description = "`panda-relay-admin approve-code ID|pair|sign-in-host JSON|devices|pending|deny ID|clear|revoke ID|rotate-connect-secret [--json]` (root).";
    };
  };

  config = lib.mkIf cfg.enable (lib.mkMerge [
    {
      users.users.panda-relay = {
        isSystemUser = true;
        group = "panda-relay";
        description = "PandaCode relay";
      };
      users.groups.panda-relay = { };
      users.groups.${connectGroup}.members = cfg.connectUsers;
      users.groups.${proxyGroup} = { };
      users.groups.${hostGroup}.members = cfg.hostUsers;

      systemd.services.panda-relay = {
        description = "PandaCode relay (pandaos-relay) on ${tunnelSocket}, ${proxySocket}, ${hostSocket} and ${listen}";
        wantedBy = [ "multi-user.target" ];
        after = [ "network.target" ];
        serviceConfig = {
          # escapeSystemdExecArgs: the name may hold spaces, quotes, % or $.
          ExecStart = utils.escapeSystemdExecArgs ([ node "${cfg.relayBundle}" ] ++ serveArgs);
          ExecStartPost = waitReady;
          User = "panda-relay";
          Group = "panda-relay";
          # The relay hands the tunnel socket, id and secret files to panda-connect, the
          # proxy socket to panda-relay-proxy and the host socket to panda-relay-host
          # (chown to a group needs membership).
          SupplementaryGroups = [ connectGroup proxyGroup hostGroup ];
          # state.json holds the token-signing secret, admin.sock mints codes:
          # 0700 dir, 0600 files, only panda-relay and root.
          StateDirectory = "panda-relay";
          StateDirectoryMode = "0700";
          # tunnel.sock/proxy.sock/host.sock (0660), relay-id and relay-secret (0640) carry
          # their own group; the directory only lets them be reached (no listing). Removed
          # when the relay stops, so no host.sock outlives it (only root can recreate the dir).
          RuntimeDirectory = "panda-relay";
          RuntimeDirectoryMode = "0711";
          UMask = "0077";
          Restart = "on-failure";
          RestartSec = 2;

          # Sandbox. Left out: MemoryDenyWriteExecute (V8's JIT needs W+X pages).
          NoNewPrivileges = true;
          CapabilityBoundingSet = "";
          AmbientCapabilities = "";
          # Own user namespace. "identity" (not "self") keeps the supplementary
          # groups mapped, so the chgrp of the sockets, id and secret files works.
          PrivateUsers = "identity";
          ProtectSystem = "strict";
          ProtectHome = true;
          PrivateTmp = true;
          PrivateDevices = true;
          PrivateIPC = true;
          ProtectHostname = true;
          ProtectClock = true;
          ProtectKernelTunables = true;
          ProtectKernelModules = true;
          ProtectKernelLogs = true;
          ProtectControlGroups = true;
          ProtectProc = "invisible";
          ProcSubset = "pid";
          RestrictAddressFamilies = [ "AF_UNIX" "AF_INET" "AF_INET6" ];
          RestrictNamespaces = true;
          RestrictRealtime = true;
          RestrictSUIDSGID = true;
          RemoveIPC = true;
          LockPersonality = true;
          SystemCallArchitectures = "native";
          # "@chown" again after "~@privileged", which contains it: the relay chgrps its
          # own sockets, id and secret files to its supplementary groups and exits on
          # EPERM. With CapabilityBoundingSet empty it can do no more than that.
          SystemCallFilter = [ "@system-service" "~@privileged" "@chown" ];
          SystemCallErrorNumber = "EPERM";
          # IP clients only ever come from loopback (a hand-made ssh -L); SSH,
          # Caddy and the local host use the Unix sockets. The relay makes no outbound connections
          # (no push keys are configured), so nothing else may reach or leave it.
          IPAddressAllow = [ "localhost" ];
          IPAddressDeny = [ "any" ];
        };
      };
    }

    (lib.mkIf (cfg.publicHost != null) {
      # Caddy terminates TLS on 443 and connects through the proxy socket, the
      # only listener whose X-Forwarded-For/-Proto the relay trusts. Caddy sets
      # X-Forwarded-For to the real client address itself and drops any value
      # the client sent (no trusted_proxies), so clients cannot spoof it.
      users.groups.${proxyGroup}.members = [ config.services.caddy.user ];
      services.caddy = {
        enable = true;
        # A config change restarts Caddy instead of reloading it through the
        # admin API (which any local user could otherwise reconfigure).
        enableReload = false;
        # The boat gateway sets the same global options when it runs Caddy.
        globalConfig = lib.mkIf (!(config.services.boat.enable or false && config.services.boat.gateway.enable or false)) ''
          admin off
          skip_install_trust
        '';
        # same-origin, as the relay sets itself: no relay URL leaks to other sites.
        # The approval form POST is checked against Origin and Sec-Fetch-Site (not
        # Referer); same-origin keeps a full Origin on this host's own POSTs.
        virtualHosts.${cfg.publicHost}.extraConfig = ''
          header Referrer-Policy same-origin
          reverse_proxy unix/${proxySocket}
        '';
      };
      networking.firewall.allowedTCPPorts = [ 80 443 ];
      # HTTP/3.
      networking.firewall.allowedUDPPorts = [ 443 ];
    })
  ]);
}
