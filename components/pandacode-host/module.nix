# PandaCode's headless host (`pandacode serve`): joins the owner's PandaCode
# Connect network, so the PandaCode app shows this box as a computer that can
# start, watch and approve tasks. Sign in once with `panda-connect sign-in`.
#
# The host and every agent it starts run as the dedicated, non-wheel system
# user `agent` (home /var/lib/agent), never as the owner: an agent that could
# write the owner's dotfiles could capture their sudo password.
#
# Sign-in runs headless as pandacode-sign-in.service: the same user, environment
# and sandbox as the host, so it reaches GitHub exactly as the host does, from a
# terminal or not (ssh without a tty, systemd-run, a script). The device code and
# every line PandaCode prints go to the journal: `journalctl -u pandacode-sign-in`.
{ config, lib, pkgs, options, ... }:
let
  cfg = config.services.pandacode-host;
  stateDir = "/var/lib/pandacode-host";
  home = config.users.users.${cfg.user}.home;
  # Mode 0644 files written by panda-connect (root). `signed-in` holds the
  # device name; `full-access` holds "on" or "off".
  fullAccessFile = "${stateDir}/full-access";
  notSignedIn = "This server is not signed in to PandaCode Connect";
  # Written by `panda-connect sign-in` (root, 0644): the device name to sign in as.
  signInName = "${stateDir}/sign-in-name";
  # PandaCode v0.3.75 prints "Signed in as <login> — this server is now hosting for your devices."
  # ponytail: matches PandaCode's message text; recheck on version bumps.
  signedInText = "now hosting for your devices";
  agentHome = "/var/lib/agent";

  # relay = "self": this server's own relay (relay.nix) instead of PandaCode Connect.
  selfRelay = cfg.relay == "self";
  relayCfg = config.services.panda-relay;
  # The relay's identity (the URL it was enrolled under, PANDACODE_RELAY_URL), not
  # where the host connects: every call and the WebSocket go through the relay's
  # host socket (relaySocket, PANDACODE_RELAY_SOCKET), never this TCP port, which
  # any local user could bind while the relay is down. Only a connection there,
  # whose relay proves the proofKey recorded at enrollment (POST /v1/relay/attest),
  # makes the host apply the Control grant root's approval offers
  # (`panda-connect approve REQUEST-ID --grant control`).
  relayUrl = "http://127.0.0.1:${toString relayCfg.port}";
  relaySocket = relayCfg.hostSocket;
  # The host's relay environment, shared by the host, pandacode-sign-in and enrollment.
  relayEnv = {
    PANDACODE_RELAY_URL = relayUrl;
    PANDACODE_RELAY_AUTH = "pairing";
    PANDACODE_RELAY_SOCKET = relaySocket;
  };
  # The own relay needs "Connect to PandaOS" on the PandaCode side: `serve
  # --device-json` and `serve --sign-in --relay-token-file`. Today that means a
  # custom PandaCode build: no published release has own-relay support yet, and
  # a version number says nothing about a local or branch build, so the gate
  # is what the binary's `serve --help` lists (relayCheck), never a version.
  # The on-image copy (docDir, below): no published ref has this section yet.
  newerDoc = "see /etc/${docDir}/agents.md, section 'Running a newer PandaCode'";

  # Exit 1, with what to do, unless the configured pandacode's `serve --help`
  # lists --device-json and --relay-token-file. PandaCode handles `serve
  # --help` before it builds the app (no display, no data dir) and prints it on
  # stderr with exit 2, so the status is ignored; an old build that does not
  # know --help fails fast without a display (timeout as a backstop).
  # Runs as the host user (pandacode-host's ExecStartPre; root units runuser it).
  relayCheck = pkgs.writeShellScript "pandacode-relay-check" ''
    help=$(${pkgs.coreutils}/bin/timeout 60 ${lib.getExe cfg.package} serve --help 2>&1) || true
    missing=
    for flag in --device-json --relay-token-file; do
      case "$help" in
        *"$flag"*) ;;
        *) missing="$missing $flag" ;;
      esac
    done
    if [ -n "$missing" ]; then
      echo "pandacode-relay-check: this PandaCode build lacks own-relay support (${lib.getExe cfg.package} serve --help does not list:$missing); use a build whose serve supports --device-json and --relay-token-file (no published PandaCode release has them yet: a custom build) for services.pandacode-host.relay = \"self\"; ${newerDoc}" >&2
      exit 1
    fi
  '';
  # relayCheck as the host user with its HOME, from a root unit.
  relayCheckAsHost = pkgs.writeShellScript "pandacode-relay-check-as-host" ''
    exec ${pkgs.util-linux}/bin/runuser -u ${cfg.user} -- ${pkgs.coreutils}/bin/env HOME=${home} PANDACODE_SECRETS_FILE=1 ${relayCheck}
  '';
  # panda-relay-host-enroll (root) writes the host's relay token here (the
  # `{token, account, relay}` line the admin socket's `sign-in-host` prints);
  # pandacode-sign-in reads it through LoadCredential, never from its argv.
  enrollDir = "/run/panda-relay-enroll";
  enrollToken = "${enrollDir}/relay-token.json";
  # PandaCode's settings (data dir ai.pandacode.desktop under the host user's
  # XDG data home): `ownRelay` {account, relay, socket, proofKey} is what an
  # enrollment through the host socket recorded.
  remoteJson = "${home}/.local/share/ai.pandacode.desktop/remote.json";

  # Exit 0 when this host must enroll with the relay (again): not signed in, or
  # signed in by an enrollment that did not record the host socket and the
  # relay's proofKey (made before the socket existed, or over TCP). Such a host
  # works but trusts no grant offer until it enrolls again. Exit 1: enrolled
  # through the socket. panda-relay-host-enroll's ExecCondition and
  # `panda-connect sign-in --self` (root).
  enrollNeeded = pkgs.writeShellScript "panda-relay-host-enroll-needed" ''
    [ -e ${cfg.signedInMarker} ] || exit 0
    if ${lib.getExe pkgs.jq} -e --arg socket ${relaySocket} \
        '.ownRelay | (.socket == $socket) and ((.proofKey // "") != "")' ${remoteJson} >/dev/null 2>&1; then
      exit 1
    fi
    echo "panda-relay-host-enroll: signed in, but ${remoteJson} records no own relay reached through ${relaySocket} with its proofKey (an enrollment from before the host socket): enrolling again"
    exit 0
  '';

  enter = pkgs.writeShellApplication {
    name = "pandacode-host-enter";
    runtimeInputs = [
      pkgs.coreutils
      pkgs.attr # setfattr
      pkgs.gnugrep
    ];
    text = builtins.readFile ./cgroup-enter.sh;
  };

  # /etc/<docDir>: docs/agents.md and docs/security.md, read by `panda-connect info`.
  docDir = "pandaos-docs";
  shippedDocs = [ "agents.md" "security.md" ];

  panda-connect = pkgs.writeShellApplication {
    name = "panda-connect";
    runtimeInputs = [
      cfg.package
      pkgs.xvfb-run
      pkgs.util-linux # runuser, setsid
      pkgs.coreutils
      pkgs.jq
      pkgs.iproute2 # ip -brief addr: the addresses `pair` prints
      config.programs.ssh.package # ssh-keygen -lf: the host key fingerprints `info` prints
      config.systemd.package
      pkgs.gnugrep
      # own-relay on: checks the wrapped extra.nix parses, then rebuilds.
      config.nix.package.out
      config.system.build.nixos-rebuild
    ];
    runtimeEnv = {
      HOST_USER = cfg.user;
      HOST_HOME = home;
      SIGN_IN_NAME = signInName;
      DEFAULT_NAME = cfg.deviceName;
      MARKER = cfg.signedInMarker;
      FULL_ACCESS_FILE = fullAccessFile;
      VERSION = lib.getVersion cfg.package;
      # `info` and `sign-in --self`: whether this package has own-relay support.
      RELAY_CHECK = relayCheck;
      RELAY_MODE = cfg.relay;
      # Where `info` and own-relay errors point: the docs shipped below (docDir).
      DOC_DIR = "/etc/${docDir}";
    } // lib.optionalAttrs selfRelay {
      RELAY_URL = relayUrl;
      RELAY_PUBLIC_HOST = toString relayCfg.publicHost;
      RELAY_TUNNEL_SOCKET = relayCfg.tunnelSocket;
      RELAY_CONNECT_GROUP = relayCfg.connectGroup;
      # The SSH users to name in `info`/`pair`: the group's configured members.
      RELAY_CONNECT_USERS = lib.concatStringsSep " " config.users.groups.${relayCfg.connectGroup}.members;
      RELAY_SECRET_FILE = relayCfg.secretFile;
      RELAY_ID_FILE = relayCfg.idFile;
      RELAY_ADMIN = lib.getExe relayCfg.adminCommand;
      # `sign-in --self`: whether this host must enroll (again), see enrollNeeded.
      ENROLL_NEEDED = enrollNeeded;
    };
    text = builtins.readFile ./panda-connect.sh;
  };

  # `--full-access` / `--no-full-access` save and exit. panda-connect's
  # choice overrides the option.
  applyFullAccess = pkgs.writeShellScript "pandacode-host-full-access" ''
    mode=${if cfg.fullAccess then "on" else "off"}
    if [ -r ${fullAccessFile} ]; then mode=$(${pkgs.coreutils}/bin/head -n 1 ${fullAccessFile}); fi
    case "$mode" in
      on) flag=--full-access ;;
      *) flag=--no-full-access ;;
    esac
    rc=0
    ${lib.getExe pkgs.xvfb-run} -a ${lib.getExe cfg.package} serve "$flag" || rc=$?
    # serve exits but leaves WebKit helpers and Xvfb in the unit's cgroup (a
    # process-group kill misses them), so stop everything there but us.
    procs=/sys/fs/cgroup$(${pkgs.coreutils}/bin/cut -d: -f3 /proc/self/cgroup)/cgroup.procs
    for sig in TERM KILL; do
      while read -r p; do
        [ "$p" = $$ ] || kill -s "$sig" "$p" 2>/dev/null || true
      done <"$procs"
      ${pkgs.coreutils}/bin/sleep 1
    done
    exit "$rc"
  '';

  # pandacode-sign-in's main process: `serve --sign-in` prints the GitHub device
  # code, waits for approval, then keeps serving. Stop at the success line; the
  # unit's stop sweeps pandacode, Xvfb and WebKit helpers from its cgroup.
  # With relay = "self" it signs in to this server's relay instead, with the
  # token panda-relay-host-enroll got for this host over the admin socket; it
  # arrives as the credential `relay-token`. No --device-name there: the name
  # was set when the token was made (`serve --device-json --device-name`).
  signInRun = pkgs.writeShellScript "pandacode-sign-in" ''
    name=$(${pkgs.coreutils}/bin/head -n 1 ${signInName} 2>/dev/null || true)
    name=''${name:-${lib.escapeShellArg cfg.deviceName}}
    ${if selfRelay then ''
      echo "pandacode-sign-in: signing in as device \"$name\" with this server's relay (${relayUrl} through ${relaySocket}) using its host token"
      set -- --relay-token-file "$CREDENTIALS_DIRECTORY/relay-token"
    '' else ''
      echo "pandacode-sign-in: signing in as device \"$name\"; open the GitHub link below and enter the code"
      set -- --device-name "$name"
    ''}
    while IFS= read -r line; do
      printf '%s\n' "$line"
      case "$line" in
        *${lib.escapeShellArg signedInText}*) exit 0 ;;
      esac
    done < <(${lib.getExe pkgs.xvfb-run} -a ${lib.getExe cfg.package} serve --sign-in "$@" 2>&1)
    echo "pandacode-sign-in: sign-in did not complete"
    ${if selfRelay then ''
      ${lib.getExe pkgs.curl} -sS -o /dev/null --max-time 15 --unix-socket ${relaySocket} \
        -w 'pandacode-sign-in: curl --unix-socket ${relaySocket} ${relayUrl}/v1/relay from here: HTTP %{http_code}\n' \
        ${relayUrl}/v1/relay 2>&1 | ${pkgs.gnused}/bin/sed 's/^curl:/pandacode-sign-in: curl:/' || true
    '' else ''
      # What this sandbox sees of GitHub, for the journal: DNS, TLS and HTTP in one line.
      ${lib.getExe pkgs.curl} -sS -o /dev/null --max-time 15 -X POST \
        -w 'pandacode-sign-in: curl https://github.com/login/device/code from here: HTTP %{http_code}, %{remote_ip}, %{time_total}s\n' \
        https://github.com/login/device/code 2>&1 | ${pkgs.gnused}/bin/sed 's/^curl:/pandacode-sign-in: curl:/' || true
    ''}
    exit 1
  '';
  # Root, after the sign-in unit stops: on success record it and start the host.
  # relay = "self": a sign-in that failed (not one stopped on purpose, which
  # ends with SERVICE_RESULT=success: panda-relay-host-enroll and panda-connect
  # stop it before they start another) while the host is still signed in is a
  # failed enrollment again (panda-relay-host-enroll stopped the host for it):
  # its old sign-in is untouched (PandaCode saves only a completed one, and the
  # relay keeps the device's old token), so bring the host back with it.
  # Without this the host stays down, and every boot repeats the enrollment.
  signInDone = pkgs.writeShellScript "pandacode-sign-in-done" ''
    ${lib.optionalString selfRelay "${pkgs.coreutils}/bin/rm -f ${enrollToken}"}
    if [ "$EXIT_STATUS" = 0 ] && [ "$SERVICE_RESULT" = success ]; then
      name=$(${pkgs.coreutils}/bin/head -n 1 ${signInName} 2>/dev/null || true)
      printf '%s\n' "''${name:-${cfg.deviceName}}" >${cfg.signedInMarker}
      ${config.systemd.package}/bin/systemctl start --no-block pandacode-host.service
      echo "pandacode-sign-in: signed in; pandacode-host.service started"
    ${lib.optionalString selfRelay ''
      elif [ "$SERVICE_RESULT" != success ] && [ -e ${cfg.signedInMarker} ]; then
        ${config.systemd.package}/bin/systemctl start --no-block pandacode-host.service || true
        echo "pandacode-sign-in: enrolling again failed ($SERVICE_RESULT); pandacode-host.service started with its old sign-in"
    ''}
    fi
  '';

  # The host's environment and sandbox, shared with pandacode-sign-in.
  hostUnit = {
    # Agent CLIs the host starts find their tools through the user's PATH
    # (per-user profile, then system packages).
    path = [ "/etc/profiles/per-user/${cfg.user}" "/run/current-system/sw" ];
    environment = {
      # docs/headless.md: secrets in a 0600 file, not a Secret Service.
      PANDACODE_SECRETS_FILE = "1";
    } // lib.optionalAttrs selfRelay relayEnv;
    serviceConfig = {
      User = cfg.user;
      WorkingDirectory = home;
      # Agents need the user's home (checkouts, CLI logins), the network,
      # and exec of anything. appimageTools runs pandacode in a bubblewrap
      # FHS env, which needs user namespaces. Left out on purpose:
      # ProtectHome, RestrictNamespaces, PrivateUsers, CapabilityBoundingSet,
      # MemoryDenyWriteExecute (Node/JIT), SystemCallFilter, and
      # ProtectKernelTunables/ProtectKernelLogs/ProtectProc: their /proc
      # overmounts make the kernel refuse bwrap's fresh /proc mount.
      # ProtectControlGroups: /sys/fs/cgroup must stay writable for the
      # delegated subtree (only it is owned by the user).
      NoNewPrivileges = true; # no sudo from agents
      ProtectSystem = "strict";
      ReadWritePaths = [ home ];
      PrivateTmp = true;
      PrivateDevices = true;
      ProtectKernelModules = true;
      ProtectClock = true;
      ProtectHostname = true;
      RestrictRealtime = true;
      RestrictSUIDSGID = true;
      LockPersonality = true;
      SystemCallArchitectures = "native";
      RestrictAddressFamilies = [ "AF_UNIX" "AF_INET" "AF_INET6" "AF_NETLINK" ];
    };
  };

  # Root, relay = "self": sign this host in over the relay's root-only admin
  # socket (`sign-in-host`: no code, no rate limit; POST /v1/auth/code on the
  # loopback port shares its auth budget with every local user, who could make
  # boot-time enrollment fail with 429). PandaCode's contract (docs/headless.md
  # in PandaCode, "Enrolling the server's own host with a token"):
  #   1. `pandacode serve --device-json --device-name NAME`, as the host user:
  #      this host's {"id","name","platform","publicKey"} (key saved on first use);
  #   2. `pandaos-relay sign-in-host '<that JSON>'` (root): {"token","account","relay"}
  #      (relay: {id, proofKey}, the key the host records and later attests);
  #   3. `pandacode serve --sign-in --relay-token-file FILE` (pandacode-sign-in,
  #      the file through LoadCredential, PANDACODE_RELAY_SOCKET set): checks the
  #      token names this device under this key and that the relay at the host
  #      socket answers for that proofKey, saves both and hosts.
  hostEnroll = pkgs.writeShellScript "panda-relay-host-enroll" ''
    set -euo pipefail
    jq=${lib.getExe pkgs.jq}
    name=$(${pkgs.coreutils}/bin/head -n 1 ${signInName} 2>/dev/null || true)
    # Enrolling again (enrollNeeded): keep the name it was signed in under.
    [ -n "$name" ] || name=$(${pkgs.coreutils}/bin/head -n 1 ${cfg.signedInMarker} 2>/dev/null || true)
    name=''${name:-${lib.escapeShellArg cfg.deviceName}}
    # One PandaCode per data dir: a sign-in or (enrolling again) the host still
    # running would race step 1. If enrolling again fails, the host comes back
    # with its old sign-in: before pandacode-sign-in starts, through the trap
    # below; once it ran and failed, through its ExecStopPost (signInDone).
    ${config.systemd.package}/bin/systemctl stop pandacode-sign-in.service pandacode-host.service || true
    trap 'rc=$?; if [ "$rc" != 0 ] && [ -e ${cfg.signedInMarker} ]; then ${config.systemd.package}/bin/systemctl start --no-block pandacode-host.service || true; fi' EXIT
    # stdout may carry other lines (Xvfb, logs): keep the last device object.
    device=$(${pkgs.util-linux}/bin/runuser -u ${cfg.user} -- ${pkgs.coreutils}/bin/env \
        HOME=${home} PANDACODE_SECRETS_FILE=1 \
        ${lib.concatStringsSep " " (lib.mapAttrsToList (k: v: "${k}=${v}") relayEnv)} \
        ${lib.getExe pkgs.xvfb-run} -a ${lib.getExe cfg.package} serve --device-json --device-name "$name" \
      | "$jq" -R -c 'fromjson? | select(type == "object" and (.id | type) == "string" and (.publicKey | type) == "string")' \
      | ${pkgs.coreutils}/bin/tail -n 1) || true
    if [ -z "$device" ]; then
      echo "panda-relay-host-enroll: \`pandacode serve --device-json\` printed no device; see the lines above (pandacode-relay-check passed, so the build has the flag)" >&2
      exit 1
    fi
    echo "panda-relay-host-enroll: device $("$jq" -r '"\(.id) \"\(.name)\""' <<<"$device")"
    # The reply holds the token: it goes only to the 0600 file, never to the journal.
    reply=$(${lib.getExe relayCfg.adminCommand} sign-in-host "$device" --json) || true
    ${pkgs.coreutils}/bin/install -d -m 0700 ${enrollDir}
    if ! (umask 077 && "$jq" -ce 'select(.ok == true and (.token | type) == "string") | {token, account} + (if (.relay | type) == "object" then {relay} else {} end)' <<<"$reply" >${enrollToken}); then
      ${pkgs.coreutils}/bin/rm -f ${enrollToken}
      if [ -z "$reply" ]; then
        echo "panda-relay-host-enroll: no reply from the admin socket; see journalctl -u panda-relay" >&2
      else
        echo "panda-relay-host-enroll: the relay refused: $("$jq" -c '{status, error}' <<<"$reply" 2>/dev/null || echo unreadable reply)" >&2
      fi
      exit 1
    fi
    # Blocks until the sign-in runs (Type=simple), so panda-connect can follow it.
    ${config.systemd.package}/bin/systemctl start pandacode-sign-in.service
    echo "panda-relay-host-enroll: signed in over the admin socket; pandacode-sign-in.service started"
  '';

  # A sign-in revoked or lost outside panda-connect makes `serve` exit
  # non-zero with this message. Drop the marker so the unit stops being
  # started (ConditionPathExists) and panda-health ignores it, instead of a
  # restart loop that fails every update's health check.
  # ponytail: matches PandaCode's message text; recheck on version bumps.
  forgetLostSignIn = pkgs.writeShellScript "pandacode-host-check-sign-in" ''
    if ${config.systemd.package}/bin/journalctl -q -o cat _SYSTEMD_INVOCATION_ID="$INVOCATION_ID" \
        | ${pkgs.gnugrep}/bin/grep -qF ${lib.escapeShellArg notSignedIn}; then
      ${pkgs.coreutils}/bin/rm -f ${cfg.signedInMarker}
      echo "pandacode-host: not signed in any more; run: panda-connect sign-in"
    fi
  '';
