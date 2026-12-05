// Workflows: what an agent actually does, step by step, and where it stops.
//
// A workflow is a file, and until now reading one meant opening JSON. This page
// draws it - one box per step, the stops marked, the skill each uses - and edits
// it in place. Every save keeps the version it replaced, and a workflow that a
// routine or an open job depends on says so before you change or remove it.

let flowSel = "", flowFull = null, flowFullFor = "", flowEdit = null, flowWhy = "";

const humanise = id => String(id || "").replace(/[-_]+/g, " ").replace(/^\w/, c => c.toUpperCase());

function flowsList() {
  return (state.workflows || []).slice().sort((a, b) =>
    (a.tool - b.tool) || String(a.project || "").localeCompare(String(b.project || "")) || a.name.localeCompare(b.name));
}

// What each kind of step is called, in the order the legend reads. The colours
// are the ones the step boxes on the page already use, so a dot in the rail and
// a box on the page say the same thing.
const STEP_KINDS = [
  ["", "does the work"],
  ["asks", "asks you"],
  ["gate", "waits for your approval"],
  ["loop", "repeats until right"],
  ["report", "reports back"],
];

// One dot per step, in order, wrapping onto a new line when a workflow is long,
// so its shape - where it stops for you - reads at a glance.
function stepDots(w) {
  const plan = w.plan || [];
  const dots = plan.length ? plan : Array.from({ length: w.steps || 0 }, () => ({}));
  return `<span class="stepdots" aria-hidden="true">${dots.map((p, i) =>
    `<i class="sd ${p.kind ? "k-" + p.kind : "k-work"}" title="${esc((i + 1) + ". " + humanise(p.id || "") +
      " — " + ((STEP_KINDS.find(([k]) => k === (p.kind || "")) || [, ""])[1]))}"></i>`).join("")}</span>`;
}

function stepLegend() {
  const el = document.createElement("div"); el.className = "steplegend"; el.dataset.k = "steplegend";
  el.innerHTML = STEP_KINDS.map(([k, label]) =>
    `<span><i class="sd ${k ? "k-" + k : "k-work"}"></i>${esc(label)}</span>`).join("");
  return el;
}

// The rail: workflows grouped by the business they belong to, tools last.
function drawFlowRail(list) {
  if (flowsList().length) list.append(stepLegend());
  const groups = new Map();
  for (const w of flowsList()) {
    const key = w.tool ? "~tools" : (w.project || "~any");
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(w);
  }
  const label = key => key === "~tools" ? "Tools" : key === "~any" ? "Any business"
    : ((state.businesses || []).find(b => b.name === key) || {}).label || key;
  for (const [key, ws] of groups) {
    const g = document.createElement("div");
    g.className = "group label"; g.textContent = label(key); g.dataset.k = "fgroup:" + key;
    list.append(g);
    for (const w of ws) {
      const el = document.createElement("button");
      el.className = "row" + (w.id === flowSel ? " on" : "");
      el.dataset.k = "flow:" + w.id;
      el.innerHTML = `${stepDots(w)}
        <span class="meta"><div class="nm">${esc(w.name || w.id)}${devBadge(w.tool)}</div>
        <div class="sub">${w.steps} step${w.steps === 1 ? "" : "s"}${w.gates ? ` · ${w.gates} wait${w.gates === 1 ? "s" : ""} for you` : ""}</div></span>`;
      el.onclick = () => { flowSel = w.id; flowEdit = null; flowWhy = ""; draw(); };
      list.append(el);
    }
  }
  if (!flowsList().length) list.innerHTML = `<div class="empty"><b>No workflows yet</b></div>`;
}

async function loadFlow(id) {
  const res = await query("workflow-get", id).catch(() => null);
  if (res && !res.error) { flowFull = res; flowFullFor = id + "@" + (state.build || "") + "@" + JSON.stringify((state.workflows || []).find(w => w.id === id) || {}); draw(); }
}

function blankFlow(project) {
  return {
    id: "", name: "", description: "", project: project || "",
    result: { requirement: "" },
    steps: [{ id: "first-step", do: "" }],
  };
}

