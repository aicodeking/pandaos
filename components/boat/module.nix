# boat: self-hosted persistent Firecracker microVMs (a boat.dev alternative).
#
#   boatd.service        root VM manager (KVM, tap/bridge, nftables, jailer)
#   boat-api.service     public API + webhooks as the unprivileged `boat` user
#   boat-images.service  downloads released guest images into imagesDir
#   boat-secrets.service creates the desktop-link HMAC key once
#   gateway/module.nix   Caddy (TLS) + boat-gateway (routes) + ssh jump host
#
# boatd reads /etc/boat/boatd.json (its Config in boatd/config.go); boat-api
# gets flags. Off unless services.boat.enable.
{ config, lib, pkgs, options, ... }:
let
  cfg = config.services.boat;
  inherit (lib) mkOption types;

  sizeType = types.submodule {
    options = {
      vcpu = mkOption { type = types.ints.positive; };
      mem_mib = mkOption { type = types.ints.positive; };
      disk_gib = mkOption { type = types.ints.positive; };
    };
  };

  # Image ids boat-api offers: first path component of each images entry, then localImages.
  imageIds = lib.unique (map (n: lib.head (lib.splitString "/" n)) (lib.attrNames cfg.images) ++ cfg.localImages);
  # boatd's and boat-api's own default when nothing is declared.
  defaultImage = if imageIds == [ ] then "ubuntu-24.04" else lib.head imageIds;

  imageType = types.submodule {
    options = {
      url = mkOption {
        type = types.strMatching "https://.+";
        description = "Release URL. A `.zst` suffix is decompressed after the hash check.";
      };
      sha256 = mkOption {
        type = types.strMatching "[0-9a-f]{64}";
        description = "Hex SHA-256 of the file at {option}`url` (before decompression).";
      };
    };
  };

  aiProxyPort = 8744;
  gatewayListenPort = 8742; # gateway/module.nix: boat-gateway -listen
  gatewayAskPort = 8743; # gateway/module.nix: boat-gateway -ask-listen
  portMin = cfg.boatdSettings.portMin or 20000;
  portMax = cfg.boatdSettings.portMax or 40000;
  hostHttpsPort = cfg.boatdSettings.hostHttpsPort or (if cfg.vmApiUrl != null then 443 else 0);
  reservedPorts = lib.unique (
    [ cfg.apiPort aiProxyPort ]
    ++ lib.optionals cfg.gateway.enable [ 80 443 gatewayListenPort gatewayAskPort ]
    ++ lib.optionals cfg.sshGateway.enable [ 22 cfg.sshGateway.port ]
    ++ lib.optional (hostHttpsPort != null && hostHttpsPort > 0) hostHttpsPort
    ++ (cfg.boatdSettings.reservedPorts or [ ])
  );
  credFile = "${cfg.dataDir}/secrets/boat-master-key.cred";
  masterCred = "boat-master-key:${credFile}";
  desktopCredFile = "${cfg.dataDir}/secrets/boat-desktop-key.cred";
  desktopCred = "boat-desktop-key:${desktopCredFile}";
  exportCredFile = "${cfg.dataDir}/secrets/boat-export-key.cred";

  # What services.boat.untrustedTenants sets: boatd/untrusted.json, the one list boatd
  # checks too. boatd refuses to start if any of its keys is overridden to something
  # weaker (config.go untrustedRules; config_test.go tries a weak value for each key).
  # Bandwidth: each VM's cap is uplinkSharePct of the uplink NIC's speed, and cake shares
  # the port between VMs. Disk: busy VMs share it by weight (ioCost; needs the disk's
  # model, services.boat.ioCostModel or boat-iocost-model.service), io.max is a ceiling.
  # jailGid: every jailed Firecracker runs with this gid, the only group given io_uring
  # (kernel.io_uring_group below), so VMMs get the Async disk engine and nothing else does.
  jailGid = 899999;
  untrustedSettings = lib.importJSON ./boatd/untrusted.json // { inherit jailGid; };

  # The Firecracker that boat-e2e tests (e2e.sh FC_VERSION + FC_SHA256), not
  # whatever nixpkgs carries: snapshots are version-sensitive. Static binaries.
  firecrackerPinned = pkgs.stdenvNoCC.mkDerivation rec {
    pname = "firecracker";
    version = "1.17.0";
    src = pkgs.fetchurl {
      url = "https://github.com/firecracker-microvm/firecracker/releases/download/v${version}/firecracker-v${version}-x86_64.tgz";
      sha256 = "06094a1108ae9e82aa4c23a775aa92758f53f1175d422270d9d6162cb9ade558";
    };
    sourceRoot = "release-v${version}-x86_64";
    dontConfigure = true;
    dontBuild = true;
    dontFixup = true;
    installPhase = ''
      install -Dm755 firecracker-v${version}-x86_64 $out/bin/firecracker
      install -Dm755 jailer-v${version}-x86_64 $out/bin/jailer
    '';
    meta = {
      license = lib.licenses.asl20;
      platforms = [ "x86_64-linux" ];
      sourceProvenance = [ lib.sourceTypes.binaryNativeCode ];
    };
  };

  # Last two labels: a heuristic (co.uk looks like a registrable domain), good
  # enough to warn on, and to refuse on under untrustedTenants (with an escape
  # hatch, untrustedTenantsAcceptRisks, for when the heuristic is wrong).
  regDomain = name: lib.concatStringsSep "." (lib.takeEnd 2 (lib.splitString "." name));
  isLocal = lib.hasSuffix ".localhost" cfg.domain;
  sameSite = name: !isLocal && regDomain name == regDomain cfg.domain;
  accepts = risk: lib.elem risk cfg.untrustedTenantsAcceptRisks;
  # untrustedTenants set by the operator (priority above mkDefault), not only by the
  # server profile's `mkDefault true`. Only then do the domain checks refuse to
  # evaluate and updates default to `staged`: an existing install with one domain and
  # on-demand TLS (what panda-install writes) keeps evaluating, with warnings.
  untrustedExplicit = cfg.untrustedTenants && options.services.boat.untrustedTenants.highestPrio < 1000;
  sameSiteMsg = what: name: ''
    services.boat.${what} (${name}) shares a registrable domain with ${cfg.domain}: tenant content
    there is same-site with api.${cfg.domain} and can set cookies for ${regDomain cfg.domain}. Use a separate
    domain (or one on the Public Suffix List); see docs/boat.md.'';

  # Exit status for "this host cannot run boatd" (EX_CONFIG): no restart loop.
  exConfig = 78;
  kvmCheck = pkgs.writeShellScript "boatd-kvm-check" ''
    if [ ! -c /dev/kvm ]; then
      echo "boatd: /dev/kvm is missing, so this machine cannot run Firecracker VMs." >&2
      echo "  Bare metal: enable VT-x/AMD-V (SVM) in the firmware setup." >&2
      echo "  Inside a VM: the hypervisor must expose nested virtualization" >&2
      echo "  (kvm_intel nested=1 / kvm_amd nested=1 on the host, CPU model 'host')." >&2
      echo "  Set services.boat.requireKvm = false only for tests with a stub boatd." >&2
      exit ${toString exConfig}
    fi
  '';

  # panda-install --data-disk writes the marker; then dataDir must be that disk.
  dataCheck = pkgs.writeShellScript "boat-data-check" ''
    if [ -e /etc/pandaos/data-disk ] && ! ${pkgs.util-linux}/bin/mountpoint -q ${cfg.dataDir}; then
      echo "boat: ${cfg.dataDir} is not mounted, but this machine has a boat data disk" >&2
      echo "  ($(cat /etc/pandaos/data-disk)). Refusing to write VM data to the system disk." >&2
      echo "  Check: lsblk -f; journalctl -b -u '$(${config.systemd.package}/bin/systemd-escape -p --suffix=mount ${cfg.dataDir})'" >&2
      exit ${toString exConfig}
    fi
  '';

  imagesScript = pkgs.writeShellScript "boat-images" ''
    set -euo pipefail
    export PATH=${lib.makeBinPath [ pkgs.coreutils pkgs.curl pkgs.zstd ]}
    default=${cfg.imagesDir}/${defaultImage}
    if [ ! -e "$default/rootfs.ext4" ] && ${lib.boolToString (cfg.images == { })}; then
      echo "boat-images: no guest image in $default and services.boat.images is empty." >&2
      echo "  Install one: sudo boat-admin images import <vmlinux> <rootfs.ext4[.zst]>" >&2
      echo "  (components/boat/guest/build.sh builds both; docs/boat.md \"Guest images\")." >&2
    fi
    fetch() { # <rel path> <url> <sha256>
      dest=${cfg.imagesDir}/$1 url=$2 sha=$3
      final=''${dest%.zst}
      if [ -e "$final" ] && [ "$(cat "$final.sha256" 2>/dev/null)" = "$sha" ]; then
        return 0
      fi
      mkdir -p "$(dirname "$dest")"
      tmp=$(mktemp "$dest.part.XXXXXX")
      trap 'rm -f "$tmp" "$tmp.out"' RETURN
      echo "boat-images: fetching $url"
      # Called as `fetch ... || rc=1`, where set -e is off: check every step.
      curl -fL --retry 5 --retry-delay 5 --proto =https -o "$tmp" "$url" || return 1
      echo "$sha  $tmp" | sha256sum -c --quiet || { echo "boat-images: sha256 mismatch for $url" >&2; return 1; }
      case "$url" in
        *.zst) zstd -dq -f -o "$tmp.out" "$tmp" || return 1 ;;
        *) mv "$tmp" "$tmp.out" || return 1 ;;
      esac
      chmod 0644 "$tmp.out" && mv -f "$tmp.out" "$final" || return 1
      echo "$sha" >"$final.sha256"
    }
    rc=0
    ${lib.concatStrings (
      lib.mapAttrsToList (
        name: img: "fetch ${lib.escapeShellArgs [ name img.url img.sha256 ]} || rc=1\n"
      ) cfg.images
    )}
    exit $rc
  '';

  # boatd's Config (boatd/config.go); unset fields keep boatd's defaults.
  boatdConfig = {
    stateDir = cfg.dataDir;
    runDir = "/run/boat";
    socket = "/run/boat/boatd.sock";
    socketGroup = "boat";
    routesGroup = "boat-routes"; # routes.json 0640: boat-gateway and the jump host's key command
    unpackSandbox = true; # snapshot imports decompress in a transient unit: no network, syscall filter
    btrfsQgroups = true; # boatd goes on without them only if dataDir is not btrfs
    inherit aiProxyPort;
    firecracker = lib.getExe' cfg.firecrackerPackage "firecracker";
    jailer = lib.getExe' cfg.firecrackerPackage "jailer";
    bridge = "boatbr0";
    subnet = "10.200.0.0/16";
    ipv6Prefix = if cfg.ipv6Prefix == null then "" else cfg.ipv6Prefix;
    publicIPv4 = cfg.publicIPv4Pool;
    inherit (cfg) sizes defaultSize;
    defaultTeam = cfg.quotas;
  }
  // lib.optionalAttrs (imageIds != [ ]) { defaultImage = lib.head imageIds; }
  # BOAT_URL (api.<domain>) resolves to this host: let guests reach Caddy's 443
  # on the host's own addresses, nothing else on the host.
  // lib.optionalAttrs (cfg.vmApiUrl != null) { hostHttpsPort = 443; }
  # Trusted: creates restore a booted template (0.32 s instead of 1.58 s cold, boat-e2e).
  # One template per image + size in use, kept on disk, not in RAM. untrusted.json and
  # hugePages turn it off again below. Restores use boatd's own default (uffdRestore, on; off with
  # hugePages). warmSpares is opt-in: each spare holds RAM, see docs/boat.md "Speed and RAM".
  // { warmPool = true; }
  // lib.optionalAttrs cfg.untrustedTenants untrustedSettings
  # Firecracker supports none of these with huge pages (boatd checks).
  // lib.optionalAttrs cfg.hugePages { hugePages = true; balloon = false; diffSnapshots = false; warmPool = false; }
  // lib.optionalAttrs (cfg.ioCostModel != null) { inherit (cfg) ioCostModel; }
  // cfg.boatdSettings
  // { inherit reservedPorts; };

  # ioCost without a model in the config: boat-iocost-model.service measures the
  # state disk once (boatd -measure-disk) into dataDir/iocost-model, which boatd reads.
  measureIOCost = (boatdConfig.ioCost or false) && !(boatdConfig ? ioCostModel);

  apiArgs = [
    "serve"
    "-data" "${cfg.dataDir}/api"
    "-listen" "127.0.0.1:${toString cfg.apiPort}"
    "-boatd" "/run/boat/boatd.sock"
    "-ssh-user" "dev" # the guest image's login user
    "-desktop-url" "https://desktop.${cfg.domain}"
    "-desktop-key-file" "%d/boat-desktop-key"
    "-ssh-policy-helper-file" (builtins.path { path = ./guest/ssh-authorize.py; name = "boat-ssh-authorize.py"; })
    "-vm-domain" cfg.vmDomain
    # Only the AI proxy, on the bridge, for VMs (boatd opens aiProxyPort to them).
    "-ai-proxy-listen" "10.200.0.1:${toString aiProxyPort}"
    "-public-url" "https://api.${cfg.domain}"
  ]
  ++ lib.optionals (cfg.vmApiUrl != null) [ "-vm-api-url" cfg.vmApiUrl ]
  ++ lib.optionals cfg.sshGateway.enable [ "-ssh-jump" "jump@ssh.${cfg.domain}:${toString cfg.sshGateway.port}" ]
  ++ lib.optionals (imageIds != [ ]) [ "-images" (lib.concatStringsSep "," imageIds) ]
  ++ lib.optionals (providerModels != "") [ "-provider-models" providerModels ]
  ++ lib.optionals (cfg.ipv6Prefix != null) [ "-webhook-deny" cfg.ipv6Prefix ]
  ++ lib.concatMap (ip: [ "-webhook-deny" "${ip}/32" ]) cfg.publicIPv4Pool;
  # "claude=sonnet,opus;codex=..." for boat-api's -provider-models.
  providerModels = lib.concatStringsSep ";" (
    lib.mapAttrsToList (agent: ms: "${agent}=${lib.concatStringsSep "," ms}") (lib.filterAttrs (_: ms: ms != [ ]) cfg.providerModels)
  );
