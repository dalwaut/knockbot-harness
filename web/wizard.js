// The agent setup wizard.
//
// An overlay rather than a form inside the business page, because setting up an
// agent is a job of its own: what it is, how it works, what it needs, and then
// connecting it. A helper model does the drafting at each stage and you correct
// it. The one thing the helper never sees is a credential - those are asked for
// last, in boxes that post straight to the service, after the connection they
// belong to exists.
//
// It renders itself rather than going through draw(): the rest of the app keeps
// updating underneath while you work, and none of that should reach in here and
// move the field you are typing in.

let wiz = null;

const WIZ_STAGES = [
  ["who", "Who it is"],
  ["how", "How it works"],
  ["needs", "What it needs"],
  ["check", "Check it"],
  ["connect", "Connect it"],
];

// The draft is kept as you go. Losing a half-built agent to a stray click, a
// reload or the app updating itself is the one thing this wizard must never do.
const WIZ_KEY = "knockbot.wizard";
function saveWizard() {
  try {
    if (!wiz || wiz.created || wiz.ask) return;
    // Nothing typed is nothing to keep - and saving it would overwrite a real
    // draft you chose to keep with an empty one.
    if (!hasWork(wiz.draft)) return;
    localStorage.setItem(WIZ_KEY, JSON.stringify({ stage: wiz.stage, draft: wiz.draft, note: wiz.note, basis: wiz.basis }));
  } catch {}
}
function savedWizard() {
  try { return JSON.parse(localStorage.getItem(WIZ_KEY) || "null"); } catch { return null; }
}
function forgetWizard() { try { localStorage.removeItem(WIZ_KEY); } catch {} }
// What each later page was worked out from. When the thing it was built on has
// changed since, the page is out of date - and saying so, with a button to
// bring it up to date, beats finding out at the end that the steps still
// describe the job you had before you changed it.
const fp = v => JSON.stringify(v);
const basisOf = {
  steps: d => fp([d.name, d.job, d.operates]),
  needs: d => fp([d.name, d.job, d.operates, (d.steps || []).map(s => [s.title, s.detail, s.gate])]),
};
function markBuilt(stage) { wiz.basis = { ...(wiz.basis || {}), [stage]: basisOf[stage](wiz.draft) }; }
function isStale(stage) {
  const d = wiz.draft;
  const has = stage === "steps" ? (d.steps || []).length : (d.use || []).length || (d.skills || []).length || (d.connections || []).length;
  return !!has && !!(wiz.basis || {})[stage] && wiz.basis[stage] !== basisOf[stage](d);
}

// Steps that have nothing mapped to them, or mappings for steps that are gone.
function needsGaps(d) {
  const titles = new Set((d.steps || []).map(s => s.title));
  const mapped = Object.keys(d.by_step || {});
  return {
    unmapped: (d.steps || []).filter(s => !(d.by_step || {})[s.title]).map(s => s.title),
    orphaned: mapped.filter(t => !titles.has(t)),
  };
}

function staleBanner(stage, onUpdate) {
  const d = wiz.draft;
  const bar = document.createElement("div"); bar.className = "wizstale";
  let what = "";
  if (stage === "steps") what = "Its name, job or rules have changed since these steps were worked out.";
  if (stage === "needs") {
    const g = needsGaps(d);
    what = "The steps have changed since this was worked out." +
      (g.unmapped.length ? ` Nothing is mapped to: ${g.unmapped.join(", ")}.` : "") +
      (g.orphaned.length ? ` Still mapped to steps that are gone: ${g.orphaned.join(", ")}.` : "");
  }
  bar.innerHTML = `<div class="setname">This page may be out of date</div><div class="capsub">${esc(what)}</div>`;
  const btns = document.createElement("div"); btns.className = "btns";
  btns.append(wBtn(wiz.busy ? "Updating…" : (stage === "steps" ? "Update the steps" : "Work it out again"), "pri", onUpdate, !!wiz.busy));
  btns.append(wBtn("Keep it as it is", "quiet", () => { markBuilt(stage); renderWizard(); }, !!wiz.busy));
  bar.append(btns);
  return bar;
}

const hasWork = d => !!(d && (d.name || d.job || d.operates || (d.steps || []).length));

function openWizard(business) {
  const saved = savedWizard();
  startWizard(business);
  if (saved && hasWork(saved.draft)) {
    // A restricted choice is buttons, and this one has three answers.
    wiz.ask = { kind: "resume", saved };
    renderWizard();
  }
}

function startWizard(business) {
  const list = state.businesses || [];
  wiz = {
    stage: "who", busy: "", why: "", note: "",
    draft: {
      business: business || (list[0] && list[0].name) || "",
      name: "", job: "", operates: "", voice: "", colour: "", shape: 0, eyes: 0,
      steps: [], feedback: "",
      use: [], services: [], skills: [], connections: [], by_step: {},
    },
    created: "", secrets: {}, tests: {},
  };
  const wrap = document.createElement("div");
  wrap.className = "modalwrap in"; wrap.id = "wizard";
  // No click-outside to close, and no Escape. Leaving is a decision you make
  // with the button that says so.
  document.body.append(wrap);
  renderWizard();
}

// Leaving with something typed asks what to do with it - keep it for later, or
// throw it away. Still testing agents means most drafts are not worth keeping,
// and keeping every one by default would bury the one that is.
function askToCloseWizard() {
  if (!wiz || wiz.busy) return;
  if (wiz.created || !hasWork(wiz.draft)) { forgetWizard(); closeWizard(); return; }
  wiz.ask = { kind: "close" };
  renderWizard();
}