// ------------------------------------------------------------------ page

function drawFlows() {
  const body = stage();
  $("headbtns").innerHTML = "";
  const list = flowsList();
  if (!flowSel && list.length && !flowEdit) flowSel = list[0].id;

  $("headbtns").append(button("New workflow", "", () => {
    flowEdit = { isNew: true, wf: blankFlow(((state.businesses || [])[0] || {}).name) };
    flowSel = ""; flowWhy = ""; draw();
  }));

  if (flowEdit) { $("title").textContent = flowEdit.isNew ? "A new workflow" : "Editing " + (flowEdit.wf.name || flowEdit.wf.id);
    $("sub").textContent = ""; drawFlowEditor(body); return; }

  const summary = list.find(w => w.id === flowSel);
  if (!summary) {
    $("title").textContent = "Workflows"; $("sub").textContent = "";
    body.innerHTML = `<div class="empty"><b>No workflow chosen</b>Pick one on the left, or make a new one.</div>`;
    return;
  }
  const key = flowSel + "@" + (state.build || "") + "@" + JSON.stringify(summary);
  if (!flowFull || flowFullFor !== key) {
    $("title").textContent = summary.name; $("sub").textContent = summary.summary || "";
    const wait = document.createElement("div"); wait.className = "capsub"; wait.textContent = "Reading…"; wait.dataset.k = "reading";
    body.append(wait);
    if (!drawFlows.loading || drawFlows.loading !== key) { drawFlows.loading = key; loadFlow(flowSel); }
    return;
  }
  const wf = flowFull.workflow;
  $("title").textContent = wf.name || wf.id;
  $("sub").textContent = wf.description || "";
  $("headbtns").prepend(button("Edit", "pri", () => {
    flowEdit = { isNew: false, wf: JSON.parse(JSON.stringify(wf)) }; flowWhy = ""; draw();
  }));
  $("headbtns").append(button("Duplicate", "quiet", () => {
    const copy = JSON.parse(JSON.stringify(wf));
    copy.id = wf.id + "-copy"; copy.name = (wf.name || wf.id) + " (copy)";
    flowEdit = { isNew: true, wf: copy }; flowWhy = ""; draw();
  }));
  $("headbtns").append(button("Remove", "danger", async () => {
    if (!confirm(`Remove “${wf.name || wf.id}”? The file is kept in the workflow history.`)) return;
    const { ok } = await act("workflow-delete", wf.id);
    if (ok) { flowSel = ""; flowFull = null; draw(); }
  }));

  // facts
  const facts = document.createElement("div"); facts.className = "card"; facts.dataset.k = "flowfacts";
  const biz = wf.project ? (((state.businesses || []).find(b => b.name === wf.project) || {}).label || wf.project) : "any business";
  const used = flowFull.used_by || [];
  facts.innerHTML = `<div class="kv"><span>for</span><span>${esc(biz)}${wf.tool ? " · a tool, not business work" : ""}</span></div>
    <div class="kv"><span>id</span><span class="mono">${esc(wf.id)}</span></div>
    <div class="kv"><span>done looks like</span><span>${esc((wf.result && wf.result.requirement) || "—")}</span></div>
    <div class="kv"><span>used by</span><span>${used.length ? used.map(esc).join("<br>") : "nothing yet"}</span></div>`;
  if (devMode()) facts.append(devRow("workflow", wf.id, !!wf.tool));
  body.append(facts);

  // the steps, drawn
  const flow = document.createElement("div"); flow.className = "wflow"; flow.dataset.k = "wflow";
  (wf.steps || []).forEach((st, i) => flow.append(stepNode(wf, st, i)));
  const end = document.createElement("div"); end.className = "wend"; end.textContent = "Done";
  flow.append(end);
  body.append(flow);
}

