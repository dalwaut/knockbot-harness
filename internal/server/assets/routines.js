// Routines: when an agent wakes by itself, and what it checks first.
//
// GrokBot keeps routines beside the conversation; here they are a tab on the
// agent's page and a button at the top of its chat. Each one says when it runs
// in the words it was understood as, what it checks before spending anything,
// and what that check said last time - because a routine that has quietly
// skipped for a week should say so, and why.

const CHECK_KINDS = [
  ["always", "Always"],
  ["not-empty", "Something is in a folder"],
  ["changed", "Something changed"],
  ["contains", "A file contains…"],
  ["new-lines", "A file gains lines"],
  ["command", "A command says so"],
];

function checkInWords(c) {
  if (!c || !c.kind) return "Starts every time — no check.";
  if (c.say) return "Starts " + c.say.replace(/^when\b/i, "when") + ".";
  const at = c.place || "?";
  switch (c.kind) {
    case "not-empty": return `Starts when there is ${c.folders ? "a folder" : "anything"} in ${at}.`;
    case "changed": return `Starts when something in ${at} has changed since last time.`;
    case "contains": return `Starts when ${c.include || "a file"} in ${at} ${c.invert ? "does not contain" : "contains"} “${c.match}”.`;
    case "new-lines": return `Starts when ${at} gains new lines.`;
    case "command": return `Starts when \`${c.command}\` succeeds in ${at}.`;
  }
  return "";
}

// When, said short: "Tue & Thu · 17:00", "1st Fri · 08:00", "Every 2 hours".
function whenShort(rt) {
  const u = rt.understood || rt.schedule || "";
  return u
    .replace(/^every day at /i, "Daily · ")
    .replace(/^weekdays at /i, "Weekdays · ")
    .replace(/^the (\w+) (\w{3})\w* of every month at /i, (_, n, d) => `${n} ${d} monthly · `)
    .replace(/^the (\d+\w\w) of every month at /i, (_, n) => `${n} monthly · `)
    .replace(/Monday/g, "Mon").replace(/Tuesday/g, "Tue").replace(/Wednesday/g, "Wed")
    .replace(/Thursday/g, "Thu").replace(/Friday/g, "Fri").replace(/Saturday/g, "Sat").replace(/Sunday/g, "Sun")
    .replace(/, (?=\w{3} at)/g, " & ").replace(/ at /, " · ")
    .replace(/^every/, "Every");
}

// "in 3 h", "tomorrow 08:00", "Fri 2 Oct"
function nextShort(iso) {
  if (!iso) return "";
  const d = new Date(iso.replace(" ", "T"));
  if (isNaN(d)) return "";
  const mins = Math.round((d - Date.now()) / 60000);
  if (mins < 1) return "any moment";
  if (mins < 60) return `in ${mins} min`;
  if (mins < 60 * 12) return `in ${Math.round(mins / 60)} h`;
  const t = d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
  const tomorrow = new Date(); tomorrow.setDate(tomorrow.getDate() + 1);
  if (d.toDateString() === tomorrow.toDateString()) return "tomorrow " + t;
  return d.toLocaleDateString(undefined, { weekday: "short", day: "numeric", month: "short" }) + " " + t;
}

