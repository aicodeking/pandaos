# First boot, once per box, on a dedicated console (tty8):
# 1. Password: only on systems not made by panda-install (no
#    /etc/pandaos/local.nix) whose panda user has no usable hash yet; the
#    installer already set the real user's password (and may lock panda on
#    purpose). Asks `passwd panda` until it succeeds.
# 2. Which agent CLIs to install (panda-agents-install, needs a network).
#    PANDA_FIRSTBOOT_AGENTS (unit environment) answers it unattended; ""
#    skips it.
# 3. Offers `panda-connect sign-in` (PandaCode Connect) and/or
#    `t3-connect sign-in` (T3 Code Connect) when a network is up. With
#    services.pandacode-host.relay = "self" there is no PandaCode sign-in to
#    offer (the host enrolls with this box's own relay at boot): it prints
#    `panda-connect info` instead, the short screen of what to enter in
#    PandaCode's "Connect to PandaOS" (addresses, SSH user and port, SSH host
#    key fingerprint; SSH needs no code; `panda-connect info --all` has the
#    full guide with HTTPS), and waits for Enter before leaving tty8.
# Then it writes /var/lib/pandaos/firstboot-done and never runs again.
# Killed half-way (a reboot), it starts over at the next boot; the password
# step skips itself once a hash exists.
#
# Why tty8 and not blocking getty on tty1: blocking would hold multi-user.target
# (and greetd on the desktop) until someone types at the console, which hangs
# headless VMs and tests. tty8 is outside logind's autovt range (1-6), so
# nothing else fights for it; getty/greetd keep running on tty1 untouched.
#
# Off by default on the live ISO: iso.nix autologins panda on the console
# there, and with no password panda cannot log in over ssh (key-only).
{
  config,
  lib,
  options,
  pkgs,
  ...
}:
let
  cfg = config.pandaos.firstboot;
  vt = "8";
  connect = config.services.pandacode-host.enable;
  # Own relay: no GitHub / PandaCode Connect code to offer, only what to enter.
  selfRelay = connect && config.services.pandacode-host.relay == "self";
  # PandaCode Connect sign-in (GitHub) is offered only with the hosted relay.
  pandaSignIn = connect && !selfRelay;
  t3connect = config.services.t3code-host.enable;
  agents = config.pandaos.agents;
  doneMarker = "/var/lib/pandaos/firstboot-done";
