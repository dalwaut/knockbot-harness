// Skills and connections: what an agent could be granted, and managing each one.
//
// A key used to be settable only while setting an agent up. This page is where
// a capability lives afterwards: what it is, how it is reached, its key (saved or
// not, changed in its own box and never shown), a test, who holds it, and the
// rule for using it.

let capSel = "", capEdit = null, capWhy = "", capTest = {};

function capsSorted() {
  return (state.capabilities || []).slice().sort((a, b) =>
    a.kind.localeCompare(b.kind) || (a.name || a.id).localeCompare(b.name || b.id));
}

// What the two kinds are, said once at the top of the rail. Everybody meets
// this page wondering which is which.
function capKindsNote() {
  const el = document.createElement("div"); el.className = "capkinds"; el.dataset.k = "capkinds";
  el.innerHTML = `<span><i class="capglyph skill">◆</i> <b>Skills</b> — know-how. Reaches nothing on its own.</span>
    <span><i class="capglyph connection">⇄</i> <b>Connections</b> — access to something real.</span>`;
  return el;
}

function drawCapRail(list) {
  list.append(capKindsNote());
  for (const [kind, label] of [["skill", "Skills"], ["connection", "Connections"]]) {
    const items = capsSorted().filter(c => c.kind === kind);
    const g = document.createElement("div");
    g.className = "group label"; g.textContent = label + (items.length ? ` (${items.length})` : "");
    g.dataset.k = "cgroup:" + kind;
    list.append(g);
    for (const c of items) {
      const el = document.createElement("button");
      el.className = "row" + (c.id === capSel ? " on" : "") + (c.enabled ? "" : " dim");
      el.dataset.k = "cap:" + c.id;
      const warn = c.kind === "connection" && c.needs_key && !c.has_key;
      const bits = [c.held_by.length ? `held by ${c.held_by.length}` : "not granted"];
      if (c.built_in) bits.push("built in");
      if (c.approval === "required") bits.push("asks first");
      if (c.approval === "never") bits.push("person only");
      el.innerHTML = `<span class="capglyph ${kind}">${kind === "skill" ? "◆" : "⇄"}</span>
        <span class="meta"><div class="nm">${esc(c.name || c.id)}${devBadge(c.dev)}</div>
        <div class="sub">${esc(bits.join(" · "))}${warn ? ` <i class="capflag warn">needs a key</i>` : ""}${
          c.enabled ? "" : ` <i class="capflag off">off</i>`}</div></span>`;
      tipFor(el, c.id);
      el.onclick = () => { capSel = c.id; capEdit = null; capWhy = ""; draw(); };
      list.append(el);
    }
    if (!items.length) list.append(Object.assign(document.createElement("div"), { className: "capsub railnote", textContent: "None yet." }));
  }
}

const HOW_LABEL = { folder: "A folder", http: "A server address", command: "A program", manual: "A person does it", note: "Nothing yet" };