// A routine at a glance: its switch, its name, when, and one line each for what
// it does and what it waits for. The detail that used to be a table of labels -
// last looked, runs, skips - is a quiet line at the foot.
function routineCard(a, rt, opts = {}) {
  const card = document.createElement("div");
  card.className = "rcard" + (rt.enabled ? "" : " off");
  card.dataset.k = "routine:" + rt.id;

  const top = document.createElement("div"); top.className = "rtop";
  const sw = document.createElement("button");
  sw.className = "switch" + (rt.enabled ? " on" : "");
  sw.title = rt.enabled ? "On — click to pause" : "Paused — click to turn on";
  sw.onclick = e => { e.stopPropagation(); act("routine-toggle", rt.id, rt.enabled ? "off" : "on"); };
  const name = document.createElement("div"); name.className = "rname";
  name.innerHTML = `<div class="rtitle">${esc(rt.title)}${devBadge(rt.dev)}</div>
    <div class="rwhen"><span class="rchip">${esc(whenShort(rt))}</span>${
      rt.enabled ? `<span class="rnext">next ${esc(nextShort(rt.next_run))}</span>` : `<span class="rnext">paused</span>`}</div>`;
  top.append(sw, name);
  card.append(top);

  const rows = document.createElement("div"); rows.className = "rrows";
  const flow = rt.workflow ? ((state.workflows || []).find(w => w.id === rt.workflow) || {}).name || rt.workflow : "";
  const does = rt.command ? "Runs “" + esc(rt.command) + "”" + (rt.place ? " at " + esc(rt.place) : "")
    : flow ? "Follows “" + esc(flow) + "”"
    : esc((rt.details || "").split("\n")[0].slice(0, 120));
  rows.innerHTML = `
    <div class="rrow"><span class="rk">Does</span><span class="rv">${does}</span></div>
    <div class="rrow"><span class="rk">Only when</span><span class="rv">${rt.check ? esc(checkInWords(rt.check).replace(/^Starts /, "").replace(/\.$/, "")) : "no check — runs every time"}</span></div>`;
  card.append(rows);

  const foot = document.createElement("div"); foot.className = "rfootline";
  const bits = [`${rt.runs} run${rt.runs === 1 ? "" : "s"}`];
  if (rt.skipped) bits.push(`${rt.skipped} skipped`);
  if (rt.last_check) bits.push(`last looked ${when(rt.last_check)}: ${rt.last_verdict || ""}`);
  foot.innerHTML = `<span class="capsub">${esc(bits.join(" · "))}</span>`;
  const acts = document.createElement("div"); acts.className = "racts";
  if (devMode()) acts.append(button(rt.dev ? "Not test" : "Mark test", "quiet",
    () => act("dev-mark", "", JSON.stringify({ kind: "routine", id: rt.id, on: !rt.dev }))));
  acts.append(button("Run now", "quiet", () => act("routine-run", rt.id)));
  acts.append(button("Edit", "quiet", () => { opts.onEdit && opts.onEdit(); openRoutineEditor(a, rt); }));
  acts.append(button("Remove", "danger", () => {
    if (confirm(`Remove “${rt.title}”? Jobs it already started are kept.`)) { opts.onEdit && opts.onEdit(); act("routine-delete", rt.id); }
  }));
  foot.append(acts);
  card.append(foot);
  return card;
}

function drawRoutines(a, body) {
  const list = a.routines || [];
  const head = document.createElement("div"); head.className = "btns"; head.dataset.k = "routinehead";
  head.append(button("New routine", "pri", () => openRoutineEditor(a, null)));
  body.append(head);
  if (!list.length) {
    const e = document.createElement("div"); e.className = "empty"; e.dataset.k = "noroutines";
    e.innerHTML = `<b>${esc(a.name)} only works when asked</b>A routine wakes it on a schedule — and can check first whether there is anything to do, so it never spends a step finding out there isn't.`;
    body.append(e);
    return;
  }
  const grid = document.createElement("div"); grid.className = "rgrid"; grid.dataset.k = "rgrid";
  for (const rt of list) grid.append(routineCard(a, rt));
  body.append(grid);
}

// The routines drop-down at the top of a chat: the list, each with its state,
// a click for the detail, and New routine at the foot.
function routinesPopup(a) {
  const pop = document.createElement("div");
  pop.className = "pop" + arriving(".pop"); pop.dataset.k = "routinespop";
  pop.innerHTML = `<div class="label">${esc(a.name)}'s routines</div>`;
  const list = a.routines || [];
  if (!list.length) {
    const e = document.createElement("div"); e.className = "popempty";
    e.textContent = "None yet. A routine wakes it on a schedule.";
    pop.append(e);
  }
  for (const rt of list) {
    const row = document.createElement("button");
    row.className = "popjob"; row.dataset.k = "poprt:" + rt.id;
    row.innerHTML = `<span class="dot ${rt.enabled ? "d-done" : "d-waiting"}"></span>
      <span class="histmain">
        <span class="histtitle">${esc(rt.title)}${devBadge(rt.dev)}</span>
        <span class="capsub">${esc(whenShort(rt))}${rt.enabled ? " · next " + esc(nextShort(rt.next_run)) : " · off"}</span>
      </span>`;
    row.onclick = () => { routinesOpen = false; draw(); openRoutineDetails(a, rt.id); };
    pop.append(row);
  }
  const foot = document.createElement("div"); foot.className = "popfoot";
  foot.append(button("New routine", "pri", () => { routinesOpen = false; draw(); openRoutineEditor(a, null); }));
  pop.append(foot);
  return pop;
}

