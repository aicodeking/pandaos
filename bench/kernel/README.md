# bench/kernel: guest boot and host kernel A/B

Runs on GitHub's KVM runners through `.github/workflows/kernel-bench.yml`, never on a
production host. Results that led to a decision are in `results/`.

| file | what it does |
|---|---|
| `install-images.sh` | puts the two guest builds into boatd as images `base` and `head`, each with a `-debug` twin that adds `initcall_debug` |
| `boot.py` | cold create A/B, samples alternating (ABBA); idle RSS, exec latency, disk throughput, stat; a boot timeline per image as raw guest output |
| `disk.py` | disk throughput of `base`, a second `base` (the noise floor) and `head`, taking turns; runs on a push with `[diskab]` in the message |
| `ready.py` | the first exec after a create, memory restore, fork and fresh boot finds a guest that is up, with its whole disk |
| `resume_death.py` | Firecracker is killed at a different moment of each of 40 resumes: the disk's data is always there, the RAM's exactly when the guest was restored |
| `hostab.py` | one host kernel setting on and off in turn (sched_ext, THP, MGLRU) while some VMs compile and others answer `exec` |
| `test_kernel_bench.py` | parsing, the decision rule and `check-config.py` |

`base` is built from main, `head` from the branch; one boatd creates both.

Reading `report.md`:

- `ready_s`: create request to the end of a first `exec true`. This is the number that counts:
  the agent answers before the guest has finished booting, but `exec` waits until it has.
- `create_s`: the create request alone. `agent_ms`, `boot_ms`, `identity_ms`: boatd's own log.
- `kernel_ms` and the later rows are guest clock times since the kernel started. They miss the
  time before that clock runs.
- The runners are VMs themselves, so a first touch of a guest page costs several times what it
  does on bare metal. Savings that come from touching less memory are smaller there.

A host setting becomes a default only if it wins outside the A/A noise and makes nothing more
than 5% worse. A sched_ext scheduler must also honour `cpu.max` and `cpu.weight`, which boatd
uses to keep tenants apart, and leave the machine on the default scheduler when it dies.
`hostab.py` checks both. Push a commit with `[hostab]` in its message to run these jobs.