in
{
  options.services.pandacode-host = {
    enable = lib.mkEnableOption "the PandaCode Connect headless host (pandacode serve)";
    package = lib.mkOption {
      type = lib.types.package;
      default = pkgs.callPackage ./package.nix { };
      defaultText = lib.literalExpression "pkgs.callPackage ./package.nix { }";
      description = "PandaCode package (provides bin/pandacode).";
    };
    user = lib.mkOption {
      type = lib.types.str;
      default = "agent";
      description = ''
        User the host and every agent CLI it starts run as. Its home holds the
        PandaCode data dir (sign-in, secrets.json), CLI logins and checkouts.
        The default `agent` is a system user created here (home ${agentHome},
        not in wheel). Never use a wheel/login user: agents could plant a
        fake `sudo` in its shell startup files.
      '';
    };
    relay = lib.mkOption {
      type = lib.types.enum [ "connect" "self" ];
      default = "connect";
      description = ''
        Which relay the host and your devices meet on. `connect`: the hosted
        PandaCode Connect relay, signed in with GitHub (`panda-connect sign-in`).
        `self`: this server's own relay (services.panda-relay): the host
        signs in to it at boot over the relay's admin socket, and devices
        connect with PandaCode's "Connect to PandaOS" (over SSH, without a
        code, as a `panda-connect` member by typing the confirmation PandaCode
        shows; otherwise with a code from
        `panda-connect approve REQUEST-ID`).
        `self` needs a PandaCode build whose `serve` supports `--device-json`
        and `--sign-in --relay-token-file`: today a custom build, since no
        published PandaCode release has own-relay support yet. Checked at
        service start (`serve --help`, pandacode-relay-check), see "Running a
        newer PandaCode" in docs/agents.md.
      '';
    };
    serveCommand = lib.mkOption {
      type = lib.types.str;
      default = "${lib.getExe pkgs.xvfb-run} -a ${lib.getExe cfg.package} serve";
      defaultText = lib.literalExpression ''"xvfb-run -a pandacode serve"'';
      internal = true;
      description = "What pandacode-host-enter execs; tests swap in a stub host.";
    };
    deviceName = lib.mkOption {
      type = lib.types.str;
      default = config.networking.hostName;
      defaultText = lib.literalExpression "config.networking.hostName";
      description = "Default name shown to your devices; used by `panda-connect sign-in`.";
    };
    fullAccess = lib.mkOption {
      type = lib.types.bool;
      default = false;
      description = ''
        Let remote devices pick Full access (no approval prompts). Applied at
        every service start; `panda-connect full-access on|off` overrides it.
      '';
    };
    signedInMarker = lib.mkOption {
      type = lib.types.str;
      default = "${stateDir}/signed-in";
      readOnly = true;
      internal = true;
      description = "Exists once `panda-connect sign-in` succeeded; holds the device name.";
    };
  };

  imports = [ ./relay.nix ];

  config = lib.mkIf cfg.enable (lib.mkMerge [
    {
      environment.systemPackages = [ panda-connect ];

      # The docs panda-connect points at (own relay, a newer PandaCode, the
      # security model), on the image so they need no checkout or network.
      environment.etc = lib.listToAttrs (map
        (doc: lib.nameValuePair "${docDir}/${doc}" { source = ../../docs + "/${doc}"; })
        shippedDocs);

      users.users = lib.mkIf (cfg.user == "agent") {
        agent = {
          isSystemUser = true;
          group = "agent";
          home = agentHome;
          # Made by tmpfiles below, not by the users activation: it must be
          # a btrfs subvolume so btrbk-agent can snapshot it (snapshots.nix).
          createHome = false;
          # For debugging only (`sudo -iu agent`); no password, no ssh keys.
          shell = pkgs.bashInteractive;
          description = "PandaCode host and agent CLIs";
        };
      };
      users.groups = lib.mkIf (cfg.user == "agent") { agent = { }; };

      # `v`: a subvolume when / is a btrfs subvolume (installed boxes), a
      # plain directory otherwise. Never converts an existing directory.
      systemd.tmpfiles.rules = [ "d ${stateDir} 0755 root root - -" ]
        ++ lib.optional (cfg.user == "agent") "v ${agentHome} 0700 agent agent - -";

      systemd.services.pandacode-host = {
        description = "PandaCode Connect headless host";
        # A rebuild must not kill running agent tasks. A new host version or
        # unit setting applies on reboot or `panda-connect restart`.
        restartIfChanged = false;
        stopIfChanged = false;
        # relay = "self": bound to the relay. It stops when the relay stops or
        # fails (its host socket is gone then, and nothing else may stand in for
        # it), restarts with it, and comes back when the relay starts again.
        wantedBy = [ "multi-user.target" ] ++ lib.optional selfRelay "panda-relay.service";
        wants = [ "network-online.target" ];
        bindsTo = lib.optional selfRelay "panda-relay.service";
        partOf = lib.optional selfRelay "panda-relay.service";
        after = [ "network-online.target" ] ++ lib.optional selfRelay "panda-relay.service";
        inherit (hostUnit) path environment;
        unitConfig = {
          # Not signed in: skipped (inactive, not failed). panda-connect sign-in
          # writes the marker and starts the unit.
          ConditionPathExists = cfg.signedInMarker;
          # Never give up; the backoff below keeps retries slow.
          StartLimitIntervalSec = 0;
        };
        serviceConfig = hostUnit.serviceConfig // {
          # Restart= skips Condition*= checks, so after forgetLostSignIn drops
          # the marker only this stops the next automatic restart.
          ExecCondition = "${pkgs.coreutils}/bin/test -e ${cfg.signedInMarker}";
          # relay = "self": refuse a build without own-relay support, saying so.
          ExecStartPre = lib.optional selfRelay relayCheck ++ [ applyFullAccess ];
          # Each agent task gets its own cgroup (see cgroup-enter.sh and the
          # agent CLI shims in agent-env, memory.oom.group=1, oom_score_adj
          # +500), so the kernel's cgroup OOM killer at agents.slice's
          # MemoryMax kills the offending task, not the host.
          Delegate = true;
          ExecStart = "${lib.getExe enter} ${cfg.serveCommand}";
          # oomd only on swap exhaustion. No ManagedOOMMemoryPressure: oomd
          # ranks by reclaim (pgscan) rate and killed an idle bystander task
          # in CI run 40876914383; the kernel picks by memory use.
          ManagedOOMSwap = "kill";
          # An OOM-killed task must not stop the unit (default OOMPolicy=stop).
          OOMPolicy = "continue";
          ExecStopPost = "+${forgetLostSignIn}";
          Restart = "on-failure";
          RestartSec = 5;
          RestartSteps = 6;
          RestartMaxDelaySec = "5min";
        };
      };

      # `panda-connect sign-in` starts it; also usable alone:
      #   echo NAME >${signInName}; systemctl start pandacode-sign-in; journalctl -fu pandacode-sign-in
      systemd.services.pandacode-sign-in = {
        description =
          if selfRelay then
            "PandaCode host sign-in to this server's relay (token from panda-relay-host-enroll)"
          else
            "PandaCode Connect sign-in (GitHub device flow; the code is in the journal)";
        inherit (hostUnit) path environment;
        # With relay = "self" it only talks to the relay's host socket, so it need
        # not wait for the network (panda-relay-host-enroll starts it at boot); it
        # stops if the relay goes down.
        wants = lib.optional (!selfRelay) "network-online.target";
        bindsTo = lib.optional selfRelay "panda-relay.service";
        after = if selfRelay then [ "panda-relay.service" ] else [ "network-online.target" ];
        # One PandaCode per data dir: starting this stops the host.
        conflicts = [ "pandacode-host.service" ];
        serviceConfig = hostUnit.serviceConfig // lib.optionalAttrs selfRelay {
          # Only systemd (root) reads the 0600 token file; the unit sees a copy
          # in its own credentials directory. Missing file: the unit fails.
          LoadCredential = [ "relay-token:${enrollToken}" ];
        } // {
          ExecStart = signInRun;
          ExecStopPost = "+${signInDone}";
          # GitHub's device codes expire after 15 minutes.
          RuntimeMaxSec = "20min";
          SyslogIdentifier = "pandacode-sign-in";
        };
      };
    }
    (lib.mkIf selfRelay {
      services.panda-relay.enable = true;
      # The host socket's group: the relay and this host's user, nobody else.
      services.panda-relay.hostUsers = [ cfg.user ];

      # Not signed in, or signed in by an enrollment that predates the host
      # socket (enrollNeeded): sign this host in to the local relay over its
      # admin socket (boot, a rebuild that turns the relay on, or
      # `panda-connect sign-in --self`). Enrolled through the socket: skipped.
      systemd.services.panda-relay-host-enroll = {
        description = "Enroll this PandaCode host with the local relay";
        wantedBy = [ "multi-user.target" ];
        requires = [ "panda-relay.service" ];
        after = [ "panda-relay.service" ];
        serviceConfig = {
          Type = "oneshot";
          ExecCondition = enrollNeeded;
          # A build without `serve --device-json`/`--relay-token-file` fails here,
          # with a message naming the fix, before anything is enrolled.
          ExecStartPre = relayCheckAsHost;
          ExecStart = hostEnroll;
          UMask = "0077";
          PrivateTmp = true;
          NoNewPrivileges = true;
          ProtectSystem = "strict";
          # /run: the token file and the admin socket's peer; the host's home:
          # `--device-json` saves its key and device id there on first use.
          # No ProtectHome: the host user's home may be under /home.
          ReadWritePaths = [ "/run" home ];
        };
      };
    })
    # The agent user reaches /mem through the panda-mem socket.
    (lib.optionalAttrs (options.services ? panda-mem) {
      services.panda-mem.clients = [ cfg.user ];
    })
  ]);
}