// One routine, in a popup. It follows the live state, so pausing it from here
// shows paused here.
function openRoutineDetails(a, id) {
  const { body, close } = popup("Routine");
  body.parentElement.classList.add("routine");
  const paint = () => {
    const agent = agents().find(x => x.id === a.id) || a;
    const rt = (agent.routines || []).find(r => r.id === id);
    if (!rt) { close(); return; }
    const staged = document.createElement("div");
    staged.append(routineCard(agent, rt, { onEdit: close }));
    patch(body, staged);
  };
  paint();
  // Redraw with the app, for as long as the popup is open.
  const wrap = body.closest(".modalwrap");
  const timer = setInterval(() => { if (!document.body.contains(wrap)) clearInterval(timer); else paint(); }, 1000);
}

// ------------------------------------------------------------- editor
//
// One card, three questions - what, when, only when - with the sentence it all
// adds up to at the top, so what you are about to create is readable before you
// create it. "Describe it" lets the helper fill the same card from one sentence,
// using only what the agent already has; you review exactly what you would have
// filled in yourself.

const PRESETS = [
  ["every hour", "Every hour"],
  ["every day at 08:00", "Every day at 08:00"],
  ["weekdays at 08:00", "Weekdays at 08:00"],
  ["every Monday at 08:00", "Mondays at 08:00"],
];
const DAYS = [["Monday", "Mon"], ["Tuesday", "Tue"], ["Wednesday", "Wed"], ["Thursday", "Thu"],
  ["Friday", "Fri"], ["Saturday", "Sat"], ["Sunday", "Sun"]];

// The custom schedule is built as the same plain words a person would type, so
// there is one parser and one meaning, whichever way it was entered.
function customText(c) {
  const times = (c.times || []).filter(Boolean);
  const at = times.length ? " at " + times.join(" and ") : "";
  switch (c.repeat) {
    case "daily": return "every day" + at;
    case "days": return (c.days.length ? c.days.join(" and ") : "Monday") + at;
    case "nth": return `the ${c.nth} ${c.weekday} of the month` + at;
    case "date": return `on the ${c.date}${ordinalSuffix(c.date)} of every month` + at;
    case "hours": return `every ${c.every || 1} hours`;
    case "minutes": return `every ${c.every || 30} minutes`;
  }
  return "";
}
function ordinalSuffix(n) {
  n = +n;
  if (n % 100 >= 11 && n % 100 <= 13) return "th";
  return ({ 1: "st", 2: "nd", 3: "rd" })[n % 10] || "th";
}

function select(options, value, onChange) {
  const el = document.createElement("select"); el.className = "edit sel";
  for (const [v, label] of options) {
    const o = document.createElement("option"); o.value = v; o.textContent = label;
    if (String(v) === String(value)) { o.selected = true; o.setAttribute("selected", ""); }
    el.append(o);
  }
  el.onchange = () => onChange(el.value);
  return el;
}