function askBar() {
  const bar = document.createElement("div"); bar.className = "wizask";
  const btns = document.createElement("div"); btns.className = "btns";
  if (wiz.ask.kind === "close") {
    bar.innerHTML = `<div class="setname">Close without creating ${esc(wiz.draft.name || "this agent")}?</div>`;
    // The question has to be gone before saving: saving is skipped while one is
    // on screen, so the other order kept nothing at all.
    btns.append(button("Keep the draft for later", "", () => { wiz.ask = null; saveWizard(); closeWizard(); }));
    btns.append(button("Throw it away", "danger", () => { forgetWizard(); wiz.ask = null; wiz.draft = {}; closeWizard(); }));
    btns.append(button("Keep going", "pri", () => { wiz.ask = null; renderWizard(); }));
  } else if (wiz.ask.kind === "resume") {
    const who = wiz.ask.saved.draft.name || "an unnamed agent";
    bar.innerHTML = `<div class="setname">You have a draft for ${esc(who)}</div>
      <div class="capsub">Saved at the “${esc((WIZ_STAGES.find(([k]) => k === wiz.ask.saved.stage) || [, "start"])[1])}” stage.</div>`;
    btns.append(button("Carry on with it", "pri", () => {
      const saved = wiz.ask.saved;
      wiz.stage = saved.stage || "who"; wiz.draft = { ...wiz.draft, ...saved.draft };
      wiz.note = saved.note || ""; wiz.basis = saved.basis || {}; wiz.ask = null; renderWizard();
    }));
    btns.append(button("Start a new one, keep that", "", () => { wiz.ask = null; wiz.keepOld = true; renderWizard(); }));
    btns.append(button("Throw that one away", "danger", () => { forgetWizard(); wiz.ask = null; renderWizard(); }));
  }
  bar.append(btns);
  return bar;
}

function closeWizard() {
  const wrap = $("wizard");
  if (!wrap) return;
  wrap.classList.add("out");
  setTimeout(() => wrap.remove(), FADE);
  const made = wiz && wiz.created;
  if (made) forgetWizard();
  wiz = null;
  if (made) {
    sel = made; view = "work"; lastChatFor = "";
    document.querySelectorAll(".navbtn").forEach(x => x.classList.toggle("on", x.dataset.v === "work"));
  }
  load(true);
}

// ---------------------------------------------------------------- helpers

async function wizardAsk(stage) {
  wiz.busy = stage; wiz.why = ""; renderWizard();
  try {
    const r = await fetch("/api/do", {
      method: "POST", headers: { "content-type": "application/json" },
      body: JSON.stringify({ action: "wizard-think", id: stage, arg: JSON.stringify(wiz.draft) }),
    });
    const out = await r.json();
    if (out.error) throw new Error(out.error);
    return out;
  } catch (e) {
    wiz.why = e.message || "The helper did not answer.";
    return null;
  } finally {
    wiz.busy = "";
  }
}

// Mark a field as wanted: red until something is in it, green once it is.
// Updated as you type, without redrawing, so the cursor stays where it is.
function need(el) {
  const paint = () => {
    const filled = el.value.trim() !== "";
    el.classList.toggle("needed", !filled);
    el.classList.toggle("given", filled);
  };
  el.addEventListener("input", paint);
  paint();
  return el;
}

function wInput(label, help, key, rows, opts = {}) {
  const wrap = document.createElement("label"); wrap.className = "field";
  wrap.innerHTML = `<div class="setname">${esc(label)}</div>` +
    (help ? `<div class="capsub">${esc(help)}</div>` : "");
  const el = document.createElement(rows > 1 ? "textarea" : "input");
  el.className = "edit"; if (rows > 1) el.rows = rows;
  if (opts.type) el.type = opts.type;
  if (opts.placeholder) el.placeholder = opts.placeholder;
  el.value = opts.get ? opts.get() : (wiz.draft[key] || "");
  el.oninput = () => { opts.set ? opts.set(el.value) : (wiz.draft[key] = el.value); saveWizard(); };
  if (opts.required) need(el);
  wrap.append(el);
  wrap.input = el;
  return wrap;
}

function wBtn(label, kind, fn, disabled) {
  const b = button(label, kind, fn);
  if (disabled) b.disabled = true;
  return b;
}

const slugify = s => String(s || "").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");

// The steps as a picture: one box per step, a line between them, the ones that
// stop for you marked as such, and what each one uses underneath it.
function flowDiagram(steps, byStep, editable) {
  const flow = document.createElement("div"); flow.className = "flow";
  steps.forEach((st, i) => {
    const node = document.createElement("div");
    node.className = "node" + (st.gate ? " gate" : "");
    const head = document.createElement("div"); head.className = "nodehead";
    head.innerHTML = `<span class="nodenum">${i + 1}</span>`;
    if (editable) {
      const t = document.createElement("input");
      t.className = "edit nodetitle"; t.value = st.title || "";
      t.oninput = () => { st.title = t.value; };
      head.append(t);
    } else {
      const t = document.createElement("span"); t.className = "nodetitle";
      t.textContent = st.title || st.id; head.append(t);
    }
    if (st.gate) {
      const g = document.createElement("span"); g.className = "gatetag";
      g.textContent = "waits for you"; head.append(g);
    }
    node.append(head);

    if (editable) {
      const d = document.createElement("textarea");
      d.className = "edit"; d.rows = 2; d.value = st.detail || "";
      d.oninput = () => { st.detail = d.value; };
      node.append(d);
      const tools = document.createElement("div"); tools.className = "btns";
      tools.append(button(st.gate ? "✓ Waits for you" : "Waits for you", st.gate ? "on" : "quiet",
        () => { st.gate = !st.gate; renderWizard(); }));
      if (i > 0) tools.append(button("↑", "quiet", () => {
        [steps[i - 1], steps[i]] = [steps[i], steps[i - 1]]; renderWizard();
      }));
      if (i < steps.length - 1) tools.append(button("↓", "quiet", () => {
        [steps[i + 1], steps[i]] = [steps[i], steps[i + 1]]; renderWizard();
      }));
      tools.append(button("Remove", "danger", () => { steps.splice(i, 1); renderWizard(); }));
      node.append(tools);
    } else if (st.detail || st.do) {
      const d = document.createElement("div"); d.className = "capsub";
      d.textContent = st.detail || st.do; node.append(d);
    }

    const uses = (byStep && byStep[st.title]) || [];
    if (uses.length) {
      const chips = document.createElement("div"); chips.className = "chips";
      for (const u of uses) {
        const c = document.createElement("span"); c.className = "chip"; c.textContent = u;
        chips.append(tipFor(c, u));
      }
      node.append(chips);
    }
    flow.append(node);
  });
  return flow;
}

// ------------------------------------------------------------ pickers

async function query(action, id, arg) {
  const r = await fetch("/api/do", {
    method: "POST", headers: { "content-type": "application/json" },
    body: JSON.stringify({ action, id: id || "", arg: arg || "" }),
  });
  return r.json();
}

