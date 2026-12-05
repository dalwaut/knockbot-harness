# The portal — KnockBot on your own devices

Two doors, and they are not the same door.

| | The front door | The portal |
|---|---|---|
| For | a connector: ChatGPT | you, on a phone or a laptop |
| Reaches | `/mcp` and the sign-in pages | the viewer and its whole API |
| Who can see it | the public internet | your tailnet, and only the logins on the list |
| Turned on by | `knockbot door open` | `knockbot portal on` |
| What guards it | the approval passphrase, then OAuth | Tailscale's tunnel, then the login list |

The viewer answers requests made **on this machine** — that is the rule, and it
is why a tailnet full of other people cannot open it. The portal is the one
deliberate exception: a request forwarded by this machine's own Tailscale, whose
`Tailscale-User-Login` is a login you listed.

## Why the header can be trusted

The listener is on loopback. Nothing outside the machine can connect to it
directly, so the only thing that can add `Tailscale-User-Login` is the local
tailscaled proxy — and it overwrites whatever a client sent. A request that
claims a login but arrives from anywhere but 127.0.0.1 is refused, and so is any
request carrying `Tailscale-Funnel-Request`: the public door never becomes the
portal, whatever it carries.

## Easy configuration

```bash
knockbot portal on      # https://<machine>.<tailnet>.ts.net — that's it
knockbot portal who     # who it answers; "me" is this machine's own account
knockbot portal who you@github,them@github
knockbot portal off
```

The list starts as the tailnet account this machine belongs to, read from
`tailscale status`, so turning it on takes no names and no addresses. In the
viewer it is a switch on Settings, under **Reach it from your own devices**, with
the address and the list beside it. The installer offers it as one question.

Someone on the list is treated as the owner: keys can be typed and the controls
worked from the road, which is the point of having it.

## Both doors live on :443

`tailscale serve` and `tailscale funnel` share the same handler, so:

- Opening the portal while the front door is open changes nothing in Tailscale —
  the forward already exists, and only KnockBot's setting was missing.
- Closing the portal while the front door is open leaves the forward alone and
  turns the setting off. The viewer stops answering through it immediately; the
  connector keeps its way in. `knockbot portal off` says so.
- Uninstalling closes both.

> The setting is what gates the viewer, never the tailscale config. That is
> deliberate: a wrong serve config would be a hole, and a wrong setting is a
> closed door.

## What it is not

Not a way to give somebody else KnockBot. Adding a login to the list hands that
account the whole desk — every business, every key box, the shutdown button.
Sharing with another *person* is the server version's job, where Bridge says
who is who. → `16-server-move.md`