// One step as a box: what kind of stop it is, what it does, the skill it uses.
function stepNode(wf, st, i) {
  const node = document.createElement("div");
  const gate = st.approval === "required", asks = !!st.checkpoint, loop = !!st.loop, report = !!st.report;
  node.className = "wnode" + (gate ? " gate" : asks ? " asks" : loop ? " loop" : report ? " report" : "");
  node.dataset.k = "step:" + st.id;
  const tags = [];
  if (gate) tags.push(`<span class="wtag gate">waits for your approval</span>`);
  if (asks) tags.push(`<span class="wtag asks">asks you</span>`);
  if (loop) tags.push(`<span class="wtag loop">repeats until ${esc(st.loop.until || "done")} · up to ${st.loop.max_rounds || "∞"} rounds</span>`);
  if (report) tags.push(`<span class="wtag report">reports back</span>`);
  const text = st.do || st.report || st.decide || (loop ? `Shows ${st.loop.show}; revises “${humanise(st.loop.revise)}”` : "");
  node.innerHTML = `<div class="whead"><span class="wnum">${i + 1}</span><span class="wtitle">${esc(humanise(st.id))}</span>${tags.join("")}</div>
    <div class="wdo">${esc(text)}</div>`;
  const meta = document.createElement("div"); meta.className = "wmeta";
  if (st.skill) {
    const c = document.createElement("span"); c.className = "chip"; c.textContent = st.skill;
    meta.append(tipFor(c, st.skill));
  }
  if (st.ask) meta.append(Object.assign(document.createElement("span"), { className: "capsub", textContent: "Asks: " + st.ask }));
  if (st.on_changes) meta.append(Object.assign(document.createElement("span"), { className: "capsub", textContent: "“Changes first” goes back to " + humanise(st.on_changes) }));
  if (meta.children.length) node.append(meta);
  return node;
}

// ---------------------------------------------------------------- editor