// A popup over the wizard. The wizard stays exactly as it was underneath.
function popup(title) {
  const wrap = document.createElement("div");
  wrap.className = "modalwrap in picker";
  const modal = document.createElement("div"); modal.className = "modal pick";
  const head = document.createElement("div"); head.className = "modalhead";
  head.innerHTML = `<span class="mono">${esc(title)}</span>`;
  const x = button("✕", "quiet", () => close()); x.classList.add("closex");
  head.append(x);
  const body = document.createElement("div"); body.className = "pickbody";
  modal.append(head, body);
  wrap.append(modal);
  document.body.append(wrap);
  const close = () => { wrap.classList.add("out"); setTimeout(() => wrap.remove(), FADE); };
  return { body, close };
}

// Browse to a folder, here or on another machine. Paths come from the service,
// because a web page is never told a real path by the browser's own file picker.
// opts.files lets a file be chosen as well as a folder - a routine that waits
// for lines added to a log needs the log, not the folder it is in.
// opts.jumps are named places to start from: the business's folder, the
// agent's own. [{ label, place }]
async function openBrowser(start, onPick, opts = {}) {
  const { body, close } = popup(opts.files ? "Choose a file or folder" : "Choose a folder");
  const places = await query("places").catch(() => ["~"]);
  let at = start || (opts.jumps && opts.jumps[0] && opts.jumps[0].place) || places[0] || "~";

  const where = document.createElement("div"); where.className = "pickwhere";
  const input = document.createElement("input"); input.className = "edit"; input.value = at;
  input.onkeydown = e => { if (e.key === "Enter") go(input.value.trim()); };
  where.append(input, button("Go", "", () => go(input.value.trim())));
  const quick = document.createElement("div"); quick.className = "chips";
  for (const j of opts.jumps || []) {
    const c = document.createElement("button"); c.className = "chip on"; c.textContent = j.label;
    c.onclick = () => go(j.place);
    quick.append(c);
  }
  for (const p of places) {
    const c = document.createElement("button"); c.className = "chip"; c.textContent = p === "~" ? "This computer" : p.replace(/:~$/, "");
    c.onclick = () => go(p);
    quick.append(c);
  }
  const list = document.createElement("div"); list.className = "picklist";
  const foot = document.createElement("div"); foot.className = "btns";
  body.append(where, quick, list, foot);

  const join = (base, name) => {
    const [host, path] = base.includes(":") && !base.startsWith("/") && !base.startsWith("~")
      ? [base.slice(0, base.indexOf(":") + 1), base.slice(base.indexOf(":") + 1)] : ["", base];
    return host + (path.endsWith("/") ? path : path + "/") + name;
  };
  const up = base => {
    const i = base.indexOf(":");
    const host = i > 0 && !base.startsWith("/") && !base.startsWith("~") ? base.slice(0, i + 1) : "";
    let path = host ? base.slice(i + 1) : base;
    path = path.replace(/\/+$/, "");
    const cut = path.lastIndexOf("/");
    return host + (cut > 0 ? path.slice(0, cut) : (path.startsWith("~") ? "~" : "/"));
  };

  async function go(place) {
    at = place; input.value = place;
    list.innerHTML = `<div class="capsub">Looking…</div>`;
    const res = await query("browse", place).catch(e => ({ ok: false, error: e.message }));
    list.innerHTML = "";
    foot.innerHTML = "";
    if (!res.ok) {
      list.innerHTML = `<div class="why">${esc(res.error || "Could not look there.")}</div>`;
    } else {
      const upBtn = document.createElement("button"); upBtn.className = "pickrow";
      upBtn.textContent = "↑  up a level"; upBtn.onclick = () => go(up(res.place));
      list.append(upBtn);
      for (const e of res.entries) {
        const row = document.createElement("button");
        row.className = "pickrow" + (e.dir ? "" : " file");
        row.textContent = (e.dir ? "▸  " : "    ") + e.name;
        if (e.dir) row.onclick = () => go(join(res.place, e.name));
        else if (opts.files) row.onclick = () => { onPick(join(res.place, e.name)); close(); };
        else row.disabled = true;
        list.append(row);
      }
      if (!res.entries.length) list.innerHTML += `<div class="capsub">Empty.</div>`;
    }
    if (opts.files) foot.append(Object.assign(document.createElement("span"),
      { className: "capsub", style: "align-self:center;margin-right:auto", textContent: "Click a file to use it, or use this folder." }));
    foot.append(button("Use this folder", "pri", () => { onPick(at); close(); }));
    foot.append(button("Cancel", "quiet", close));
  }
  go(at);
}

// "Point me in the right direction and I'll look." The service outlines the
// place you pointed at and the helper proposes where the thing most likely is.
// You approve one; nothing is taken without that.
async function openLocate(conn, onPick) {
  const { body, close } = popup("Help me find: " + (conn.name || "this"));
  const places = await query("places").catch(() => ["~"]);
  const intro = document.createElement("div"); intro.className = "help";
  intro.textContent = `${conn.summary || ""} Tell me roughly where to start — a machine, or a folder you think it's under — and anything that might help. I'll look and show you what I find.`;
  const start = document.createElement("input"); start.className = "edit";
  start.placeholder = "ops@homeserver:/srv   or   ~/Projects";
  start.value = places.find(p => p !== "~") || "~";
  const quick = document.createElement("div"); quick.className = "chips";
  for (const p of places) {
    const c = document.createElement("button"); c.className = "chip";
    c.textContent = p === "~" ? "This computer" : p.replace(/:~$/, "");
    c.onclick = () => { start.value = p; };
    quick.append(c);
  }
  const hint = document.createElement("textarea"); hint.className = "edit"; hint.rows = 2;
  hint.placeholder = "Anything that helps — \"it's the web app on the server\", \"backups go next to the others\"";
  const results = document.createElement("div"); results.className = "pickresults";
  const btns = document.createElement("div"); btns.className = "btns";
  const look = button("Look", "pri", async () => {
    look.disabled = true; look.textContent = "Looking…";
    results.innerHTML = `<div class="capsub">Reading what is there and working out where it is…</div>`;
    const res = await query("wizard-locate", "", JSON.stringify({
      business: wiz.draft.business, agent: wiz.draft.name, job: wiz.draft.job,
      need: conn.name, summary: conn.summary, label: (conn.fields || [])[0]?.label || "location",
      start: start.value.trim(), hint: hint.value.trim(),
    })).catch(e => ({ error: e.message }));
    look.disabled = false; look.textContent = "Look again";
    results.innerHTML = "";
    if (res.error) { results.innerHTML = `<div class="why">${esc(res.error)}</div>`; return; }
    if (res.question) {
      const q = document.createElement("div"); q.className = "wizneed";
      q.innerHTML = `<div class="setname">I need a bit more to go on</div><div class="capsub">${esc(res.question)}</div>`;
      results.append(q);
    }
    for (const cand of (res.candidates || [])) {
      const row = document.createElement("div"); row.className = "cand";
      row.innerHTML = `<div class="candpath mono">${esc(cand.path)}</div>
        <div class="capsub">${esc(cand.why)} <span class="conf c-${cand.confidence}">${esc(cand.confidence)}</span></div>`;
      const r = document.createElement("div"); r.className = "btns";
      r.append(button("Use this", "pri", () => { onPick(cand.path); close(); }));
      r.append(button("Look inside", "quiet", () => { close(); openBrowser(cand.path, onPick); }));
      row.append(r);
      results.append(row);
    }
  });
  btns.append(look, button("Browse myself", "quiet", () => { close(); openBrowser(start.value.trim(), onPick); }));
  body.append(intro, start, quick, hint, btns, results);
}