in
{
  # panda-agents-install and pandaos.agents.clis.
  imports = [ ../../components/agent-clis/module.nix ];

  options.pandaos.firstboot.enable = lib.mkOption {
    type = lib.types.bool;
    default = !(options ? isoImage);
    defaultText = lib.literalMD "`true`, except on the live ISO";
    description = "Run the first-boot console steps (password if unset, agent CLIs, PandaCode Connect / T3 Code Connect) once.";
  };

  config = lib.mkIf (cfg.enable && config.users.mutableUsers) {
    systemd.services.panda-firstboot = {
      description = "PandaOS first boot: password, agent CLIs, PandaCode Connect / T3 Code Connect";
      wantedBy = [ "multi-user.target" ];
      unitConfig.ConditionPathExists = "!${doneMarker}";
      # Start after the login managers so their VT switch to tty1 is done.
      after = [
        "systemd-user-sessions.service"
        "getty.target"
        "display-manager.service"
      ]
      # `panda-connect info` prints an SSH host key fingerprint: once sshd made them.
      ++ lib.optionals selfRelay [
        "sshd-keygen.service"
        "sshd.service"
      ];
      path = [
        pkgs.coreutils
        pkgs.gnugrep
        pkgs.iproute2
        pkgs.kbd
        pkgs.shadow
      ];
      serviceConfig = {
        # simple, not oneshot: must never hold up multi-user.target.
        Type = "simple";
        StandardInput = "tty";
        StandardOutput = "tty";
        StandardError = "journal";
        TTYPath = "/dev/tty${vt}";
        TTYReset = true;
        TTYVHangup = true;
        TTYVTDisallocate = true;
      };
      script = ''
        # ponytail: fixed sleep to let greetd finish its own VT switch first.
        sleep 3
        chvt ${vt}
        echo
        echo "Welcome to PandaOS."
        # Boxes from panda-install already have their user's password.
        needs_password() {
          [ ! -e /etc/pandaos/local.nix ] || return 1
          case "$(grep '^panda:' /etc/shadow | cut -d: -f2)" in
            "" | "!" | "*" | "!*" | "!!") return 0 ;;
            *) return 1 ;;
          esac
        }
        if needs_password; then
          until
            echo "Set a password for the 'panda' user (it is also your sudo password)."
            passwd panda
          do
            echo "Password not set, try again."
            sleep 1
          done
        fi
        online() { [ -n "$(ip -4 route show default; ip -6 route show default)" ]; }
        install=${lib.getExe agents.installer}
        # Ctrl-C stops the install or sign-in, not this script. 2>&1 below:
        # stderr is the journal here, the console should see why it failed.
        trap echo INT
        echo
        if [ -n "''${PANDA_FIRSTBOOT_AGENTS+x}" ]; then
          clis=$PANDA_FIRSTBOOT_AGENTS
        else
          # Ask again until the names are valid or blank.
          while
            printf 'Which agent CLIs should this box run? [%s] (space-separated, blank to skip) ' \
              "${toString agents.installable}"
            read -r clis || clis=
            # shellcheck disable=SC2086 # one word per CLI
            [ -n "$clis" ] && ! "$install" --check $clis 2>&1
          do :; done
        fi
        if [ -z "$clis" ]; then
          echo "No agent CLIs. Add some later: sudo panda-agents-install codex"
        elif online; then
          # shellcheck disable=SC2086
          "$install" $clis 2>&1 ||
            echo "Not installed. Retry later: sudo panda-agents-install $clis"
        else
          echo "No network yet. When online, run: sudo panda-agents-install $clis"
        fi
        ${lib.optionalString (connect || t3connect) ''
          echo
          panda_connect=/run/current-system/sw/bin/panda-connect
          t3_connect=/run/current-system/sw/bin/t3-connect
          panda_hint() {
            echo "PandaCode: run 'sudo panda-connect sign-in', or use the desktop menu (PandaCode Connect)."
          }
          t3_hint() {
            echo "T3 Code: run 'sudo t3-connect sign-in' (Connect), 'sudo t3-connect start && sudo t3-connect pair' (direct/SSH), or on desktop use the menu (T3 Code Connect)."
          }
          panda_sign_in() {
            "$panda_connect" sign-in ||
              echo "Sign-in did not finish. Try again later: sudo panda-connect sign-in"
          }
          t3_sign_in() {
            t3_rc=0
            "$t3_connect" sign-in || t3_rc=$?
            if [ "$t3_rc" -eq 130 ]; then
              echo "Sign-in is still running in the background (check 't3-connect logs --sign-in -o cat -b', or 'sudo t3-connect stop' to cancel)."
            elif [ "$t3_rc" -ne 0 ]; then
              echo "Sign-in did not finish. Try again later: sudo t3-connect sign-in"
            fi
          }
          ${lib.optionalString selfRelay ''
            # Works without a default route too: devices may be on the LAN.
            echo "PandaCode: this box is its own relay. Nothing to sign in; the host enrolls itself."
            "$panda_connect" info 2>&1 ||
              echo "PandaCode: run 'panda-connect info' to see what to enter in Connect to PandaOS."
            echo "Show this again: panda-connect info (desktop: menu > PandaCode Connect > Own relay: connect a device > Connect a device)."
          ''}
          ${lib.optionalString (pandaSignIn || t3connect) ''
          if online; then
            # Not read -p: its prompt goes to stderr, which is the journal here.
            ${
              if pandaSignIn && t3connect then
                ''
                  printf 'Connect this box now? [p] PandaCode, [t] T3 Code, [b] both, [N] skip '
                  read -r answer || answer=
                  case "$answer" in
                    [pP]*) panda_sign_in ;;
                    [tT]*) t3_sign_in ;;
                    [bB]*) panda_sign_in; t3_sign_in ;;
                    *) echo "Later:"; panda_hint; t3_hint ;;
                  esac
                ''
              else if pandaSignIn then
                ''
                  printf 'Connect this box to PandaCode now? [y/N] '
                  read -r answer || answer=
                  case "$answer" in
                    [yY]*) panda_sign_in ;;
                    *) echo "Later:"; panda_hint ;;
                  esac
                ''
              else
                ''
                  printf 'Connect this box to T3 Code now? [y/N] '
                  read -r answer || answer=
                  case "$answer" in
                    [yY]*) t3_sign_in ;;
                    *) echo "Later:"; t3_hint ;;
                  esac
                ''
            }
          else
            echo "No network yet. To connect this box later:"
            ${lib.optionalString pandaSignIn "panda_hint"}
            ${lib.optionalString t3connect "t3_hint"}
          fi
          ''}
        ''}
        mkdir -p ${dirOf doneMarker}
        touch ${doneMarker}
        ${if selfRelay then ''
          # The connect details (host key fingerprints included) above go away
          # with this console: let them be read or copied first.
          echo
          printf 'Done. Press Enter to continue to the main console (this screen is cleared; panda-connect info shows it again). '
          read -r _ || true
        '' else ''
          echo "Done. Log in on the main console."
          sleep 2
        ''}
        chvt 1
      '';
    };
  };
}