function drawFlowEditor(body) {
  const e = flowEdit, wf = e.wf;
  const skills = (state.capabilities || []).filter(c => c.kind === "skill");

  if (flowWhy) body.append(Object.assign(document.createElement("div"), { className: "why", textContent: flowWhy, dataset: { k: "why" } }));

  const top = document.createElement("div"); top.className = "card"; top.dataset.k = "flowtop";
  top.append(wField("Name", "", 1, () => wf.name, v => { wf.name = v; if (e.isNew && !e.idTouched) wf.id = slugify(v); }, { required: true }));
  if (e.isNew) {
    top.append(wField("Id", "Used in files and by routines. Lower case, no spaces.", 1, () => wf.id,
      v => { wf.id = v; e.idTouched = true; }, { required: true }));
  }
  top.append(wField("What it is for", "One or two sentences.", 2, () => wf.description, v => { wf.description = v; }));
  const bl = document.createElement("label"); bl.className = "field"; bl.dataset.k = "field:business";
  bl.innerHTML = `<div class="setname">Belongs to</div>`;
  bl.append(select([["", "Any business"]].concat((state.businesses || []).map(b => [b.name, b.label || b.name])),
    wf.project || "", v => { wf.project = v; draw(); }));
  top.append(bl);
  wf.result = wf.result || {};
  top.append(wField("Done looks like", "What is true when a run has finished properly.", 2,
    () => wf.result.requirement, v => { wf.result.requirement = v; }, { required: true }));
  body.append(top);

  const flow = document.createElement("div"); flow.className = "wflow editing"; flow.dataset.k = "wflowedit";
  wf.steps.forEach((st, i) => {
    const node = document.createElement("div");
    const gate = st.approval === "required";
    node.className = "wnode" + (gate ? " gate" : st.checkpoint ? " asks" : "");
    node.dataset.k = "estep:" + i;

    const head = document.createElement("div"); head.className = "whead";
    head.innerHTML = `<span class="wnum">${i + 1}</span>`;
    const name = document.createElement("input"); name.className = "edit wname"; name.value = humanise(st.id);
    name.oninput = () => { st.id = slugify(name.value) || st.id; };
    head.append(name);
    node.append(head);

    const kind = st.report !== undefined && st.do === undefined ? "report" : "do";
    const kindSel = select([["do", "Does work"], ["report", "Reports back to you"]], kind, v => {
      if (v === "report") { st.report = st.report || st.do || ""; delete st.do; }
      else { st.do = st.do || st.report || ""; delete st.report; }
      draw();
    });
    const stopSel = select([["none", "Runs straight through"], ["approval", "Waits for your approval first"], ["ask", "Asks you a question"]],
      gate ? "approval" : st.checkpoint ? "ask" : "none", v => {
        delete st.approval; delete st.checkpoint;
        if (v === "approval") { st.approval = "required"; if (!st.on_changes && i > 0) st.on_changes = wf.steps[i - 1].id; }
        if (v === "ask") st.checkpoint = true;
        if (v !== "approval") delete st.on_changes;
        draw();
      });
    const row = document.createElement("div"); row.className = "wrow";
    row.append(kindSel, stopSel);
    const skillSel = select([["", "No particular skill"]].concat(skills.map(c => [c.id, c.name || c.id])), st.skill || "",
      v => { if (v) st.skill = v; else delete st.skill; draw(); });
    row.append(skillSel);
    node.append(row);

    const ta = document.createElement("textarea"); ta.className = "edit"; ta.rows = 3;
    ta.value = kind === "report" ? (st.report || "") : (st.do || "");
    ta.placeholder = kind === "report" ? "What it tells you when it gets here" : "What happens in this step";
    ta.oninput = () => { if (kind === "report") st.report = ta.value; else st.do = ta.value; };
    node.append(ta);

    if (st.checkpoint) {
      const ask = document.createElement("input"); ask.className = "edit"; ask.value = st.ask || "";
      ask.placeholder = "The question it asks you";
      ask.oninput = () => { st.ask = ask.value; };
      node.append(ask);
    }
    if (gate && i > 0) {
      const r = document.createElement("div"); r.className = "wrow";
      r.append(Object.assign(document.createElement("span"), { className: "capsub", textContent: "“Changes first” sends it back to" }));
      r.append(select(wf.steps.slice(0, i).map(p => [p.id, humanise(p.id)]), st.on_changes || wf.steps[i - 1].id,
        v => { st.on_changes = v; }));
      node.append(r);
    }
    if (st.loop) {
      node.append(Object.assign(document.createElement("div"), { className: "wiznote",
        textContent: `This step repeats until ${st.loop.until}, up to ${st.loop.max_rounds || "∞"} rounds. Its loop is kept as it is.` }));
    }

    const tools = document.createElement("div"); tools.className = "btns";
    if (i > 0) tools.append(button("↑", "quiet", () => { [wf.steps[i - 1], wf.steps[i]] = [wf.steps[i], wf.steps[i - 1]]; draw(); }));
    if (i < wf.steps.length - 1) tools.append(button("↓", "quiet", () => { [wf.steps[i + 1], wf.steps[i]] = [wf.steps[i], wf.steps[i + 1]]; draw(); }));
    tools.append(button("Add a step after", "quiet", () => {
      wf.steps.splice(i + 1, 0, { id: "new-step-" + (wf.steps.length + 1), do: "" }); draw();
    }));
    if (wf.steps.length > 1) tools.append(button("Remove", "danger", () => { wf.steps.splice(i, 1); draw(); }));
    node.append(tools);
    flow.append(node);
  });
  body.append(flow);

  const foot = document.createElement("div"); foot.className = "rfoot"; foot.dataset.k = "flowfoot";
  foot.append(button("Cancel", "quiet", () => { flowEdit = null; flowWhy = ""; draw(); }));
  foot.append(button(e.isNew ? "Create workflow" : "Save — the old version is kept", "pri", async () => {
    // The order on screen is the order it runs: chain each step to the next,
    // except where a step loops, which keeps its own exit.
    wf.steps.forEach((st, i) => {
      if (st.loop) return;
      if (i < wf.steps.length - 1) st.next = wf.steps[i + 1].id; else delete st.next;
    });
    const { ok, why } = await act("workflow-save", "", JSON.stringify(wf));
    if (!ok) { flowWhy = why; draw(); return; }
    flowSel = slugify(wf.id); flowEdit = null; flowWhy = ""; flowFull = null; draw();
  }));
  body.append(foot);
}
