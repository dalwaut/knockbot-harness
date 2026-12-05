"""Where KnockBot keeps things.

State lives under KNOCKBOT_HOME, never beside the code. Two reasons: the service
runs with the application directory read-only, and a repo that accumulates its
own runtime state is a repo that eventually commits someone's task history.

    KNOCKBOT_HOME/                default ~/.local/share/knockbot
        state/                    agents, tasks, oauth clients, the registry
        workspaces/               one folder per business
        requests.log              every inbound request

If KNOCKBOT_HOME is unset, everything falls back to a `data/` folder beside the
code, which is what you want when poking at it by hand.
"""

import os

HERE = os.path.dirname(os.path.abspath(__file__))
HOME = os.environ.get("KNOCKBOT_HOME")

if HOME:
    HOME = os.path.expanduser(HOME)
    DATA = os.path.join(HOME, "state")
    LOG_PATH = os.path.join(HOME, "requests.log")
else:
    HOME = os.path.expanduser("~/.local/share/knockbot")
    DATA = os.path.join(HERE, "data")
    LOG_PATH = os.path.join(HERE, "requests.log")

WORKSPACES = os.path.join(HOME, "workspaces")

STATE_PATH = os.path.join(DATA, "state.json")
OAUTH_PATH = os.path.join(DATA, "oauth.json")
REGISTRY_PATH = os.path.join(DATA, "registry.json")

os.makedirs(DATA, exist_ok=True)
