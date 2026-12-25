# Compiled guest agent: gate result

**Not passed.** A resume is 21.4% faster with the Go agent; the limit for porting the rest
was 25%. The image keeps `boat-agent.py`. The Go files here have the ops a restore needs
(health, reseed, set_identity, set_clock, set_env, get_env, exec, exec_attach, sync, shutdown)
and are not built into the image.

Setup: boatbench `sides=ab`, preset trusted-warm, run 51764082527. One KVM runner, the same
boatd (b29f4a0) on both sides, 5 repeats x 4 alternating rounds, no warm spares. Base is the
image of 457658e (Python agent), head the image of b29f4a0 (Go agent).

| p50 [min-max], n=20 per side | Python | Go | less |
|---|---|---|---|
| resume, boatd total, ms | 194.4 [155.7-217.9] | 152.7 [127.3-166.5] | 21.4% |
| - wait for the agent, ms | 81.5 [62.1-107.2] | 58.4 [44.1-73.7] | 28.3% |
| - set_clock and set_env, ms | 20.0 [13.5-30.2] | 11.7 [6.5-17.8] | 41.4% |
| resume_ready_s (with the SSH policy step) | 0.501 [0.467-0.531] | 0.451 [0.426-0.469] | 10.0% |
| fork-release, boatd total, ms | 295.7 [278.6-317.8] | 221.7 [208.7-239.4] | 25.0% |
| fork_ready_s | 0.988 [0.917-1.020] | 0.874 [0.817-0.920] | 11.5% |
| warm create, boatd total, ms | 279.9 [249.2-415.1] | 210.9 [194.1-359.9] | 24.7% |
| create_ready_s | 0.536 [0.511-0.912] | 0.448 [0.438-0.852] | 16.4% |

The bootstrap 95% interval of the resume total is 17.8% to 26.9%, so 25% is not ruled out,
but it was not shown. The SSH policy step runs in Python on both sides and did not change:
369 ms p50 in the guest over 80 calls.

KVM faults (`membench.py`, backing "file-hot, tracked", n=20 each). A sample is one restore, then
health, reseed and one fixed set of commands that starts Python's SSH helper on both sides:

| median [min-max] | Python | Go | less |
|---|---|---|---|
| `pf_taken` | 21,295 [20,821-21,665] | 17,172 [16,920-17,585] | 19.4% |

These come from two runs on two runners with different CPUs (Python 51773517335 at 191b5da, Go
51764099831 at b29f4a0), so only the counts compare, not the times. Run 51764099831 was to measure
both images; it failed to start the second one because the API data of the first was still there.

So the Python agent costs about 4,100 faults of a restore: a real part, but not most of them.

## Checks of the Go agent

`conformance/conformance.py REFERENCE_CMD CANDIDATE_CMD` (root, Linux) sends the requests of
`transcripts.json` to both agents and compares the replies. One known difference: `set_env`
refuses a name that ends in a newline, which the Python agent accepts.

Go tests: `go vet . && go test -race .` on Linux.