// ---------------------------------------------------------------- stages

function stageWho(body) {
  const d = wiz.draft;
  const list = state.businesses || [];
  if (list.length > 1) {
    body.append(choiceRow("Which business", "Every job it does belongs to this one.",
      list.map(b => [b.name, b.label || b.name]), d.business,
      v => { d.business = v; renderWizard(); }));
  }
  body.append(wInput("What to call it", "A name, the way you would say it. \"Vela Writer\" is fine.", "name", 1));
  body.append(wInput("Its main job", "One line — what it is for.", "job", 1,
    { placeholder: "Writes local-interest articles from the events calendar" }));
  body.append(wInput("How it operates",
    "Its standing rules: how it works, what it checks, and what it must never do. Leave it empty and let the helper write a first go.",
    "operates", 7));
  body.append(wInput("How it talks", "Optional. Manner only — it changes nothing it is allowed to do.", "voice", 1));

  // The same look editor the agent's profile uses - one function, so the two
  // cannot come to offer different choices.
  const lk = document.createElement("div"); lk.className = "wizsection";
  lk.innerHTML = `<div class="label">How it looks</div>`;
  const now = { colour: d.colour || "", shape: d.shape || 0, eyes: d.eyes || 0 };
  lk.append(lookEditor(slugify(d.name) || "new", now, next => {
    d.colour = next.colour; d.shape = next.shape; d.eyes = next.eyes; renderWizard();
  }));
  body.append(lk);

  const row = document.createElement("div"); row.className = "btns";
  row.append(wBtn(wiz.busy === "rules" ? "Writing…" : "Write the rules for me", "", async () => {
    if (!d.name || !d.job) { wiz.why = "Give it a name and a main job first."; renderWizard(); return; }
    const out = await wizardAsk("rules");
    if (out) { d.operates = out.operates || d.operates; d.voice = d.voice || out.voice || ""; }
    renderWizard();
  }, !!wiz.busy));
  body.append(row);
}

function stageHow(body) {
  const d = wiz.draft;
  const intro = document.createElement("div"); intro.className = "help";
  intro.textContent = "The general steps it follows to do its job. This becomes its workflow: what you agree here is what it actually does. Edit anything, and mark the steps that must stop for your approval.";
  body.append(intro);

  if (!d.steps.length) {
    const row = document.createElement("div"); row.className = "btns";
    row.append(wBtn(wiz.busy === "steps" ? "Working it out…" : "Work out the steps", "pri", async () => {
      const out = await wizardAsk("steps");
      if (out) { d.steps = out.steps || []; wiz.note = out.note || ""; markBuilt("steps"); }
      renderWizard();
    }, !!wiz.busy));
    row.append(wBtn("I'll write them", "quiet", () => {
      d.steps = [{ title: "", detail: "", gate: false }]; markBuilt("steps"); renderWizard();
    }, !!wiz.busy));
    body.append(row);
    return;
  }

  if (isStale("steps")) {
    body.append(staleBanner("steps", async () => {
      const before = d.feedback;
      d.feedback = "The agent's name, job or rules have changed. Update the steps so they fit " +
        "what it is now, keeping anything that still applies.";
      const out = await wizardAsk("steps");
      d.feedback = before;
      if (out) { d.steps = out.steps || d.steps; wiz.note = out.note || ""; markBuilt("steps"); }
      renderWizard();
    }));
  }
  if (wiz.note) {
    const n = document.createElement("div"); n.className = "wiznote"; n.textContent = wiz.note;
    body.append(n);
  }
  body.append(flowDiagram(d.steps, null, true));
  const add = document.createElement("div"); add.className = "btns";
  add.append(button("Add a step", "quiet", () => {
    d.steps.push({ title: "", detail: "", gate: false }); renderWizard();
  }));
  body.append(add);

  body.append(wInput("Or tell the helper what to change", "", "feedback", 2,
    { placeholder: "Check the calendar twice a week, and ask me before contacting anyone" }));
  const redo = document.createElement("div"); redo.className = "btns";
  redo.append(wBtn(wiz.busy === "steps" ? "Changing it…" : "Change it", "", async () => {
    if (!d.feedback.trim()) return;
    const out = await wizardAsk("steps");
    if (out) { d.steps = out.steps || d.steps; wiz.note = out.note || ""; d.feedback = ""; markBuilt("steps"); }
    renderWizard();
  }, !!wiz.busy));
  body.append(redo);
}

// Taking the helper's answer for what an agent needs. Anything you had already
// filled in for a connection it proposes again is carried over, so working it
// out again does not throw away a path or an address you typed.
function applyNeeds(out) {
  const d = wiz.draft;
  const prior = new Map((d.connections || []).map(c => [slugify(c.id || c.name), c]));
  d.use = (out.use || []).filter(id => (state.capabilities || []).some(c => c.id === id));
  d.services = out.services || [];
  d.skills = out.skills || [];
  d.connections = (out.connections || []).map(c => {
    const was = prior.get(slugify(c.id || c.name));
    return { ...c, values: (was && was.values) || {} };
  });
  d.by_step = out.by_step || {};
}