function openRoutineEditor(a, existing) {
  let { body, close } = popup(existing ? "Change a routine" : "New routine for " + a.name);
  body.parentElement.classList.add("routine");
  const flows = (state.workflows || []).filter(w => !w.tool && (!w.project || w.project === (a.project || a.biz)));
  const presetValues = PRESETS.map(p => p[0]);
  const r = {
    title: existing?.title || "",
    details: existing?.details || "",
    schedule: existing?.schedule || "",
    workflow: existing?.workflow || "",
    // A command routine's work IS the command, so its brief is normally
    // empty. Without these two fields the browser could render a command
    // routine and neither create nor edit one.
    command: existing?.command || "",
    place: existing?.place || "",
    check: existing?.check ? { ...existing.check } : { kind: "always" },
  };
  const ui = {
    mode: existing ? "manual" : "describe",
    request: "", drafting: false, summary: "", question: "", warnings: [],
    custom: !!(existing && !presetValues.includes(existing.schedule)),
    c: { repeat: "days", days: ["Tuesday", "Thursday"], nth: "1st", weekday: "Friday", date: 1,
      every: 2, times: ["17:00"] },
    helperOpen: false, when: "", helperQuestion: "",
    // What it does each time: a brief, a command, or a workflow by id. A
    // routine has a workflow or a command, never both.
    does: existing?.command ? "__command" : (existing?.workflow || "__brief"),
  };

  const sentence = () => {
    const whenText = heardText || r.schedule || "at some point";
    const what = r.command ? r.command
      : r.workflow ? ((flows.find(w => w.id === r.workflow) || {}).name || r.workflow)
      : (r.title || "does its job");
    const only = r.check.kind && r.check.kind !== "always" ? ", " + checkInWords(r.check).replace(/^Starts /, "only ").replace(/\.$/, "") : "";
    return `${a.name} runs “${r.title || what}” ${whenText}${only}.`;
  };
  let heardText = "";
  const liveBody = body;
  const live = () => liveBody;

  const paint = () => {
    // Built off to the side and patched in, so a click changes the part that
    // changed. Rebuilding the whole popup on every press made it jump.
    const live = body;
    body = document.createElement("div");
    try { paintInto(); } finally { patch(live, body); body = live; }
  };
  const paintInto = () => {

    // mode
    const seg = document.createElement("div"); seg.className = "seg"; seg.dataset.k = "seg";
    seg.append(button("✦ Describe it", ui.mode === "describe" ? "on" : "quiet", () => { ui.mode = "describe"; paint(); }));
    seg.append(button("Set it up myself", ui.mode === "manual" ? "on" : "quiet", () => { ui.mode = "manual"; paint(); }));
    if (!existing) body.append(seg);

    if (ui.mode === "describe") {
      const box = document.createElement("div"); box.className = "describe"; box.dataset.k = "describe";
      box.innerHTML = `<div class="setname">What should ${esc(a.name)} do, and when?</div>
        <div class="capsub">One or two sentences. I'll build it from what ${esc(a.name)} already has — its job, its workflows, and the places it can reach — and you'll check it before anything is created.</div>`;
      const ta = document.createElement("textarea"); ta.className = "edit"; ta.rows = 3;
      ta.placeholder = "Every weekday at 8am, work through new suggestions — but only if one hasn't been dealt with yet.";
      ta.value = ui.request; ta.oninput = () => { ui.request = ta.value; };
      box.append(ta);
      const go = document.createElement("div"); go.className = "btns";
      const draftBtn = button(ui.drafting ? "Drafting…" : "Draft it", "pri", async () => {
        if (!ui.request.trim()) { toast("Say what it should do first."); return; }
        ui.drafting = true; paint();
        const res = await query("routine-draft", a.id, ui.request).catch(e => ({ error: e.message }));
        ui.drafting = false;
        if (res.error) { toast(res.error); paint(); return; }
        r.title = res.title || ""; r.details = res.details || ""; r.workflow = res.workflow || "";
        r.schedule = res.schedule || ""; r.check = res.check || { kind: "always" };
        ui.does = r.workflow || "__brief";
        ui.summary = res.summary || ""; ui.question = res.question || ""; ui.warnings = res.warnings || [];
        ui.custom = !presetValues.includes(r.schedule);
        ui.mode = "manual";
        paint();
      });
      draftBtn.disabled = ui.drafting;
      go.append(draftBtn);
      box.append(go);
      if (ui.drafting) {
        const sk = document.createElement("div"); sk.className = "skeleton";
        sk.innerHTML = "<i></i><i></i><i></i>";
        box.append(sk);
      }
      body.append(box);
      return;
    }

    // what it adds up to
    const sum = document.createElement("div"); sum.className = "rsummary"; sum.dataset.k = "summary";
    sum.innerHTML = `<div class="label">What you're creating</div><div class="rsentence">${esc(ui.summary || sentence())}</div>`;
    body.append(sum);
    if (ui.question || ui.warnings.length) {
      const note = document.createElement("div"); note.className = ui.warnings.length ? "wizstale" : "wizneed";
      note.innerHTML = [...ui.warnings, ui.question].filter(Boolean).map(x => `<div class="capsub">${esc(x)}</div>`).join("");
      body.append(note);
    }

    // WHAT
    const what = document.createElement("div"); what.className = "rsec"; what.dataset.k = "what";
    what.innerHTML = `<div class="rsechead">What</div>`;
    what.append(wField("Name", "", 1, () => r.title, v => { r.title = v; }, { required: true }));
    const follow = document.createElement("label"); follow.className = "field";
    follow.innerHTML = `<div class="setname">Each time it runs</div>`;
    // The two sentinels are prefixed so a workflow whose id happened to be
    // "command" could not be mistaken for one.
    follow.append(select([["__brief", "Work from a brief"], ["__command", "Run a command"]]
      .concat(flows.map(w => [w.id, "Follow “" + (w.name || w.id) + "”"])),
      ui.does, v => {
        ui.does = v;
        r.workflow = (v === "__brief" || v === "__command") ? "" : v;
        if (v !== "__command") { r.command = ""; r.place = ""; }
        paint();
      }));
    what.append(follow);
    if (ui.does === "__brief") {
      what.append(wField("The brief", "What to do, what done looks like, what to leave alone.", 4,
        () => r.details, v => { r.details = v; }, { required: true }));
    } else if (ui.does === "__command") {
      // Run as typed, and whatever it prints on stdout is the message, byte
      // for byte. No model reads it, rewrites it or summarises it.
      what.append(wField("The command", "Run exactly as typed. What it prints is sent as the message, unchanged.", 2,
        () => r.command, v => { r.command = v; }, { required: true,
          placeholder: "vela-scout daily" }));
      what.append(wField("Where to run it", "A folder on this machine, or user@host:/folder for another one. Leave empty to run where the service runs.", 1,
        () => r.place, v => { r.place = v; }, { placeholder: "ops@homeserver:/home/ops/vela-scout" }));
    }
    body.append(what);

    // WHEN
    const whenSec = document.createElement("div"); whenSec.className = "rsec"; whenSec.dataset.k = "when";
    whenSec.innerHTML = `<div class="rsechead">When</div>`;
    const presets = document.createElement("div"); presets.className = "presets"; presets.dataset.k = "presets";
    for (const [v, label] of PRESETS) {
      presets.append(button(label, !ui.custom && r.schedule === v ? "on" : "quiet", () => {
        ui.custom = false; r.schedule = v; paint();
      }));
    }
    presets.append(button("Custom…", ui.custom ? "on" : "quiet", () => {
      ui.custom = true; r.schedule = customText(ui.c); paint();
    }));
    whenSec.append(presets);

    if (ui.custom) {
      const c = ui.c;
      const pick = document.createElement("div"); pick.className = "custom"; pick.dataset.k = "custom";
      const rebuild = () => { r.schedule = customText(c); paint(); };
      const row1 = document.createElement("div"); row1.className = "crow";
      row1.append(Object.assign(document.createElement("span"), { className: "clabel", textContent: "Repeat" }));
      row1.append(select([["daily", "Every day"], ["days", "On certain days"], ["nth", "Monthly, on a weekday"],
        ["date", "Monthly, on a date"], ["hours", "Every few hours"], ["minutes", "Every few minutes"]],
        c.repeat, v => { c.repeat = v; rebuild(); }));
      pick.append(row1);

      if (c.repeat === "days") {
        const row = document.createElement("div"); row.className = "crow";
        row.append(Object.assign(document.createElement("span"), { className: "clabel", textContent: "On" }));
        const chips = document.createElement("div"); chips.className = "daychips";
        for (const [full, short] of DAYS) {
          const on = c.days.includes(full);
          chips.append(button(short, on ? "on" : "quiet", () => {
            c.days = on ? c.days.filter(d => d !== full) : DAYS.map(d => d[0]).filter(d => d === full || c.days.includes(d));
            rebuild();
          }));
        }
        row.append(chips); pick.append(row);
      }
      if (c.repeat === "nth") {
        const row = document.createElement("div"); row.className = "crow";
        row.append(Object.assign(document.createElement("span"), { className: "clabel", textContent: "On the" }));
        row.append(select([["1st", "1st"], ["2nd", "2nd"], ["3rd", "3rd"], ["4th", "4th"], ["last", "last"]], c.nth, v => { c.nth = v; rebuild(); }));
        row.append(select(DAYS.map(([f]) => [f, f]), c.weekday, v => { c.weekday = v; rebuild(); }));
        row.append(Object.assign(document.createElement("span"), { className: "capsub", textContent: "of the month" }));
        pick.append(row);
      }
      if (c.repeat === "date") {
        const row = document.createElement("div"); row.className = "crow";
        row.append(Object.assign(document.createElement("span"), { className: "clabel", textContent: "On the" }));
        row.append(select(Array.from({ length: 31 }, (_, i) => [i + 1, (i + 1) + ordinalSuffix(i + 1)]), c.date, v => { c.date = v; rebuild(); }));
        row.append(Object.assign(document.createElement("span"), { className: "capsub", textContent: "of every month (the last day, in shorter months)" }));
        pick.append(row);
      }
      if (c.repeat === "hours" || c.repeat === "minutes") {
        const row = document.createElement("div"); row.className = "crow";
        row.append(Object.assign(document.createElement("span"), { className: "clabel", textContent: "Every" }));
        const n = document.createElement("input"); n.type = "number"; n.min = 1; n.className = "edit num";
        n.value = c.every; n.onchange = () => { c.every = Math.max(1, +n.value || 1); rebuild(); };
        row.append(n, Object.assign(document.createElement("span"), { className: "capsub", textContent: c.repeat }));
        pick.append(row);
      } else {
        const row = document.createElement("div"); row.className = "crow";
        row.append(Object.assign(document.createElement("span"), { className: "clabel", textContent: "At" }));
        const ts = document.createElement("div"); ts.className = "times";
        c.times.forEach((t, i) => {
          const wrap = document.createElement("span"); wrap.className = "timechip";
          const inp = document.createElement("input"); inp.type = "time"; inp.className = "edit"; inp.value = t;
          inp.onchange = () => { c.times[i] = inp.value; rebuild(); };
          wrap.append(inp);
          if (c.times.length > 1) wrap.append(button("×", "quiet", () => { c.times.splice(i, 1); rebuild(); }));
          ts.append(wrap);
        });
        ts.append(button("+ another time", "quiet", () => { c.times.push("12:00"); rebuild(); }));
        row.append(ts); pick.append(row);
      }
      whenSec.append(pick);
    }
    // The read-back is fetched after the paint, so it writes into the element on
    // the screen, found by key - the one built here is about to be patched away.
    const heard = document.createElement("div"); heard.className = "capsub heard"; heard.dataset.k = "heard";
    whenSec.append(heard);
    const scheduleNow = r.schedule;
    setTimeout(async () => {
      const shown = () => live().querySelector('[data-k="heard"]');
      if (!scheduleNow.trim()) { if (shown()) shown().textContent = "Pick when it runs."; return; }
      const res = await query("routine-parse", "", scheduleNow).catch(() => null);
      const el = shown();
      if (!res || !el || scheduleNow !== r.schedule) return;
      el.className = "capsub heard " + (res.ok ? "good" : "bad");
      el.textContent = res.ok ? `Runs ${res.understood} — next ${res.next}.` : res.error;
      if (res.ok && heardText !== res.understood) {
        heardText = res.understood;
        const sen = live().querySelector(".rsentence");
        if (sen && !ui.summary) sen.textContent = sentence();
      }
    }, 0);
    body.append(whenSec);

    // ONLY WHEN
    const onlySec = document.createElement("div"); onlySec.className = "rsec"; onlySec.dataset.k = "only";
    onlySec.innerHTML = `<div class="rsechead">Only start when</div>`;
    onlySec.append(select(CHECK_KINDS, r.check.kind || "always", v => { r.check = { ...r.check, kind: v }; ui.summary = ""; paint(); }));
    const k = r.check.kind;
    if (!k || k === "always") {
      onlySec.append(Object.assign(document.createElement("div"), { className: "capsub", textContent: "It starts every time the schedule comes round." }));
    } else {
      if (r.check.say) onlySec.append(Object.assign(document.createElement("div"), { className: "wiznote", textContent: checkInWords(r.check) }));
      const needsFile = k === "new-lines", needsFolder = k === "not-empty";
      const place = wField(needsFile ? "The file" : needsFolder ? "The folder" : "The file or folder",
        "Here or on another machine — or one of this business's own folders.", 1,
        () => r.check.place || "", v => { r.check.place = v; }, { required: true });
      onlySec.append(place);
      const pt = document.createElement("div"); pt.className = "btns";
      pt.append(button("Browse…", "quiet", async () => {
        // Start from the folders KnockBot already keeps for this business and
        // this agent, since that is where most things worth watching are.
        const jumps = [];
        const biz = await query("files-in", "biz:" + (a.project || "")).catch(() => null);
        if (biz && biz.root) jumps.push({ label: "The business's folder", place: biz.root });
        const own = await query("files-in", "agent:" + a.id).catch(() => null);
        if (own && own.root) jumps.push({ label: a.name + "'s own folder", place: own.root });
        openBrowser(r.check.place || "", v => { r.check.place = v; paint(); }, { files: !needsFolder, jumps });
      }));
      onlySec.append(pt);
      if (k === "not-empty") {
        const l = document.createElement("label"); l.className = "field";
        l.innerHTML = `<div class="setname">Count</div>`;
        l.append(select([["any", "Anything in it"], ["folders", "Folders only"]], r.check.folders ? "folders" : "any",
          v => { r.check.folders = v === "folders"; paint(); }));
        onlySec.append(l);
      }
      if (k === "contains") {
        onlySec.append(wField("In files named", "e.g. suggestion.md or *.log — empty means every file.", 1,
          () => r.check.include || "", v => { r.check.include = v; }));
        onlySec.append(wField("Looking for", "Text or a pattern. ^ is the start of a line.", 1,
          () => r.check.match || "", v => { r.check.match = v; }, { required: true }));
        const l = document.createElement("label"); l.className = "field";
        l.innerHTML = `<div class="setname">Start when a file</div>`;
        l.append(select([["has", "has it"], ["lacks", "doesn't have it"]], r.check.invert ? "lacks" : "has",
          v => { r.check.invert = v === "lacks"; paint(); }));
        onlySec.append(l);
      }
      if (k === "command") {
        onlySec.append(wField("Command", "Runs in that folder. Exit 0 means there is work.", 1,
          () => r.check.command || "", v => { r.check.command = v; }, { required: true }));
      }
      const result = document.createElement("div"); result.dataset.k = "testresult";
      if (ui.test) {
        result.className = "testresult " + ui.test.cls;
        result.innerHTML = ui.test.html;
      }
      const tr = document.createElement("div"); tr.className = "btns"; tr.dataset.k = "testbtns";
      tr.append(button("Test it now", "", async () => {
        ui.test = { cls: "", html: "Looking…" }; paint();
        const res = await query("check-test", "", JSON.stringify({ check: r.check })).catch(e => ({ ok: false, why: e.message }));
        ui.test = { cls: res.ok ? (res.work ? "good" : "idle") : "bad",
          html: `<b>${res.ok ? (res.work ? "It would start." : "It would skip.") : "It couldn't tell, so it would skip."}</b> ${esc(res.why || "")}` };
        paint();
      }));
      onlySec.append(tr, result);
    }
    // the check helper, tucked away until wanted
    const hl = document.createElement("button"); hl.className = "linkish";
    hl.textContent = ui.helperOpen ? "Hide the helper" : "✦ Let the helper write the check";
    hl.onclick = () => { ui.helperOpen = !ui.helperOpen; paint(); };
    onlySec.append(hl);
    if (ui.helperOpen) {
      const help = document.createElement("div"); help.className = "wizitem";
      help.append(wField("When should it start?", "", 2, () => ui.when, v => { ui.when = v; },
        { placeholder: "when there's a suggestion nobody has dealt with yet" }));
      help.append(wField("Roughly where to look", "", 1, () => r.check.place || "", v => { r.check.place = v; }));
      const b = document.createElement("div"); b.className = "btns";
      const w = button("Work it out", "pri", async () => {
        if (!ui.when.trim()) { toast("Say when it should start first."); return; }
        w.disabled = true; w.textContent = "Reading what's there…";
        const res = await query("wizard-check", "", JSON.stringify({ agent: a.name, job: a.job, title: r.title, when: ui.when, place: r.check.place }))
          .catch(e => ({ error: e.message }));
        if (res.error) { toast(res.error); w.disabled = false; w.textContent = "Work it out"; return; }
        r.check = { kind: res.kind, place: res.place, folders: res.folders, include: res.include, match: res.match,
          invert: res.invert, command: res.command, say: res.say };
        ui.helperQuestion = res.question || ""; ui.summary = "";
        paint();
      });
      b.append(w); help.append(b);
      if (ui.helperQuestion) help.append(Object.assign(document.createElement("div"), { className: "wizneed", textContent: ui.helperQuestion }));
      onlySec.append(help);
    }
    body.append(onlySec);

    // footer
    const foot = document.createElement("div"); foot.className = "rfoot"; foot.dataset.k = "foot";
    foot.append(button("Cancel", "quiet", close));
    foot.append(button(existing ? "Save changes" : "Create routine", "pri", async () => {
      // What is sent is derived from the mode, never read straight off r.
      // A command typed under "Run a command" and then abandoned - by
      // switching to a brief, or by going back to Describe it and drafting -
      // is still sitting in r.command, and sending it unconditionally saved a
      // command the form said had been discarded: the chooser read "Work from
      // a brief", the field was hidden, and the routine ran a shell command
      // twice a day. routineSave cannot catch that, because with workflow
      // empty its both-kinds refusal never fires. Derived here rather than
      // cleared in each handler, so the next handler cannot reintroduce it.
      const runsCommand = ui.does === "__command";
      const payload = { agent: a.id, title: r.title, details: r.details, schedule: r.schedule,
        workflow: ui.does === "__brief" || runsCommand ? "" : r.workflow,
        command: runsCommand ? r.command : "",
        place: runsCommand ? r.place : "",
        check: r.check.kind === "always" ? null : r.check };
      const { ok } = await act("routine-save", existing ? existing.id : "", JSON.stringify(payload));
      if (ok) close();
    }));
    body.append(foot);
  };
  paint();
}

// A field for the routine editor: reads and writes through getters so a repaint
// shows what was typed.
function wField(label, help, rows, get, set, opts = {}) {
  const wrap = document.createElement("label"); wrap.className = "field";
  if (label) wrap.dataset.k = "field:" + label;
  wrap.innerHTML = (label ? `<div class="setname">${esc(label)}</div>` : "") +
    (help ? `<div class="capsub">${esc(help)}</div>` : "");
  const el = document.createElement(rows > 1 ? "textarea" : "input");
  el.className = "edit"; if (rows > 1) el.rows = rows;
  if (opts.placeholder) el.placeholder = opts.placeholder;
  el.value = get() || "";
  el.oninput = () => set(el.value);
  if (opts.required) need(el);
  wrap.append(el);
  return wrap;
}