function drawCaps() {
  const body = stage();
  $("headbtns").innerHTML = "";
  $("headbtns").append(button("New skill", "", () => { capEdit = { isNew: true, c: { kind: "skill", name: "", summary: "", projects: [], approval: "none" } }; capSel = ""; capWhy = ""; draw(); }));
  $("headbtns").append(button("New connection", "", () => { capEdit = { isNew: true, c: { kind: "connection", name: "", summary: "", projects: [], approval: "required", how: "folder", where: "", wants_key: false } }; capSel = ""; capWhy = ""; draw(); }));

  if (capEdit) { drawCapEditor(body); return; }

  const list = capsSorted();
  if (!capSel && list.length) capSel = list[0].id;
  const c = list.find(x => x.id === capSel);
  if (!c) {
    $("title").textContent = "What agents can do"; $("sub").textContent = "Skills are know-how · Connections are access";
    body.innerHTML = `<div class="empty"><b>Nothing here yet</b>Add a skill or a connection — or let the agent setup wizard suggest them.</div>`;
    return;
  }
  $("title").textContent = c.name || c.id;
  $("sub").textContent = c.kind === "skill" ? "A skill — know-how an agent can be granted"
    : "A connection — access an agent can be granted";
  $("headbtns").prepend(button("Edit", "pri", () => {
    capEdit = { isNew: false, c: { ...c, wants_key: c.needs_key } }; capWhy = ""; draw();
  }));

  // What it is, before anything about managing it: the name, what it knows how
  // to do, and whether it is on. It used to open on a switch and a table of
  // ids - the page told you how to administer a thing it never named.
  const scope = c.projects.length ? c.projects.map(p => ((state.businesses || []).find(b => b.name === p) || {}).label || p).join(", ") : "any business";
  const top = document.createElement("div"); top.className = "card capidentity"; top.dataset.k = "captop";
  const warnKey = c.kind === "connection" && c.needs_key && !c.has_key;
  top.innerHTML = `<div class="caphead">
      <span class="capmark ${esc(c.kind)}">${c.kind === "skill" ? "◆" : "⇄"}</span>
      <span class="capnames">
        <span class="capname">${esc(c.name || c.id)}${devBadge(c.dev)}</span>
        <span class="capbadges">
          <i class="capflag ${esc(c.kind)}">${c.kind === "skill" ? "skill" : "connection"}</i>
          ${c.built_in ? `<i class="capflag built">built in</i>` : ""}
          ${c.enabled ? "" : `<i class="capflag off">off</i>`}
          ${warnKey ? `<i class="capflag warn">needs a key</i>` : ""}
        </span>
      </span>
    </div>
    <div class="capwhat">
      <div class="label">${c.kind === "skill" ? "What it knows how to do" : "What it gives access to"}</div>
      <div class="capwhattext${c.summary ? "" : " empty"}">${c.summary
        ? esc(c.summary)
        : "Nothing written down yet. Press Edit and say what it is for — it is what an agent is told when it is granted this."}</div>
    </div>`;
  const swWrap = document.createElement("div"); swWrap.className = "capswitch";
  const sw = document.createElement("button"); sw.className = "switch" + (c.enabled ? " on" : "");
  sw.onclick = () => act("cap-toggle", c.id);
  swWrap.append(sw, Object.assign(document.createElement("div"), {
    className: "capsub",
    textContent: c.enabled ? "On — agents granted it may use it." : "Off for everyone — nobody may use it, whatever they are granted.",
  }));
  top.querySelector(".caphead").append(swWrap);
  top.insertAdjacentHTML("beforeend", `<div class="capfacts">
    <span><b>id</b> <span class="mono">${esc(c.id)}</span></span>
    <span><b>may be used in</b> ${esc(scope)}</span>
    <span><b>held by</b> ${c.held_by.length ? c.held_by.length + " agent" + (c.held_by.length === 1 ? "" : "s") : "nobody yet"}</span>
  </div>`);
  if (devMode()) top.append(devRow("capability", c.id, !!c.dev));
  body.append(top);

  // how it is reached, and a test
  if (c.kind === "connection") {
    const reach = document.createElement("div"); reach.className = "card"; reach.style.marginTop = "10px"; reach.dataset.k = "capreach";
    reach.innerHTML = `<div class="label">How it's reached</div>
      <div class="kv"><span>by</span><span>${esc(HOW_LABEL[c.how] || c.how)}</span></div>
      ${c.where ? `<div class="kv"><span>where</span><span class="mono">${esc(c.where)}</span></div>` : ""}`;
    const t = capTest[c.id];
    const tb = document.createElement("div"); tb.className = "btns";
    tb.append(button("Test it", "", async () => {
      capTest[c.id] = { busy: true }; draw();
      const r = await query("cap-test", c.id).catch(e => ({ ok: false, lines: [e.message] }));
      capTest[c.id] = r; draw();
    }));
    reach.append(tb);
    if (t) {
      const res = document.createElement("div"); res.dataset.k = "captest";
      res.className = "testresult " + (t.busy ? "" : t.ok ? "good" : "bad");
      res.innerHTML = t.busy ? "Testing…" : (t.error ? [t.error] : t.lines || []).map(x => `<div>${esc(x)}</div>`).join("");
      reach.append(res);
    }
    body.append(reach);

    // the key
    if (c.needs_key || c.how === "http" || c.how === "command") {
      const key = document.createElement("div"); key.className = "card"; key.style.marginTop = "10px"; key.dataset.k = "capkey";
      key.innerHTML = `<div class="label">Key</div>
        <div class="capsub">${c.has_key ? "Saved. It is kept in a file only you can read, and it is never shown again." : "Not saved yet — this connection cannot get in until it is."}</div>`;
      const kr = document.createElement("div"); kr.className = "secretrow";
      const inp = document.createElement("input"); inp.type = "password"; inp.className = "edit"; inp.autocomplete = "off";
      inp.placeholder = c.has_key ? "Paste a new key to replace it" : "Paste the key";
      kr.append(inp, button(c.has_key ? "Replace key" : "Save key", c.has_key ? "" : "pri", async () => {
        const v = inp.value.trim();
        if (!v) { toast("Paste the key first."); return; }
        const { ok } = await act("cap-secret", c.id, v);
        inp.value = "";   // gone from the page the moment it is saved
        if (ok) { toast("Key saved."); capTest[c.id] = null; }
      }));
      key.append(kr);
      key.append(Object.assign(document.createElement("div"), { className: "capsub", style: "margin-top:6px",
        textContent: "Keys can only be typed here, on this machine — never in a chat or through Telegram." }));
      body.append(key);
    }
  }

  // the rule for using it
  const rule = document.createElement("div"); rule.className = "card"; rule.style.marginTop = "10px"; rule.dataset.k = "caprule";
  rule.innerHTML = `<div class="label">Before an agent uses it</div>`;
  const rb = document.createElement("div"); rb.className = "btns";
  for (const [v, label] of [["none", "Just do it"], ["required", "Ask me first"], ["never", "Never — a person does it"]]) {
    rb.append(button(label, c.approval === v ? "on" : "quiet", () => act("approval", c.id, v)));
  }
  rule.append(rb);
  body.append(rule);

  // who holds it
  const who = document.createElement("div"); who.className = "card"; who.style.marginTop = "10px"; who.dataset.k = "capwho";
  who.innerHTML = `<div class="label">Held by</div>`;
  const everyone = agents();
  if (!c.held_by.length) who.append(Object.assign(document.createElement("div"), { className: "capsub", textContent: "No agent holds it yet." }));
  for (const id of c.held_by) {
    const ag = everyone.find(x => x.id === id);
    const r = document.createElement("div"); r.className = "heldrow"; r.dataset.k = "held:" + id;
    r.innerHTML = `${ag ? icon(ag.id, 22, look(ag), moodOf(ag)) : ""}<span class="heldname">${esc(ag ? ag.name : id)}</span><span class="capsub">${esc(ag ? ag.biz : "")}</span>`;
    r.append(button("Take it away", "quiet", () => act("revoke", id, c.id)));
    who.append(r);
  }
  const eligible = everyone.filter(ag => !c.held_by.includes(ag.id) && (!c.projects.length || c.projects.includes(ag.project)));
  if (eligible.length) {
    const g = document.createElement("div"); g.className = "wrow";
    let pick = eligible[0].id;
    g.append(select(eligible.map(ag => [ag.id, ag.name + " · " + ag.biz]), pick, v => { pick = v; }));
    g.append(button("Grant", "", () => act("grant", pick, c.id)));
    who.append(g);
  }
  body.append(who);

  // A built-in is part of KnockBot, so there is nothing to remove - the switch
  // at the top is what turns it off, and that is what somebody wants anyway.
  if (c.built_in) {
    const note = document.createElement("div"); note.className = "capsub"; note.dataset.k = "capbuiltin";
    note.style.marginTop = "14px";
    note.textContent = "This one comes with KnockBot. There is no key and nothing to set up, " +
      "and it cannot be removed — turn it off above and no agent can use it.";
    body.append(note);
    return;
  }

  const danger = document.createElement("div"); danger.className = "btns"; danger.dataset.k = "capdanger";
  danger.style.marginTop = "14px";
  danger.append(button("Remove it", "danger", async () => {
    if (c.held_by.length) { toast("Take it away from the agents that hold it first."); return; }
    if (!confirm(`Remove “${c.name || c.id}”? A saved key file is left where it is.`)) return;
    const { ok } = await act("cap-delete", c.id);
    if (ok) { capSel = ""; draw(); }
  }));
  body.append(danger);
}