function stageNeeds(body) {
  const d = wiz.draft;
  const missing = (d.connections || []).filter(c => c.name && ["folder", "http", "command"].includes(c.how) &&
    !((c.values || {})[{ folder: "path", http: "url", command: "command" }[c.how]] || "").trim());
  if (missing.length && (d.use.length || d.skills.length || d.connections.length)) {
    const ask = document.createElement("div"); ask.className = "wizneed";
    ask.innerHTML = `<div class="setname">I need to know where ${missing.length === 1 ? "one thing is" : missing.length + " things are"}</div>
      <div class="capsub">${missing.map(c => esc(c.name)).join(", ")}. Point me in the right direction and I'll look and show you what I find to approve — or browse to it yourself.</div>`;
    body.append(ask);
  }
  const intro = document.createElement("div"); intro.className = "help";
  intro.innerHTML = `<b>Two different things.</b> <span style="color:var(--accent)">◆ Skills</span> are know-how —
    what it knows how to do, reaching nothing by itself.
    <span style="color:#6ec6d8">⇄ Connections</span> are access — a folder, a service, an account it can actually touch.
    The helper suggests; you decide. Keys come at the very end, in their own boxes, and the helper never sees them.`;
  body.append(intro);

  const asked = d.use.length || d.skills.length || d.connections.length;
  if (!asked) {
    const row = document.createElement("div"); row.className = "btns";
    row.append(wBtn(wiz.busy === "needs" ? "Working it out…" : "Work out what it needs", "pri", async () => {
      const out = await wizardAsk("needs");
      if (out) { applyNeeds(out); markBuilt("needs"); }
      renderWizard();
    }, !!wiz.busy));
    row.append(wBtn("It needs nothing", "quiet", () => { d.use = [""]; markBuilt("needs"); renderWizard(); }, !!wiz.busy));
    body.append(row);
    return;
  }

  if (isStale("needs")) {
    body.append(staleBanner("needs", async () => {
      const out = await wizardAsk("needs");
      if (out) { applyNeeds(out); markBuilt("needs"); }
      renderWizard();
    }));
  }

  // What comes with KnockBot. Always on the page, whatever the helper said: a
  // switch is a better answer than a conversation for something that needs
  // nothing set up, and it is how somebody turns web search on without asking.
  const builtIn = (state.capabilities || []).filter(c => c.built_in && c.enabled !== false);
  if (builtIn.length) {
    const bi = document.createElement("div"); bi.className = "wizsection"; bi.dataset.k = "wizbuiltin";
    bi.innerHTML = `<div class="label">Comes with KnockBot</div>
      <div class="capsub">Nothing to set up and no keys — switch on what ${esc(d.name || "this agent")} may use.</div>`;
    for (const c of builtIn) {
      const on = (d.use || []).includes(c.id);
      const row = document.createElement("div"); row.className = "setrow"; row.dataset.k = "wizbi:" + c.id;
      row.innerHTML = `<div class="setmain"><div class="setname">${esc(c.name || c.id)}</div>
        <div class="capsub">${esc(c.summary || "")}</div></div>`;
      const sw = document.createElement("button"); sw.className = "switch" + (on ? " on" : "");
      sw.onclick = () => {
        d.use = on ? (d.use || []).filter(x => x !== c.id) : [...(d.use || []), c.id];
        renderWizard();
      };
      row.append(sw);
      bi.append(row);
    }
    body.append(bi);
  }

  // Services the app sets up itself, in the shape they actually have - never a
  // form asking how Telegram is reached.
  const services = (d.services || []).map(id => WIZ_SERVICES[id]).filter(Boolean);
  if (services.length) {
    const sv = document.createElement("div"); sv.className = "wizsection"; sv.dataset.k = "wizservices";
    sv.innerHTML = `<div class="label">Services it uses</div>`;
    for (const s of services) {
      const box = document.createElement("div"); box.className = "wizitem";
      box.innerHTML = `<div class="setname">${esc(s.name)}</div>
        <div class="capsub">${esc(s.summary)} Needs ${esc(s.needs)}. Set up at ${esc(s.where)}</div>`;
      sv.append(box);
    }
    body.append(sv);
  }

  // What already exists and it will be granted.
  const have = document.createElement("div"); have.className = "wizsection";
  have.innerHTML = `<div class="label">Already set up — it will be granted these</div>`;
  const chips = document.createElement("div"); chips.className = "chips";
  for (const id of d.use.filter(Boolean)) {
    const c = document.createElement("button"); c.className = "chip";
    c.textContent = id + "  ×";
    c.onclick = () => { d.use = d.use.filter(x => x !== id); renderWizard(); };
    chips.append(tipFor(c, id));
  }
  if (!d.use.filter(Boolean).length) chips.innerHTML = `<span class="capsub">None.</span>`;
  have.append(chips);
  body.append(have);

  // New skills.
  const sk = document.createElement("div"); sk.className = "wizsection skills"; sk.dataset.k = "wizskills";
  sk.innerHTML = `<div class="wizkind"><span class="g">◆</span><span class="n">Skills</span>
      <span class="w">know-how. Reaches nothing on its own.</span></div>
    <div class="capsub">A kind of work, shared across agents — not one of this agent's steps. Fewer is better: if two are always used together, they are one.</div>`;
  d.skills.forEach((s, i) => {
    const box = document.createElement("div"); box.className = "wizitem";
    box.append(wInput("Name", "", null, 1, { get: () => s.name, set: v => { s.name = v; } }));
    box.append(wInput("What it knows how to do", "", null, 2, { get: () => s.summary, set: v => { s.summary = v; } }));
    const bizLabel = ((state.businesses || []).find(b => b.name === d.business) || {}).label || d.business;
    box.append(choiceRow("Who can use it", "Shared skills can be granted to any agent, in any business.", [
      ["shared", "Any agent"], ["mine", "Only " + bizLabel],
    ], s.shared === false ? "mine" : "shared", v => { s.shared = v === "shared"; renderWizard(); }));
    const r = document.createElement("div"); r.className = "btns";
    r.append(button("Remove", "danger", () => { d.skills.splice(i, 1); renderWizard(); }));
    box.append(r);
    sk.append(box);
  });
  const addSkill = document.createElement("div"); addSkill.className = "btns";
  addSkill.append(button("Add a skill", "quiet", () => { d.skills.push({ name: "", summary: "", shared: true }); renderWizard(); }));
  sk.append(addSkill);
  body.append(sk);

  // New connections: how each is reached, and the non-secret details.
  const cn = document.createElement("div"); cn.className = "wizsection conns"; cn.dataset.k = "wizconns";
  cn.innerHTML = `<div class="wizkind"><span class="g">⇄</span><span class="n">Connections</span>
      <span class="w">access to something real: a folder, a service, an account.</span></div>
    <div class="capsub">Each one has to be reachable from this machine, and some need a key — typed at the end, in its own box.</div>`;
  d.connections.forEach((c, i) => {
    const box = document.createElement("div"); box.className = "wizitem";
    box.append(wInput("Name", "", null, 1, { get: () => c.name, set: v => { c.name = v; } }));
    box.append(wInput("What it gives access to", "", null, 2, { get: () => c.summary, set: v => { c.summary = v; } }));
    box.append(choiceRow("How it is reached",
      "Most services are a program: something this machine runs, holding a key. "
      + "A server address is only for a server that is already running somewhere "
      + "and accepts a key in a header — not for a service you have an API token for.", [
      ["folder", "A folder"], ["http", "A server address"], ["command", "A program"], ["manual", "A person does it"],
    ], c.how, v => { c.how = v; renderWizard(); }));
    box.append(choiceRow("Before it is used", "", [
      ["none", "Just do it"], ["required", "Ask me first"], ["never", "Never — a person does it"],
    ], c.approval || "required", v => { c.approval = v; renderWizard(); }));

    const needKey = { folder: "path", http: "url", command: "command" }[c.how];
    if (needKey) {
      const label = { path: "The folder's path", url: "The server's address", command: "The command that starts it" }[needKey];
      const help = needKey === "path"
        ? "Here or on another machine — /home/you/folder, or user@host:/path. Type it, browse to it, or let me look."
        : "";
      const f = wInput(label, help, null, 1, {
        get: () => (c.values || {})[needKey] || "",
        set: v => { c.values = { ...(c.values || {}), [needKey]: v }; },
        placeholder: (c.fields || []).find(f => f.key === needKey)?.placeholder || "",
        required: true,
      });
      box.append(f);
      if (needKey === "path") {
        const setPath = v => {
          c.values = { ...(c.values || {}), path: v };
          f.input.value = v; f.input.dispatchEvent(new Event("input"));
          saveWizard();
        };
        const tools = document.createElement("div"); tools.className = "btns";
        tools.append(button("Browse…", "", () => openBrowser((c.values || {}).path || "", setPath)));
        tools.append(button("Help me find it", "", () => openLocate(c, setPath)));
        box.append(tools);
      }
    }
    // Everything else the connection said it needs. Only the one field implied
    // by "how it is reached" used to be drawn, so a service wanting a workspace
    // id as well as a token could be filled in completely on screen and still
    // arrive with the id missing - there was nowhere to type it.
    for (const f of (c.fields || [])) {
      if (f.secret || !f.key || f.key === needKey) continue;
      box.append(wInput(f.label || f.key, f.where || "", null, 1, {
        get: () => (c.values || {})[f.key] || "",
        set: v => { c.values = { ...(c.values || {}), [f.key]: v }; },
        placeholder: f.placeholder || "",
        required: true,
      }));
    }
    // The key, said properly. This used to be one sentence floating under an
    // address box - "Needs ClickUp API token" beneath "The server's address" -
    // which reads as a contradiction, because it is one. Now it names the key,
    // says where to get it, and says plainly that this screen is not where it
    // goes.
    for (const f of (c.fields || []).filter(f => f.secret)) {
      const s = document.createElement("div"); s.className = "wiznote";
      s.innerHTML = `<b>${esc(f.label || f.key)}</b> — not typed here.`
        + (f.where ? `<br><span class="capsub">${esc(f.where)}</span>` : "")
        + `<br><span class="capsub">You are asked for it on the last step, in its own box.
           It is stored for this install only and never shown to the helper.</span>`;
      box.append(s);
    }
    const r = document.createElement("div"); r.className = "btns";
    r.append(button("Remove", "danger", () => { d.connections.splice(i, 1); renderWizard(); }));
    box.append(r);
    cn.append(box);
  });
  const addConn = document.createElement("div"); addConn.className = "btns";
  addConn.append(button("Add a connection", "quiet", () => {
    d.connections.push({ name: "", summary: "", how: "command", approval: "required", fields: [], values: {} });
    renderWizard();
  }));
  cn.append(addConn);
  body.append(cn);
}

