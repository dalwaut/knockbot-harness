# Why the service is shaped the way it is

Design notes behind `install.sh` and `deploy/knockbot.service`. Moved out of the
vault note, which should carry decisions and traps rather than build detail.

| Decision | Why |
|---|---|
| A systemd **user** unit, not system-wide | It runs as you, with your Claude login and your credentials. A business-agent harness is not a system daemon |
| `Restart=always`, five failures in five minutes then stop | A harness that quietly dies is worse than one that crashes loudly — but a bad config shouldn't spin forever |
| **linger enabled** | Without it, user services stop at logout. That defeats routines that run while nobody is watching |
| State under `KNOCKBOT_HOME`, application directory read-only | `ProtectSystem=strict` plus `ReadWritePaths`. A service that can write its own code can only surprise you, and a repo that accumulates runtime state eventually commits someone's task history |
| The binary is **copied**, not symlinked | An upgrade should be a deliberate act. A service whose binary changes under it is how a deployment silently serves new code |
| The door is a separate command from the service | The service can run with the door shut: agents, routines and the local viewer keep working, only remote clients lose reach. That separation is what makes a kill switch meaningful |
| `panic` closes the door **first** | It works even when the service is wedged and can't be talked to. Stopping a wedged service may not |
| Bind to `127.0.0.1` only | The tunnel is what makes it public. There is never a moment where binding to `0.0.0.0` was the reason something leaked |

## Facts that constrain the agent runner

From the headless Claude Code guidance, and they are constraints rather than
tuning knobs:

- **Never trust `stdout` as JSON.** A hard failure can still print to stderr and return non-zero with empty or malformed stdout. Check the exit code first, parse second.
- **A single long `claude -p` call can stall indefinitely** — a run that searches, fetches several pages, then writes a large document hangs after the fetches. Break work into micro-steps.
- **Static tokens die; use a refreshing auth helper** for anything long-running. A harness whose credentials expire at 3am stops at 3am.
- **Subscription limits leave bots stuck mid-task** — reported by GrokBot users, and we run on a subscription too. A bot must stop, say why, and resume, never die quietly halfway.