function drawCapEditor(body) {
  const e = capEdit, c = e.c;
  $("title").textContent = e.isNew ? (c.kind === "skill" ? "A new skill" : "A new connection") : "Editing " + (c.name || c.id);
  $("sub").textContent = "";
  if (capWhy) body.append(Object.assign(document.createElement("div"), { className: "why", textContent: capWhy, dataset: { k: "why" } }));

  const card = document.createElement("div"); card.className = "card"; card.dataset.k = "capedit";
  card.append(wField("Name", "", 1, () => c.name, v => { c.name = v; }, { required: true }));
  card.append(wField(c.kind === "skill" ? "What it knows how to do" : "What it gives access to", "", 2,
    () => c.summary, v => { c.summary = v; }, { required: true }));

  if (c.kind === "connection") {
    const hl = document.createElement("label"); hl.className = "field"; hl.dataset.k = "field:how";
    hl.innerHTML = `<div class="setname">How it's reached</div>`;
    hl.append(select([["folder", "A folder — here or on another machine"], ["http", "A server address"],
      ["command", "A program that runs its server"], ["manual", "A person does it, always"]], c.how || "folder",
      v => { c.how = v; draw(); }));
    card.append(hl);
    const label = { folder: "The folder", http: "The server's address", command: "The command" }[c.how];
    if (label) {
      card.append(wField(label, c.how === "folder" ? "/path, ~/path, or user@host:/path" : "", 1,
        () => c.where, v => { c.where = v; }, { required: true }));
      if (c.how === "folder") {
        const b = document.createElement("div"); b.className = "btns"; b.dataset.k = "browse";
        b.append(button("Browse…", "quiet", () => openBrowser(c.where || "", v => { c.where = v; draw(); })));
        card.append(b);
      }
      if (c.how !== "folder") {
        const kl = document.createElement("label"); kl.className = "field"; kl.dataset.k = "field:key";
        kl.innerHTML = `<div class="setname">Does it need a key?</div>`;
        kl.append(select([["no", "No"], ["yes", "Yes — I'll paste it on the next page"]], c.wants_key ? "yes" : "no",
          v => { c.wants_key = v === "yes"; }));
        card.append(kl);
      }
    }
  }

  const bizs = state.businesses || [];
  const scope = document.createElement("div"); scope.className = "field"; scope.dataset.k = "field:scope";
  scope.innerHTML = `<div class="setname">May be used in</div>`;
  const sb = document.createElement("div"); sb.className = "btns";
  sb.append(button("Any business", c.projects.length ? "quiet" : "on", () => { c.projects = []; draw(); }));
  for (const b of bizs) {
    const on = c.projects.includes(b.name);
    sb.append(button(b.label || b.name, on ? "on" : "quiet", () => {
      c.projects = on ? c.projects.filter(p => p !== b.name) : [...c.projects, b.name]; draw();
    }));
  }
  scope.append(sb);
  card.append(scope);

  if (e.isNew) {
    const al = document.createElement("div"); al.className = "field"; al.dataset.k = "field:approval";
    al.innerHTML = `<div class="setname">Before an agent uses it</div>`;
    const ab = document.createElement("div"); ab.className = "btns";
    for (const [v, label] of [["none", "Just do it"], ["required", "Ask me first"], ["never", "Never — a person does it"]]) {
      ab.append(button(label, c.approval === v ? "on" : "quiet", () => { c.approval = v; draw(); }));
    }
    al.append(ab); card.append(al);
  }
  body.append(card);

  const foot = document.createElement("div"); foot.className = "rfoot"; foot.dataset.k = "capfoot";
  foot.append(button("Cancel", "quiet", () => { capEdit = null; capWhy = ""; draw(); }));
  foot.append(button(e.isNew ? "Create it" : "Save", "pri", async () => {
    const { ok, why } = await act("cap-save", "", JSON.stringify({ ...c, new: e.isNew }));
    if (!ok) { capWhy = why; draw(); return; }
    capSel = slugify(c.id || c.name); capEdit = null; capWhy = ""; draw();
  }));
  body.append(foot);
}