function stageCheck(body) {
  const d = wiz.draft;
  const stale = [["steps", "How it works", "how"], ["needs", "What it needs", "needs"]].filter(([k]) => isStale(k));
  if (stale.length) {
    const bar = document.createElement("div"); bar.className = "wizstale";
    bar.innerHTML = `<div class="setname">Something may be out of date</div>
      <div class="capsub">${stale.map(([, label]) => label).join(" and ")} ${stale.length > 1 ? "were" : "was"} worked out before your last changes.</div>`;
    const btns = document.createElement("div"); btns.className = "btns";
    for (const [, label, stage] of stale) {
      btns.append(button("Go to " + label, "", () => { wiz.stage = stage; renderWizard(); }));
    }
    btns.append(button("Create it anyway", "quiet", () => { stale.forEach(([k]) => markBuilt(k)); renderWizard(); }));
    bar.append(btns);
    body.append(bar);
  }
  const top = document.createElement("div"); top.className = "wizface";
  top.innerHTML = `<div class="ring small">${icon(slugify(d.name) || "new", 56, { colour: d.colour, shape: d.shape, eyes: d.eyes })}</div>
    <div><div class="pname">${esc(d.name)}</div><div class="capsub">${esc(d.job)}</div></div>`;
  body.append(top);

  const rules = document.createElement("div"); rules.className = "wizsection";
  rules.innerHTML = `<div class="label">Its rules</div><div class="say">${esc(d.operates)}</div>`;
  body.append(rules);

  if (d.steps.length) {
    const how = document.createElement("div"); how.className = "wizsection";
    how.innerHTML = `<div class="label">How it works</div>`;
    how.append(flowDiagram(d.steps, d.by_step, false));
    body.append(how);
  }

  // Ids the same way round as the server derives them: the given id first, the
  // name only as a fallback. Backwards, this listed capabilities under names that
  // were never created, so the review step promised things that would not exist.
  const gets = [...d.use.filter(Boolean), ...d.skills.map(s => slugify(s.id || s.name)),
    ...d.connections.map(c => slugify(c.id || c.name))].filter(Boolean);
  const caps = document.createElement("div"); caps.className = "wizsection";
  caps.innerHTML = `<div class="label">It will be granted</div>`;
  if (gets.length) {
    const row = document.createElement("div"); row.className = "chips";
    for (const g of gets) {
      const c = document.createElement("span"); c.className = "chip"; c.textContent = g;
      row.append(tipFor(c, g));
    }
    caps.append(row);
    const hint = document.createElement("div"); hint.className = "capsub";
    hint.textContent = "Rest on one for a moment to see what it is.";
    caps.append(hint);
  } else {
    caps.innerHTML += `<div class="capsub">Nothing yet.</div>`;
  }
  body.append(caps);
}

