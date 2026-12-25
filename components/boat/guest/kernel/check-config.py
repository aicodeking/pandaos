#!/usr/bin/env python3
"""check-config.py .config [fragment...]: fail unless the built guest kernel has what the guest needs.

Checks the REQUIRED options below, every CONFIG_X=value line of the given fragments, and that
each `# CONFIG_X is not set` line in them really is off (olddefconfig can turn both around).
build.sh runs it on the config it is about to compile and on the one it ships.
"""
import re
import sys

REQUIRED = {
    "root disk, network, agent transport": "VIRTIO_MMIO VIRTIO_BLK VIRTIO_NET VIRTIO_VSOCKETS VSOCKETS EXT4_FS EXT4_FS_POSIX_ACL "
        "EXT4_FS_SECURITY IP_PNP DEVTMPFS DEVTMPFS_MOUNT SERIAL_8250_CONSOLE TUN IPV6",
    "fork safety, clock, density": "ACPI VMGENID KVM_GUEST PTP_1588_CLOCK_KVM VIRTIO_BALLOON PAGE_REPORTING RANDOM_TRUST_CPU HW_RANDOM",
    "docker": "OVERLAY_FS FUSE_FS BRIDGE BRIDGE_NETFILTER VETH VXLAN MACVLAN IPVLAN DUMMY NF_NAT IP_NF_IPTABLES IP_NF_FILTER IP_NF_NAT "
        "IP_NF_MANGLE IP6_NF_IPTABLES IP6_NF_FILTER IP6_NF_NAT NETFILTER_XT_MATCH_ADDRTYPE NETFILTER_XT_MATCH_CONNTRACK "
        "NETFILTER_XT_TARGET_MASQUERADE IP_VS BLK_DEV_LOOP POSIX_MQUEUE SYSVIPC",
    "nftables": "NF_TABLES NFT_COMPAT NFT_NAT NFT_MASQ NFT_REDIR NFT_CT NFT_FIB_IPV4",
    "cgroups, namespaces, systemd": "CGROUPS MEMCG CGROUP_PIDS CPUSETS CGROUP_FREEZER CGROUP_DEVICE CGROUP_CPUACCT CGROUP_BPF CFS_BANDWIDTH BLK_CGROUP "
        "NAMESPACES USER_NS PID_NS NET_NS UTS_NS IPC_NS TMPFS TMPFS_XATTR TMPFS_POSIX_ACL AUTOFS_FS SIGNALFD TIMERFD EPOLL "
        "INOTIFY_USER FANOTIFY FHANDLE BINFMT_MISC UNIX98_PTYS",
    "eBPF, io_uring, sandboxes": "BPF_SYSCALL IO_URING PERF_EVENTS USERFAULTFD IA32_EMULATION AIO",
    "filesystems a tenant can mount": "XFS_FS SQUASHFS NFS_FS NFS_V4",
    "security: never trimmed for speed": "SECURITY SECURITY_NETWORK SECURITY_SELINUX SECURITY_LANDLOCK SECCOMP SECCOMP_FILTER KEYS AUDIT CPU_MITIGATIONS "
        "PAGE_TABLE_ISOLATION RETPOLINE RETHUNK RANDOMIZE_BASE RANDOMIZE_MEMORY RANDOMIZE_KSTACK_OFFSET STACKPROTECTOR_STRONG "
        "STRICT_KERNEL_RWX VMAP_STACK HARDENED_USERCOPY FORTIFY_SOURCE SLAB_FREELIST_RANDOM SLAB_FREELIST_HARDENED "
        "SHUFFLE_PAGE_ALLOCATOR BPF_UNPRIV_DEFAULT_OFF DEBUG_LIST BUG_ON_DATA_CORRUPTION SCHED_STACK_END_CHECK",
}


def parse(text):
    on = dict(re.findall(r"^CONFIG_(\w+)=(.*)$", text, re.M))
    return on, set(re.findall(r"^# CONFIG_(\w+) is not set$", text, re.M))


def problems(config, fragments=()):
    on, _ = parse(config)
    out = ["%s: CONFIG_%s is not =y" % (why, o) for why, names in REQUIRED.items() for o in names.split() if on.get(o) != "y"]
    for text in fragments:
        want, off = parse(text)
        out += ["fragment: CONFIG_%s=%s, built %s" % (o, v, on.get(o, "off")) for o, v in want.items() if on.get(o) != v]
        out += ["fragment: CONFIG_%s should be off, built %s" % (o, on[o]) for o in sorted(off) if o in on]
    return out


def main(argv):
    texts = []
    for path in argv:
        with open(path) as f:
            texts.append(f.read())
    bad = problems(texts[0], texts[1:])
    print("\n".join("kernel config: " + b for b in bad) or "kernel config: ok", file=sys.stderr if bad else sys.stdout)
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
