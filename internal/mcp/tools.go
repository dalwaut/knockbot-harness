package mcp

// Tools is the entire surface.
//
// It used to be two, because ChatGPT freezes a connector's tool definitions
// once it is approved and each tool added is one you are stuck with. That
// constraint has not gone away - it is why the rest are shaped as nouns with an
// action enum rather than a verb each. A new capability is then a new word in
// an enum, which needs no re-approval; a new tool would.
//
// list_agents and assign_task are kept exactly as they were. The live ChatGPT
// connector was approved against them, and renaming either would break it.
var Tools = []map[string]any{
	{
		"name":  "list_agents",
		"title": "List KnockBot agents",
		"description": "List the KnockBot agents (bots) that exist, what each one's job is, " +
			"and how many tasks are waiting on its list. Call this before assigning a task " +
			"so the task goes to the right agent.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"project": map[string]any{
					"type":        "string",
					"description": "Optional: only agents belonging to this project/business.",
				},
			},
			"required":             []string{},
			"additionalProperties": false,
		},
		"annotations": map[string]any{
			"title":         "List KnockBot agents",
			"readOnlyHint":  true,
			"openWorldHint": false,
		},
	},
	{
		"name":  "assign_task",
		"title": "Assign a task to a KnockBot agent",
		"description": "Put a task on a KnockBot agent's list. The agent picks it up when it is " +
			"next free. Use list_agents first to get a valid agent id. Set recurrence for a " +
			"repeating task, otherwise leave it out.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"agent":   map[string]any{"type": "string", "description": "Agent id from list_agents, e.g. 'ledger'."},
				"project": map[string]any{"type": "string", "description": "Which project/business this task belongs to. Always pass it explicitly."},
				"title":   map[string]any{"type": "string", "description": "One line saying what to do."},
				"details": map[string]any{"type": "string", "description": "The full brief: context, what done looks like, what not to do."},
				"recurrence": map[string]any{"type": "string",
					"description": "Optional. Plain English, e.g. 'every Monday 08:00'. Omit for a one-off."},
			},
			"required":             []string{"agent", "project", "title"},
			"additionalProperties": false,
		},
		"annotations": map[string]any{
			"title":           "Assign a task to a KnockBot agent",
			"readOnlyHint":    false,
			"destructiveHint": false,
			"idempotentHint":  false,
			"openWorldHint":   false,
		},
	},
	// ---- The noun tools -------------------------------------------------
	//
	// One per thing KnockBot holds, each taking an action. The action is an
	// enum rather than a tool of its own because ChatGPT freezes the tool list
	// when a connector is approved: a new verb here is a new word in a
	// description, which costs nothing, where a new tool is a re-approval.
	{
		"name":  "knockbot_list",
		"title": "List what KnockBot holds",
		"description": "Read KnockBot: its businesses, the agents that work for them, the jobs " +
			"on those agents, the workflows agents can be given, the skills and connections " +
			"they can hold, and the routines that start work on a schedule. Call this first - " +
			"every other tool wants an id this returns.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"what": map[string]any{
					"type": "string",
					"enum": []string{"businesses", "agents", "jobs", "workflows", "skills", "routines"},
					"description": "Which list. 'businesses' is the top of the tree and a good " +
						"place to start.",
				},
				"of": map[string]any{
					"type": "string",
					"description": "Optional filter. For agents and workflows, a business name. " +
						"For jobs and routines, an agent id or a business name. For skills, an " +
						"agent id or a business name.",
				},
				"include_closed": map[string]any{
					"type":        "boolean",
					"description": "Jobs only. Finished jobs are left out unless this is true.",
				},
			},
			"required":             []string{"what"},
			"additionalProperties": false,
		},
		"annotations": map[string]any{
			"title": "List what KnockBot holds", "readOnlyHint": true, "openWorldHint": false,
		},
	},
	{
		"name":  "knockbot_businesses",
		"title": "Create or change a KnockBot business",
		"description": "A business is the top of the tree: agents, workflows and Telegram groups " +
			"all belong to one. Use action=create to add one, action=update to change one that " +
			"already exists (only the fields you pass are changed; pass \"-\" to clear one), " +
			"and the Telegram actions to give it a chat. Removing a business deletes its agents " +
			"too, so it asks you to confirm first.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"type": "string",
					"enum": []string{"create", "update", "report", "telegram", "pair", "disconnect", "remove"},
				},
				"name": map[string]any{"type": "string",
					"description": "The business. On create, anything readable: it is filed under one " +
						"lower-case word (\"Test Co\" becomes test-co) and what you typed becomes its " +
						"label. Afterwards, the name knockbot_list shows."},
				"label": map[string]any{"type": "string", "description": "Its display name, if different from the id."},
				// A business is described by two fields. There were six; about,
				// offers, audience and voice reached no bot's prompt and were
				// retired on 2026-10-05. A connector approved against the old
				// schema may still send one, and the server ignores it rather
				// than refusing, because its definitions are frozen at approval.
				"website": map[string]any{"type": "string", "description": "Its website."},
				"notes":   map[string]any{"type": "string", "description": "Anything every agent here should know."},
				"report":  map[string]any{"type": "string", "description": "action=report: when to send a summary, in plain English."},
				"bot":     map[string]any{"type": "string", "description": "action=telegram: the bot token or @name."},
				"confirm": map[string]any{"type": "string", "description": "Only for action=remove, and only after the person said yes. The token the first call gave you."},
			},
			"required":             []string{"action", "name"},
			"additionalProperties": false,
		},
		"annotations": map[string]any{
			"title": "Create or change a KnockBot business", "readOnlyHint": false,
			"destructiveHint": true, "idempotentHint": false, "openWorldHint": false,
		},
	},
	{
		"name":  "knockbot_agents",
		"title": "Create or change a KnockBot agent",
		"description": "An agent is a role, not a computer: a short id, one main job, and the " +
			"rules it operates under. Creating one needs a business and an 'operates' - the " +
			"rules travel with every job it ever runs, so KnockBot refuses an agent without " +
			"them. Deleting one asks you to confirm first.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"type": "string",
					"enum": []string{"create", "update", "move", "pause", "resume", "delete"},
				},
				"id":       map[string]any{"type": "string", "description": "The agent id, e.g. 'ledger'. Required for everything but create."},
				"business": map[string]any{"type": "string", "description": "Which business it works for. Required for create, and for move."},
				"name":     map[string]any{"type": "string", "description": "Its display name."},
				"job":      map[string]any{"type": "string", "description": "Its one main job, in a line."},
				"operates": map[string]any{"type": "string", "description": "How it works, including what it must never do. Required to create one."},
				"voice":    map[string]any{"type": "string", "description": "How it writes. Pass \"-\" to clear it."},
				"confirm":  map[string]any{"type": "string", "description": "Only for action=delete, and only after the person said yes."},
			},
			"required":             []string{"action"},
			"additionalProperties": false,
		},
		"annotations": map[string]any{
			"title": "Create or change a KnockBot agent", "readOnlyHint": false,
			"destructiveHint": true, "idempotentHint": false, "openWorldHint": false,
		},
	},
	{
		"name":  "knockbot_jobs",
		"title": "Put work on a KnockBot agent, or answer it",
		"description": "A job is one piece of work on one agent. Assign it with a title and a " +
			"brief, or name a workflow to run a recipe instead. The rest of the actions are how " +
			"you deal with a job that has knocked: answer a question it asked, approve or refuse " +
			"something waiting at a checkpoint, stop it, close it, or run it again.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"type": "string",
					"enum": []string{"assign", "answer", "approve", "refuse", "stop", "close", "again"},
				},
				"agent":    map[string]any{"type": "string", "description": "action=assign: which agent does it."},
				"id":       map[string]any{"type": "string", "description": "The job id, for everything but assign."},
				"title":    map[string]any{"type": "string", "description": "One line saying what to do."},
				"brief":    map[string]any{"type": "string", "description": "The full brief: context, what done looks like, what not to do."},
				"workflow": map[string]any{"type": "string", "description": "Run this workflow instead of a free-text brief."},
				"every":    map[string]any{"type": "string", "description": "Make it a routine: plain English, e.g. 'every Monday 08:00'."},
				"text":     map[string]any{"type": "string", "description": "action=answer: the answer. action=refuse: why."},
				"step":     map[string]any{"type": "string", "description": "action=approve: which step, if it named one."},
			},
			"required":             []string{"action"},
			"additionalProperties": false,
		},
		"annotations": map[string]any{
			"title": "Put work on a KnockBot agent, or answer it", "readOnlyHint": false,
			"destructiveHint": false, "idempotentHint": false, "openWorldHint": false,
		},
	},
	{
		"name":  "knockbot_workflows",
		"title": "Write or read a KnockBot workflow",
		"description": "A workflow is a recipe an agent is given instead of a free-text brief: " +
			"numbered steps, and checkpoints where it stops for your approval. The agent still " +
			"thinks at each step. Read an existing one with action=get to copy its shape before " +
			"writing a new one. Deleting asks you to confirm first.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action":   map[string]any{"type": "string", "enum": []string{"save", "get", "delete"}},
				"id":       map[string]any{"type": "string", "description": "Short id, e.g. 'monthly-close'."},
				"name":     map[string]any{"type": "string", "description": "What it is called."},
				"summary":  map[string]any{"type": "string", "description": "One line on what it does."},
				"business": map[string]any{"type": "string", "description": "Optional: confine it to one business."},
				"result": map[string]any{
					"type": "string",
					"description": "Required to save: one line saying what done looks like. A " +
						"workflow without it is refused, because nothing can tell whether it finished.",
				},
				"steps": map[string]any{
					"type": "array",
					"description": "The steps, in order. Each is an object with \"id\" and \"do\" " +
						"(what to do at that step). Add \"checkpoint\":true to stop for your " +
						"approval, \"ask\" to put a question at that stop, \"skill\" to name the " +
						"skill it uses, and \"report\" for what it should say when the step is done.",
					"items": map[string]any{"type": "object"},
				},
				"json": map[string]any{
					"type": "string",
					"description": "A whole workflow document as JSON, instead of the fields above. " +
						"Use this to save back something action=get returned.",
				},
				"confirm": map[string]any{"type": "string", "description": "Only for action=delete, and only after the person said yes."},
			},
			"required":             []string{"action"},
			"additionalProperties": false,
		},
		"annotations": map[string]any{
			"title": "Write or read a KnockBot workflow", "readOnlyHint": false,
			"destructiveHint": true, "idempotentHint": false, "openWorldHint": false,
		},
	},
	{
		"name":  "knockbot_skills",
		"title": "Give a KnockBot agent a skill, or manage one",
		"description": "A skill is something an agent knows how to do; a connection is something " +
			"it reaches. An agent can only do what it has been granted. Use grant and revoke to " +
			"change what an agent holds, and create/update to define a new one. A key is never " +
			"set from here - it has its own box in the KnockBot viewer so a secret never enters " +
			"a chat. Deleting asks you to confirm first.",
		"inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"action": map[string]any{
					"type": "string",
					"enum": []string{"grant", "revoke", "create", "update", "approval", "enable", "disable", "delete"},
				},
				"id":      map[string]any{"type": "string", "description": "The skill or connection id."},
				"agent":   map[string]any{"type": "string", "description": "For grant and revoke: which agent."},
				"kind":    map[string]any{"type": "string", "enum": []string{"skill", "connection"}},
				"name":    map[string]any{"type": "string", "description": "What it is called."},
				"summary": map[string]any{"type": "string", "description": "One line on what it lets an agent do."},
				"approval": map[string]any{
					"type": "string",
					"description": "Whether using it waits for you. 'none' runs straight through; " +
						"anything outward-facing should not be 'none'.",
				},
				"businesses": map[string]any{
					"type": "array", "items": map[string]any{"type": "string"},
					"description": "Which businesses may use it. Empty means all of them.",
				},
				"how":       map[string]any{"type": "string", "description": "How it is reached, e.g. a command or an API."},
				"where":     map[string]any{"type": "string", "description": "The non-secret part of where: a path, an address, a command."},
				"wants_key": map[string]any{"type": "boolean", "description": "True if it needs a key. The key itself is set in the viewer, never here."},
				"confirm":   map[string]any{"type": "string", "description": "Only for action=delete, and only after the person said yes."},
			},
			"required":             []string{"action"},
			"additionalProperties": false,
		},
		"annotations": map[string]any{
			"title": "Give a KnockBot agent a skill, or manage one", "readOnlyHint": false,
			"destructiveHint": true, "idempotentHint": false, "openWorldHint": false,
		},
	},
}