function stageConnect(body) {
  const d = wiz.draft;
  const intro = document.createElement("div"); intro.className = "help";
  intro.textContent = `${d.name} exists. Anything below that needs a key gets it here — typed into this box, saved to a file only you can read, and never sent to the helper, the chat or a log. Test each one before you rely on it.`;
  body.append(intro);

  if ((d.services || []).includes("telegram") || (d.use || []).includes("telegram")) {
    body.append(wizTelegram(d));
  }

  const conns = d.connections.filter(c => c.name);
  if (!conns.length) {
    const none = document.createElement("div"); none.className = "capsub";
    none.textContent = "Nothing else to connect — it only uses skills and what was already set up.";
    body.append(none);
    return;
  }
  for (const c of conns) {
    // The id the capability was actually created under. The server derives it
    // from c.id first and only falls back to the name; this used to do the
    // opposite, so any connection whose id was not simply its slugified name was
    // tested under an id that had never existed - and the key was saved to that
    // same id, which is the worse half, because saving looked like it worked.
    const id = slugify(c.id || c.name);
    const box = document.createElement("div"); box.className = "wizitem";
    box.innerHTML = `<div class="setname">${esc(c.name)}</div><div class="capsub">${esc(c.summary || "")}</div>`;
    for (const f of (c.fields || []).filter(f => f.secret)) {
      const holder = document.createElement("div"); holder.className = "secretrow";
      const inp = document.createElement("input");
      inp.type = "password"; inp.className = "edit"; inp.autocomplete = "off";
      inp.placeholder = f.label || "Key";
      holder.append(inp);
      holder.append(button(wiz.secrets[id] ? "Saved ✓" : "Save", wiz.secrets[id] ? "on" : "pri", async () => {
        const v = inp.value.trim();
        if (!v) return;
        const { ok } = await act("cap-secret", id, v);
        inp.value = "";   // gone from the page the moment it is saved
        if (ok) wiz.secrets[id] = true;
        renderWizard();
      }));
      box.append(holder);
    }
    const t = wiz.tests[id];
    const row = document.createElement("div"); row.className = "btns";
    row.append(button("Test it", "", async () => {
      const r = await fetch("/api/do", {
        method: "POST", headers: { "content-type": "application/json" },
        body: JSON.stringify({ action: "cap-test", id }),
      });
      wiz.tests[id] = await r.json();
      renderWizard();
    }));
    box.append(row);
    if (t) {
      const res = document.createElement("div");
      res.className = "testresult " + (t.ok ? "good" : "bad");
      res.innerHTML = (t.error ? [t.error] : t.lines || []).map(x => `<div>${esc(x)}</div>`).join("");
      box.append(res);
      // A failure has to say what to do about it. "no capability x" in
      // particular means it was never created - which is not something to read
      // and shrug at on the one screen that has no Back.
      if (!t.ok) {
        const fix = document.createElement("div"); fix.className = "capsub";
        if ((t.error || "").startsWith("no capability")) {
          fix.textContent = `${c.name} was never created — so there is nothing to `
            + `test yet, and a key saved now would go nowhere. Create it and it is `
            + `made and granted to ${d.name} without leaving this step.`;
          box.append(fix);
          const b = document.createElement("div"); b.className = "btns";
          b.append(button("Create it now", "pri", async () => {
            const { ok, why } = await act("wiz-conn-create", d.id || slugify(d.name),
              JSON.stringify({ business: d.business, connection: c }));
            wiz.tests[id] = ok ? null : { ok: false, error: why || "could not create it" };
            renderWizard();
          }));
          box.append(b);
        } else if ((t.lines || []).some(x => /not there|not installed/.test(x))) {
          fix.textContent = "Fix the path or install the program, then test again. "
            + "Nothing is granted that cannot be reached, so this stays red until it can.";
          box.append(fix);
        } else {
          fix.textContent = "Save the key above, then test again.";
          box.append(fix);
        }
      }
    }
    body.append(box);
  }
}

// The services KnockBot sets up itself, in the words a person reads. Kept in
// step with internal/registry/services.go - the app decides what exists, this
// decides how it reads.
const WIZ_SERVICES = {
  telegram: {
    name: "Telegram", summary: "Talking to people in the business's group, each agent in its own topic.",
    needs: "one bot token for the whole business — never one per agent",
    where: "the business, once: Connect Telegram, then pair the group. Nothing per agent.",
  },
  "web-search": {
    name: "Web search", summary: "Searching the web and reading the pages it finds.",
    needs: "nothing at all — it comes with the Claude subscription",
    where: "nowhere: granting it is the whole of it. No key, no account, no sign-up.",
  },
};