in
{
  imports = [ ./gateway/module.nix ./ops.nix ];

  options.services.boat = {
    enable = lib.mkEnableOption "boat, persistent Firecracker microVMs for agents";
    domain = mkOption {
      type = types.strMatching "[a-z0-9]([a-z0-9.-]*[a-z0-9])?";
      example = "boat.example.com";
      description = "Base domain: api., desktop., *.desktop. and ssh. live under it (see docs/boat.md for DNS).";
    };
    vmDomain = mkOption {
      type = types.strMatching "[a-z0-9]([a-z0-9.-]*[a-z0-9])?";
      default = "vm.${cfg.domain}";
      defaultText = lib.literalExpression ''"vm.''${config.services.boat.domain}"'';
      example = "boatvms.example.net";
      description = ''
        Port routes live at `<port>-<vmid>.<vmDomain>`; that is tenant-controlled
        content. Use a different registrable domain from {option}`domain` (or one
        on the Public Suffix List), so tenant apps cannot set cookies for `api.`
        or the desktops.
      '';
    };
    desktopDomain = mkOption {
      type = types.strMatching "[a-z0-9]([a-z0-9.-]*[a-z0-9])?";
      default = "desktop.${cfg.domain}";
      defaultText = lib.literalExpression ''"desktop.''${config.services.boat.domain}"'';
      description = "Each VM's desktop is its own origin, `<vmid>.<desktopDomain>`.";
    };
    acmeEmail = mkOption {
      type = types.nullOr types.str;
      default = null;
      example = "ops@example.com";
      description = "ACME account e-mail for Caddy's certificates.";
    };
    ipv6Prefix = mkOption {
      type = types.nullOr types.str;
      default = null;
      example = "2a01:4f8:1:2:b0a7::/80";
      description = "Routed IPv6 prefix; each VM gets a public address from it. Null: IPv4 NAT only.";
    };
    publicIPv4Pool = mkOption {
      type = types.listOf types.str;
      default = [ ];
      example = [ "203.0.113.10" "203.0.113.11" ];
      description = "Extra routed IPv4 addresses boatd may assign 1:1 to VMs (dedicated IPs).";
    };
    sizes = mkOption {
      type = types.attrsOf sizeType;
      default = {
        small = { vcpu = 2; mem_mib = 4096; disk_gib = 51; };
        default = { vcpu = 4; mem_mib = 8192; disk_gib = 51; };
        large = { vcpu = 8; mem_mib = 16384; disk_gib = 111; };
        xlarge = { vcpu = 16; mem_mib = 32768; disk_gib = 251; };
      };
      description = "VM sizes (`boat new --size NAME`); disks are sparse.";
    };
    defaultSize = mkOption {
      type = types.str;
      default = "default";
      description = "Size used when a create request names none; must be in {option}`sizes`.";
    };
    quotas = mkOption {
      description = ''
        Default per-team limits (boatd `defaultTeam`); 0 = unlimited. With trusted tenants
        (one trust domain) running VMs, vCPUs and RAM default to 0: the host's own admission
        (`memOvercommit`, `cpuOvercommit`, the disk floor) is the limit, so the owner's team
        can fill the host. With {option}`untrustedTenants` they default to 10 VMs, 32 vCPUs
        and 64 GiB per team, so no single tenant takes the host; raise one team with
        `boatdSettings.teams.<team> = { maxVMs = ...; maxVCPU = ...; maxMemMiB = ...; }`.
      '';
      default = { };
      type = types.submodule {
        options = {
          maxVMs = mkOption {
            type = types.ints.unsigned;
            default = if cfg.untrustedTenants then 10 else 0;
            defaultText = lib.literalExpression "if untrustedTenants then 10 else 0";
          };
          maxVCPU = mkOption {
            type = types.ints.unsigned;
            default = if cfg.untrustedTenants then 32 else 0;
            defaultText = lib.literalExpression "if untrustedTenants then 32 else 0";
          };
          maxMemMiB = mkOption {
            type = types.ints.unsigned;
            default = if cfg.untrustedTenants then 65536 else 0;
            defaultText = lib.literalExpression "if untrustedTenants then 65536 else 0";
          };
          maxTotalVMs = mkOption {
            type = types.ints.unsigned;
            default = 50;
            description = "VMs including stopped ones (their disks stay on the host).";
          };
          maxSnapshots = mkOption { type = types.ints.unsigned; default = 100; };
          maxDiskGiB = mkOption {
            type = types.ints.unsigned;
            default = 1000;
            description = "Committed storage: VM disks, memory files and snapshots.";
          };
          maxPorts = mkOption {
            type = types.ints.unsigned;
            default = 50;
            description = "Port routes across the team's VMs. Each can cost an ACME certificate without DNS-01.";
          };
          allowIntraTeam = mkOption {
            type = types.bool;
            default = false;
            description = "Let a team's VMs reach each other (other teams: never).";
          };
        };
      };
    };
    dataDir = mkOption {
      type = types.strMatching "/.+";
      default = "/var/lib/boat";
      description = "VM disks, snapshots, API database and secrets. Put it on the btrfs data disk.";
    };
    imagesDir = mkOption {
      type = types.strMatching "/.+";
      default = "${cfg.dataDir}/images";
      defaultText = lib.literalExpression ''"''${config.services.boat.dataDir}/images"'';
      readOnly = true;
      description = "Guest images, `<id>/{vmlinux,rootfs.ext4}` (boatd reads `<dataDir>/images`).";
    };
    images = mkOption {
      type = types.attrsOf imageType;
      default = { };
      example = lib.literalExpression ''
        {
          "ubuntu-24.04/vmlinux" = { url = "https://github.com/AICodeKing/pandaos/releases/download/boat-guest-v1/vmlinux"; sha256 = "..."; };
          "ubuntu-24.04/rootfs.ext4.zst" = { url = "https://.../rootfs-slim.ext4.zst"; sha256 = "..."; };
        }
      '';
      description = ''
        Guest images boat-images.service downloads. The name is the path under
        {option}`imagesDir` (a trailing `.zst` is dropped after decompression);
        its first component is the image id boat-api offers (first = default).
      '';
    };
    localImages = mkOption {
      type = types.listOf (types.strMatching "[a-z0-9][a-z0-9._-]{0,63}");
      default = [ ];
      example = [ "ubuntu-24.04-full" ];
      description = ''
        Image ids installed by hand under {option}`imagesDir` (`sudo boat-admin images import
        --id ID <vmlinux> <rootfs>`), offered after those of {option}`images`. With neither,
        boat-api offers `ubuntu-24.04`, which `boat-admin images import` installs by default.
      '';
    };
    hugePages = mkOption {
      type = types.bool;
      default = false;
      description = ''
        Back guest memory with 2 MiB huge pages (Firecracker `huge_pages`): fewer TLB misses
        for memory-heavy guests. Firecracker supports neither the balloon nor diff snapshots
        with them (both turned off here), and restores huge-page memory only through UFFD,
        not the memory file boatd uses: VMs then have no snapshots or forks, and a stop shuts
        the guest down, so the next start cold-boots its disk. Pages come from the kernel's
        surplus pool (`vm.nr_overcommit_hugepages`), so huge-page memory is not counted in a
        VM's cgroup memory limit; refused with {option}`untrustedTenants`.
      '';
    };
    firecrackerPackage = mkOption {
      type = types.package;
      default = firecrackerPinned;
      defaultText = lib.literalExpression "Firecracker v1.17.0, the release boat-e2e tests";
      description = "Provides bin/firecracker and bin/jailer. Changing it leaves your VMs' snapshots on an untested version.";
    };
    boatdPackage = mkOption {
      type = types.package;
      default = pkgs.callPackage ./boatd/package.nix { };
      defaultText = lib.literalExpression "pkgs.callPackage ./boatd/package.nix { }";
    };
    apiPackage = mkOption {
      type = types.package;
      default = pkgs.callPackage ./api/package.nix { };
      defaultText = lib.literalExpression "pkgs.callPackage ./api/package.nix { }";
      description = "Provides bin/boat-api.";
    };
    cliPackage = mkOption {
      type = types.package;
      default = pkgs.callPackage ./cli/package.nix { };
      defaultText = lib.literalExpression "pkgs.callPackage ./cli/package.nix { }";
      description = "Provides bin/boat (installed system-wide).";
    };
    apiPort = mkOption {
      type = types.port;
      default = 8740;
      description = "boat-api listens on 127.0.0.1 only; Caddy publishes it as api.<domain>.";
    };
    boatdSettings = mkOption {
      type = types.attrsOf types.anything;
      default = { };
      example = { egressMbit = 200; storageOvercommit = 2; idleStopS = 3600; warmPool = true; ksmTeam = "ci"; teams.ci = { maxVMs = 50; }; };
      description = "Extra keys merged into /etc/boat/boatd.json (see boatd/config.go and PROTOCOL.md \"Performance and density\"); they win over the module's.";
    };
    ioCostModel = mkOption {
      type = types.nullOr (types.strMatching "((rbps|rseqiops|rrandiops|wbps|wseqiops|wrandiops)=[0-9]+ ?)+");
      default = null;
      example = "rbps=3000000000 rseqiops=400000 rrandiops=400000 wbps=2000000000 wseqiops=300000 wrandiops=300000";
      description = ''
        blk-iocost model of the disk under {option}`dataDir`, for boatd's `ioCost`
        (on with {option}`untrustedTenants`): bytes/s and 4 KiB IOPS the disk sustains.
        null: `boat-iocost-model.service` measures the disk once before boatd starts
        (`boatd -measure-disk`, about 25 s of direct I/O) and keeps the result in
        `dataDir/iocost-model`; delete that file to measure again (new disk). Without
        either (the measurement failed), boatd still starts: iocost stays off and each
        VM is held to the `ioMaxMBps`/`ioMaxIOPS` ceilings; it logs the command to run.
      '';
    };
    untrustedTenants = lib.mkEnableOption ''
      hosting tenants you do not trust. Turns on what is off by default because it costs
      performance or density: SMT off (`nosmt=force`, half the threads of an SMT host),
      CPU mitigations and flushes on the kernel command line, per-VM egress, ingress and connection
      limits, the disk shared by weight (blk-iocost, see {option}`ioCostModel`) under per-VM
      ceilings, committed storage capped at the disk's size, memory overcommit 1.0, io_uring
      only for Firecracker (`kernel.io_uring_disabled = 1` with `kernel.io_uring_group` the
      jailed VMMs' shared gid), each VM's bandwidth capped at a quarter of the uplink's speed
      and the uplink fair-queued between VMs (cake), SMTP out blocked, no swap, and refuses
      KSM, `warmPool` and {option}`hugePages`. The list is boatd/untrusted.json. Needs a reboot to take effect; until then boatd refuses to start.
      Each limit can be raised in {option}`boatdSettings`, not removed.

      The server profile turns this on by default (`lib.mkDefault true`); opt out on a host
      whose tenants you trust with `services.boat.untrustedTenants = false;`. Off, the host
      runs at trusted density: `memOvercommit` 1.5 with the balloon's free page reporting
      (an idle `default` VM uses about 528 MiB of its 8 GiB), the warm pool, SMT, and
      per-team quotas bounded by host capacity. Left at the profile default, the domain
      checks ({option}`untrustedTenantsAcceptRisks`) are warnings and updates stay
      `automatic`; set it to `true` explicitly to make them errors and updates `staged`
    '';
    stopTimeoutSec = mkOption {
      type = types.ints.positive;
      default = 900;
      description = ''
        How long boatd may take to stop. On stop (reboot, shutdown) it pauses
        every running VM and writes its memory to disk, in parallel; budget the
        total RAM of all running VMs over the disk's write speed.
      '';
    };
    requireKvm = mkOption {
      type = types.bool;
      default = true;
      description = "Refuse to start boatd without /dev/kvm. Turn off only for stub-boatd tests.";
    };
    vmApiUrl = mkOption {
      type = types.nullOr (types.strMatching "https?://.+");
      default = "https://api.${cfg.domain}";
      defaultText = lib.literalExpression ''"https://api.''${config.services.boat.domain}"'';
      example = "https://api.boat.example.com";
      description = ''
        boat-api as guests reach it (`-vm-api-url`): injected into each VM as
        `BOAT_URL` together with a per-VM token, so code in a VM can call the API
        about itself. Set, boatd lets guests reach tcp/443 on the host's own
        addresses (`hostHttpsPort`), as `api.<domain>` resolves to this host;
        nothing else on the host opens to guests. Null: guests get only `BOAT_ID`.
      '';
    };
    apiMemoryMax = mkOption {
      type = types.str;
      default = "2G";
      example = "4G";
      description = ''
        Hard memory limit (systemd `MemoryMax`) for boat-api. Past it the kernel
        kills boat-api inside its own cgroup (and systemd restarts it) instead of
        the host OOM killer picking tenant VMs. Imports stream to disk, so this
        bounds the API's own state, not archive sizes.
      '';
    };
    providerModels = mkOption {
      type = types.attrsOf (types.listOf types.str);
      default = { claude = [ "sonnet" "opus" "haiku" ]; };
      example = { claude = [ "sonnet" "opus" ]; codex = [ "gpt-5-codex" ]; };
      description = ''
        Models boat-api lists per agent harness of the guest image (`GET /api/v1/provider-models`,
        boat-api's `-provider-models`). Agents: claude, codex, opencode, pi, prime, kimi, mistral;
        boat-api refuses to start on any other name. The default lists the Claude Code aliases,
        which do not go stale with model releases; an agent left out is still listed, with no
        models, and a prompt without `model` uses that harness's own default.
      '';
    };
    untrustedTenantsAcceptRisks = mkOption {
      type = types.listOf (types.enum [ "shared-registrable-domain" "on-demand-tls" ]);
      # Both, while untrustedTenants is only the server profile's default (see there).
      default = lib.optionals (cfg.untrustedTenants && !untrustedExplicit) [ "shared-registrable-domain" "on-demand-tls" ];
      defaultText = lib.literalMD "both, while `untrustedTenants` comes only from the server profile's default; else `[ ]`";
      example = [ "shared-registrable-domain" ];
      description = ''
        Escape hatch for checks that {option}`untrustedTenants` turns from warnings
        into errors. `shared-registrable-domain`: vmDomain or desktopDomain shares
        the last two labels with {option}`domain` (right when that parent is on the
        Public Suffix List, e.g. a `co.uk` name, which the check cannot tell).
        `on-demand-tls`: no {option}`gateway.dnsProvider`, so a tenant can exhaust
        the domain's Let's Encrypt rate limit. Each entry accepts that risk.
      '';
    };
    sshGateway = {
      enable = lib.mkEnableOption "the ssh jump host for VMs" // { default = true; };
      port = mkOption {
        type = types.port;
        default = 2222;
        description = "sshd port reserved for the `jump` user (ProxyJump into VMs).";
      };
    };
  };

  config = lib.mkIf cfg.enable {
    # Trusted tenants: a warning. untrustedTenants: an error (assertions below),
    # unless accepted in untrustedTenantsAcceptRisks.
    warnings = lib.optionals (!cfg.untrustedTenants || accepts "shared-registrable-domain") (
      lib.optional (sameSite cfg.vmDomain) (sameSiteMsg "vmDomain" cfg.vmDomain)
      ++ lib.optional (sameSite cfg.desktopDomain) (sameSiteMsg "desktopDomain" cfg.desktopDomain)
    )
    ++ lib.optional (cfg.untrustedTenants && !untrustedExplicit && (sameSite cfg.vmDomain || sameSite cfg.desktopDomain || (!isLocal && cfg.gateway.dnsProvider == null))) ''
      services.boat.untrustedTenants is on by the server profile's default, which accepts the domain
      risks above (untrustedTenantsAcceptRisks). For strangers' code: give vmDomain/desktopDomain their
      own registrable domains, set gateway.dnsProvider, then services.boat.untrustedTenants = true. A host
      whose tenants you trust: services.boat.untrustedTenants = false. See docs/boat.md.'';

    assertions = [
      {
        assertion = lib.all (n: !(lib.hasPrefix "/" n) && !(lib.elem ".." (lib.splitString "/" n))) (lib.attrNames cfg.images);
        message = "services.boat.images names must be relative paths without '..'.";
      }
      {
        assertion = lib.hasAttr cfg.defaultSize cfg.sizes;
        message = "services.boat.defaultSize must name one of services.boat.sizes.";
      }
      {
        assertion = cfg.untrustedTenants && !accepts "shared-registrable-domain" -> !sameSite cfg.vmDomain && !sameSite cfg.desktopDomain;
        message = lib.concatStringsSep "\n" (
          [ "services.boat.untrustedTenants refuses tenant content on the API's site:" ]
          ++ lib.optional (sameSite cfg.vmDomain) (sameSiteMsg "vmDomain" cfg.vmDomain)
          ++ lib.optional (sameSite cfg.desktopDomain) (sameSiteMsg "desktopDomain" cfg.desktopDomain)
          ++ [ ''If that parent domain is on the Public Suffix List (the check only compares the last two labels),
            set services.boat.untrustedTenantsAcceptRisks = [ "shared-registrable-domain" ];'' ]
        );
      }
      {
        assertion = cfg.untrustedTenants -> !cfg.hugePages;
        message = "services.boat.untrustedTenants refuses hugePages: huge-page guest memory is outside the VMs' cgroup memory limits.";
      }
      {
        assertion = cfg.untrustedTenants -> !(cfg.boatdSettings.warmPool or false) && (cfg.boatdSettings.ksmTeam or "") == "";
        message = "services.boat.untrustedTenants refuses warmPool (templates share ASLR across tenants) and ksmTeam (a side channel between guests).";
      }
      {
        assertion = lib.all (p: !(p >= portMin && p <= portMax)) reservedPorts;
        message = "services.boat: host service and reserved ports (${lib.concatStringsSep ", " (map toString reservedPorts)}) must lie outside boatd's VM port range (${toString portMin}..${toString portMax}).";
      }
    ];

    boot.kernelModules = [ "kvm" "tun" "vhost_net" "bridge" "nf_tables" "nf_conntrack" ];
    # Firecracker's production host recommendations. Unknown parameters are ignored, so
    # the Intel-only ones are harmless on AMD.
    boot.kernelParams = lib.optionals cfg.untrustedTenants [
      "nosmt=force"
      "mitigations=auto,nosmt"
      "spec_store_bypass_disable=seccomp"
      "spectre_v2_user=seccomp"
      "l1tf=full,force"
      "kvm-intel.vmentry_l1d_flush=always"
      "kvm.nx_huge_pages=force"
    ];
    zramSwap.enable = lib.mkIf cfg.untrustedTenants (lib.mkForce false); # guest memory stays out of swap
    swapDevices = lib.mkIf cfg.untrustedTenants (lib.mkForce [ ]);
    boot.kernel.sysctl = {
      "net.ipv4.ip_forward" = 1;
      # A VM's flows are capped at ctPerVM (default 4096), so about 256 VMs at the cap fit.
      # The kernel's default, about 260k on 16 GiB, is 64: one team could fill it.
      "net.netfilter.nf_conntrack_max" = 1048576;
    }
    // lib.optionalAttrs cfg.untrustedTenants {
      # io_uring only for CAP_SYS_ADMIN and jailGid, the jailed VMMs' gid (boatd checks both
      # at start; Linux >= 6.6). Firecracker's Async engine moves disk I/O off its one VMM thread.
      "kernel.io_uring_disabled" = 1;
      "kernel.io_uring_group" = jailGid;
    }
    // lib.optionalAttrs cfg.hugePages {
      # Huge pages on demand from free memory, none reserved while no VM runs.
      "vm.nr_overcommit_hugepages" = lib.mkDefault 1048576;
    }
    // lib.optionalAttrs (cfg.ipv6Prefix != null) {
      "net.ipv6.conf.all.forwarding" = 1;
      # Forwarding turns off RA on the uplink; keep RA-configured uplinks (OVH) working.
      "net.ipv6.conf.default.accept_ra" = 2;
      # ...but never from a VM: the bridge inherits `default`. udev reapplies
      # this when the interface appears (boatd also writes it).
      "net.ipv6.conf.boatbr0.accept_ra" = 0;
    };
    networking.nftables.enable = true;

    users.users.boat = {
      isSystemUser = true;
      group = "boat";
      extraGroups = [ "boat-routes" ]; # API inventory reads routes.json
      description = "boat API";
    };
    users.groups.boat = { };
    # May read /run/boat/routes.json (0640): every running VM's IP and team.
    users.groups.boat-routes = { };
    # The jailed Firecrackers' shared gid (boatd jailGid), named for ps/ls; nobody is a member.
    users.groups.boat-vmm = lib.mkIf cfg.untrustedTenants { gid = jailGid; };

    environment.etc."boat/boatd.json".text = builtins.toJSON boatdConfig;

    systemd.tmpfiles.rules = [
      # 0751: boat-gateway (no boat group) reads routes.json (0640 root:boat-routes) by
      # name; it cannot list the directory, and boatd's socket is 0660 root:boat.
      "d /run/boat 0751 root boat - -"
      # `v`: a btrfs subvolume when on btrfs (outside root snapshots, reflink
      # clones for fork/snapshot), a plain directory elsewhere.
      "v ${cfg.dataDir} 0750 root boat - -"
      "d ${cfg.imagesDir} 0755 root root - -"
      # Sealed credentials: only systemd (PID 1) reads them, for the units below.
      "d ${cfg.dataDir}/secrets 0700 root root - -"
      "d ${cfg.dataDir}/api 0700 boat boat - -"
      "d ${cfg.dataDir}/ssh 0750 boat boat - -"
    ];

    # Operator entry point to boat-api's admin commands with the sealed master
    # key, e.g. `sudo boat-admin init -user me -team ops`.
    environment.systemPackages = [
      cfg.cliPackage
      (pkgs.writeShellApplication {
        name = "boat-admin";
        runtimeInputs = [ config.systemd.package pkgs.coreutils pkgs.jq pkgs.zstd pkgs.e2fsprogs ];
        runtimeEnv = {
          BOAT_API = lib.getExe' cfg.apiPackage "boat-api";
          DATA_DIR = cfg.dataDir;
          IMAGES_DIR = cfg.imagesDir;
          MASTER_CRED = masterCred;
          IMAGE_IDS = lib.concatStringsSep "," imageIds;
        };
        text = builtins.readFile ./boatd/boat-admin.sh;
      })
    ];

    systemd.services.boat-secrets = {
      description = "boat: create the desktop-link key and the sealed API master key";
      wantedBy = [ "multi-user.target" ];
      after = [ "systemd-tmpfiles-setup.service" ];
      unitConfig.RequiresMountsFor = cfg.dataDir;
      path = [ pkgs.coreutils pkgs.diffutils config.systemd.package ];
      serviceConfig = {
        Type = "oneshot";
        RemainAfterExit = true;
        UMask = "0077";
      };
      script = ''
        # boat-api's master key (seals tenant secrets and webhook keys) and the
        # desktop/route HMAC key live only as systemd credentials, encrypted
        # with the TPM2 when present and the host key
        # (/var/lib/systemd/credential.secret, not under dataDir), so a backup
        # of dataDir holds no usable key. A plaintext key from an older install
        # is sealed, verified, then removed.
        seal() { # name plaintext-path credential-path
          name=$1 plain=$2 cred=$3
          [ -s "$cred" ] && return 0
          if [ -s "$plain" ]; then src=$plain; else src=$(mktemp); head -c 32 /dev/urandom >"$src"; fi
          systemd-creds encrypt --with-key=auto --name="$name" "$src" "$cred.tmp"
          if ! systemd-creds decrypt --name="$name" "$cred.tmp" - | cmp -s - "$src"; then
            echo "boat-secrets: sealed $name does not decrypt; nothing changed" >&2
            rm -f "$cred.tmp"
            [ "$src" = "$plain" ] || rm -f "$src" # a key generated just now, never used
            exit 1
          fi
          mv "$cred.tmp" "$cred"
          if [ "$src" = "$plain" ]; then shred -u "$plain" 2>/dev/null || rm -f "$plain"; else rm -f "$src"; fi
        }
        seal boat-master-key ${cfg.dataDir}/api/master.key ${credFile}
        seal boat-desktop-key ${cfg.dataDir}/secrets/desktop.key ${desktopCredFile}
        # boatd's HMAC over snapshot exports: whoever has it can get Firecracker to restore
        # a crafted vmstate.
        seal boat-export-key ${cfg.dataDir}/export.key ${exportCredFile}
      '';
    };

    systemd.services.boat-images = {
      description = "boat: download guest images";
      wantedBy = [ "multi-user.target" ];
      wants = [ "network-online.target" ];
      after = [ "network-online.target" "systemd-tmpfiles-setup.service" ];
      serviceConfig = {
        Type = "oneshot";
        RemainAfterExit = true;
        ExecStart = imagesScript;
        ProtectSystem = "strict";
        ReadWritePaths = [ cfg.imagesDir ];
        PrivateTmp = true;
        ProtectHome = true;
        NoNewPrivileges = true;
      };
    };

    systemd.services.boat-iocost-model = lib.mkIf measureIOCost {
      description = "boat: measure the state disk once for blk-iocost";
      unitConfig = {
        RequiresMountsFor = cfg.dataDir;
        ConditionPathExists = "!${cfg.dataDir}/iocost-model";
      };
      serviceConfig = {
        Type = "oneshot";
        RemainAfterExit = true;
        ExecStartPre = dataCheck;
        ExecStart = "${lib.getExe' cfg.boatdPackage "boatd"} -measure-disk -config /etc/boat/boatd.json";
        TimeoutStartSec = 300;
        ProtectSystem = "strict";
        ReadWritePaths = [ cfg.dataDir ];
        PrivateTmp = true;
        ProtectHome = true;
        NoNewPrivileges = true;
      };
    };

    systemd.services.boatd = {
      description = "boat VM manager (Firecracker)";
      wantedBy = [ "multi-user.target" ];
      wants = [ "boat-images.service" "network-online.target" ] ++ lib.optional measureIOCost "boat-iocost-model.service";
      requires = [ "boat-secrets.service" ];
      after = [ "boat-images.service" "boat-secrets.service" "network-online.target" ] ++ lib.optional measureIOCost "boat-iocost-model.service";
      # Persistent VMs: never restart on `nixos-rebuild switch` or the daily
      # auto-upgrade; a new boatd takes effect on reboot or a manual restart.
      restartIfChanged = false;
      stopIfChanged = false;
      path = [
        cfg.firecrackerPackage pkgs.iproute2 pkgs.nftables pkgs.conntrack-tools pkgs.coreutils pkgs.procps pkgs.gnutar pkgs.zstd
        pkgs.e2fsprogs pkgs.btrfs-progs pkgs.util-linux
      ];
      # VM disks live there: never start on (or write to) the bare mountpoint.
      unitConfig.RequiresMountsFor = cfg.dataDir;
      serviceConfig = {
        ExecStartPre = [ dataCheck ] ++ lib.optional cfg.requireKvm kvmCheck;
        ExecStart = lib.getExe' cfg.boatdPackage "boatd";
        # Read from $CREDENTIALS_DIRECTORY/boat-export-key.
        LoadCredentialEncrypted = [ "boat-export-key:${exportCredFile}" ];
        Restart = "on-failure";
        RestartSec = 5;
        RestartPreventExitStatus = exConfig;
        # SIGTERM lets boatd pause/snapshot VMs; then everything in the cgroup dies.
        KillMode = "mixed";
        TimeoutStopSec = cfg.stopTimeoutSec;
        # The host OOM killer should take a VM, not the manager of all of them.
        # boatd sets each Firecracker's oom_score_adj back up (they inherit this).
        OOMScoreAdjust = -900;
        # VMs live in boatd's own cgroup tree (boat-vms, at the cgroup root), so
        # a boatd crash spares them. Do not set ProtectControlGroups here.
        # Root: jailer needs chroot/mknod/setuid/namespaces, boatd needs
        # CAP_NET_ADMIN for taps and nftables. Firecracker itself runs jailed
        # (own uid, chroot, seccomp). Sandbox what does not break that.
        ProtectSystem = "full";
        ProtectHome = true;
        PrivateTmp = true;
        ProtectKernelModules = true;
        ProtectKernelLogs = true;
        ProtectClock = true;
        RestrictRealtime = true;
        LimitNOFILE = 1048576;
      };
    };

    systemd.services.boat-api = {
      description = "boat public API";
      wantedBy = [ "multi-user.target" ];
      wants = [ "boatd.service" "network-online.target" ];
      after = [ "boatd.service" "boat-secrets.service" "network-online.target" ];
      requires = [ "boat-secrets.service" ];
      unitConfig.RequiresMountsFor = cfg.dataDir;
      serviceConfig = {
        ExecStart = lib.escapeShellArgs ([ (lib.getExe' cfg.apiPackage "boat-api") ] ++ apiArgs);
        ExecStartPre = dataCheck;
        RestartPreventExitStatus = exConfig;
        # Read by boat-api from $CREDENTIALS_DIRECTORY/boat-master-key.
        LoadCredentialEncrypted = [ masterCred desktopCred ];
        # Bounded: a leak or a flood kills boat-api inside its own cgroup and
        # Restart=always brings it back in 2 s; the host OOM killer never has to
        # choose between it and tenant VMs. No OOMScoreAdjust protection
        # either: a restartable API should not outrank a tenant's VM.
        MemoryMax = cfg.apiMemoryMax;
        MemorySwapMax = 0;
        User = "boat";
        Group = "boat";
        Restart = "always";
        RestartSec = 2;
        ReadWritePaths = [ "${cfg.dataDir}/api" "${cfg.dataDir}/ssh" ];
        ProtectSystem = "strict";
        ProtectHome = true;
        PrivateTmp = true;
        PrivateDevices = true;
        NoNewPrivileges = true;
        ProtectKernelTunables = true;
        ProtectKernelModules = true;
        ProtectKernelLogs = true;
        ProtectControlGroups = true;
        ProtectClock = true;
        ProtectHostname = true;
        RestrictNamespaces = true;
        RestrictRealtime = true;
        RestrictSUIDSGID = true;
        LockPersonality = true;
        MemoryDenyWriteExecute = true;
        SystemCallArchitectures = "native";
        SystemCallFilter = [ "@system-service" "~@privileged" ];
        CapabilityBoundingSet = "";
        # Unix: boatd socket; inet: clients via Caddy and outbound webhooks.
        RestrictAddressFamilies = [ "AF_UNIX" "AF_INET" "AF_INET6" ];
        UMask = "0027";
      };
    };
  };
}