// Telegram, in the wizard.
//
// Talking to people in Telegram is not a connection to set up per agent - it
// belongs to the business, and the agent inherits it. So this says which of the
// three states the business is in and offers the one action that moves it on.
// Nothing here ever asks for a bot token per agent, and a business with no
// Telegram is a perfectly finished agent: knocks arrive at the desk instead.
function wizTelegram(d) {
  const b = (state.businesses || []).find(x => x.name === d.business) || {};
  const box = document.createElement("div"); box.className = "wizitem"; box.dataset.k = "wiztg";
  const onTg = !!b.bot, paired = !!b.chat_id;

  if (paired) {
    box.innerHTML = `<div class="setname">Telegram · connected</div>
      <div class="capsub">${esc(bizName(b))} is on <b>@${esc(b.bot)}</b>.
      ${b.forum ? `${esc(d.name || "This agent")} gets its own topic in the group the moment it is created.`
        : "Topics are off in that group, so it talks in the main thread. Turn Topics on (group name → Edit → Topics) to give each agent its own."}</div>`;
    return box;
  }

  if (onTg) {
    // Half-connected. The same setup as the business page - one object, so a
    // fix to the flow is a fix everywhere it is reached from.
    box.innerHTML = `<div class="setname">Telegram · not finished</div>
      <div class="capsub">The bot exists, but nobody has told it which group is ${esc(bizName(b))}'s.
      Until then ${esc(d.name || "this agent")} works here at the desk, and knocks arrive here.</div>`;
    box.append(telegramSetup(b, { done: () => renderWizard() }));
    return box;
  }

  box.innerHTML = `<div class="setname">Telegram · not connected</div>
    <div class="capsub">${esc(bizName(b))} is not on Telegram, so ${esc(d.name || "this agent")} talks to you here.
    Connecting is a business-wide thing — do it once and every agent, this one included, gets its own topic.</div>`;
  if (wiz.connecting) {
    box.append(telegramSetup(b, { done: () => { wiz.connecting = false; renderWizard(); } }));
  } else {
    const btns = document.createElement("div"); btns.className = "btns";
    btns.append(wBtn("Connect Telegram", "", () => { wiz.connecting = true; renderWizard(); }));
    box.append(btns);
  }
  return box;
}

// ---------------------------------------------------------------- frame

function renderWizard() {
  const wrap = $("wizard");
  if (!wrap || !wiz) return;
  saveWizard();
  const d = wiz.draft;
  const idx = WIZ_STAGES.findIndex(([k]) => k === wiz.stage);

  const modal = document.createElement("div"); modal.className = "modal wizard";
  const head = document.createElement("div"); head.className = "modalhead";
  head.innerHTML = `<span class="mono">A new agent</span>`;
  const x = button("✕", "quiet", askToCloseWizard);
  x.title = "Close"; x.classList.add("closex");
  head.append(x);
  modal.append(head);

  const steps = document.createElement("div"); steps.className = "wizsteps";
  WIZ_STAGES.forEach(([k, label], i) => {
    const s = document.createElement("span");
    const staleHere = (k === "how" && isStale("steps")) || (k === "needs" && isStale("needs"));
    s.className = "wizstep" + (i === idx ? " now" : i < idx ? " past" : "") + (staleHere ? " stale" : "");
    s.innerHTML = `<i>${i < idx ? "✓" : i + 1}</i>${esc(label)}`;
    steps.append(s);
  });
  modal.append(steps);

  const body = document.createElement("div"); body.className = "wizbody";
  if (wiz.ask) {
    body.append(askBar());
    modal.append(body);
    wrap.replaceChildren(modal);
    return;
  }
  if (wiz.why) {
    const bad = document.createElement("div"); bad.className = "why"; bad.textContent = wiz.why;
    body.append(bad);
  }
  ({ who: stageWho, how: stageHow, needs: stageNeeds, check: stageCheck, connect: stageConnect })[wiz.stage](body);
  modal.append(body);

  const foot = document.createElement("div"); foot.className = "wizfoot";
  const go = k => { wiz.stage = k; wiz.why = ""; renderWizard(); };
  if (wiz.stage !== "connect" && idx > 0) foot.append(wBtn("Back", "quiet", () => go(WIZ_STAGES[idx - 1][0]), !!wiz.busy));
  const spacer = document.createElement("span"); spacer.style.flex = "1"; foot.append(spacer);

  if (wiz.stage === "who") {
    foot.append(wBtn("Next", "pri", () => {
      if (!d.name.trim() || !d.job.trim()) { wiz.why = "It needs a name and a main job."; return renderWizard(); }
      if (!d.operates.trim()) { wiz.why = "It needs rules to work by — write them, or let the helper draft them."; return renderWizard(); }
      go("how");
    }, !!wiz.busy));
  } else if (wiz.stage === "how") {
    foot.append(wBtn("Skip", "quiet", () => go("needs"), !!wiz.busy));
    foot.append(wBtn("Next", "pri", () => {
      d.steps = d.steps.filter(s => (s.title || "").trim());
      go("needs");
    }, !!wiz.busy));
  } else if (wiz.stage === "needs") {
    foot.append(wBtn("Next", "pri", () => go("check"), !!wiz.busy));
  } else if (wiz.stage === "check") {
    foot.append(wBtn(wiz.busy === "create" ? "Creating…" : "Create " + (d.name || "it"), "pri", async () => {
      wiz.busy = "create"; renderWizard();
      const draft = { ...d, use: d.use.filter(Boolean),
        skills: d.skills.filter(s => s.name).map(s => ({ ...s, id: slugify(s.id || s.name) })),
        connections: d.connections.filter(c => c.name).map(c => ({ ...c, id: slugify(c.id || c.name) })) };
      const { ok, why } = await act("wizard-create", "", JSON.stringify(draft));
      wiz.busy = "";
      if (!ok) { wiz.why = why; return renderWizard(); }
      wiz.created = slugify(d.name);
      forgetWizard();
      go("connect");
    }, !!wiz.busy));
  } else if (wiz.stage === "connect") {
    foot.append(button("Done — go and talk to " + (d.name || "it"), "pri", () => { forgetWizard(); closeWizard(); }));
  }
  modal.append(foot);

  // Keep the scroll where it was: re-rendering after a press should not throw
  // you back to the top of a long stage.
  const old = wrap.querySelector(".wizbody");
  const scroll = old ? old.scrollTop : 0;
  wrap.replaceChildren(modal);
  const fresh = wrap.querySelector(".wizbody");
  if (fresh && old && WIZ_STAGES[idx][0] === wrap.dataset.stage) fresh.scrollTop = scroll;
  wrap.dataset.stage = wiz.stage;
}
