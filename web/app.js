// An agent is a flat shape with two capsule eyes. Silhouette, colour and where
// the eyes look all come from the id, so the same agent looks the same
// everywhere and nobody has to draw one. Agent colours are the only colour the
// interface carries - the chrome is monochrome so identity never competes.
const SHAPES = [
  "M50 6c24 0 44 20 44 44s-20 44-44 44S6 74 6 50 26 6 50 6z",
  "M50 4c14 22 40 30 40 52a40 40 0 01-80 0c0-22 26-30 40-52z",
  "M24 8h52a16 16 0 0116 16v52a16 16 0 01-16 16H24A16 16 0 018 76V24A16 16 0 0124 8z",
  "M50 6l38 22v44L50 94 12 72V28z",
  "M50 8c22 0 34 10 34 30 0 26-16 54-34 54S16 64 16 38C16 18 28 8 50 8z",
  "M28 20c14-14 44-16 56 4 10 16 4 32-6 44-12 14-34 20-48 8C16 64 12 36 28 20z",
  // Nine more, because six shapes ran out at six agents. Each one has to read at
  // 26px in the bar as well as at 40, so they are silhouettes with no interior
  // detail and no thin waists - a shape that needs squinting is not an identity.
  "M50 8l40 74a6 6 0 01-5 9H15a6 6 0 01-5-9z",                    // triangle
  "M50 6l44 44-44 44L6 50z",                                       // diamond
  "M50 6l42 30-16 50H24L8 36z",                                    // pentagon
  "M50 6a28 28 0 0128 28v32a28 28 0 01-56 0V34A28 28 0 0150 6z",   // capsule
  "M32 8h36l24 24v36l-24 24H32L8 68V32z",                          // octagon
  "M40 8h20a6 6 0 016 6v20h20a6 6 0 016 6v20a6 6 0 01-6 6H66v20a6 6 0 01-6 6H40a6 6 0 01-6-6V66H14a6 6 0 01-6-6V40a6 6 0 016-6h20V14a6 6 0 016-6z", // cross
  "M50 6l38 12v34c0 24-18 38-38 42-20-4-38-18-38-42V18z",          // shield
  "M50 8l12 26 28 3-21 19 6 28-25-14-25 14 6-28L10 37l28-3z",      // star
  "M50 8a34 34 0 0134 34v38a8 8 0 01-8 8H24a8 8 0 01-8-8V42A34 34 0 0150 8z", // arch
];
const COLOURS = ["#8b6fe8","#3d9bf5","#35c48f","#e8734a","#e0518b","#d9a83c","#6ec6d8","#b5794a"];
// Nine palette entries with black among them, because black is a choice here
// and not a mistake. Eyes are the whole face: tilt and lift, nothing else.
const PICKABLE = COLOURS.concat(["#000000", "#f2f2f3"]);
const EYES = [[0, 0], [-12, -6], [12, -6], [0, -6], [0, 5], [-6, 4], [8, 2], [-16, 0]];
const hash = s => { let h = 0; for (const c of s) h = (h * 31 + c.charCodeAt(0)) >>> 0; return h; };
function icon(id, size, look, anim) {
  // The shifts are signed on purpose. A hash with the top bit set indexes past
  // the start of the palette and lands on nothing, and black is what that
  // looked like - Poster among them, and Dale likes it. So it stays, as a
  // deliberate fallback rather than an accident: an agent gets a colour or it
  // gets the silhouette, and neither is ever the string "undefined".
  const h = hash(id);
  let shape = SHAPES[h % SHAPES.length];
  let col = COLOURS[(h >> 3) % COLOURS.length] || "#000000";
  let tilt = ((h >> 6) % 9) - 4, lift = ((h >> 9) % 7) - 3;
  // A chosen look wins over the derived one. Nothing about an agent should be
  // decided for ever by the letters in its name.
  if (look) {
    if (look.colour) col = look.colour;
    if (look.shape) shape = SHAPES[(look.shape - 1) % SHAPES.length];
    if (look.eyes) { const e = EYES[(look.eyes - 1) % EYES.length]; tilt = e[0]; lift = e[1]; }
  }
  // The body and the eyes are separate groups so each can move on its own, and
  // the agent's own tilt stays on a group nothing animates - a CSS transform
  // replaces an element's transform attribute rather than adding to it. The
  // delay comes from the hash, so a list of agents does not blink in unison.
  const delay = -((h % 9000) / 1000);
  return `<svg class="kb-icon ${anim || ""}" width="${size}" height="${size}" viewBox="0 0 100 100" aria-hidden="true" style="flex:none;--kb-delay:${delay}s">
    <g class="kb-body">
      <path d="${shape}" fill="${col}"/>
      <g transform="rotate(${tilt} 50 50) translate(0 ${lift})">
        <g class="kb-eyes">
          <rect class="kb-eye kb-eye-l" x="34" y="40" width="9" height="20" rx="4.5" fill="#fff"/>
          <rect class="kb-eye kb-eye-r" x="57" y="40" width="9" height="20" rx="4.5" fill="#fff"/>
          <path class="kb-arc" d="M33 54Q38.5 42 44 54M56 54Q61.5 42 67 54" fill="none" stroke="#fff" stroke-width="5" stroke-linecap="round"/>
        </g></g></g></svg>`;
}

const $ = id => document.getElementById(id);
const esc = s => (s || "").replace(/[&<>]/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;" }[c]));
const money = n => "$" + (n || 0).toFixed(2);
let state = { businesses: [], workflows: [] }, view = "landing", sel = null, selJob = null, sideOpen = false;
// What the side panel is showing. A job's working copy, or an agent's desk: both
// are a folder with things in it, and the panel is where this app puts detail.
let sideView = "job", deskAgent = null;

// Switching agents closes everything that belonged to the last one.
//
// The side panel, the desk, the jobs and routines dropdowns, a half-typed field
// and the job you had selected all belong to one agent, and none of them used to
// be cleared. Clicking Poster in the rail left you reading Poster's chat with
// Overwatch's desk still open beside it, and the panel said nothing about whose
// desk it was - so the obvious reading was that Poster had those files.
//
// Only on an actual change, so clicking the agent you are already on does not
// shut the folder you are working in. Declared as a function rather than a const
// because the first caller is above it in the file.
function switchAgent(id) {
  if (id !== sel) closeAgentPanels();
  sel = id;
}

// Everything that is about one agent and must not outlive it. One list, because
// six call sites each remembering their own version of it is the shape of every
// other fault in this file.
function closeAgentPanels() {
  selJob = null;
  sideOpen = false; sideView = "job"; deskAgent = null;
  jobsOpen = false; routinesOpen = false;
  newJobFor = ""; editing = null;
  draft.field = "";
}

// Nothing here reloads. A draw builds the new screen off to one side, and this
// puts the difference into the live one: what is new fades in, what has gone
// fades out, and anything that merely says something different is swapped where
// it stands. A renamed agent changes its text without its card blinking, and a
// job that has just arrived arrives rather than appears.
const FADE = 500;

// Typing is the only thing a redraw must never interrupt. A button being
// focused is not typing - guarding it meant the card holding the button you had
// just pressed could never be rebuilt, so "Rename" did nothing at all.
function isTyping(el) {
  const ae = document.activeElement;
  return !!ae && el.contains(ae) && /^(INPUT|TEXTAREA|SELECT)$/.test(ae.tagName);
}

// Handlers live as properties, not attributes, so they do not survive a copy.
// They have to be carried across or a kept button goes on doing what it was
// told to do three draws ago - pausing an agent that is already paused.
const HANDLERS = ["onclick", "oninput", "onkeydown", "onkeyup", "onchange", "onsubmit"];

// morph makes an existing element equal to a new one without replacing it.
// That is the whole point: a form whose help text changed should change its
// help text, not be built again - which is what made the field you were in
// blink and steal focus back every time you picked an option.
function morph(old, nk) {
  if (old.nodeType !== nk.nodeType) { old.replaceWith(nk); return nk; }
  if (old.nodeType === Node.TEXT_NODE) {
    if (old.nodeValue !== nk.nodeValue) old.nodeValue = nk.nodeValue;
    return old;
  }
  if (old.nodeType !== Node.ELEMENT_NODE) return old;
  if (old.tagName !== nk.tagName) { old.replaceWith(nk); return nk; }

  for (const at of [...nk.attributes]) {
    if (old.getAttribute(at.name) !== at.value) old.setAttribute(at.name, at.value);
  }
  for (const at of [...old.attributes]) {
    if (!nk.hasAttribute(at.name)) old.removeAttribute(at.name);
  }
  for (const h of HANDLERS) if (nk[h] || old[h]) old[h] = nk[h] || null;

  // A dropdown's choice is a property, not an attribute, so copying attributes
  // leaves it showing the old option. Take the new one after its options are
  // in place.
  if (old.tagName === "SELECT") {
    patch(old, nk);
    if (nk.value !== old.value) old.value = nk.value;
    return old;
  }
  // What somebody typed beats what the draw thinks is in there - including the
  // moment after they pressed a button, when focus has left the field. The old
  // rule only protected a field while it had focus, so a refused form redrew
  // with every box emptied and looked as though it had simply eaten the input.
  // The draw may fill a field that is empty; it may never replace one that is
  // not. Code that genuinely means to clear a box does it directly.
  if (/^(INPUT|TEXTAREA)$/.test(old.tagName)) {
    if (old.value === "" && nk.value) old.value = nk.value;
    return old;
  }
  patch(old, nk);
  return old;
}

// patch reconciles one level of children, then lets morph do each of them. New
// children fade in where they belong; children that have gone fade out; what
// stayed is updated in place and never touched otherwise.
function patch(parent, next) {
  const olds = [...parent.childNodes], news = [...next.childNodes];
  const key = (n, i) => (n.nodeType === Node.ELEMENT_NODE && n.dataset && n.dataset.k) || "#" + i;
  const byKey = new Map();
  olds.forEach((el, i) => {
    if (el.nodeType === Node.ELEMENT_NODE) {
      // Anything marked keep is somebody's, not the draw's - a file they
      // opened, say. It is left exactly where it is.
      if (el.classList.contains("out") || el.dataset.keep) return;
    }
    byKey.set(key(el, i), el);
  });
  const kept = new Set();

  const want = news.map((nk, i) => {
    const k = key(nk, i);
    if (nk.nodeType === Node.ELEMENT_NODE) nk.dataset.k = k;
    kept.add(k);
    const old = byKey.get(k);
    if (!old) {
      if (nk.nodeType === Node.ELEMENT_NODE) nk.classList.add("in");
      return nk;
    }
    const same = morph(old, nk);
    byKey.set(k, same);
    return same;
  });

  // Put each one where it belongs, first time. Appending and then sorting is
  // what made new content appear at the foot of the page and snap upwards.
  let cursor = parent.firstChild;
  for (const node of want) {
    while (cursor && cursor.nodeType === Node.ELEMENT_NODE &&
           (cursor.classList.contains("out") || cursor.dataset.keep)) {
      cursor = cursor.nextSibling;
    }
    if (cursor === node) { cursor = node.nextSibling; continue; }
    parent.insertBefore(node, cursor);
  }

  for (const [k, el] of byKey) {
    if (kept.has(k)) continue;
    if (el.nodeType !== Node.ELEMENT_NODE) { el.remove(); continue; }
    el.classList.remove("in");
    el.classList.add("out");
    setTimeout(() => el.remove(), FADE + 40);
  }
}

// The look editor. The profile and the setup wizard both use this one function,
// so changing how looks are chosen changes it in both places at once - the
// alternative is two copies that quietly disagree after the first edit.
function lookEditor(id, now, onChange) {
  const wrap = document.createElement("div"); wrap.className = "looked";
  const help = document.createElement("div"); help.className = "help";
  help.textContent = "Colour, silhouette and where its eyes sit. Nothing about an agent should be decided for ever by the letters in its name.";
  wrap.append(help);
  const set = next => onChange({ ...now, ...next });

  const sample = document.createElement("div"); sample.className = "lookrow";
  sample.innerHTML = `<div class="ring small">${icon(id || "new", 56, now)}</div>`;

  const cols = document.createElement("div"); cols.className = "swatches";
  for (const c of PICKABLE) {
    const b = document.createElement("button");
    b.className = "swatch" + (now.colour === c ? " on" : "");
    b.style.background = c; b.title = c;
    b.onclick = () => set({ colour: c });
    cols.append(b);
  }
  const colRow = document.createElement("div"); colRow.className = "setrow"; colRow.dataset.k = "lookcolour";
  colRow.innerHTML = `<div class="setmain"><div class="setname">Colour</div></div>`;
  const colWrap = document.createElement("div"); colWrap.className = "lookpick";
  colWrap.append(cols); colRow.append(colWrap);

  const shapeRow = document.createElement("div"); shapeRow.className = "setrow"; shapeRow.dataset.k = "lookshape";
  shapeRow.innerHTML = `<div class="setmain"><div class="setname">Silhouette</div></div>`;
  const shapes = document.createElement("div"); shapes.className = "lookpick";
  for (let i = 1; i <= SHAPES.length; i++) {
    const b = document.createElement("button");
    b.className = "shapebtn" + (now.shape === i ? " on" : "");
    b.innerHTML = `<svg width="26" height="26" viewBox="0 0 100 100"><path d="${SHAPES[i - 1]}" fill="${now.colour || "#6a6a72"}"/></svg>`;
    b.onclick = () => set({ shape: i });
    shapes.append(b);
  }
  shapeRow.append(shapes);

  const eyeRow = document.createElement("div"); eyeRow.className = "setrow"; eyeRow.dataset.k = "lookeyes";
  eyeRow.innerHTML = `<div class="setmain"><div class="setname">Eyes</div></div>`;
  const eyes = document.createElement("div"); eyes.className = "lookpick";
  for (let i = 1; i <= EYES.length; i++) {
    const b = document.createElement("button");
    b.className = "shapebtn" + (now.eyes === i ? " on" : "");
    b.innerHTML = icon(id || "new", 26, { ...now, eyes: i, colour: now.colour || "#2f2f37" });
    b.onclick = () => set({ eyes: i });
    eyes.append(b);
  }
  eyeRow.append(eyes);

  wrap.append(sample, colRow, shapeRow, eyeRow);
  const chosen = now.colour || now.shape || now.eyes;
  const reset = document.createElement("div"); reset.className = "btns"; reset.dataset.k = "lookreset";
  if (chosen) {
    reset.append(button("Back to the one from its id", "quiet", () => onChange({ colour: "", shape: 0, eyes: 0 })));
  } else {
    const hint = document.createElement("span"); hint.className = "capsub";
    hint.textContent = "Nothing chosen — its icon comes from its id.";
    reset.append(hint);
  }
  wrap.append(reset);
  return wrap;
}

// Arrival, honestly asked: a panel fades in the first time it opens, and sits
// still on every redraw after that. Animating on rebuild is what made picking a
// workflow look like the page reloading.
const arriving = sel => (document.querySelector(sel) ? "" : " in");

// A description that comes up if you rest on something for two seconds. Long
// enough that it never flickers past while you are moving the mouse across a
// row of chips; short enough that asking "what is this?" gets an answer.
let tipTimer = null;
function hideTip() {
  clearTimeout(tipTimer);
  const t = document.getElementById("tip");
  if (t) t.remove();
}
function showTip(el) {
  hideTip();
  const text = el.getAttribute("data-tip");
  if (!text) return;
  const tip = document.createElement("div");
  tip.id = "tip"; tip.className = "tip in";
  const title = el.getAttribute("data-tip-title");
  tip.innerHTML = (title ? `<div class="tiptitle">${esc(title)}</div>` : "") + `<div>${esc(text)}</div>`;
  document.body.append(tip);
  const r = el.getBoundingClientRect(), w = tip.offsetWidth, h = tip.offsetHeight;
  let x = Math.min(Math.max(8, r.left + r.width / 2 - w / 2), innerWidth - w - 8);
  let y = r.bottom + 8;
  if (y + h > innerHeight - 8) y = r.top - h - 8;
  tip.style.left = x + "px"; tip.style.top = y + "px";
}
document.addEventListener("mouseover", e => {
  const el = e.target.closest && e.target.closest("[data-tip]");
  clearTimeout(tipTimer);
  if (!el) return;
  tipTimer = setTimeout(() => showTip(el), 2000);
});
document.addEventListener("mouseout", e => {
  const el = e.target.closest && e.target.closest("[data-tip]");
  if (el && !el.contains(e.relatedTarget)) hideTip();
});
document.addEventListener("mousedown", hideTip);

// What a capability is, for a tooltip: the registry's words, or a draft's.
function capTip(id) {
  const c = (state.capabilities || []).find(x => x.id === id);
  if (c) return { title: (c.name || c.id) + " · " + c.kind, text: c.summary || "No description." };
  if (typeof wiz !== "undefined" && wiz) {
    const slug = s => String(s || "").toLowerCase().replace(/[^a-z0-9]+/g, "-").replace(/^-|-$/g, "");
    const s = (wiz.draft.skills || []).find(x => slug(x.id || x.name) === id);
    if (s) return { title: s.name + " · new skill" + (s.shared === false ? "" : ", shared"), text: s.summary || "No description yet." };
    const k = (wiz.draft.connections || []).find(x => slug(x.id || x.name) === id);
    if (k) return { title: k.name + " · new connection", text: k.summary || "No description yet." };
  }
  return null;
}
function tipFor(el, id) {
  const t = capTip(id);
  if (t) { el.setAttribute("data-tip", t.text); el.setAttribute("data-tip-title", t.title); }
  return el;
}

// Each view draws into this, not into the page. draw() then patches it in.
let STAGE = null;
const stage = () => STAGE;

function toast(msg) {
  const t = $("toast"); t.textContent = msg; t.classList.add("on");
  clearTimeout(toast.t); toast.t = setTimeout(() => t.classList.remove("on"), 3200);
}

// The service pushes a change whenever anything moves, and a clock ticking is
// not a thing moving. Redrawing on every heartbeat replayed every animation and
// emptied whatever was being typed, which read as the page reloading itself.
let lastKey = "";
async function load(force) {
  let next;
  try { next = await (await fetch("/api/state")).json(); }
  catch { toast("Lost the service. Is it running?"); return; }
  // A new service means new code. Reload rather than run yesterday's app
  // against today's state - the two disagreeing is a whole class of bug that
  // looks like the fix never happened.
  //
  // But put you back where you were. A bare location.reload() threw away which
  // agent you had open, which job you were reading, how far down the thread you
  // had scrolled and - worst - whatever you had half typed into the box. Being
  // dropped at the top of somebody else's conversation mid-sentence reads as a
  // crash, and it happened every single time the service was updated.
  if (next.build) {
    if (!load.build) load.build = next.build;
    else if (load.build !== next.build) { keepMyPlace(next.build); location.reload(); return; }
  }
  const key = JSON.stringify({ ...next, now: "", build: "" });
  if (!force && key === lastKey) return;
  lastKey = key;
  const prevState = state;
  state = next;
  try { noticeChanges(prevState, next); } catch (e) { console.error(e); }
  const all = agents();
  if (!all.find(a => a.id === sel)) switchAgent(all.length ? all[0].id : null);
  draw();
}
const look = a => ({ colour: a.colour, shape: a.shape, eyes: a.eyes });
const agents = () => (state.businesses || [])
  .flatMap(b => (b.agents || []).map(a => ({ ...a, jobs: a.jobs || [], biz: b.label || b.name })));
const current = () => agents().find(a => a.id === sel);
const openJobs = a => (a?.jobs || []).filter(j => !j.closed);

// act reports whether the service accepted it. A form that closes on a refusal
// throws away what you typed and takes the reason with it - the reason flashes
// past in a toast and you are left with an empty screen and no idea why.
// A question whose answer is words rather than a tap.
//
// Every ask that carries no options is one of these by construction: if the
// agent knew what the answers were it would have listed them, and the list is
// what the step prompt asks for. The desk offered only "Yes, go ahead" for
// them, so the single way to say anything else was `knockbot answer` at a
// command line - and t0139 asked what Vela does about a 120-guest food truck
// booking under two buttons, neither of which is an answer to that question.
//
// Yes-or-no stays beside the box rather than instead of it. "Publish it now?"
// is a real question with no options and one tap is the whole answer to it;
// that is pinned by a check of its own (web/tests/patch.html 16j) and removing
// it would be trading this gap for that one. The box is what was missing.
//
// The field carries a data-k of its own so morph reuses it across a redraw -
// which is what keeps a half-typed answer on screen, because morph may fill an
// empty field and never replaces one that is not. For the same reason every
// read goes through liveField: after a redraw this closure's node is detached
// and the box somebody typed into is the one on the page.
function replyField(jobId, host) {
  const wrap = document.createElement("div");
  wrap.className = "replybox"; wrap.dataset.k = "reply:" + jobId;
  const ta = document.createElement("textarea");
  ta.className = "edit"; ta.rows = 2;
  ta.placeholder = "Answer in your own words";
  wrap.append(ta);
  const send = async () => {
    const live = liveField(wrap) || ta;
    const text = live.value.trim();
    // Said, not silently ignored: a button that does nothing and does not say
    // why is its own bug, and this file has had that one twice.
    if (!text) { toast("Type an answer first."); return; }
    live.value = "";
    const { ok } = (await act("answer", jobId, text)) || {};
    // A refusal must not cost them what they wrote. Put it back in whatever
    // field is live by then, which after the redraw a refusal triggers is not
    // the one we just cleared.
    if (!ok) { const back = liveField(wrap) || live; back.value = text; }
  };
  ta.onkeydown = e => {
    if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); send(); }
  };
  const row = document.createElement("div"); row.className = "btns";
  row.append(button("Send reply", "pri", send));
  wrap.append(row);
  host.append(wrap);
  return wrap;
}

// The answers to a waiting job, on the card and in the side panel both. One
// place, because the two used to each grow their own idea of what a question
// looks like - and a pick-many question drawn as one button per answer means
// the first tap decides and the rest are thrown away.
function jobAnswers(j, host, add) {
  const opts = j.options || [];
  if (!opts.length) {
    replyField(j.id, host);
    // The yes-or-no pair only when the question might actually mean one.
    // `wants_words` comes off the step the agent wrote, so this is the asker
    // saying "the answer is a sentence" rather than this guessing from the
    // absence of options - which is what put "Yes, go ahead" under "what do we
    // do about a booking for 120 guests". A question that says nothing keeps
    // the old behaviour exactly.
    if (!j.wants_words) {
      add("Yes, go ahead", "pri", () => act("answer", j.id, "yes, go ahead"));
    }
    return;
  }
  if (!j.pick_many) {
    // "choice", not "pri": an answer can be a sentence, and five accent-filled
    // buttons sized to their text is a row nobody can read.
    for (const o of opts) add(o, "choice", () => act("answer", j.id, o));
    // Buttons and a box, when the asker said words are welcome too: "approve,
    // or tell me what to change". Dale, 2026-10-13.
    if (j.wants_words) replyField(j.id, host);
    return;
  }
  const list = document.createElement("div"); list.className = "choices";
  // Read off the boxes when Send is pressed - see the chat card for why a Set
  // beside them does not survive a redraw.
  const send = button("Send", "pri", pressed => {
    const live = pressed?.closest(".choices") || list;
    const picked = [...live.querySelectorAll("input[type=checkbox]")]
      .filter(b => b.checked).map(b => b.dataset.opt);
    if (!picked.length) { toast("Tick at least one, then Send."); return; }
    act("answer", j.id, picked.join("; "));
  });
  for (const o of opts) {
    const row = document.createElement("label"); row.className = "tickrow";
    const box = document.createElement("input");
    box.type = "checkbox"; box.dataset.opt = o;
    row.append(box, Object.assign(document.createElement("span"), { textContent: o }));
    list.append(row);
  }
  const row = document.createElement("div"); row.className = "btns";
  row.append(send); list.append(row);
  host.append(list);
}

async function act(action, id, arg) {
  let ok = false, why = "";
  try {
    const r = await fetch("/api/do", {
      method: "POST", headers: { "content-type": "application/json" },
      body: JSON.stringify({ action, id, arg: arg || "" }),
    });
    ok = r.status === 204;
    if (!ok) why = (await r.json().catch(() => ({}))).error || "That did not go through.";
  } catch { why = "The service did not answer. Is it running?"; }
  if (!ok) toast(why);
  if (ok) {
    const agentFor = jobID => agents().find(ag => (ag.jobs || []).some(j => j.id === jobID))?.id;
    const who = ["say"].includes(action) ? id
      : ["answer", "approve", "refuse", "changes"].includes(action) ? agentFor(id)
      : action === "job-new" ? id : "";
    if (who) {
      if (action === "say") thinking.set(who, Date.now());
      react(who, "anim-nod");
    }
  }
  await load(true);
  return { ok, why };
}

// Where you were, across a reload you did not ask for.
//
// sessionStorage rather than anything cleverer: it belongs to this tab, it
// survives exactly one reload, and it is gone when the tab is. Wrapped in
// try/catch because a browser with storage turned off must still reload - being
// put back where you were is worth having and not worth failing over.
const PLACE = "knockbot:place";

function keepMyPlace(toBuild) {
  try {
    const box = document.querySelector("#composer textarea");
    const thread = document.querySelector('[data-k="thread"]');
    sessionStorage.setItem(PLACE, JSON.stringify({
      view, sel, selJob, sideOpen, sideView, deskAgent, jobsOpen,
      // The unsent message is the one that actually hurts to lose.
      draft: box ? box.value : "",
      scroll: thread ? thread.parentElement.scrollTop : 0,
      // What we came from, so the notice can say what changed.
      from: load.build, to: toBuild,
    }));
  } catch { /* no storage: reload anyway, just without the courtesy */ }
}

function takeMyPlaceBack() {
  let was;
  try {
    const raw = sessionStorage.getItem(PLACE);
    sessionStorage.removeItem(PLACE);
    if (!raw) return;
    was = JSON.parse(raw);
  } catch { return; }
  if (!was) return;
  if (was.view) view = was.view;
  if (was.sel) sel = was.sel;
  selJob = was.selJob || null;
  sideOpen = !!was.sideOpen;
  sideView = was.sideView || "job";
  deskAgent = was.deskAgent || null;
  jobsOpen = !!was.jobsOpen;
  draw();
  // After the draw, or there is nothing to put it back into.
  const box = document.querySelector("#composer textarea");
  if (box && was.draft) { box.value = was.draft; box.dispatchEvent(new Event("input")); }
  const thread = document.querySelector('[data-k="thread"]');
  if (thread && was.scroll) thread.parentElement.scrollTop = was.scroll;
  whatChanged();
}

// What changed, in the words the changes were written in.
//
// A notice in the corner, not a window in the middle. The first version was a
// modal with a backdrop: it took the page over after an update nobody asked for,
// which is a worse interruption than the silent reload it was meant to explain.
// This one sits out of the way, does not block anything, and goes when you close
// it.
//
// The commit subjects, not a summary of them: they are written to be read by a
// person, so the plain-language line already exists and summarising it again
// only moves it further from the truth.
async function whatChanged() {
  let news;
  try {
    const r = await fetch("/api/do", {
      method: "POST", headers: { "content-type": "application/json" },
      body: JSON.stringify({ action: "whats-new", id: "", arg: "" }),
    });
    if (!r.ok) return;
    news = await r.json();
  } catch { return; }
  if (news) updateNotice(news);
}

// Drawing it, separate from asking for it. Two reasons: what is on screen after
// an update is worth being able to check without a network in the way, and the
// fetch is the part that has nothing to do with whether the notice blocks the
// page.
function updateNotice(news) {
  document.querySelector('[data-k="update"]')?.remove();
  const note = document.createElement("div");
  note.className = "notice in"; note.dataset.k = "update";

  const head = document.createElement("div"); head.className = "noticehead";
  head.innerHTML = `<span class="noticetitle">Update</span>
    <span class="capsub mono">${esc(news.to || "")}</span>`;
  const shut = document.createElement("button");
  shut.className = "noticex"; shut.title = "Close"; shut.textContent = "✕";
  const close = () => { note.classList.add("out"); setTimeout(() => note.remove(), FADE); };
  shut.onclick = close;
  head.append(shut);
  note.append(head);

  const changes = news.changes || [];
  const body = document.createElement("div"); body.className = "noticebody";
  if (changes.length) {
    // One line each, and the first few. An update with twenty commits in it is
    // not twenty things to read in the corner of a screen.
    for (const c of changes.slice(0, 4)) {
      const row = document.createElement("div");
      row.className = "noticeline";
      // The headline, then what it means. The subject alone is written for
      // somebody who already knows the codebase; the paragraph under it is the
      // one that tells you whether this update matters to you.
      row.innerHTML = `<div class="noticewhat">${esc(c.text)}</div>` +
        (c.plain ? `<div class="noticeplain">${esc(c.plain)}</div>` : "");
      body.append(row);
    }
    if (changes.length > 4) {
      body.append(Object.assign(document.createElement("div"),
        { className: "capsub", textContent: "and " + (changes.length - 4) + " more" }));
    }
  } else {
    body.append(Object.assign(document.createElement("div"),
      { className: "capsub", textContent: news.why || "Something changed, but I cannot say what." }));
  }
  note.append(body);

  if (changes.length) {
    const row = document.createElement("div"); row.className = "noticefoot";
    row.append(button("See diff", "quiet", () => showBuildDiff(news)));
    note.append(row);
  }
  document.body.append(note);
}

// The whole change, when somebody asks for it. Only then: a diff is expensive to
// read and most updates are noticed and dismissed without anybody wanting one.
async function showBuildDiff(news) {
  const wrap = document.createElement("div");
  wrap.className = "modalwrap in"; wrap.dataset.k = "builddiff";
  wrap.innerHTML = `<div class="modal">
      <div class="modalhead">
        <span>What changed</span>
        <span class="capsub mono">${esc(news.from || "")} → ${esc(news.to || "")}</span>
      </div>
      <div class="modalbody">Reading…</div>
    </div>`;
  const close = () => { wrap.classList.add("out"); setTimeout(() => wrap.remove(), FADE); };
  wrap.onclick = e => { if (e.target === wrap) close(); };
  wrap.querySelector(".modalhead").append(button("Close", "quiet", close));
  document.body.append(wrap);
  const esc2 = e => { if (e.key === "Escape") { close(); document.removeEventListener("keydown", esc2); } };
  document.addEventListener("keydown", esc2);

  const pane = wrap.querySelector(".modalbody");
  const list = (news.changes || []).map(c =>
    `<li><div class="noticewhat">${esc(c.text)}</div>` +
    (c.plain ? `<div class="noticeplain">${esc(c.plain)}</div>` : "") + `</li>`).join("");
  let diff = "";
  try {
    const r = await fetch("/api/do", {
      method: "POST", headers: { "content-type": "application/json" },
      body: JSON.stringify({ action: "build-diff", id: "", arg: "" }),
    });
    diff = r.ok ? await r.text() : "";
  } catch { /* the list on its own is still worth showing */ }
  pane.className = "modalbody prose";
  pane.innerHTML = list ? `<ul class="newslist">${list}</ul>` : "";
  // The diff is folded away. What changed is the answer to the question
  // somebody had; the lines that changed it are for the times the answer is not
  // enough, and opening with a wall of red and green buries the sentence they
  // came to read.
  if (diff) {
    const fold = document.createElement("details");
    fold.className = "difffold";
    fold.innerHTML = `<summary>Show the diff <span class="capsub">` +
      `${(diff.split("\n").length)} lines</span></summary>`;
    fold.append(Object.assign(document.createElement("pre"),
      { className: "code diffbody", textContent: diff }));
    pane.append(fold);
  } else {
    pane.append(Object.assign(document.createElement("p"), { className: "capsub",
      textContent: "The diff itself could not be read here. " + (news.diff || "") + " has it." }));
  }
}

// ------------------------------------------------------------------- rail

function drawRail() {
  // "Skills and connections" named the two lists; "What agents can do" says why
  // the page exists, which is the question somebody arriving actually has.
  $("railtitle").textContent = { work: "Work", agents: "Agents", flows: "Workflows",
    caps: "What agents can do", biz: "Businesses", settings: "Settings" }[view] || "";
  const list = document.createElement("div");

  if (view === "work" || view === "agents") {
    for (const b of (state.businesses || [])) {
      const g = document.createElement("div");
      g.className = "group label"; g.textContent = b.label || b.name;
      g.dataset.k = "group:" + b.name; list.append(g);
      for (const a of (b.agents || [])) {
        const jobs = a.jobs || [];
        // Closed jobs do not need answering. This badge was the one counter of
        // the six that did not say so, and a job closed while parked kept the
        // status - so the rail read 2 with one job actually open.
        const needs = jobs.filter(needsAnswer).length;
        const busy = jobs.some(j => j.status === "running");
        const el = document.createElement("button");
        el.className = "row" + (a.id === sel ? " on" : "");
        el.dataset.k = "agent:" + a.id;
        el.dataset.agent = a.id;
        // Something said that you have not read. The badge already counts
        // questions, and a plain reply had nothing at all - Sentry answered and
        // the only sign anywhere was a Telegram notification. An agent that
        // replies into a list that looks unchanged has not really replied.
        const fresh = unread(a);
        el.innerHTML = icon(a.id, 28, look(a), moodOf(a)) +
          `<span class="meta"><div class="nm">${esc(a.name)}${devBadge(a.dev)}</div>
           <div class="sub">${a.paused ? "paused" : busy ? "working" : esc(a.job)}</div></span>` +
          (needs ? `<span class="badge">${needs}</span>`
            : fresh ? `<span class="badge new" title="${fresh} new">${fresh}</span>`
            : busy ? `<span class="badge q">⋯</span>` : "");
        el.classList.toggle("unread", !!fresh && a.id !== sel);
        // Which business's list this row is in. Reordering only ever permutes
        // one business, so the drag needs to know its neighbours without
        // walking back up to the group heading.
        el.dataset.biz = b.name;
        el.onclick = () => {
          // A drag that has just finished ends with a pointerup over the row,
          // and the browser calls that a click. Opening the agent you have just
          // put somewhere is not what you asked for.
          if (dragJustEnded()) return;
          switchAgent(a.id); draw();
        };
        el.addEventListener("pointerdown", ev => armReorder(el, ev));
        list.append(el);
      }
    }
    if (!agents().length) list.innerHTML = `<div class="empty"><b>No agents yet</b>Add one on the Businesses screen.</div>`;
  }
  if (view === "flows" && typeof drawFlowRail === "function") drawFlowRail(list);
  if (view === "caps" && typeof drawCapRail === "function") drawCapRail(list);
  patch($("raillist"), list);
  $("spend").textContent = money(state.spend?.week) + " this week";
}

// ------------------------------------------------------- reordering the rail

// The order agents sit in is yours to set: pick one up and put it where you
// want it, and it stays there.
//
// Held, not dragged on contact. The rail is also the thing you scroll and the
// thing you click to change agent, and a list where a slightly long press
// rearranges your team is a list you stop trusting. So the row has to be held
// still first, and the hold is cancelled by the two gestures it could be
// confused with - a flick to scroll, and a click to open.
const HOLD_MS = 600;   // how long the row is held before it lifts
const SLOP = 8;        // how far a finger may stray in that time and still count

// The whole gesture in one place. `held` is the only thing anything outside
// here asks about: while a row is off the ground the list must not be redrawn
// underneath it.
const reorder = {
  el: null, biz: "", timer: 0, held: false,
  startY: 0, rows: [], from: 0, to: 0, rowH: 0, endedAt: 0, scroll: 0,
};

// True for the moment right after a drop. The pointerup that finishes a drag
// also fires the row's click handler, which would open the agent you have just
// moved - so the click is swallowed, once.
const dragJustEnded = () => Date.now() - reorder.endedAt < 250;

// A row is being carried: nothing may redraw the list it is being carried in.
const reordering = () => reorder.held;

function armReorder(el, ev) {
  // The left button only. A right-click is the context menu and a middle-click
  // is not a gesture this list has.
  if (ev.button !== 0 && ev.pointerType === "mouse") return;
  cancelReorder();
  reorder.el = el;
  reorder.biz = el.dataset.biz || "";
  reorder.startY = ev.clientY;
  reorder.timer = setTimeout(() => liftRow(ev), HOLD_MS);

  const stray = e => {
    if (Math.abs(e.clientY - reorder.startY) > SLOP && !reorder.held) cancelReorder();
  };
  const done = () => { if (!reorder.held) cancelReorder(); };
  reorder.watching = () => {
    document.removeEventListener("pointermove", stray);
    document.removeEventListener("pointerup", done);
    document.removeEventListener("pointercancel", cancelReorder);
  };
  document.addEventListener("pointermove", stray);
  document.addEventListener("pointerup", done);
  // A finger that starts scrolling the rail is taken away from us by the
  // browser as a pointercancel. That is the scroll case, and it is a no.
  document.addEventListener("pointercancel", cancelReorder);
}

function cancelReorder() {
  clearTimeout(reorder.timer);
  reorder.timer = 0;
  if (reorder.watching) { reorder.watching(); reorder.watching = null; }
  if (!reorder.held) reorder.el = null;
}

// The row comes off the list: it shakes, it lights up, and the rail stops
// answering to anything else until it is put down.
function liftRow(ev) {
  const el = reorder.el;
  if (!el || !el.isConnected) return cancelReorder();
  if (reorder.watching) { reorder.watching(); reorder.watching = null; }

  const rows = [...$("raillist").querySelectorAll('.row[data-biz]')]
    .filter(r => r.dataset.biz === reorder.biz && !r.classList.contains("out"));
  // One agent on its own has nowhere to go. Better to do nothing than to lift a
  // row, shake it, and refuse every position it is offered.
  if (rows.length < 2) return cancelReorder();

  const box = el.getBoundingClientRect();
  reorder.rows = rows;
  reorder.from = rows.indexOf(el);
  reorder.to = reorder.from;
  // Rows are one line each, so they are all the same height and a drop position
  // is arithmetic rather than a hit test against every neighbour. The 2 is the
  // 1px margin above and below, which the rectangle does not count.
  reorder.rowH = box.height + 2;
  reorder.held = true;
  reorder.startY = ev.clientY;

  $("raillist").classList.add("reordering");
  el.classList.add("lifted");
  try { el.setPointerCapture(ev.pointerId); } catch { /* a mouse may refuse; the document listeners still work */ }
  // The one bit of feedback a phone can give that the screen cannot: it is in
  // your hand now.
  try { navigator.vibrate && navigator.vibrate(12); } catch { /* not every browser has it */ }

  document.addEventListener("pointermove", onCarry);
  document.addEventListener("pointerup", onDrop);
  document.addEventListener("pointercancel", onCancelDrop);
  document.addEventListener("keydown", onDropKey);
  // Non-passive, because this is the listener that stops the page scrolling
  // under the finger while the finger is busy carrying something.
  document.addEventListener("touchmove", swallowTouch, { passive: false });
}

const swallowTouch = e => { if (reorder.held) e.preventDefault(); };

function onCarry(ev) {
  if (!reorder.held) return;
  const dy = ev.clientY - reorder.startY + reorder.scroll;
  reorder.el.style.transform = `translateY(${dy}px)`;

  const to = Math.max(0, Math.min(reorder.rows.length - 1,
    reorder.from + Math.round(dy / reorder.rowH)));
  if (to !== reorder.to) {
    reorder.to = to;
    layOut();
  }
  edgeScroll(ev.clientY);
}

// Everything the carried row has passed steps into the gap it left. This is the
// whole of "the others move out of the way": one row is under your finger and
// the rest are told where they would be if you let go now.
function layOut() {
  const { rows, from, to, rowH } = reorder;
  rows.forEach((r, i) => {
    if (r === reorder.el) return;
    const shift = i > from && i <= to ? -rowH : i < from && i >= to ? rowH : 0;
    r.style.transform = shift ? `translateY(${shift}px)` : "";
  });
}

// Carrying a row to a position that is off the bottom of a long list has to be
// possible without a second hand. Only while the finger is actually at an edge.
function edgeScroll(y) {
  const list = $("raillist");
  const box = list.getBoundingClientRect();
  const zone = 44;
  let by = 0;
  if (y < box.top + zone) by = -Math.min(12, (box.top + zone - y) / 3);
  else if (y > box.bottom - zone) by = Math.min(12, (y - (box.bottom - zone)) / 3);
  if (!by) return;
  const was = list.scrollTop;
  list.scrollTop += by;
  // Scrolling moves the list, not the finger. What actually moved is added to
  // the carried row's offset so it stays under the finger rather than sliding
  // away from it.
  reorder.scroll += list.scrollTop - was;
}

function onDropKey(e) {
  if (e.key === "Escape") { e.preventDefault(); finishReorder(false); }
}
function onCancelDrop() { finishReorder(false); }
function onDrop() { finishReorder(true); }

// Putting it down. The row travels from where your finger left it to the slot
// it is going into, and only then does the list redraw - so it lands rather
// than vanishing from one place and reappearing in another.
function finishReorder(commit) {
  if (!reorder.held) return cancelReorder();
  const { el, rows, from, to, rowH, biz } = reorder;
  reorder.held = false;
  document.removeEventListener("pointermove", onCarry);
  document.removeEventListener("pointerup", onDrop);
  document.removeEventListener("pointercancel", onCancelDrop);
  document.removeEventListener("keydown", onDropKey);
  document.removeEventListener("touchmove", swallowTouch);
  reorder.endedAt = Date.now();
  reorder.scroll = 0;

  const moved = commit && to !== from;
  el.classList.remove("lifted");
  el.classList.add("landing");
  el.style.transform = moved ? `translateY(${(to - from) * rowH}px)` : "";

  const land = () => {
    el.classList.remove("landing");
    $("raillist").classList.remove("reordering");
    for (const r of rows) r.style.transform = "";
    if (moved) {
      // The list is put in its new order here, before the service has been
      // told. Waiting for the round trip means the row you just moved springs
      // back to where it was for as long as the network takes.
      const order = rows.map(r => r.dataset.agent);
      order.splice(to, 0, order.splice(from, 1)[0]);
      applyOrder(biz, order);
      draw();
      act("agent-order", biz, order.join(","));
    } else {
      draw();
    }
  };
  // The landing is a transition when there is somewhere to travel to, and
  // nothing at all when the row is being put back where it came from.
  if (moved) setTimeout(land, 190);
  else land();
}

// The same permutation the service is about to be asked for, applied to the
// state already on screen.
function applyOrder(biz, order) {
  const b = (state.businesses || []).find(x => x.name === biz);
  if (!b || !b.agents) return;
  const at = id => { const i = order.indexOf(id); return i < 0 ? order.length : i; };
  b.agents = [...b.agents].sort((x, y) => at(x.id) - at(y.id));
}

// How much an agent has said since you last looked at it.
//
// Per viewer and per browser, so it lives in localStorage: what Dale has read
// is not a fact about the install, and a second person signing in must not mark
// his messages read. Every read and write is wrapped, because a private window
// or blocked site data must not stop the rail drawing.
const SEEN = "knockbot:seen";

function seenMap() {
  try { return JSON.parse(localStorage.getItem(SEEN) || "{}") || {}; }
  catch { return {}; }
}

// What counts as being told something. Only its own words: the harness saying
// "out of credit" is worth seeing, but a progress card ticking over is not news,
// and neither is an agent saying it has started - "On it", "Right - carrying on",
// "Thanks - running publish now". Those are the agent thinking out loud, and
// badging them meant the rail lit up purple for every step of a job you had just
// answered.
const INTERIM = new Set(["taken", "queued", "start", "settled", "resumed", "progress"]);
const isNews = l => (l.who === "agent" || l.who === "system") && !INTERIM.has(l.kind);

// unread counts what the agent has said after the last line you had on screen.
function unread(a) {
  // On screen is read, and said so here rather than left to the stored mark.
  // drawRail() runs before drawWork(), so the badge was computed from the mark as
  // it stood on the previous draw and markSeen updated it a moment too late: the
  // count sat there at (1) while Dale was reading the very message it counted.
  // Being in the conversation is zero by definition, and that needs no ordering
  // to be right.
  if (view === "work" && a.id === sel) return 0;
  const all = a.chat || [];
  const said = all.filter(isNews);
  if (!said.length) return 0;
  const mark = seenMap()[a.id];
  if (!mark) return 0;          // never opened: not unread, just unvisited
  // Found among every line, not only the ones that count: the mark is the
  // newest line on screen, and that may be one that is not news.
  const at = all.findIndex(l => l.id === mark);
  // The mark has rolled out of the window the conversation keeps, so everything
  // still in it is newer than the last thing you saw. Counting that as nothing
  // unread means the longer you stay away, the less the rail tells you.
  return at < 0 ? said.length : all.slice(at + 1).filter(isNews).length;
}

// Reading it is having it on screen. Called from the chat draw rather than the
// click, so arriving by any route - a knock, a job card, the rail - counts.
function markSeen(a) {
  const said = a.chat || [];
  if (!said.length) return;
  const newest = said[said.length - 1].id;
  try {
    const m = seenMap();
    if (m[a.id] === newest) return;
    m[a.id] = newest;
    localStorage.setItem(SEEN, JSON.stringify(m));
  } catch { /* no storage: the rail simply never marks anything read */ }
}

// ------------------------------------------------------------------- jobs

// The few glyphs the header needs, drawn rather than typed.
//
// A word is the honest control for anything whose meaning is not obvious, so
// these are for the two where a shape says it better: the state of a switch, and
// a folder. Both carry a real label as well - as a title and as aria-label - so
// nothing here is mystery meat, and the label is what a screen reader gets.
//
// currentColor throughout, so they take the colour of whatever button they are
// in and follow the theme without knowing about it. The folder echoes the mark:
// flat top, cut corners, the same chunky geometry as the hexagon.
const GLYPHS = {
  pause: `<rect x="26" y="20" width="16" height="60" rx="3"/>
          <rect x="58" y="20" width="16" height="60" rx="3"/>`,
  play: `<path d="M30 18l50 32-50 32z"/>`,
  folder: `<path d="M12 30h26l8 10h34a6 6 0 0 1 6 6v28a6 6 0 0 1-6 6H18a6 6 0 0 1-6-6V30z"/>`,
  add: `<path d="M50 24v52M24 50h52" stroke="currentColor" stroke-width="12"
          stroke-linecap="round" fill="none"/>`,
};

function glyph(name, size) {
  return `<svg width="${size || 15}" height="${size || 15}" viewBox="0 0 100 100"
    fill="currentColor" aria-hidden="true" style="flex:none">${GLYPHS[name] || ""}</svg>`;
}

// A button that is a shape, and says in words what it is for.
function iconButton(name, label, kind, fn) {
  const b = button("", kind, fn);
  b.innerHTML = glyph(name);
  b.classList.add("icon");
  b.title = label;
  b.setAttribute("aria-label", label);
  return b;
}

function button(label, kind, fn) {
  const b = document.createElement("button");
  b.className = "btn" + (kind ? " " + kind : ""); b.textContent = label;
  // The button that was clicked is passed on, because after a redraw it is not
  // this one. The draw reuses the old element and gives it this handler, so
  // anything that has to read the live page must start from the click and not
  // from a node captured when the handler was made - that node is detached and
  // its inputs are all as they were drawn.
  b.onclick = e => { e.stopPropagation(); fn(e.currentTarget); };
  return b;
}

function jobCard(j) {
  const el = document.createElement("div");
  el.className = "card" + (j.id === selJob ? " on" : "");
  el.dataset.k = "job:" + j.id;
  el.innerHTML = `<div class="top">
      <span class="dot d-${j.status.replace(/ /g, "-")}"></span>
      <span class="t">${esc(j.title)}</span>
      <span class="id mono">${j.id}</span>
      <span class="st">${esc(j.status)}${j.step ? " · " + esc(j.step) : ""}${j.round ? " · round " + j.round : ""}${j.spent ? " · " + money(j.spent) : ""}</span>
    </div>` +
    (j.status === "running" ? `<div class="line">Step ${j.step_no || 1} — working</div>`
      // note_by is the code of whatever wrote the note. Shown beside it, not
      // instead of it: the wording is for you, the code says which part of the
      // harness produced it. Jobs stored before the codes existed have none,
      // and those must still read as a plain line.
      : j.note ? `<div class="line">${esc(j.note)}${j.note_by ? ` <span class="mono capsub">(${esc(j.note_by)})</span>` : ""}</div>`
      : j.brief ? `<div class="line">${esc(j.brief.slice(0, 160))}</div>` : "") +
    (j.asking ? `<div class="ask">${esc(j.asking)}</div>` : "") +
    // Parked on a question that has not been put to you yet, because this agent
    // is already waiting on an answer. Saying so beats a job that claims to be
    // waiting on you with nothing anywhere asking anything.
    (j.held ? `<div class="capsub">Queued behind your other question</div>` : "");

  const btns = document.createElement("div"); btns.className = "btns";
  const add = (l, k, f) => btns.append(button(l, k, f));

  if (j.gate_step) {
    add("Approve", "pri", () => act("approve", j.id, j.gate_step));
    add("Refuse", "danger", () => act("refuse", j.id));
    add("Done, close it", "quiet", () => act("close", j.id));
  } else if (j.status === "waiting on you") {
    // No "Reply..." here any more. It opened a window.prompt - one line, no
    // paste worth having, and a modal that blocks the page - and jobAnswers now
    // puts a real field in this card for exactly the questions it existed for.
    jobAnswers(j, btns, add);
    add("Close", "quiet", () => act("close", j.id));
  } else if (j.status === "running" || j.status === "waiting") {
    add("Stop", "danger", () => act("stop", j.id));
    add("Close", "quiet", () => act("close", j.id));
  } else {
    add("Close", "pri", () => act("close", j.id));
    add("Run again", "", () => act("again", j.id));
  }
  el.append(btns);
  el.querySelector(".top").onclick = () => { selJob = j.id; sideView = "job"; sideOpen = true; draw(); };
  return el;
}

// ------------------------------------------------------------------ views

// One definition of "this job is waiting for an answer from you".
//
// It was written out six times across this file and one copy left out `!j.closed`:
// the badge on the rail. t0066 was approved, went green, was merged and closed, and
// because a job closed while parked kept the status the rail went on counting it -
// it read 2 with one job actually open. Five right copies and one wrong one is what
// a duplicated predicate always eventually is, so there is one now.
const needsAnswer = j => j.status === "waiting on you" && !j.closed;
const openQuestions = a => (a.jobs || []).filter(needsAnswer).length;

const RANK = { "waiting on you": 0, running: 1, done: 2, failed: 3, waiting: 4, paused: 5, cancelled: 6 };

// Seven states, and only these. Said in words, because a colour on its own is
// a quiz.
const STATES = [
  ["running", "working on it now"],
  ["waiting on you", "stopped at a gate, needs an answer"],
  ["waiting", "on the list, nobody has picked it up"],
  ["paused", "stopped by hand, or out of credit"],
  ["done", "finished"],
  ["failed", "stopped short"],
  ["cancelled", "called off"],
];
const cls = st => "d-" + String(st).replace(/ /g, "-");

// What state to show for a job. A closed job is closed: leaving it amber and
// pulsing says somebody is waiting on you for work that was filed away.
const stateOf = j => (j.closed ? "closed" : j.status);

// A job, one line, for a list that has to be read at a glance.
function jobBullet(a, j, onPick) {
  const row = document.createElement("button");
  row.className = "popjob"; row.dataset.k = "pop:" + j.id;
  row.innerHTML = `<span class="dot ${cls(stateOf(j))}"></span>
    <span class="histmain">
      <span class="histtitle">${esc(j.title)}</span>
      <span class="capsub">${esc(stateOf(j))}${j.step ? " · " + esc(j.step) : ""}${
        j.round ? " · round " + j.round : ""}${j.spent ? " · " + money(j.spent) : ""}</span>
    </span>
    <span class="id mono">${j.id}</span>`;
  row.onclick = () => onPick(j);
  return row;
}

function stateLegend() {
  const l = document.createElement("div"); l.className = "legend";
  l.innerHTML = STATES.map(([st]) =>
    `<span><i class="dot ${cls(st)}"></i>${esc(st)}</span>`).join("");
  return l;
}

let jobsOpen = false, routinesOpen = false, changing = "";

// The list of what this agent has on, without leaving the screen you are on.
// What an agent keeps between jobs, from the row where you are already looking at
// it. The Desk tab shows the same folder, but a tab means leaving the conversation
// to answer "what has it actually got?" - and the answer is usually one file you
// want to open and read.
function jobsPopup(a) {
  const pop = document.createElement("div");
  pop.className = "pop" + arriving(".pop"); pop.dataset.k = "jobspop";
  const jobs = (a.jobs || []).filter(j => !j.closed)
    .sort((x, y) => (RANK[x.status] ?? 9) - (RANK[y.status] ?? 9));
  pop.innerHTML = `<div class="label">${esc(a.name)}'s list</div>`;
  if (!jobs.length) {
    const e = document.createElement("div"); e.className = "popempty";
    e.textContent = "Nothing open. Its finished work is under History.";
    pop.append(e);
  } else {
    for (const j of jobs) pop.append(jobBullet(a, j, j2 => {
      switchAgent(a.id); selJob = j2.id; sideView = "job"; sideOpen = true;
      view = "work";
            draw();
    }));
  }
  pop.append(stateLegend());
  return pop;
}

// Clicking anywhere else closes it. Registered once, not per draw.
document.addEventListener("click", e => {
  if (!jobsOpen && !routinesOpen) return;
  if (e.target.closest(".pop") || e.target.closest("#jobsbtn") ||
      e.target.closest("#routinesbtn") || e.target.closest("#deskbtn")) return;
  // A popup over the page (the routine editor, its details) is not "elsewhere".
  if (e.target.closest(".modalwrap")) return;
  jobsOpen = false; routinesOpen = false; draw();
});

function jobsButton(a) {
  const b = button("Jobs" + (openJobs(a).length ? " (" + openJobs(a).length + ")" : ""),
    jobsOpen ? "on" : "quiet", () => { jobsOpen = !jobsOpen; routinesOpen = false; draw(); });
  b.id = "jobsbtn";
  return b;
}

// Work is the conversation. GrokBot's centre pane is a chat and nothing else -
// what the agent is doing turns up in the flow as it happens, the list of jobs
// lives at the top, and the working copy is the right-hand pane. Pulling the
// work out into cards of its own is what made this feel like a board with a
// reply box stapled to it.
// Reactions: one moment of movement for one event, then back to what the agent
// is doing. They are picked up by comparing each fresh state with the last one,
// so they fire whichever window caused the change - a job started from Telegram
// still makes the agent jump on the desk.
const reactions = new Map();       // agent id -> { cls, until }
const thinking = new Map();        // agent id -> time the question was sent
const REACT_SECONDS = {
  "anim-jump": 3, "anim-nod": 3.6, "anim-double-take": 5, "anim-done": 6,
  "anim-wobble": 3.2, "anim-dizzy": 2.4, "anim-roll": 6, "anim-shiver": 4,
};

function react(agentID, cls) {
  const secs = REACT_SECONDS[cls] || 3;
  reactions.set(agentID, { cls, until: Date.now() + secs * 1000 });
  setTimeout(() => {
    const r = reactions.get(agentID);
    if (r && r.until <= Date.now() + 50) { reactions.delete(agentID); draw(); }
  }, secs * 1000 + 60);
  draw();
}

// Where each reaction lives. Written as a table so the whole cast is in one
// place: what happened, and how the agent takes it.
function noticeChanges(prev, next) {
  if (!prev || !prev.businesses) return;
  const before = new Map((prev.businesses || []).flatMap(b => (b.agents || []).map(a => [a.id, a])));
  for (const a of (next.businesses || []).flatMap(b => b.agents || [])) {
    const was = before.get(a.id);
    if (!was) continue;
    const oldJobs = new Map((was.jobs || []).map(j => [j.id, j]));
    const jobs = a.jobs || [];
    const lastLine = id => (id.chat || []).map(l => l.id);
    const seen = new Set(lastLine(was));
    const fresh = (a.chat || []).filter(l => !seen.has(l.id) && l.who === "agent");

    // An answer arrived: the agent has stopped thinking about your question.
    if (fresh.some(l => !l.kind || l.kind === "propose" || l.kind === "settled")) thinking.delete(a.id);

    let r = "";
    const started = jobs.some(j => j.status === "running" && (oldJobs.get(j.id)?.status !== "running"));
    const finished = jobs.some(j => j.status === "done" && oldJobs.has(j.id) && oldJobs.get(j.id).status !== "done");
    const resumed = fresh.some(l => l.kind === "resumed");
    const needsYou = fresh.some(l => l.kind === "ask" || l.kind === "gate");
    const openBefore = (was.jobs || []).filter(j => !j.closed).length;
    const openNow = jobs.filter(j => !j.closed).length;
    if (finished) r = "anim-done";                        // a job landed
    else if (resumed) r = "anim-dizzy";                   // knocked over by a restart, back up
    else if (needsYou) r = "anim-double-take";            // something needs you
    else if (started) r = "anim-jump";                    // off it goes
    else if (openBefore > 0 && openNow === 0) r = "anim-roll"; // list cleared
    if (r) react(a.id, r);
  }

  // Money: a budget threshold crossed this refresh makes everyone shiver once.
  const s0 = prev.spend || {}, s1 = next.spend || {};
  const cap = s1.budget_week;
  if (cap) {
    const crossed = (s1.warn_at || []).some(f => (s0.week || 0) < cap * f && (s1.week || 0) >= cap * f);
    if (crossed) for (const a of (next.businesses || []).flatMap(b => b.agents || [])) react(a.id, "anim-shiver");
  }
}

// Poke one and it wobbles. The only reaction you cause on purpose.
document.addEventListener("click", e => {
  const icon = e.target.closest && e.target.closest("svg.kb-icon");
  const host = icon && icon.closest("[data-agent]");
  if (host) react(host.dataset.agent, "anim-wobble");
});

// What an agent is doing, as how it moves.
function moodOf(a) {
  if (!a) return "anim-idle";
  const r = reactions.get(a.id);
  if (r && r.until > Date.now()) return r.cls + " anim-once";
  // Waiting on its own reply to you: it thinks, until the answer lands. Three
  // minutes at most, so a reply that never comes does not leave it frozen.
  const t = thinking.get(a.id);
  if (t && Date.now() - t < 180000) return "anim-thinking";
  if (a.paused) return "anim-asleep";
  const jobs = (a.jobs || []).filter(j => !j.closed);
  if (jobs.some(j => j.status === "running")) return "anim-working";
  if (jobs.some(j => j.status === "waiting on you")) return "anim-waiting";
  if (jobs.some(j => j.status === "failed")) return "anim-sad";
  if (jobs.some(j => j.status === "done")) return "anim-happy";
  return "anim-idle";
}

// What an agent is doing, in words, right now. Its one-line job is a fact about
// the agent and belongs on its profile; the header is the place that should say
// whether anything is actually happening.
// One word beside the name, not a sentence.
//
// It used to read "working on draft the Boxwood post · write" up there, which
// pushed the name off the left of a narrow window and told you something the
// job list says better. The header answers one question - is it doing anything
// - and the details stay where the details are.
function doingNow(a) {
  if (a.paused) return "paused";
  const jobs = (a.jobs || []).filter(j => !j.closed);
  if (thinking.has(a.id)) return "replying";
  if (jobs.some(j => j.status === "running")) return "working";
  if (jobs.some(j => j.status === "waiting on you")) return "waiting on you";
  const queued = jobs.filter(j => j.status === "waiting").length;
  if (queued) return queued === 1 ? "1 queued" : queued + " queued";
  return "idle";
}

// The full version, for anywhere with room to say it.
function doingNowLong(a) {
  if (a.paused) return "paused — nothing will start";
  const jobs = (a.jobs || []).filter(j => !j.closed);
  const running = jobs.find(j => j.status === "running");
  if (running) return "working on " + running.title + (running.step ? " · " + running.step : "");
  const asking = jobs.find(j => j.status === "waiting on you");
  if (asking) return "waiting on you about " + asking.title;
  const queued = jobs.filter(j => j.status === "waiting").length;
  if (queued) return queued + " waiting to start";
  return "idle";
}

function drawWork() {
  const a = current();
  $("headbtns").innerHTML = "";
  // | Name — state            icon            Pause  Jobs  Routines |
  if ($("headleft")) {
    $("headleft").innerHTML = a
      ? `<span class="whoname"><span class="nmtext">${esc(a.name)}</span> <small title="${esc(doingNowLong(a))}">${esc(doingNow(a))}</small></span>`
      : "";
  }
  $("title").innerHTML = a
    ? `<span class="who" data-agent="${esc(a.id)}">${icon(a.id, 40, look(a), moodOf(a))}</span>`
    : "Nothing here yet";
  $("sub").textContent = "";
  const body = stage();
  if (!a) {
    body.innerHTML = `<div class="empty"><b>No agents yet</b>Add one on the Businesses screen.</div>`;
    return;
  }
  // Paused shows a play, running shows a pause: the button is the state as well
  // as the switch. It read "Pause" while running and "Resume" while paused,
  // which is the same information written as the thing you would do next - so
  // there was nothing on screen that said which it was until you read the verb.
  $("headbtns").append(iconButton(a.paused ? "play" : "pause",
    a.paused ? "Paused — resume " + a.name : "Running — pause " + a.name,
    a.paused ? "paused" : "quiet",
    () => act("pause", a.id, a.paused ? "off" : "on")));
  $("headbtns").append(jobsButton(a));
  const nr = (a.routines || []).filter(r => r.enabled).length;
  const rb = button("Routines" + (nr ? " (" + nr + ")" : ""), routinesOpen ? "on" : "quiet", () => {
    routinesOpen = !routinesOpen; jobsOpen = false; draw();
  });
  rb.id = "routinesbtn";
  $("headbtns").append(rb);
  // The desk opens the side panel, the same place a job shows its detail. It was
  // a dropdown, which is the wrong shape for a folder: a dropdown closes when you
  // look away from it, and a folder is something you work in.
  const onDesk = sideOpen && sideView === "desk" && deskAgent === a.id;
  const db = iconButton("folder", a.name + "'s desk", onDesk ? "on" : "quiet", () => {
    if (onDesk) { sideOpen = false; draw(); return; }
    sideView = "desk"; deskAgent = a.id; sideOpen = true;
    jobsOpen = false; routinesOpen = false; draw();
  });
  db.id = "deskbtn";
  $("headbtns").append(db);
  if (jobsOpen) $("headbtns").append(jobsPopup(a));
  if (routinesOpen && typeof routinesPopup === "function") $("headbtns").append(routinesPopup(a));
  // Having it on screen is reading it.
  markSeen(a);
  drawChat(a, body);
}

// Editing an agent happens in place: the card becomes the form, and the only
// primary button on screen is the save. Nothing here can create a capability -
// that handles keys, so it stays at the desk.
let editing = null, draft = { field: "", text: "", at: 0 }, agentTab = "profile";

// A date a person can read. Job ids are precise; "3 Sep, 14:20" is what you
// actually scan a history with.
const when = t => {
  if (!t) return "";
  const d = new Date(t.replace(" ", "T"));
  if (isNaN(d)) return t;
  return d.toLocaleDateString(undefined, { day: "numeric", month: "short" }) + ", " +
    d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
};

function capsOf(kind) { return (state.capabilities || []).filter(c => c.kind === kind); }

const APPROVALS = [
  ["none", "Just do it"],
  ["required", "Ask me first"],
  ["never", "Never"],
];

function capRow(a, c) {
  const held = (a.grants || []).includes(c.id);
  const el = document.createElement("div");
  el.className = "caprow" + (held ? " held" : "");
  const reach = c.kind === "connection"
    ? { server: "reaches a server", folder: "reaches a folder", none: "reaches nothing yet" }[c.reach] || c.reach
    : "";
  el.innerHTML = `<div class="capmain">
      <div class="capname">${esc(c.name || c.id)} <span class="id mono">${esc(c.id)}</span></div>
      <div class="capsub">${esc(c.summary || "")}${reach ? (c.summary ? " · " : "") + reach : ""}${c.enabled ? "" : " · turned off for everyone"}</div>
    </div>`;
  const btns = document.createElement("div"); btns.className = "capbtns";
  btns.append(button(held ? "Granted" : "Grant", held ? "quiet" : "",
    () => act(held ? "revoke" : "grant", a.id, c.id)));
  el.append(btns);

  if (held) {
    const ask = document.createElement("div");
    ask.className = "capask" + arriving(`[data-k="cap:${c.id}"] .capask`);
    // Approval belongs to the capability, not to one grant of it. Say so, or
    // the row reads as a per-agent setting and somebody loosens it for everyone.
    ask.innerHTML = `<span class="label">before anyone uses this</span>`;
    const g = document.createElement("div"); g.className = "choice";
    for (const [v, label] of APPROVALS) {
      const b = button(label, c.approval === v ? "on" : "quiet", () => act("approval", c.id, v));
      g.append(b);
    }
    ask.append(g); el.append(ask);
  }
  return el;
}

function capList(a, kind, emptyLine) {
  const wrap = document.createElement("div"); wrap.className = "caps";
  const list = capsOf(kind);
  if (!list.length) { wrap.innerHTML = `<div class="capempty">${emptyLine}</div>`; return wrap; }
  const held = list.filter(c => (a.grants || []).includes(c.id));
  const rest = list.filter(c => !(a.grants || []).includes(c.id));
  for (const c of held.concat(rest)) wrap.append(capRow(a, c));
  return wrap;
}

function editCard(a, field, label, help, value, lines) {
  const card = document.createElement("div");
  card.className = "card"; card.style.marginTop = "10px";
  if (editing !== field) {
    card.innerHTML = `<div class="label">${label}</div>
      <div class="say">${esc(value) || '<span class="dim">nothing written down</span>'}</div>`;
    const btns = document.createElement("div"); btns.className = "btns";
    btns.append(button("Edit", "quiet", () => {
      editing = field; draft = { field, text: value || "", at: (value || "").length }; draw();
    }));
    card.append(btns);
    return card;
  }
  card.innerHTML = `<div class="label">${label}</div><div class="help">${help}</div>`;
  const ta = document.createElement("textarea");
  ta.className = "edit"; ta.rows = lines; ta.dataset.k = "edit:" + field;
  // Survive a redraw: a job can finish while you are half way through a
  // sentence, and the sentence is not the thing that should lose.
  ta.value = draft.field === field ? draft.text : (value || "");
  ta.oninput = () => { draft = { field, text: ta.value, at: ta.selectionStart }; };
  ta.onkeyup = ta.onclick = () => { draft.at = ta.selectionStart; };
  card.append(ta);
  const btns = document.createElement("div"); btns.className = "btns";
  btns.append(button("Save", "pri", () => {
    const box = document.querySelector(`[data-k="edit:${field}"]`) || ta;
    const v = box.value.trim();
    if (!v) { toast("It needs something to go on."); return; }
    editing = null; draft = { field: "", text: "", at: 0 }; act(field, a.id, v);
  }));
  btns.append(button("Cancel", "quiet", () => {
    editing = null; draft = { field: "", text: "", at: 0 }; draw();
  }));
  card.append(btns);
  setTimeout(() => {
    ta.focus();
    const at = Math.min(draft.field === field ? draft.at : ta.value.length, ta.value.length);
    ta.setSelectionRange(at, at);
  }, 0);
  return card;
}

function drawAgent() {
  const a = current(), body = stage();
  $("headbtns").innerHTML = "";
  if (!a) { body.innerHTML = `<div class="empty"><b>No agents yet</b>Create one with /newagent in the business group.</div>`; return; }
  $("title").textContent = a.name;
  $("sub").textContent = a.job;
  $("headbtns").append(button(a.paused ? "Resume agent" : "Pause agent", "quiet",
    () => act("pause", a.id, a.paused ? "off" : "on")));
  $("headbtns").append(jobsButton(a));
  if (jobsOpen) $("headbtns").append(jobsPopup(a));
  const done = (a.jobs || []).filter(j => j.closed).length;
  body.innerHTML = "";

  // Its own face, at the top and centred, the way a profile reads. The icon is
  // the one place colour identifies an agent, so this page leads with it.
  const profile = document.createElement("div");
  profile.className = "profile" + arriving(".profile");
  profile.dataset.k = "agentface";
  profile.innerHTML = `<div class="ring" data-agent="${esc(a.id)}">${icon(a.id, 84, look(a), moodOf(a))}</div>
    <div class="pname">${esc(a.name)}</div>
    <div class="pjob">${esc(a.job)}${a.paused ? " · paused" : ""}</div>`;
  body.append(profile);

  const facts = document.createElement("div"); facts.className = "card"; facts.style.marginTop = "10px";
  facts.innerHTML = `<div class="label">Where it stands</div>
    <div class="kv"><span>works for</span><span>${esc(a.biz)}</span></div>
    <div class="kv"><span>workspace</span><span class="mono">${esc(a.project || a.id)}</span></div>
    <div class="kv"><span>open jobs</span><span>${openJobs(a).length}</span></div>
    <div class="kv"><span>jobs closed</span><span>${done}</span></div>
    <div class="kv"><span>this week</span><span>${money(a.spent_week)}</span></div>`;
  body.append(facts);

  // What the business it works for is, as far as anyone has said. Only when
  // something has been said: an empty card here would teach nobody anything.
  const biz = (state.businesses || []).find(x => x.name === a.project);
  if (biz && biz.profile && Object.values(biz.profile).some(v => (v || "").trim())) {
    const wf = document.createElement("div"); wf.className = "card"; wf.style.marginTop = "10px"; wf.dataset.k = "worksfor";
    wf.innerHTML = `<div class="worksforhead">${bizIcon(biz, 30)}<div><div class="label" style="margin:0">Works for ${esc(bizName(biz))}</div>
      <div class="capsub">As described on the business's page.</div></div></div>`;
    for (const [key, label] of ABOUT_FIELDS) {
      const v = (biz.profile[key] || "").trim();
      if (!v) continue;
      const row = document.createElement("div"); row.className = "aboutrow";
      row.innerHTML = `<div class="setname">${esc(label)}</div><div class="aboutval">${key === "website"
        ? `<a href="${esc(v)}" target="_blank" rel="noreferrer">${esc(v)}</a>` : esc(v).replace(/\n/g, "<br>")}</div>`;
      wf.append(row);
    }
    const go = document.createElement("div"); go.className = "btns";
    go.append(button("Open " + bizName(biz), "quiet", () => { view = "biz"; bizSel = biz.name;
      draw(); }));
    wf.append(go);
    body.append(wf);
  }

  const tabs = document.createElement("div");
  tabs.className = "btns"; tabs.style.margin = "0 0 4px";
  const nJobs = (a.jobs || []).length;
  const live = openJobs(a).length;
  tabs.append(button("Profile", agentTab === "profile" ? "on" : "quiet",
    () => { agentTab = "profile"; draw(); }));
  tabs.append(button(`Jobs${live ? " (" + live + ")" : ""}`, agentTab === "jobs" ? "on" : "quiet",
    () => { agentTab = "jobs"; draw(); }));
  const nRoutines = (a.routines || []).length;
  tabs.append(button(`Routines${nRoutines ? " (" + nRoutines + ")" : ""}`, agentTab === "routines" ? "on" : "quiet",
    () => { agentTab = "routines"; draw(); }));
  tabs.append(button(`History (${nJobs})`, agentTab === "history" ? "on" : "quiet",
    () => { agentTab = "history"; draw(); }));
  // Called Desk, because that is what it is: the folder this agent keeps between
  // jobs. Named "Files" it read as an implementation detail, and the one thing
  // worth looking at - what the agent decided to hold on to - was behind a word
  // nobody would click for that.
  tabs.append(button("Desk", agentTab === "files" ? "on" : "quiet",
    () => { agentTab = "files"; draw(); }));
  tabs.dataset.k = "agenttabs";
  body.append(tabs);

  if (agentTab === "files") {
    body.append(folderCard("agent:" + a.id, "Its desk",
      `What ${esc(a.name)} keeps between jobs: what it learned, formats it settled `
      + `on, results worth having again. This survives every job — a job's own `
      + `folder does not. You can leave it something only it needs here, and `
      + `nothing in it is shared with other agents.`));
    if ((a.grants || []).includes("business-files")) {
      const owner = (state.businesses || []).find(x => x.name === a.project) || { name: a.project, label: a.biz };
      body.append(folderCard("biz:" + a.project, "The business's shared folder", sharedFolderHelp(owner, a)));
    }
    return;
  }
  if (agentTab === "jobs") { drawJobs(a, body); return; }
  if (agentTab === "routines" && typeof drawRoutines === "function") { drawRoutines(a, body); return; }
  if (agentTab === "history") { drawHistory(a, body); return; }

  body.append(editCard(a, "job", "What it does",
    "One line. It is what the roster and the topic header show.", a.job, 2));
  body.append(editCard(a, "voice", "How it talks",
    "Manner only — brisk, warm, dry, whatever suits. It changes nothing it is allowed to do, which is why it is not part of the rules.",
    a.voice, 3));
  body.append(editCard(a, "operates", "How it operates",
    "Its standing rules — how to work, what to check, and what it must never do. The agent reads this before every step.",
    a.operates, 10));

  const admin = document.createElement("div"); admin.className = "card"; admin.style.marginTop = "10px";
  admin.innerHTML = `<div class="label">The agent itself</div>`;
  const names = (state.businesses || []).map(b => [b.name, b.label || b.name]);
  if (names.length > 1) {
    admin.append(choiceRow("Works for", "Its finished jobs keep the business they were done for.",
      names, a.project || a.biz, v => act("agent-move", a.id, v)));
  }
  const arow = document.createElement("div"); arow.className = "setrow";
  arow.innerHTML = `<div class="setmain"><div class="setname">Name and removal</div>
    <div class="capsub">Deleting needs every job closed first. Finished jobs stay in the record — deleting somebody does not undo what they did.</div></div>`;
  const abtns = document.createElement("div"); abtns.className = "btns"; abtns.style.marginLeft = "auto";
  abtns.append(button("Rename", "quiet", () => {
    const v = prompt("What should it be called?", a.name);
    if (v && v.trim()) act("name", a.id, v.trim());
  }));
  abtns.append(button("Delete agent", "danger", () => {
    if (openJobs(a).length) { toast(`${a.name} still has work open.`); return; }
    if (confirm(`Delete ${a.name}? Its finished jobs stay in the record. This cannot be undone.`))
      act("agent-delete", a.id);
  }));
  arow.append(abtns); admin.append(arow);
  if (devMode()) admin.append(devRow("agent", a.id, a.dev));
  body.append(admin);

  const plan = (state.workflows || []).find(w => w.id === a.id + "-work");
  if (plan && plan.plan?.length && typeof flowDiagram === "function") {
    const how = document.createElement("div");
    how.className = "card"; how.style.marginTop = "10px"; how.dataset.k = "howitworks";
    how.innerHTML = `<div class="label">How it works</div>
      <div class="help">The steps it follows. The ones marked wait for your approval before they run.</div>`;
    how.append(flowDiagram(plan.plan.map(p => ({ title: p.id.replace(/-/g, " "), detail: p.do, gate: p.gate })), null, false));
    body.append(how);
  }

  const looks = document.createElement("div");
  looks.className = "card"; looks.style.marginTop = "10px"; looks.dataset.k = "looks";
  looks.innerHTML = `<div class="label">How it looks</div>`;
  looks.append(lookEditor(a.id, look(a), next => act("look", a.id, JSON.stringify(next))));
  body.append(looks);

  const skills = document.createElement("div"); skills.className = "card"; skills.style.marginTop = "10px";
  skills.innerHTML = `<div class="label">Skills</div>
    <div class="help">What it knows how to do. A skill reaches nothing on its own, but one that acts on the world can still be gated.</div>`;
  skills.append(capList(a, "skill", "No skills exist yet. <code>knockbot cap add</code> makes one."));
  body.append(skills);

  const conns = document.createElement("div"); conns.className = "card"; conns.style.marginTop = "10px";
  conns.innerHTML = `<div class="label">Connections</div>
    <div class="help">What it can reach. Granting one hands over real access, so each says what has to happen first.</div>`;
  conns.append(capList(a, "connection", "No connections exist yet. Creating one handles keys, so it stays at the desk: <code>knockbot cap add</code>."));
  body.append(conns);

  body.append(chatStartCard(a));
  if ((a.grants || []).includes("hand-off")) body.append(handoffCard(a));
}

// What happens when you ask this one for something in conversation.
//
// "Yes, do that" followed by a button labelled "Start it" is the same yes asked
// for twice, and it is most of what made talking to an agent feel like filling
// in a form. Per agent, and off by default, for the reason the handoff terms are:
// an agent that makes its own jobs can spend without anybody deciding to.
function chatStartCard(a) {
  const card = document.createElement("div");
  card.className = "card"; card.style.marginTop = "10px"; card.dataset.k = "chatstart";
  card.innerHTML = `<div class="label">When you ask it for something</div>
    <div class="help">Either way the job has the same step budget and the same spend
    ceiling, and anything going out of the building still stops at the gate. This only
    decides who presses.</div>`;
  card.append(choiceRow("Work asked for in the chat",
    a.chat_start
      ? "It answers and gets on with it. Right for the ones you talk to like a colleague."
      : "It says what it would do and waits for you to press Start it.", [
      ["offer", "Offer it to me first"], ["start", "Just get on with it"],
    ], a.chat_start ? "start" : "offer",
    v => act("chat-start", a.id, v === "start" ? "on" : "off")));
  return card;
}

// Who this agent may give work to, and on what terms.
//
// The skill says it may hand work over at all; this says to whom, how many a
// day, and whether a person still presses the button. Set per agent, so a
// watcher can pass findings to a writer automatically while an orchestrator's
// jobs still wait for you.
function handoffCard(a) {
  const card = document.createElement("div");
  card.className = "card"; card.style.marginTop = "10px"; card.dataset.k = "handoff";
  const h = a.handoff || { to: [], start: false, max: 10 };
  const others = agents().filter(o => o.id !== a.id && (o.project || o.biz) === (a.project || a.biz));
  card.innerHTML = `<div class="label">Hands work to</div>
    <div class="help">Work ${esc(a.name)} finds that belongs to a colleague becomes that colleague's job.
    It goes through their list in order, and pausing or holding them still holds it.</div>`;

  if (!others.length) {
    card.append(Object.assign(document.createElement("div"), { className: "capsub",
      textContent: "Nobody else works for this business yet." }));
    return card;
  }
  const save = next => act("handoff", a.id, JSON.stringify({ ...h, ...next }));

  const who = document.createElement("div"); who.className = "chips"; who.dataset.k = "handto";
  for (const o of others) {
    const on = (h.to || []).includes(o.id);
    const c = document.createElement("button");
    c.className = "chip" + (on ? " on" : "");
    c.innerHTML = `${icon(o.id, 16, look(o))} ${esc(o.name)}`;
    c.onclick = () => save({ to: on ? h.to.filter(x => x !== o.id) : [...(h.to || []), o.id] });
    who.append(c);
  }
  card.append(who);

  card.append(choiceRow("When it hands something over",
    "Starting it straight away is real orchestration — and real spend with nobody in between.", [
      ["offer", "Offer it to me first"], ["start", "Start it straight away"],
    ], h.start ? "start" : "offer", v => save({ start: v === "start" })));

  card.append(choiceRow("At most, each day", h.max < 0
      ? "No limit: right for an orchestrator whose whole job is making jobs — and nothing stops a loop but you."
      : "The number at which a loop stops being a loop and becomes a bill.", [
    ["3", "3"], ["10", "10"], ["25", "25"], ["-1", "No limit"],
  ], String(h.max || 10), v => save({ max: Number(v) })));

  if (!(h.to || []).length) {
    card.append(Object.assign(document.createElement("div"), { className: "capsub", style: "margin-top:6px",
      textContent: "Nobody picked yet, so it hands nothing over." }));
  }
  return card;
}

// Asking for work. Without this the viewer could watch, answer and approve but
// never ask for anything, which makes Telegram compulsory by the back door.
let newJobFor = "", jobFlow = "", jobEvery = "";
let jobDraft = { title: "", brief: "" }, jobWhy = "";

function newJobForm(a) {
  const form = document.createElement("div");
  form.className = "form" + arriving('[data-k="newjob"] .form');
  if (jobWhy) {
    const bad = document.createElement("div");
    bad.className = "why" + arriving('[data-k="newjob"] .why');
    bad.dataset.k = "why";
    bad.textContent = jobWhy;
    form.append(bad);
  }
  // Only the recipes written for this business, and never the engine's own
  // test workflows unless you go looking for them.
  const flows = (state.workflows || []).filter(w =>
    !w.tool && (!w.project || w.project === (a.project || a.biz)));
  const chosen = flows.find(w => w.id === jobFlow);

  const title = field("What is it", chosen
    ? "Optional — it takes the workflow's name if you leave it."
    : "One line. It is what the list and the knock will call it.", 1);
  title.input.value = jobDraft.title;
  title.input.oninput = e => { jobDraft.title = e.target.value; };
  const brief = field(chosen ? "Anything to add" : "The brief", chosen
    ? "The workflow already says how the work goes. This is for what is different about this run — which topic, which month, what to leave alone."
    : "What to work from, what done looks like, and what not to touch. An agent given a title invents the rest, which is expensive and usually wrong.", 6);
  brief.input.value = jobDraft.brief;
  brief.input.oninput = e => { jobDraft.brief = e.target.value; };
  form.append(title, brief);

  if (flows.length) {
    form.append(choiceRow("How it should work",
      "A workflow is a recipe: fixed steps, its own checkpoints, and a loop it cannot run away with. Without one, the agent works out the shape of the job from your brief.",
      [["", "Work from the brief"]].concat(flows.map(w => [w.id, w.name || w.id])),
      jobFlow, v => { jobFlow = v; draw(); }));
    if (chosen) {
      const note = document.createElement("div"); note.className = "capsub";
      note.dataset.k = "flownote";
      note.style.margin = "2px 0 6px";
      note.textContent = `${chosen.summary} — ${chosen.steps} steps` +
        (chosen.gates ? `, ${chosen.gates} of them wait for you` : ", none of them wait for you");
      form.append(note);
    }
  }
  form.append(choiceRow("Repeat", "A repeating job comes back on its own once this one is done.", [
    ["", "Once"], ["Monday 08:00", "Weekly, Monday"], ["day 08:00", "Every day"],
  ], jobEvery, v => { jobEvery = v; draw(); }));

  const btns = document.createElement("div"); btns.className = "btns";
  btns.dataset.k = "formbtns";
  btns.append(button("Give it the job", "pri", async () => {
    jobDraft = { title: title.val(), brief: brief.val() };
    const { ok, why } = await act("job-new", a.id, JSON.stringify({
      title: jobDraft.title, brief: jobDraft.brief, workflow: jobFlow, every: jobEvery,
    }));
    jobWhy = ok ? "" : why;
    if (ok) { newJobFor = ""; jobFlow = ""; jobEvery = ""; jobDraft = { title: "", brief: "" }; }
    draw();
  }));
  btns.append(button("Cancel", "quiet", () => {
    newJobFor = ""; jobWhy = ""; jobDraft = { title: "", brief: "" }; draw();
  }));
  form.append(btns);
  if (form.classList.contains("in")) setTimeout(() => title.input.focus(), 0);
  return form;
}

// ------------------------------------------------------------- businesses

// A business is a bot, a group and the agents in it. Setting one up needs a bot
// token, which is a credential - and credentials never go through a chat. This
// screen is where that rule leaves somewhere to type it: it runs on your
// machine, and answers 404 to anything arriving through the tunnel.
let newBiz = false, newAgentIn = "", connecting = "", editingBiz = "";
// Which business is open, and which of its agents have been unfolded. A list
// that starts compressed shows you the shape of the business; opening one is
// asking about that one, and nothing else moves.
let bizSel = "", openAgents = new Set(), bizJobsOpen = new Set();
let editingAbout = "";

// What the shared folder is for and how it is used - said where the folder is,
// because a folder with no explanation gets used as a dumping ground or not at all.
function sharedFolderHelp(b, agent) {
  const name = esc(bizName(b));
  const who = agent
    ? `${esc(agent.name)} has been given it, so it can read and write everything here.`
    : `Only agents given <b>The business's shared folder</b> (a built-in connection, granted on the agent's page) can reach it; the others cannot see it at all.`;
  return `<div class="sharedhelp">
    <p><b>What it is for.</b> Reference material every agent in ${name} should be able to use — the things you would otherwise paste into each job:
      a price list, a style or tone guide, product details, brand assets, templates, examples of past work. Nothing here belongs to a single job, so it lasts.</p>
    <p><b>Who can use it.</b> ${who} It is <span class="mono">shared/</span> inside the business's folder; each job's working copy and each agent's own folder are kept apart from it.</p>
    <p><b>How it is used.</b> Add files here, or drop them on this card. An agent reads them when a job calls for it — say so in the job or in the agent's rules, e.g. "use the price list in the shared folder".
      Agents can write here too, for something every agent should have; an agent's working notes belong in its own folder instead.</p>
    <p><b>Acting on changes.</b> To have an agent start work when something arrives or changes here, give it a routine and point <b>Only start when</b> at the file or folder.</p>
  </div>`;
}

// A business's face: its logo, a monogram, or - until somebody chooses - the
// mark derived from its name, the same way an agent starts.
function bizIcon(b, size) {
  const lk = b.look || {};
  if (lk.kind === "logo" && lk.logo) {
    return `<img class="bizlogo" src="${esc(lk.logo)}" width="${size}" height="${size}" alt="" style="width:${size}px;height:${size}px">`;
  }
  if (lk.kind === "monogram" && lk.letters) {
    const letters = esc(lk.letters.slice(0, 3));
    const fs = letters.length === 1 ? 52 : letters.length === 2 ? 40 : 30;
    return `<svg class="bizmono" width="${size}" height="${size}" viewBox="0 0 100 100" aria-hidden="true">
      <rect x="4" y="4" width="92" height="92" rx="22" fill="${esc(lk.colour || "#6a6a72")}"/>
      <text x="50" y="52" text-anchor="middle" dominant-baseline="central" font-size="${fs}" font-weight="700"
        font-family="ui-sans-serif,system-ui,sans-serif" fill="#fff" letter-spacing="-1">${letters}</text></svg>`;
  }
  return icon("biz:" + b.name, size);
}

// Straight to an agent's conversation, from anywhere.
function openAgentChat(agentID, jobID) {
  switchAgent(agentID); selJob = jobID || null; sideOpen = !!jobID; view = "work"; lastChatFor = "";
    draw();
}

const ABOUT_FIELDS = [
  ["about", "What it is", "One or two sentences — what the business is, the way you would say it to someone new.", 2],
  ["offers", "What it offers", "Its products or services.", 2],
  ["audience", "Who it is for", "Its customers or readers.", 2],
  ["voice", "How it sounds", "Warm and plain, dry and technical — whatever fits.", 1],
  ["website", "Website", "", 1],
  ["notes", "What every agent here should know", "The things you would otherwise repeat to each one.", 3],
];

// A business's work in flight: every agent's jobs that are not finished and not
// filed away. A failed job stays - it still needs someone to look at it.
function bizOpenJobs(b) {
  return (b.agents || []).flatMap(a => (a.jobs || [])
    .filter(j => !j.closed && j.status !== "done" && j.status !== "cancelled")
    .map(j => ({ a, j })))
    .sort((x, y) => (RANK[x.j.status] ?? 9) - (RANK[y.j.status] ?? 9));
}

// "Jobs (3)", folded, opening into the list. Clicking a job takes you to that
// agent's conversation with the job open beside it.
function bizJobsFold(b) {
  const wrap = document.createElement("div"); wrap.className = "bizjobs"; wrap.dataset.k = "bizjobs:" + b.name;
  const list = bizOpenJobs(b);
  const open = bizJobsOpen.has(b.name);
  const t = button(`${open ? "▾" : "▸"} Jobs (${list.length})`, open ? "on" : "quiet", () => {
    open ? bizJobsOpen.delete(b.name) : bizJobsOpen.add(b.name); draw();
  });
  t.onclick = e => { e.stopPropagation(); open ? bizJobsOpen.delete(b.name) : bizJobsOpen.add(b.name); draw(); };
  wrap.append(t);
  if (open) {
    const box = document.createElement("div");
    box.className = "bizjoblist" + arriving(`[data-k="bizjobs:${b.name}"] .bizjoblist`);
    if (!list.length) box.append(Object.assign(document.createElement("div"), { className: "capsub", textContent: "Nothing in flight." }));
    for (const { a, j } of list) {
      const row = document.createElement("button"); row.className = "bizjob"; row.dataset.k = "bj:" + j.id;
      row.innerHTML = `${icon(a.id, 22, look(a), moodOf(a))}
        <span class="histmain"><span class="histtitle">${esc(j.title)}</span>
          <span class="capsub">${esc(a.name)} · ${esc(j.status)}${j.step ? " · " + esc(j.step) : ""}${j.spent ? " · " + money(j.spent) : ""}</span></span>
        <span class="dot ${cls(stateOf(j))}"></span>`;
      row.onclick = e => {
        e.stopPropagation();
        switchAgent(a.id); selJob = j.id; sideView = "job"; sideOpen = true; view = "work"; lastChatFor = "";
                draw();
      };
      box.append(row);
    }
    wrap.append(box);
  }
  return wrap;
}

const bizName = b => b.label || b.name;

// The card is a summary you can click. Everything you can change about a
// business lives on its own page, so a list of businesses stays a list.
function bizCard(b) {
  const card = document.createElement("div");
  card.className = "card bizcard"; card.dataset.k = "biz:" + b.name;
  card.style.marginTop = "10px";
  const list = b.agents || [];
  const jobs = list.flatMap(a => (a.jobs || []).map(j => ({ ...j, agent: a })));
  const open = jobs.filter(j => !j.closed);
  const waiting = open.filter(needsAnswer);
  const busy = open.some(j => j.status === "running");
  const spent = list.reduce((n, a) => n + (a.spent_week || 0), 0);
  const onTg = !!b.bot, paired = !!b.chat_id;
  // notes, not about: a business had six description fields and four of them
  // reached no bot's prompt, so they were retired on 2026-10-05. notes is the one
  // that stays and the only one left to put here.
  const about = (b.profile || {}).notes || "";
  const site = (b.profile || {}).website || "";

  card.innerHTML = `<div class="bizhead">
      <span class="bizface">${bizIcon(b, 46)}</span>
      <span class="bizmain">
        <span class="biztitle"><span class="t">${esc(bizName(b))}</span>
          <span class="dot ${busy ? "d-running" : waiting.length ? "d-waiting-on-you" : "d-done"}"></span></span>
        <span class="capsub">${about ? esc(about.length > 140 ? about.slice(0, 137) + "…" : about)
          : `<span class="mono">${esc(b.name)}</span> · nothing noted yet`}</span>
      </span>
    </div>
    <div class="bizstats">
      <span><b>${list.length}</b> agent${list.length === 1 ? "" : "s"}</span>
      <span><b>${open.length}</b> open job${open.length === 1 ? "" : "s"}</span>
      ${waiting.length ? `<span class="warnstat"><b>${waiting.length}</b> waiting on you</span>` : ""}
      <span><b>${b.routines || 0}</b> routine${b.routines === 1 ? "" : "s"}</span>
      <span><b>${money(spent)}</b> this week</span>
    </div>
    <div class="line">${onTg
      ? (paired ? "Telegram @" + esc(b.bot) + " · " + (b.forum ? b.topics + " topic" + (b.topics === 1 ? "" : "s") : "topics are off")
                : "Telegram @" + esc(b.bot) + " · group not paired")
      : "Not on Telegram — knocks arrive here"}${b.report ? " · report " + esc(b.report) : ""}${
        site ? ` · <a href="${esc(site)}" target="_blank" rel="noreferrer">${esc(site.replace(/^https?:\/\//, "").replace(/\/$/, ""))}</a>` : ""}</div>`;
  card.querySelector(".bizhead").onclick = () => { bizSel = b.name; draw(); };

  // Who works here, each one a way into its conversation.
  if (list.length) {
    const faces = document.createElement("div"); faces.className = "bizfaces"; faces.dataset.k = "faces";
    for (const a of list) {
      const f = document.createElement("button"); f.className = "bizface-agent";
      const w = openQuestions(a);
      f.innerHTML = `${icon(a.id, 28, look(a), moodOf(a))}<span>${esc(a.name)}</span>${w ? `<i class="badge">${w}</i>` : ""}`;
      f.title = a.job || a.name;
      f.onclick = () => openAgentChat(a.id);
      faces.append(f);
    }
    card.append(faces);
  }

  // Half-finished Telegram is worth saying on the card, but the setup itself
  // belongs in one place. Showing the code here and the button that made it on
  // the business page is exactly how it came to look like nothing happened.
  if (b.bot && !b.chat_id) {
    const w = document.createElement("div");
    w.className = "pair" + arriving(`[data-k="biz:${b.name}"] .pair`);
    w.innerHTML = `<b>Telegram is not finished</b>
      <b>@${esc(b.bot)}</b> has no group yet, so ${esc(bizName(b))} knocks here at the desk.`;
    const go = document.createElement("div"); go.className = "btns";
    go.append(button("Finish connecting", "pri",
      () => { bizSel = b.name; connecting = b.name; draw(); }));
    w.append(go);
    card.append(w);
  }

  const btns = document.createElement("div"); btns.className = "btns";
  btns.append(button("Open", "pri", () => { bizSel = b.name; draw(); }));
  if (waiting.length) {
    const first = waiting[0];
    btns.append(button(waiting.length === 1 ? "Answer " + first.agent.name : `Answer (${waiting.length})`, "",
      () => openAgentChat(first.agent.id, first.id)));
  }
  btns.append(button("New agent", "quiet", () => openWizard(b.name)));
  btns.append(button("Edit details", "quiet", () => { bizSel = b.name; editingAbout = b.name; draw(); }));
  if (state.local) btns.append(button("Open in Files", "quiet", () => act("folder-reveal", "business:" + b.name, "")));
  card.append(btns);
  card.append(bizJobsFold(b));
  return card;
}

// What the business is, as filled in. Read-only until you press Edit; empty
// fields are not shown at all.
function aboutCard(b) {
  const card = document.createElement("div");
  card.className = "card"; card.style.marginTop = "10px"; card.dataset.k = "bizabout";
  const prof = b.profile || {};
  card.innerHTML = `<div class="label">About ${esc(bizName(b))}</div>`;

  if (editingAbout === b.name) {
    const form = document.createElement("div"); form.className = "form" + arriving('[data-k="bizabout"] .form');
    form.append(Object.assign(document.createElement("div"), { className: "help",
      textContent: "All optional. Whatever you fill in is shown here and on each of its agents' pages. Leave a box empty and it is not shown anywhere." }));
    const vals = {};
    for (const [key, label, help, rows] of ABOUT_FIELDS) {
      const f = field(label, help, rows);
      f.input.value = prof[key] || "";
      if (key === "website") f.input.placeholder = "example.com";
      vals[key] = f;
      form.append(f);
    }
    const btns = document.createElement("div"); btns.className = "btns";
    btns.append(button("Save", "pri", async () => {
      const out = {};
      for (const [key] of ABOUT_FIELDS) out[key] = vals[key].val();
      const { ok } = await act("business-profile", b.name, JSON.stringify(out));
      if (ok) { editingAbout = ""; draw(); }
    }));
    btns.append(button("Cancel", "quiet", () => { editingAbout = ""; draw(); }));
    form.append(btns);
    card.append(form);
    return card;
  }

  const filled = ABOUT_FIELDS.filter(([key]) => (prof[key] || "").trim());
  if (!filled.length) {
    card.append(Object.assign(document.createElement("div"), { className: "capsub",
      textContent: "Nothing described yet. A sentence about what it is and who it is for helps anyone looking at this business, and shows on each of its agents' pages." }));
  } else {
    for (const [key, label] of filled) {
      const row = document.createElement("div"); row.className = "aboutrow";
      const v = prof[key];
      row.innerHTML = `<div class="setname">${esc(label)}</div><div class="aboutval">${key === "website"
        ? `<a href="${esc(v)}" target="_blank" rel="noreferrer">${esc(v)}</a>` : esc(v).replace(/\n/g, "<br>")}</div>`;
      card.append(row);
    }
  }
  const btns = document.createElement("div"); btns.className = "btns";
  btns.append(button(filled.length ? "Edit details" : "Describe it", filled.length ? "quiet" : "pri",
    () => { editingAbout = b.name; draw(); }));
  card.append(btns);
  return card;
}

// Choosing how a business looks: its own mark, a monogram, or a logo.
function bizLookCard(b) {
  const card = document.createElement("div");
  card.className = "card"; card.style.marginTop = "10px"; card.dataset.k = "bizlook";
  const lk = b.look || {};
  card.innerHTML = `<div class="label">How it looks</div>`;
  const kind = lk.kind || "";

  card.append(choiceRow("Its icon", "", [
    ["", "Its own mark"], ["monogram", "Letters"], ["logo", "A logo"],
  ], kind, async v => {
    if (v === "") { await act("business-look", b.name, JSON.stringify({ kind: "" })); return; }
    if (v === "monogram") {
      const letters = lk.letters || bizName(b).split(/\s+/).map(w => w[0] || "").join("").slice(0, 2).toUpperCase() || "B";
      await act("business-look", b.name, JSON.stringify({ kind: "monogram", letters, colour: lk.colour || PICKABLE[0] }));
      return;
    }
    if (v === "logo") {
      if (lk.has_logo) await act("business-look", b.name, JSON.stringify({ kind: "logo" }));
      else card.querySelector('input[type="file"]').click();
    }
  }));

  if (kind === "monogram") {
    const letters = field("Letters", "One to three.", 1);
    letters.input.value = lk.letters || ""; letters.input.maxLength = 3;
    const cols = document.createElement("div"); cols.className = "swatches";
    for (const c of PICKABLE) {
      const sw = document.createElement("button");
      sw.className = "swatch" + (lk.colour === c ? " on" : ""); sw.style.background = c; sw.title = c;
      sw.onclick = () => act("business-look", b.name, JSON.stringify({ kind: "monogram", letters: letters.val() || lk.letters, colour: c }));
      cols.append(sw);
    }
    const row = document.createElement("div"); row.className = "btns";
    row.append(button("Use these letters", "", () =>
      act("business-look", b.name, JSON.stringify({ kind: "monogram", letters: letters.val(), colour: lk.colour || PICKABLE[0] }))));
    card.append(letters, cols, row);
  }

  const pick = document.createElement("input");
  pick.type = "file"; pick.accept = "image/png,image/jpeg,image/gif,image/webp"; pick.style.display = "none";
  pick.onchange = async () => {
    const file = pick.files[0];
    if (!file) return;
    const data = await new Promise(done => {
      const fr = new FileReader();
      fr.onload = () => done(String(fr.result).split(",")[1] || "");
      fr.readAsDataURL(file);
    });
    const { ok } = await act("business-logo", b.name, JSON.stringify({ data }));
    if (ok) toast("Logo saved.");
  };
  card.append(pick);
  if (kind === "logo") {
    const row = document.createElement("div"); row.className = "btns";
    row.append(button("Upload a different logo", "", () => pick.click()));
    row.append(Object.assign(document.createElement("span"), { className: "capsub", style: "align-self:center",
      textContent: "PNG, JPEG, GIF or WebP, under 2 MB. Square looks best." }));
    card.append(row);
  }
  return card;
}

// Everything you can change about a business, on its own page.
function bizAdmin(b) {
  const card = document.createElement("div");
  card.className = "card"; card.style.marginTop = "10px"; card.dataset.k = "bizadmin";
  card.innerHTML = `<div class="label">The business itself</div>`;
  const onTg = !!b.bot, paired = !!b.chat_id;

  if (onTg) {
    card.append(choiceRow("Weekly spend report", "Sent to the group, with the week's cost per agent.", [
      ["Tuesday 08:00", "Tuesday"], ["Monday 08:00", "Monday"], ["Friday 17:00", "Friday"], ["off", "None"],
    ], b.report || "off", v => act("business-report", b.name, v)));
  }

  const row = document.createElement("div"); row.className = "setrow";
  row.innerHTML = `<div class="setmain"><div class="setname">Name, Telegram and removal</div>
    <div class="capsub">The id it was made with never changes — it is in every job and every workspace path.
    Deleting needs the business empty first.</div></div>`;
  const btns = document.createElement("div"); btns.className = "btns"; btns.style.marginLeft = "auto";
  // One button, and it opens the setup itself. It used to mint a pairing code
  // here and draw it on the businesses list, which reads as nothing happening.
  btns.append(button(connecting === b.name ? "Close setup"
    : !onTg ? "Connect Telegram" : !paired ? "Finish connecting" : "Check the connection",
    onTg && paired ? "quiet" : "", () => {
      connecting = connecting === b.name ? "" : b.name; draw();
    }));
  btns.append(button("Rename", "quiet", () => {
    editingBiz = editingBiz === b.name ? "" : b.name; draw();
  }));
  if (onTg) btns.append(button("Disconnect", "quiet", () => {
    if (confirm(`Take ${bizName(b)} off Telegram? Its agents, jobs and history are untouched — knocks arrive here instead.`))
      act("business-disconnect", b.name);
  }));
  btns.append(button("Delete", "danger", () => {
    if ((b.agents || []).length) { toast(`${bizName(b)} still has agents in it.`); return; }
    if (confirm(`Delete ${bizName(b)}? Its bot token is removed from this machine. This cannot be undone.`))
      { bizSel = ""; act("business-remove", b.name); }
  }));
  row.append(btns); card.append(row);

  if (editingBiz === b.name) {
    const f = document.createElement("div");
    f.className = "form" + arriving('[data-k="bizadmin"] .form');
    const label = field("What to call it", "Only ever shown. The id it was made with never changes.", 1);
    label.input.value = bizName(b);
    const r = document.createElement("div"); r.className = "btns";
    r.append(button("Save", "pri", () => {
      editingBiz = ""; act("business-label", b.name, label.val());
    }));
    r.append(button("Cancel", "quiet", () => { editingBiz = ""; draw(); }));
    f.append(label, r);
    card.append(f);
  }
  if (connecting === b.name) card.append(telegramSetup(b, { done: () => { connecting = ""; draw(); } }));
  return card;
}

function field(label, help, rows) {
  const wrap = document.createElement("label"); wrap.className = "field";
  wrap.dataset.k = "field:" + label;
  wrap.innerHTML = `<div class="setname">${label}</div><div class="capsub">${help}</div>`;
  const el = document.createElement(rows > 1 ? "textarea" : "input");
  el.className = "edit"; if (rows > 1) el.rows = rows;
  wrap.append(el); wrap.input = el;
  // Read what is on the screen. A redraw keeps the node you typed into and
  // throws away the one this closure was handed, so asking the closure for the
  // value silently gives you nothing.
  wrap.val = () => (liveField(wrap) || el).value.trim();
  wrap.set = v => { const n = liveField(wrap) || el; n.value = v; };
  return wrap;
}

// liveField finds the element on screen that corresponds to one built in a draw.
function liveField(wrap) {
  const k = wrap.dataset.k;
  if (!k) return null;
  const host = document.querySelector(`[data-k="${k.replace(/"/g, '\\"')}"]`);
  return host ? host.querySelector("input, textarea") : null;
}

// Connecting Telegram is a wizard because it is four things in order, and three
// of them happen in Telegram. The token is typed here and nowhere else: this is
// the desk, not a chat.
function connectForm(b, done) {
  const form = document.createElement("div");
  form.className = "form" + arriving(".form");
  form.innerHTML = `<div class="steps">
      <div><b>1</b> Message <b>@BotFather</b> and send <code>/newbot</code>. It gives you a token.</div>
      <div><b>2</b> Make a Telegram group for ${esc(bizName(b))}, and turn Topics on
        (group name → Edit → Topics), so each agent gets its own thread.</div>
      <div><b>3</b> Add the bot to the group and make it an admin with Manage Topics.
        Without admin it cannot see ordinary messages, and pairing looks broken.</div>
      <div><b>4</b> Paste the token here. We check it with Telegram, then give you a
        <code>/pair</code> code to send in the group.</div>
    </div>`;
  const tok = field("The bot token", "Written to this machine, owner-only, and never shown again.", 1);
  tok.input.type = "password"; tok.input.autocomplete = "off";
  form.append(tok);
  const btns = document.createElement("div"); btns.className = "btns";
  btns.append(button("Check and connect", "pri", async () => {
    const t = tok.val();
    if (!t) { toast("Paste the token BotFather gave you."); return; }
    const { ok } = await act("business-telegram", b.name, t);
    if (ok) { connecting = ""; if (done) done(true); else draw(); }
  }));
  btns.append(button("Cancel", "quiet", () => { connecting = ""; if (done) done(false); else draw(); }));
  form.append(btns);
  if (form.classList.contains("in")) setTimeout(() => tok.input.focus(), 0);
  return form;
}


// ------------------------------------------------------------- telegram setup

// One Telegram setup, wherever it is reached from: a business just created,
// the business page, or the agent wizard. One object in all three places
// because two copies drifted apart once already - the button that minted a
// pairing code lived on the business page and the code itself was drawn on the
// businesses list, so pressing it looked like nothing happened at all.
//
// Nothing here reports success from our own writes. Every line is what
// Telegram last answered: the group claimed, Topics on, the bot an admin that
// may manage topics, and a thread for each agent. Setup is finished when all
// of those are true, and not before.

let tgAsked = {};

// tgCheck asks the service to look at the group for real. Opening the setup
// runs one; the guard is because drawing is re-entrant - a check refreshes the
// state, which redraws this, which would ask again forever.
function tgCheck(name, force) {
  const now = Date.now();
  if (!force && tgAsked[name] && now - tgAsked[name] < 20000) return;
  tgAsked[name] = now;
  act("business-check", name);
}

function tgLine(ok, label, detail) {
  const row = document.createElement("div");
  row.className = "tgline" + (ok ? " good" : "");
  row.innerHTML = `<i>${ok ? "✓" : "✗"}</i><b>${esc(label)}</b><span>${detail || ""}</span>`;
  return row;
}

function telegramSetup(b, opts) {
  opts = opts || {};
  const box = document.createElement("div");
  box.className = "tgsetup" + arriving(`[data-k="tgsetup:${b.name}"]`);
  box.dataset.k = "tgsetup:" + b.name;
  const onTg = !!b.bot, paired = !!b.chat_id, c = b.check || null;
  const btns = document.createElement("div"); btns.className = "btns";

  // Step 1 - a bot of its own.
  if (!onTg) {
    box.innerHTML = `<div class="setname">Connect Telegram · step 1 of 3</div>
      <div class="capsub">${esc(bizName(b))} needs a bot of its own. Message
      <b>@BotFather</b>, send <code>/newbot</code>, and paste what it gives you.</div>`;
    box.append(connectForm(b, opts.done || (() => draw())));
    return box;
  }

  // Step 2 - the bot has to be in a group, and only a person can put it there.
  if (!paired) {
    box.innerHTML = `<div class="setname">Connect Telegram · step 2 of 3</div>
      <div class="capsub"><b>@${esc(b.bot)}</b> is live but has no group.
      One tap puts it in the group you pick and offers to make it an admin —
      leave <b>Manage Topics</b> ticked, or it cannot give an agent a thread.
      It will ask, in the group, whether that is ${esc(bizName(b))}'s.</div>`;
    if (b.invite) {
      const a = document.createElement("a");
      a.className = "btn pri"; a.href = b.invite; a.target = "_blank"; a.rel = "noopener";
      a.textContent = "Add @" + b.bot + " to a group";
      btns.append(a);
    }
    if (b.pair_code) {
      const w = document.createElement("div"); w.className = "pair";
      w.innerHTML = `<b>Or say so in the group</b>
        Send <code>/pair ${esc(b.pair_code)}</code> in ${esc(bizName(b))}'s group.
        The code keeps until you pair or cancel.
        <span class="capsub">Telegram has no way for a bot to make a group. If the
        picker does not offer a new one, make the group first, then come back.</span>`;
      box.append(w);
      btns.append(button("Stop waiting", "quiet", () => act("business-pair-cancel", b.name)));
    } else {
      btns.append(button("Rather type a code", "quiet", () => act("business-pair", b.name)));
    }
    box.append(btns);
    return box;
  }

  // Step 3 - paired is not connected. Ask Telegram what is actually true.
  tgCheck(b.name);
  const agents = (b.agents || []).length;
  const missing = (c && c.missing) || [];
  const ready = !!c && !c.err && c.forum && c.admin && c.manage_topics && !missing.length;

  box.innerHTML = `<div class="setname">Telegram · ${ready ? "connected" : "step 3 of 3"}</div>`;
  if (c && c.err) {
    box.append(tgLine(false, "Telegram", esc(c.err)));
  } else if (!c) {
    box.append(tgLine(false, "Checking", "asking Telegram about the group…"));
  } else {
    box.append(tgLine(true, "Group", esc(c.title || "paired") + " · @" + esc(b.bot)));
    // A basic group has no Topics setting at all, so "go and turn them on" sends
    // somebody looking for a control Telegram never drew. Say what is actually
    // wrong instead: the group is the wrong kind, and only a new one fixes it.
    const basic = c.kind && c.kind !== "supergroup";
    box.append(tgLine(c.forum, "Topics",
      c.forum ? "on — each agent gets its own thread"
        : basic ? "impossible in this group — it is a basic group, and Telegram only offers "
          + "Topics on a supergroup. Make a <b>new group</b>, turn <b>Topics</b> on in it, "
          + "then pair that one. Every agent shares one thread until you do."
          : "off, so every agent shares one thread. Turn them on: <b>group name → Edit → Topics</b>"));
    box.append(tgLine(c.admin && c.manage_topics, "The bot",
      !c.admin ? "not an admin, so it cannot see ordinary messages. Make <b>@" + esc(b.bot) + "</b> an admin."
        : c.manage_topics ? "an admin, and may manage topics"
          : "an admin, but without <b>Manage Topics</b> — it cannot make an agent a thread"));
    box.append(tgLine(!missing.length, "Agents",
      !agents ? "none yet — the first one made gets a topic"
        : missing.length ? esc(missing.join(", ")) + " still without a topic"
          : agents + (agents === 1 ? " agent has its own topic" : " agents have their own topics")));
    const when = document.createElement("div");
    when.className = "capsub"; when.textContent = "Last checked " + (c.at || "just now") + ".";
    box.append(when);
  }
  btns.append(button(ready ? "Check again" : "I have done that — check again", ready ? "quiet" : "pri",
    () => tgCheck(b.name, true)));
  if (!ready) btns.append(button("Use a different group", "quiet", () => act("business-pair", b.name)));
  box.append(btns);
  if (ready && opts.done) {
    btns.append(button("Done", "pri", () => opts.done(true)));
  }
  return box;
}

let agentWhy = "";

function newAgentForm(b) {
  const form = document.createElement("div");
  form.className = "form" + arriving(".form");
  if (agentWhy) {
    const bad = document.createElement("div");
    bad.className = "why"; bad.dataset.k = "why"; bad.textContent = agentWhy;
    form.append(bad);
  }
  const id = field("Its id", "One word, lower case. It never changes.", 1);
  const job = field("Its one main job", "One line — \"bookkeeping and invoice chasing\".", 1);
  const ops = field("How it operates", "Travels with every job it ever runs, so write the limits here rather than assuming them. Say what it must never do.", 6);
  form.append(id, job, ops);
  const btns = document.createElement("div"); btns.className = "btns";
  btns.append(button("Create agent", "pri", async () => {
    const { ok, why } = await act("agent-new", b.name, JSON.stringify({
      id: id.val(), job: job.val(), operates: ops.val(),
    }));
    agentWhy = ok ? "" : why;
    if (ok) newAgentIn = "";
    draw();
  }));
  btns.append(button("Cancel", "quiet", () => { newAgentIn = ""; agentWhy = ""; draw(); }));
  form.append(btns);
  if (form.classList.contains("in")) setTimeout(() => id.input.focus(), 0);
  return form;
}

function newBizForm() {
  const form = document.createElement("div"); form.className = "card"; form.style.marginTop = "10px";
  form.innerHTML = `<div class="label">A new business</div>
    <div class="help">A business is a name, the agents in it, and the work they do. Telegram is optional —
    connect it afterwards if you want knocks on your phone.</div>`;
  const id = field("Its id", "One word, lower case. Every job and every workspace path carries it, so it never changes.", 1);
  const label = field("What to call it", "Optional. Shown instead of the id.", 1);
  form.append(id, label);
  const btns = document.createElement("div"); btns.className = "btns";
  btns.append(button("Create it", "pri", async () => {
    const n = id.val();
    if (!n) { toast("It needs an id."); return; }
    const { ok } = await act("business-add", n, label.val());
    // Straight on into Telegram rather than back to a list: a business is not
    // finished until it can reach you, and a separate screen for that is the
    // step people never come back for. Skipping is one button away.
    if (ok) { newBiz = false; bizSel = n; connecting = n; draw(); }
  }));
  btns.append(button("Cancel", "quiet", () => { newBiz = false; draw(); }));
  form.append(btns);
  if (form.classList.contains("in")) setTimeout(() => id.input.focus(), 0);
  return form;
}

// One agent, folded. Open it and you get its work without leaving the business.
function agentRow(b, a) {
  const jobs = a.jobs || [], open = openAgents.has(a.id);
  const needs = jobs.filter(needsAnswer).length;
  const busy = jobs.some(j => j.status === "running");
  const live = jobs.filter(j => !j.closed);
  const el = document.createElement("div");
  el.className = "agrow" + (open ? " open" : "");
  el.dataset.k = "agrow:" + a.id;

  const head = document.createElement("button");
  head.className = "aghead";
  head.innerHTML = `<span class="fold">${open ? "▾" : "▸"}</span>` + icon(a.id, 26, look(a), moodOf(a)) +
    `<span class="histmain">
       <span class="histtitle">${esc(a.name)}</span>
       <span class="capsub">${esc(a.job)}</span>
     </span>
     <span class="agstate">
       <span class="dot ${a.paused ? "d-paused" : busy ? "d-running" : needs ? "d-waiting-on-you" : "d-done"}"></span>
       <span class="capsub">${a.paused ? "paused" : busy ? "working" : needs ? needs + " waiting on you" :
         live.length ? live.length + " on its list" : "idle"}</span>
     </span>`;
  head.onclick = () => {
    openAgents.has(a.id) ? openAgents.delete(a.id) : openAgents.add(a.id);
    draw();
  };
  el.append(head);

  if (open) {
    const inner = document.createElement("div");
    inner.className = "agbody" + arriving(`[data-k="agrow:${a.id}"] .agbody`);
    if (!live.length) {
      inner.innerHTML = `<div class="capsub">Nothing on ${esc(a.name)}'s list. ${jobs.length ? jobs.length + " job" + (jobs.length === 1 ? "" : "s") + " in its history." : ""}</div>`;
    } else {
      for (const j of live.sort((x, y) => (RANK[x.status] ?? 9) - (RANK[y.status] ?? 9))) {
        const row = document.createElement("div"); row.className = "agjob";
        row.innerHTML = `<span class="dot d-${j.status.replace(/ /g, "-")}"></span>
          <span class="histmain"><span class="histtitle">${esc(j.title)}</span>
            <span class="capsub">${esc(j.status)}${j.step ? " · " + esc(j.step) : ""}${j.spent ? " · " + money(j.spent) : ""}</span></span>
          <span class="id mono">${j.id}</span>`;
        row.onclick = () => { switchAgent(a.id); selJob = j.id; sideView = "job"; sideOpen = true; draw(); };
        inner.append(row);
      }
    }
    const btns = document.createElement("div"); btns.className = "btns";
    btns.append(button("Open " + a.name, "", () => {
      switchAgent(a.id); view = "agents"; agentTab = "profile";
            draw();
    }));
    btns.append(button("Talk to it", "", () => {
      switchAgent(a.id); view = "work";
            draw();
    }));
    btns.append(button(a.paused ? "Resume" : "Pause", "quiet", () => act("pause", a.id, a.paused ? "off" : "on")));
    inner.append(btns);
    el.append(inner);
  }
  return el;
}

function bizDetail(b) {
  const body = stage();
  $("title").textContent = bizName(b);
  $("sub").textContent = b.bot ? "@" + b.bot : "not on Telegram";
  $("headbtns").innerHTML = "";
  $("headbtns").append(button("← Businesses", "quiet", () => { bizSel = ""; draw(); }));

  const list = b.agents || [];
  const spent = list.reduce((n, a) => n + (a.spent_week || 0), 0);
  const openJ = list.reduce((n, a) => n + (a.jobs || []).filter(j => !j.closed).length, 0);
  const needs = list.reduce((n, a) => n + openQuestions(a), 0);

  const profile = document.createElement("div");
  profile.className = "profile" + arriving(".profile"); profile.dataset.k = "bizface";
  const about = (b.profile || {}).notes || "";
  profile.innerHTML = `<div class="ring bizring">${bizIcon(b, 84)}</div>
    <div class="pname">${esc(bizName(b))}</div>
    <div class="pjob">${about ? esc(about) : `<span class="mono">${esc(b.name)}</span>`}${b.chat_id ? " · paired" : b.bot ? " · not paired" : ""}</div>`;
  body.append(profile);

  const quick = document.createElement("div"); quick.className = "btns bizquick"; quick.dataset.k = "bizquick";
  quick.append(button("New agent", "pri", () => openWizard(b.name)));
  const waiting = list.flatMap(a => (a.jobs || []).filter(needsAnswer).map(j => ({ j, a })));
  if (waiting.length) quick.append(button(`Answer (${waiting.length})`, "", () => openAgentChat(waiting[0].a.id, waiting[0].j.id)));
  quick.append(button("Edit details", "quiet", () => { editingAbout = b.name; draw(); }));
  if (state.local) quick.append(button("Open the business in Files", "quiet", () => act("folder-reveal", "business:" + b.name, "")));
  body.append(quick);

  body.append(aboutCard(b));

  const facts = document.createElement("div");
  facts.className = "card"; facts.style.marginTop = "10px"; facts.dataset.k = "bizfacts";
  facts.innerHTML = `<div class="label">Where it stands</div>
    <div class="kv"><span>agents</span><span>${list.length}</span></div>
    <div class="kv"><span>jobs open</span><span>${openJ}${needs ? " · " + needs + " waiting on you" : ""}</span></div>
    <div class="kv"><span>this week</span><span>${money(spent)}</span></div>
    <div class="kv"><span>telegram</span><span>${b.bot ? "@" + esc(b.bot) + (b.chat_id
      ? " · " + (b.forum ? b.topics + " topic" + (b.topics === 1 ? "" : "s") : "topics are off")
      : " · group not paired") : "not connected"}</span></div>
    <div class="kv"><span>weekly report</span><span>${b.report ? esc(b.report) : "none"}</span></div>`;
  body.append(facts);

  const jobsCard = document.createElement("div");
  jobsCard.className = "card"; jobsCard.style.marginTop = "10px"; jobsCard.dataset.k = "bizjobscard";
  jobsCard.append(bizJobsFold(b));
  body.append(jobsCard);

  const who = document.createElement("div");
  who.className = "card"; who.style.marginTop = "10px"; who.dataset.k = "bizagents";
  who.innerHTML = `<div class="label">Who works here</div>
    <div class="help">Each one folds open to show what it is doing now.</div>`;
  if (!list.length) {
    who.innerHTML += `<div class="capsub" style="margin-top:10px">Nobody yet. An agent is what actually does the work.</div>`;
  } else {
    const wrap = document.createElement("div"); wrap.className = "agents";
    for (const a of list) wrap.append(agentRow(b, a));
    who.append(wrap);
  }
  const abtn = document.createElement("div"); abtn.className = "btns";
  abtn.append(button("New agent", "pri", () => openWizard(b.name)));
  who.append(abtn);
  body.append(who);

  body.append(folderCard("biz:" + b.name, "The business's shared folder", sharedFolderHelp(b)));

  body.append(bizLookCard(b));
  body.append(bizAdmin(b));
}

function drawBiz() {
  const body = stage();
  const list = state.businesses || [];
  const open = list.find(b => b.name === bizSel);
  if (bizSel && open) { bizDetail(open); return; }
  bizSel = "";
  $("headbtns").innerHTML = "";
  $("title").textContent = "Businesses";
  $("sub").textContent = "A name, the agents in it, and the work they do";
  $("headbtns").append(button(newBiz ? "Cancel" : "Add a business", newBiz ? "quiet" : "",
    () => { newBiz = !newBiz; draw(); }));
  if (newBiz) body.append(newBizForm());
  if (!list.length && !newBiz) {
    body.innerHTML = `<div class="empty"><b>No businesses yet</b>Every job belongs to one. Add a business, then give it an agent.</div>`;
    return;
  }
  for (const b of list) body.append(bizCard(b));
}

// ------------------------------------------------------------------ chat

let saying = "";   // what is half-typed in the box, kept across redraws

// Reading a file, rather than looking at one. A draft with headings should
// have headings; a JSON file should show you which part is which. Small and
// self-contained on purpose - a syntax highlighter is not worth a dependency
// here, and the point is legibility, not a full renderer.
const KEYWORDS = /\b(func|function|return|if|else|for|range|var|let|const|type|struct|interface|import|package|class|def|from|async|await|new|try|catch|switch|case|break|continue|map|nil|null|true|false|this|export|default)\b/g;

function highlightCode(text) {
  // Order matters: strings and comments first, so a keyword inside a string
  // stays part of the string.
  const holes = [];
  let out = esc(text);
  const stash = (re, klass) => {
    out = out.replace(re, m => {
      holes.push(`<span class="${klass}">${m}</span>`);
      // Letters around the index, so the number pass below cannot mistake a
      // placeholder for a number and highlight the scaffolding.
      return `\u0000H${holes.length - 1}H\u0000`;
    });
  };
  stash(/(\/\/[^\n]*|#[^\n]*|\/\*[\s\S]*?\*\/)/g, "c-com");
  // esc() leaves quotes alone, so match the real ones.
  stash(/("(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*'|`[^`]*`)/g, "c-str");
  out = out.replace(KEYWORDS, m => `<span class="c-key">${m}</span>`);
  out = out.replace(/\b(\d+(?:\.\d+)?)\b/g, `<span class="c-num">$1</span>`);
  return out.replace(/\u0000H(\d+)H\u0000/g, (_, i) => holes[+i]);
}

function highlightJSON(text) {
  return esc(text)
    .replace(/("(?:[^"\\]|\\.)*")(\s*:)/g, '<span class="c-key">$1</span>$2')
    .replace(/:\s*("(?:[^"\\]|\\.)*")/g, ': <span class="c-str">$1</span>')
    .replace(/\b(-?\d+(?:\.\d+)?(?:e[-+]?\d+)?)\b/gi, '<span class="c-num">$1</span>')
    .replace(/\b(true|false|null)\b/g, '<span class="c-lit">$1</span>');
}

// Markdown, the parts a draft actually uses.
//
// The subtlety is paragraphs. A draft is hard-wrapped at about eighty columns,
// so a paragraph arrives as six separate lines - treat each as its own and the
// result is a column of orphans that reads exactly like the plain text it was
// meant to replace. Lines join; a blank line is what ends a paragraph.
function renderMarkdown(src) {
  const blocks = [];
  src = src.replace(/```(\w*)\n([\s\S]*?)```/g, (_, lang, code) => {
    blocks.push(`<pre class="code">${lang === "json" ? highlightJSON(code) : highlightCode(code)}</pre>`);
    return `\u0000B${blocks.length - 1}\u0000`;
  });
  // A link, once made, is held aside until the end.
  //
  // LINK matches a bare URL and runs last, so it found the URL inside the href of
  // an anchor made a moment earlier and wrapped it in a second anchor - which
  // splits the tag and spills "target=_blank rel=noreferrer" into the message as
  // text. It showed up on wikilinks and was waiting to happen to any [text](url)
  // whose URL survived to that point. Same trick the code fences use above.
  const inline = t => {
    const held = [];
    const keep = html => `\u0000L${held.push(html) - 1}\u0000`;
    const link = (href, text) =>
      keep(`<a href="${href}" target="_blank" rel="noreferrer">${text}</a>`);
    const out = esc(t)
      .replace(/`([^`]+)`/g, "<code>$1</code>")
      // A vault wikilink is a real link, and the note's title is the link text -
      // not the URL, which is long and says nothing. Agents quote titles the way
      // the vault writes them, [[like this]]. The viewer resolves a note by name,
      // which is exactly what a wikilink means; with no viewer the brackets come
      // off and the title stays.
      .replace(/\[\[([^\]\n]+)\]\]/g, (_, inner) => {
        const bar = inner.indexOf("|");
        const name = bar < 0 ? inner : inner.slice(0, bar);
        const shown = bar < 0 ? inner : inner.slice(bar + 1);
        const base = (state.vault_viewer || "").replace(/\/$/, "");
        if (!base) return shown;
        return link(`${base}/wiki/vault/${encodeURIComponent(name)}`, shown);
      })
      .replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>")
      .replace(/(^|[^*])\*([^*]+)\*/g, "$1<em>$2</em>")
      .replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, (_, text, href) => link(href, text))
      .replace(LINK, m => link(m, m));
    return out.replace(/\u0000L(\d+)\u0000/g, (_, i) => held[i]);
  };

  const lines = src.split("\n");
  const out = [];
  let para = [], list = null;
  const endPara = () => { if (para.length) { out.push(`<p>${inline(para.join(" "))}</p>`); para = []; } };
  const endList = () => { if (list) { out.push(`</${list}>`); list = null; } };

  // A pipe table, if this line and the next look like one.
  const tableAt = i => {
    const head = lines[i] || "", rule = lines[i + 1] || "";
    if (!/\|/.test(head) || !/^\s*\|?[\s:-]*-[\s:|-]*$/.test(rule)) return null;
    const cells = row => row.replace(/^\s*\|/, "").replace(/\|\s*$/, "").split("|").map(c => c.trim());
    const rows = [];
    let j = i + 2;
    for (; j < lines.length && /\|/.test(lines[j]) && lines[j].trim(); j++) rows.push(cells(lines[j]));
    return {
      html: `<table><thead><tr>${cells(head).map(c => `<th>${inline(c)}</th>`).join("")}</tr></thead>` +
        `<tbody>${rows.map(r => `<tr>${r.map(c => `<td>${inline(c)}</td>`).join("")}</tr>`).join("")}</tbody></table>`,
      next: j,
    };
  };

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i].replace(/\s+$/, "");
    const table = tableAt(i);
    if (table) { endPara(); endList(); out.push(table.html); i = table.next - 1; continue; }

    const bullet = line.match(/^\s*[-*+]\s+(.*)$/);
    const numbered = line.match(/^\s*(\d+)[.)]\s+(.*)$/);
    if (bullet || numbered) {
      endPara();
      const want = bullet ? "ul" : "ol";
      if (list !== want) { endList(); out.push(`<${want}>`); list = want; }
      out.push(`<li>${inline(bullet ? bullet[1] : numbered[2])}</li>`);
      continue;
    }
    endList();

    const h = line.match(/^(#{1,6})\s+(.*)$/);
    if (h) { endPara(); out.push(`<h${h[1].length}>${inline(h[2])}</h${h[1].length}>`); continue; }
    if (/^\s*(---+|\*\*\*+|___+)\s*$/.test(line)) { endPara(); out.push("<hr>"); continue; }
    if (/^\s*>\s?/.test(line)) {
      endPara();
      out.push(`<blockquote>${inline(line.replace(/^\s*>\s?/, ""))}</blockquote>`);
      continue;
    }
    if (/^\u0000B\d+\u0000$/.test(line.trim())) { endPara(); out.push(line.trim()); continue; }
    if (line.trim() === "") { endPara(); continue; }
    para.push(line.trim());
  }
  endPara(); endList();
  return out.join("\n").replace(/\u0000B(\d+)\u0000/g, (_, i) => blocks[+i]);
}

function renderFile(name, text) {
  const ext = (name.split(".").pop() || "").toLowerCase();
  if (ext === "md" || ext === "markdown") return { html: renderMarkdown(text), kind: "prose" };
  if (ext === "json") return { html: `<pre class="code">${highlightJSON(text)}</pre>`, kind: "code" };
  if (["js", "ts", "go", "py", "sh", "css", "html", "yaml", "yml", "toml", "sql"].includes(ext)) {
    return { html: `<pre class="code">${highlightCode(text)}</pre>`, kind: "code" };
  }
  return { html: `<pre class="code">${esc(text)}</pre>`, kind: "plain" };
}

// A file opens in a window of its own. In the pane it was a wall of text under
// the job's details; as a window it is the file, and the job is still behind it.
// The two folders that belong to somebody rather than to a job: a business's
// own, shared by its agents, and an agent's own, which outlives its jobs.
//
// Asked for when the card is drawn rather than carried in every state: it is a
// folder on disk, and reading it on every step of every job to tell nobody
// anything is work for its own sake.
const folders = new Map();   // where + "|" + sub -> { loading, root, path, files }
const folderAt = new Map();  // where -> the sub-folder being looked at

function folderCard(where, title, blurb) {
  const sub = folderAt.get(where) || "";
  const key = where + "|" + sub;
  const card = document.createElement("div");
  card.className = "card"; card.style.marginTop = "10px"; card.dataset.k = "folder:" + where;
  card.innerHTML = `<div class="label">${esc(title)}</div><div class="capsub">${blurb}</div>`;

  const got = folders.get(key);
  if (!got) {
    folders.set(key, { loading: true });
    query("files-in", where, sub).then(r => {
      // A folder that has gone away sends you back to the top rather than
      // leaving you looking at an error inside a folder that is not there.
      if (r && r.error && sub) { folderAt.delete(where); folders.delete(key); draw(); return; }
      folders.set(key, { ...r, loading: false }); draw();
    }).catch(() => { folders.set(key, { loading: false, files: [] }); draw(); });
  }
  const refresh = () => { for (const k of [...folders.keys()]) if (k.startsWith(where + "|")) folders.delete(k); draw(); };
  const go = next => { folderAt.set(where, next); draw(); };

  // Where you are: the folder, then each folder inside it, each one a way back.
  const crumbs = document.createElement("div"); crumbs.className = "crumbs"; crumbs.dataset.k = "crumbs";
  const parts = sub ? sub.split("/") : [];
  const top = document.createElement("button"); top.className = "crumb" + (parts.length ? "" : " here");
  top.textContent = title.replace(/^The /, "").replace(/^Its own /, "") ; top.onclick = () => go("");
  crumbs.append(top);
  parts.forEach((p, i) => {
    crumbs.append(Object.assign(document.createElement("span"), { className: "sep", textContent: "/" }));
    const c = document.createElement("button");
    c.className = "crumb" + (i === parts.length - 1 ? " here" : "");
    c.textContent = p; c.onclick = () => go(parts.slice(0, i + 1).join("/"));
    crumbs.append(c);
  });
  card.append(crumbs);

  const list = document.createElement("div"); list.className = "filelist"; list.dataset.k = "files:" + sub;
  if (!got || got.loading) {
    list.innerHTML = `<div class="capsub">Looking…</div>`;
  } else if (!(got.files || []).length) {
    list.innerHTML = `<div class="capsub">${sub ? "This folder is empty." : "Nothing here yet. Drop a file in and any agent granted this folder can read it."}</div>`;
  } else {
    for (const f of got.files) {
      const path = sub ? sub + "/" + f.name : f.name;
      const row = document.createElement("div"); row.className = "filerow" + (f.dir ? " isdir" : ""); row.dataset.k = "f:" + path;
      row.innerHTML = `<span class="fglyph">${f.dir ? "▸" : "·"}</span><span class="fname ${f.dir ? "" : "mono"}">${esc(f.name)}</span>
        <span class="capsub">${f.dir ? "folder" : size(f.size)} · ${esc(when(f.when))}</span>`;
      if (f.dir) row.querySelector(".fname").onclick = () => go(path);
      const btns = document.createElement("div"); btns.className = "btns"; btns.style.marginLeft = "auto";
      if (f.dir) btns.append(button("Open", "quiet", () => go(path)));
      else btns.append(button("Open", "quiet", () => showFolderFile(where, path)));
      btns.append(button("Remove", "quiet", async () => {
        if (!confirm(f.dir ? `Remove the folder ${f.name}? It has to be empty.` : `Remove ${f.name}? It is deleted from the folder.`)) return;
        const { ok } = await act("file-remove", "", JSON.stringify({ where, name: path }));
        if (ok) refresh();
      }));
      row.append(btns);
      list.append(row);
    }
  }
  card.append(list);

  // Dropping a file in: into the folder you are looking at. The button and the
  // card both work, because half the time the file is already being dragged.
  const pick = document.createElement("input");
  pick.type = "file"; pick.multiple = true; pick.style.display = "none";
  pick.onchange = () => dropInto(where, [...pick.files], sub);
  const row = document.createElement("div"); row.className = "btns";
  // The file manager, for looking at it properly and managing it the ordinary
  // way. Only at the machine itself: it opens on this machine's screen.
  if (state.local) {
    row.append(button("Open in Files", "pri", () => act("folder-reveal", where, sub)));
  }
  row.append(button("Add files…", state.local ? "" : "pri", () => pick.click()));
  row.append(button("New folder", "quiet", async () => {
    const name = (prompt("Name the new folder") || "").trim();
    if (!name) return;
    const { ok } = await act("folder-make", "", JSON.stringify({ where, sub, name }));
    if (ok) refresh();
  }));
  if (got && got.path) {
    row.append(Object.assign(document.createElement("span"),
      { className: "capsub mono", style: "margin-left:auto;align-self:center", textContent: got.path }));
  }
  card.append(pick, row);

  card.ondragover = e => { e.preventDefault(); card.classList.add("dropping"); };
  card.ondragleave = () => card.classList.remove("dropping");
  card.ondrop = e => {
    e.preventDefault(); card.classList.remove("dropping");
    dropInto(where, [...(e.dataTransfer?.files || [])], sub);
  };
  return card;
}

async function dropInto(where, files, sub) {
  for (const file of files) {
    const data = await new Promise(done => {
      const fr = new FileReader();
      fr.onload = () => done(String(fr.result).split(",")[1] || "");
      fr.readAsDataURL(file);
    });
    const { ok } = await act("file-drop", "", JSON.stringify({ where, sub: sub || "", name: file.name, data }));
    if (!ok) return;   // act has already said why
  }
  if (files.length) toast(files.length === 1 ? "Added." : files.length + " added.");
  for (const k of [...folders.keys()]) if (k.startsWith(where + "|")) folders.delete(k);
  draw();
}

function size(n) {
  if (n < 1024) return n + " B";
  if (n < 1024 * 1024) return Math.round(n / 1024) + " KB";
  return (n / 1024 / 1024).toFixed(1) + " MB";
}

// showFile opens a job's file. showFolderFile opens one from a business's or an
// agent's own folder: the same window, a different place to read from.
async function showFolderFile(where, name) { return showFile(where, name, true); }

async function showFile(jobID, name, fromFolder) {
  const wrap = document.createElement("div");
  wrap.className = "modalwrap in";
  wrap.innerHTML = `<div class="modal">
      <div class="modalhead">
        <span class="mono">${esc(name)}</span>
        <span class="capsub">${esc(jobID)}</span>
      </div>
      <div class="modalbody">Reading…</div>
    </div>`;
  const close = () => { wrap.classList.add("out"); setTimeout(() => wrap.remove(), FADE); };
  wrap.onclick = e => { if (e.target === wrap) close(); };
  const bar = wrap.querySelector(".modalhead");
  bar.append(button("Close", "quiet", close));
  document.body.append(wrap);
  const esc2 = e => { if (e.key === "Escape") { close(); document.removeEventListener("keydown", esc2); } };
  document.addEventListener("keydown", esc2);

  const r = await fetch("/api/do", {
    method: "POST", headers: { "content-type": "application/json" },
    body: JSON.stringify({ action: fromFolder ? "file-open" : "read", id: jobID, arg: name }),
  });
  const text = r.ok ? await r.text() : "That file could not be read.";
  const shown = renderFile(name, text);
  const pane = wrap.querySelector(".modalbody");
  let raw = false;
  const paint = () => {
    pane.className = "modalbody" + (raw || shown.kind !== "prose" ? " asfile" : " prose");
    pane.innerHTML = raw ? `<pre class="code">${esc(text)}</pre>` : shown.html;
  };
  paint();
  if (shown.kind !== "plain") {
    bar.insertBefore(button("Raw", "quiet", () => { raw = !raw; paint(); }),
      bar.querySelector(".btn"));
  }
}

// The steps behind a job, newest first. Asked for once when the panel is drawn
// rather than carried in the state every viewer polls: one `git log` per job per
// redraw is sixty processes a second on a real list.
function stepsCard(j) {
  const card = document.createElement("div");
  card.className = "card"; card.style.marginTop = "10px"; card.dataset.k = "steps:" + j.id;
  card.innerHTML = `<div class="label">The workings</div>
    <div class="help">Every step committed this job's working copy. This is that log.</div>`;
  const out = document.createElement("pre");
  out.className = "code"; out.textContent = "Reading…";
  card.append(out);
  fetch("/api/do", {
    method: "POST", headers: { "content-type": "application/json" },
    body: JSON.stringify({ action: "job-steps", id: j.id, arg: "" }),
  }).then(r => r.ok ? r.text() : "Could not read the steps.")
    .then(t => { out.textContent = t.trim() || "Nothing committed yet."; })
    .catch(() => { out.textContent = "The service did not answer."; });
  return card;
}

// A link ends where the sentence resumes. Without trimming the trailing
// punctuation, "live at https://site/post." asks for "post." - which is a
// different page, and usually a 404 that reads as the work having failed.
const LINK = /https?:\/\/[^\s<>()"']*[^\s<>()"'.,;:!?]/g;

// A numbered list in a message is a menu, not prose - and splitting it is the
// server's job, not this file's. There was a parser here once, and the Go one in
// internal/telegram/choices.go, and they did not match the same thing: Go took
// "1)" and "1.", this took "1)" with a single digit only. So a bot numbering its
// choices "1." got buttons on a phone and a wall of prose here. The line now
// arrives with its options already split and its text already stripped, by
// lineAsk in cmd/knockbot/tell.go. See docs/00-STANDARDS.md section 2.

// The preview is fetched once per link and remembered, because a redraw must
// not mean another round trip to somebody else's server.
const previews = new Map();

function linkCard(url) {
  const card = document.createElement("a");
  card.className = "linkcard"; card.href = url;
  card.target = "_blank"; card.rel = "noreferrer";
  card.dataset.k = "link:" + url;
  const host = (() => { try { return new URL(url).host; } catch { return url; } })();
  const seen = previews.get(url);
  card.innerHTML = `<div class="linktitle">${esc(seen?.title || host)}</div>
    <div class="capsub">${esc(seen?.description || (seen ? "" : "Looking…"))}</div>
    <div class="linkfoot"><span>${esc(seen?.site || host)}</span>
      <span class="capsub">${esc(seen?.note || "Open ↗")}</span></div>`;
  if (!seen) {
    previews.set(url, { title: host, description: "", site: host });
    fetch("/api/do", {
      method: "POST", headers: { "content-type": "application/json" },
      body: JSON.stringify({ action: "preview", arg: url }),
    }).then(r => r.ok ? r.json() : null).then(p => {
      if (!p) { previews.set(url, { title: host, description: "That link did not answer.", site: host }); }
      else previews.set(url, p);
      draw();
    }).catch(() => {});
  }
  return card;
}

// Text with its links live. Everything else is escaped, because a message is
// text and text is not markup.
function withLinks(text) {
  const holder = document.createElement("span");
  let at = 0;
  for (const m of text.matchAll(LINK)) {
    holder.append(document.createTextNode(text.slice(at, m.index)));
    const a = document.createElement("a");
    a.href = m[0]; a.target = "_blank"; a.rel = "noreferrer"; a.textContent = m[0];
    holder.append(a);
    at = m.index + m[0].length;
  }
  holder.append(document.createTextNode(text.slice(at)));
  return holder;
}

// Which file a gate is actually about. BRIEF.md is the instruction you wrote;
// showing it back to you at the moment of approval answers a question nobody
// asked. Prefer a draft, then any other document, and never the brief.
function pickTheWork(files) {
  const docs = files.filter(f => /\.(md|markdown|txt)$/i.test(f));
  const notBrief = docs.filter(f => !/^(brief|readme)\b/i.test(f));
  return notBrief.find(f => /draft/i.test(f)) || notBrief[0] || docs[0] || files[0];
}

// What a gate is about, shown where the decision is made. Approving something
// you cannot see is not approving it.
const fileCache = new Map();

function draftBox(jobID, name) {
  const box = document.createElement("div");
  box.className = "draft"; box.dataset.k = "draft:" + name;
  const key = jobID + "/" + name;
  const seen = fileCache.get(key);
  if (seen === undefined) {
    box.innerHTML = `<div class="capsub">Fetching ${esc(name)}…</div>`;
    fileCache.set(key, null);
    fetch("/api/do", {
      method: "POST", headers: { "content-type": "application/json" },
      body: JSON.stringify({ action: "read", id: jobID, arg: name }),
    }).then(r => r.ok ? r.text() : "").then(t => { fileCache.set(key, t); draw(); })
      .catch(() => {});
    return box;
  }
  if (!seen) { box.innerHTML = `<div class="capsub">${esc(name)}</div>`; return box; }
  const shown = renderFile(name, seen);
  box.innerHTML = `<div class="drafthead"><span class="mono">${esc(name)}</span></div>
    <div class="draftbody ${shown.kind === "prose" ? "prose" : ""}">${shown.html}</div>`;
  const btns = document.createElement("div"); btns.className = "btns";
  btns.append(button("Open it", "quiet", () => showFile(jobID, name)));
  box.append(btns);
  return box;
}

// Which line each job's controls belong on: the newest one about it. Repeating
// Yes/No under every message is five copies of one decision.
function newestPerJob(lines) {
  const last = new Map();
  for (const l of lines) if (l.job) last.set(l.job, l.id);
  return last;
}

// Which option was taken, for a question that has already been settled.
//
// A past choice list used to draw every option the same shade of grey, so the
// one record of what was decided read as four things nobody picked - and the
// answer was sitting in the next line of the same conversation the whole time.
// Matched on the option's own text, which is exactly what the buttons send, and
// only on an exact match: a near miss is left unmarked rather than guessed at,
// because marking the wrong one is worse than marking none.
function answeredPerAsk(lines) {
  const answer = new Map();   // ask line id -> the text that answered it
  const pending = new Map();  // job -> the ask line waiting for its answer
  for (const l of lines) {
    if (!l.job) continue;
    // The question carries its own answer now. Picking an option no longer posts
    // a message, so there is nothing after the question to read it from - and
    // reading it from the next reply was guesswork anyway: it got the wrong one
    // whenever a question was asked twice, which is every job that went a second
    // round.
    if (l.answer) { answer.set(l.id, l.answer); pending.delete(l.job); continue; }
    if (l.who === "agent" && (l.options || []).length) { pending.set(l.job, l.id); continue; }
    // Lines written before the answer was kept on the question. Still the next
    // reply after the question, still a guess, and still better than drawing four
    // identical grey rows over a decision that was made.
    if (l.who === "you" && pending.has(l.job)) {
      answer.set(pending.get(l.job), l.text || "");
      pending.delete(l.job);
    }
  }
  return answer;
}

// Was this option the one taken? Pick-many sends its choices joined with "; ",
// the same join the tick list uses, so one rule reads both shapes. Comparing the
// whole reply against a single option is the bug that recorded every ticked list
// as a refusal; this splits first.
function wasChosen(reply, text) {
  if (!reply) return false;
  return reply.split("; ").some(part => part.trim() === text);
}

function chatLine(a, l, ctx) {
  const el = document.createElement("div");
  el.className = "msg " + (l.who === "you" ? "mine" : l.who === "system" ? "sys" : "theirs") +
    (l.kind === "ask" || l.kind === "gate" ? " asks" : "");
  el.dataset.k = "msg:" + l.id;
  const head = l.who === "you" ? "You" : l.who === "system" ? "KnockBot" : a.name;
  el.innerHTML = `<div class="msghead">${esc(head)}<span class="capsub">${esc(when(l.when))}${
    l.job ? " · " + esc(l.job) : ""}</span></div>`;
  // The progress card: one message per job that fills in as the work moves.
  if (l.progress?.length) {
    const steps = document.createElement("div"); steps.className = "stages";
    for (const st of l.progress) {
      const row = document.createElement("div");
      row.className = "stage s-" + st.state;
      row.innerHTML = `<span class="dot ${st.state === "done" ? "d-done"
        : st.state === "doing" ? "d-running" : "d-waiting"}"></span>
        <span>${esc(st.label)}</span>`;
      steps.append(row);
    }
    el.append(steps);
  }

  // The job this line is about, if it is still waiting on an answer. Found before
  // the choices, because it is the better source for them.
  const onAsk = l.job && (a.jobs || []).find(x =>
    x.id === l.job && !x.closed && x.status === "waiting on you" &&
    !x.gate_step && !x.held);

  // Options given as a list beat options guessed out of prose. Parsing was the
  // only way once, so an agent that phrased its choices its own way - or put them
  // in its summary rather than its question - lost them and got a bare yes/no.
  //
  // And the JOB's choices beat the line's, because the line is a record of what
  // was said and the job is what is being asked right now. The two were kept in
  // step by whoever wrote the code that said the question - and four separate
  // times in one day they went out of step, most recently with t0066's panel
  // offering "Leave the branch and stop" while the conversation offered "Yes, go
  // ahead" under the same question. Reading the job here makes them agree by
  // construction, and repairs every line already written without rewriting one.
  const numbered = xs => ({ question: l.text, options: xs.map((t, i) => ({ n: String(i + 1), text: t })) });
  let asked = (l.options || []).length ? numbered(l.options)
    : { question: l.text, options: [] };
  // The job is the last resort before yes-or-no, not the first choice.
  //
  // It is worth asking at all because the line is a record of what was said and
  // the job is what is being asked right now, and four separate times in one day
  // those went out of step - most recently t0066's panel offering "Leave the
  // branch and stop" while the conversation offered "Yes, go ahead" under the same
  // question. Reading the job repairs every line already written without
  // rewriting one.
  //
  // Last, though, because a job's options can themselves be a scrape: with no
  // list from the agent the panel falls back to pulling numbers out of the
  // question, so "1", "2", "3" is a possible value there and is plainly worse
  // than the prose it came from. Preferring it turned three readable choices into
  // three bare digits, which is how this was caught.
  let fromJob = null;
  if (!asked.options.length && onAsk && (onAsk.options || []).length) {
    fromJob = numbered(onAsk.options);
    asked = fromJob;
  }
  const body = document.createElement("div"); body.className = "msgtext";
  // The same markdown the file view renders. Chat used to be plain text nodes,
  // so an agent writing **done** had its asterisks shown - and the agent asked
  // to fix that could not, because how a message looks belongs to the surface
  // showing it, not to the one writing it.
  body.innerHTML = renderMarkdown(asked.question);
  el.append(body);
  for (const url of [...new Set(l.text.match(LINK) || [])].slice(0, 2)) el.append(linkCard(url));
  if (l.files?.length && l.kind !== "gate") {
    const row = document.createElement("div"); row.className = "chips";
    for (const f of l.files) {
      const c = document.createElement("button"); c.className = "chip";
      c.textContent = f;
      c.onclick = () => showFile(l.job, f);
      row.append(c);
    }
    el.append(row);
  }
  if (l.propose) {
    const offer = document.createElement("div"); offer.className = "offer";
    offer.innerHTML = `<div class="setname">${esc(l.propose.title)}</div>
      <div class="capsub">${esc(l.propose.brief)}</div>` +
      // Pressing Start on work that will edit software should not look the same
      // as pressing it on a blog post. Say which codebase, and what you already
      // approved that lets it.
      (l.propose.repo ? `<div class="capsub offerrepo">a branch of
        <b>${esc(l.propose.repo)}</b>${l.propose.about
          ? ` · you approved <span class="mono">${esc(l.propose.about)}</span>` : ""}
        · its own tests decide when it is done</div>` : "");
    // Once it is answered the offer keeps its title and brief - that is the
    // record of what was on the table - but the buttons go. Two live buttons on
    // a decision you made an hour ago read as a question still waiting.
    if (l.propose.started || l.propose.declined) {
      const out = document.createElement("div");
      out.className = "capsub settled";
      out.textContent = l.propose.started
        ? "Started " + when(l.propose.started) + (l.propose.job ? " · " + l.propose.job : "")
        : "Declined " + when(l.propose.declined);
      offer.append(out);
    } else {
      const btns = document.createElement("div"); btns.className = "btns";
      btns.append(button("Start it", "pri", () => act("job-new", a.id, JSON.stringify({
        title: l.propose.title, brief: l.propose.brief, from: l.id,
        repo: l.propose.repo || "", decides: l.propose.about || "",
      }))));
      btns.append(button("Not now", "quiet",
        () => act("job-decline", a.id, JSON.stringify({ from: l.id }))));
      offer.append(btns);
    }
    el.append(offer);
  }

  // The choices it offered, one per line, each one a press. Shown while that
  // job is still waiting; afterwards the message stays as a record of what was
  // on the table.
  // A held question is one the agent has written down and NOT said out loud
  // yet, so the job reads "waiting on you" with nothing in the thread asking
  // anything. Without the !x.held the yes/no fallback below fired on whatever
  // the last progress line happened to be - so a status update ended with
  // "Yes, go ahead / No, stop it" under it, answering a question nobody asked.
  const asking = l.job && (ctx ? ctx.newest.get(l.job) === l.id : true) &&
    (a.jobs || []).find(x =>
      x.id === l.job && !x.closed && x.status === "waiting on you" &&
      !x.gate_step && !x.held);
  // Several answers at once: boxes and one send. A button each would mean the
  // first tap answers and the rest are thrown away, which is the wrong shape for
  // "which of these" and was how it behaved.
  const chatPick = !asking && l.who === "agent" && ctx && ctx.last === l.id;
  const many = fromJob ? !!onAsk.pick_many : !!l.pick_many;
  if (asked.options.length && many && (asking || chatPick)) {
    const list = document.createElement("div"); list.className = "choices";
    // What is ticked is read off the boxes when Send is pressed, not kept in a
    // Set beside them.
    //
    // The draw reuses the old <input> - so the tick survives a redraw - and
    // replaces its handlers with the new card's, which close over a new and
    // empty Set. Every redraw left the boxes looking ticked with nothing behind
    // them, and Send returned early: the button did nothing, twice a minute,
    // for no visible reason. The DOM is the state; nothing else needs to be.
    const send = button("Send", "pri", pressed => {
      const live = pressed?.closest(".choices") || list;
      const picked = [...live.querySelectorAll("input[type=checkbox]")]
        .filter(b => b.checked).map(b => b.dataset.opt);
      // Said, not silently ignored. A button that does nothing and does not say
      // why is the same bug as the one above wearing a different hat.
      if (!picked.length) { toast("Tick at least one, then Send."); return; }
      const answer = picked.join("; ");
      asking ? act("answer", asking.id, answer) : act("say", a.id, answer);
    });
    for (const o of asked.options) {
      const row = document.createElement("label");
      row.className = "tickrow";
      const box = document.createElement("input");
      box.type = "checkbox"; box.dataset.opt = o.text;
      row.append(box, Object.assign(document.createElement("span"),
        { textContent: o.n + ") " + o.text }));
      list.append(row);
    }
    const row = document.createElement("div"); row.className = "btns";
    row.append(send);
    list.append(row);
    el.append(list);
  } else if (asked.options.length) {
    // Choices offered in conversation rather than by a job parked on a
    // question. There is nothing to answer, so pressing one says it back - the
    // same thing as typing it, and the thing the agent asked for. Only on the
    // last line said: an offer three messages up is a record, not a question.
    const chatting = !asking && l.who === "agent" && ctx && ctx.last === l.id;
    // What was answered, and whether the job it belongs to has been put away.
    const reply = ctx?.answered?.get(l.id);
    const settled = !!reply;
    const shut = !!(l.job && (a.jobs || []).find(x => x.id === l.job && x.closed));
    const list = document.createElement("div");
    list.className = "choices" + (settled ? " settled" : "");
    for (const o of asked.options) {
      const label = o.n + ") " + o.text;
      if (asking) {
        // The answer is the choice, not the label it is drawn with. Sending the
        // numbered label meant "1) Fail the job and name the skill" arrived where
        // the harness was looking for "Fail the job and name the skill", so it
        // matched no offered option and every single-choice answer was recorded
        // as a refusal. 4.2 is on the record as refused for exactly this, and
        // pick-many has always sent the bare text - so the two disagreed.
        list.append(button(label, "choice", () => act("answer", asking.id, o.text)));
      } else if (chatting) {
        list.append(button(label, "choice", () => act("say", a.id, o.text)));
      } else {
        // Settled, so nothing here is a button. The one that was taken is
        // highlighted and the rest are dimmed, which is the whole record of the
        // decision - picking an option no longer says it back as a message.
        //
        // And once the job is closed, only the one taken is drawn. What the
        // question was and what was answered is worth keeping for "what were we
        // doing"; the three that were not chosen stop being information.
        const chosen = wasChosen(reply, o.text);
        if (settled && shut && !chosen) continue;
        const dead = document.createElement("div");
        dead.className = "choice-past" + (chosen ? " chosen" : "");
        // A tick, not the word: the highlight says it was chosen, and saying it
        // twice is what this whole change is about.
        dead.textContent = chosen ? "\u2713 " + o.text : label;
        list.append(dead);
      }
    }
    el.append(list);
  }

  // A question with no numbered options still has an answer worth one tap.
  // Telegram has offered these two since the start; the desk left you typing
  // "yes" at a job that had already said everything it needed. Same two
  // answers and the same words, so the surfaces do not disagree.
  //
  // And the box above them, because one tap is the whole answer to "Publish it
  // now?" and no answer at all to "what do we do about a booking for 120
  // guests". Both of those arrive here as a question with no options - nothing
  // in a step tells them apart - so the surface has to offer both shapes and
  // let the person pick. On Telegram that shape is a reply to the message,
  // which has always worked; here there was nothing.
  // Options and words both: the buttons above, and a box for a correction.
  if (asking && asked.options.length && !many && asking.wants_words) {
    replyField(asking.id, el);
  }
  if (asking && !asked.options.length && !many) {
    replyField(asking.id, el);
    // And no yes-or-no pair at all when the asker said the answer is words.
    // Dale, 2026-10-06: "drop the Yes and No buttons, we only need the send
    // reply button." Stop stays reachable on the job card and in the panel, so
    // nothing loses its only way out of a job.
    if (!asking.wants_words) {
      const yn = document.createElement("div"); yn.className = "btns"; yn.dataset.k = "yesno";
      yn.append(button("Yes, go ahead", "pri", () => act("answer", asking.id, "yes, go ahead")));
      yn.append(button("No, stop it", "danger", () => act("stop", asking.id)));
      el.append(yn);
    }
  }

  const j = l.job && (a.jobs || []).find(x => x.id === l.job);
  const newest = ctx && ctx.newest.get(l.job) === l.id;

  // A gate: what is going out, then yes or no. Anything else it made is a chip.
  const atGate = j && !j.closed && j.gate_step && (l.kind === "gate" || newest);
  if (atGate) {
    const main = pickTheWork(l.files || []);
    if (main) el.append(draftBox(l.job, main));
    const rest = (l.files || []).filter(f => f !== main);
    if (rest.length) {
      const row = document.createElement("div"); row.className = "chips";
      for (const f of rest) {
        const c = document.createElement("button"); c.className = "chip";
        c.textContent = f; c.onclick = () => showFile(l.job, f);
        row.append(c);
      }
      el.append(row);
    }
    const yesno = document.createElement("div"); yesno.className = "btns";
    yesno.append(button("Yes, go ahead", "pri", () => act("approve", j.id, j.gate_step)));
    yesno.append(button(changing === j.id ? "Never mind" : "Changes first", "", () => {
      changing = changing === j.id ? "" : j.id; draw();
    }));
    yesno.append(button("No, hold it", "danger", () => act("refuse", j.id)));
    el.append(yesno);
    if (changing === j.id) {
      // The usual answer at a gate is not yes or no, it is "not like that".
      const f = document.createElement("div"); f.className = "form"; f.dataset.k = "changes";
      const what = field("What should be different", "It goes back and does that part again, then shows you.", 3);
      f.append(what);
      const row = document.createElement("div"); row.className = "btns"; row.dataset.k = "changebtns";
      row.append(button("Send it back", "pri", async () => {
        const v = what.val();
        if (!v) { toast("Say what should change."); return; }
        const { ok } = await act("changes", j.id, v);
        if (ok) { changing = ""; draw(); }
      }));
      row.append(button("Cancel", "quiet", () => { changing = ""; draw(); }));
      f.append(row);
      el.append(f);
    }
  }

  // The pill says which job this is about. It earns its place when the subject
  // changes, or on the line carrying the decision - not under every sentence.
  const decisive = ["taken", "queued", "gate", "done", "failed", "ask"].includes(l.kind);
  if (j && (decisive || newest || (ctx && ctx.prevJob !== l.job))) {
    const pill = document.createElement("button");
    pill.className = "pill";
    pill.innerHTML = `<span class="dot ${cls(stateOf(j))}"></span>
      <span class="mono">${j.id}</span>
      <span class="capsub">${esc(j.title)} · ${esc(stateOf(j))}${j.spent ? " · " + money(j.spent) : ""}</span>`;
    pill.onclick = () => { selJob = j.id; sideView = "job"; sideOpen = true; draw(); };
    el.append(pill);
  }
  return el;
}

// What it says while it thinks. Ours, in KnockBot's voice - a desk, a job, a
// person waiting - and deliberately dull enough to read fifty times a day.
const BUSY_WORDS = [
  "Thinking", "Reading it back", "Weighing it up", "Chewing it over",
  "Looking it over", "Finding the thread", "Lining it up", "Working it out",
  "Checking its notes", "Picking the words", "Turning it over", "Getting to it",
];

function busyWord(id, at) {
  // Changes every few seconds so it is alive, and starts somewhere different
  // per agent so two of them side by side do not chant in unison.
  let seed = 0;
  for (const ch of id || "") seed = (seed * 31 + ch.charCodeAt(0)) % 997;
  return BUSY_WORDS[(seed + Math.floor((Date.now() - at) / 4000)) % BUSY_WORDS.length];
}

function typingLine(a) {
  const at = thinking.get(a.id) || Date.now();
  const el = document.createElement("div");
  el.className = "msg theirs typing"; el.dataset.k = "typing";
  el.innerHTML = `<div class="msghead">${esc(a.name)}</div>
    <div class="busy"><span class="busyicon">${icon(a.id, 22, look(a), "anim-thinking")}</span>
      <span class="busyword">${esc(busyWord(a.id, at))}</span>
      <span class="dots"><i></i><i></i><i></i></span></div>`;
  return el;
}

function drawChat(a, body) {
  const lines = a.chat || [];
  const thread = document.createElement("div");
  thread.className = "thread"; thread.dataset.k = "thread";
  if (!lines.length) {
    thread.innerHTML = `<div class="empty"><b>Nothing said yet</b>Ask ${esc(a.name)} for something the way you would ask anybody — what to work from, what done looks like, what to leave alone.</div>`;
  } else {
    const newest = newestPerJob(lines);
    const answered = answeredPerAsk(lines);
    const last = lines[lines.length - 1].id;
    let prevJob = null;
    for (const l of lines) {
      thread.append(chatLine(a, l, { newest, last, prevJob, answered }));
      if (l.job) prevJob = l.job;
    }
  }
  // Something is happening.
  //
  // An agent takes a few seconds to answer, and silence in a chat window reads
  // as nothing having been sent. A small line at the foot of the thread - the
  // agent's own icon, three dots, and a word for what it is doing - costs
  // nothing and answers the only question being asked in those seconds. It is
  // not a message: it is never saved, and it disappears the moment the real
  // answer arrives.
  if (thinking.has(a.id)) thread.append(typingLine(a));

  body.append(thread);

  // The structured version of the same request: a workflow to follow, or a
  // schedule to repeat on. It opens above the box you were typing in, because
  // it is the same conversation - not another screen.
  if (newJobFor === a.id) {
    const card = document.createElement("div");
    card.className = "card"; card.dataset.k = "newjob";
    card.innerHTML = `<div class="label">A job for ${esc(a.name)}</div>`;
    card.append(newJobForm(a));
    body.append(card);
  }

  const stageBox = document.createElement("div");
  const box = document.createElement("div");
  box.className = "composer"; box.dataset.k = "composer";
  const wrap = document.createElement("div");
  wrap.className = "sayfield"; wrap.dataset.k = "field:say";
  const ta = document.createElement("textarea");
  ta.className = "edit"; ta.rows = 2;
  ta.placeholder = `Message ${a.name}`;
  ta.value = saying;
  // The floating composer starts at two lines and grows with what is being
  // written, up to a point - past that it scrolls, so a pasted essay cannot
  // push the conversation off the screen.
  const grow = () => {
    const f = liveField(wrap) || ta;
    f.style.height = "auto";
    f.style.height = Math.min(f.scrollHeight, 180) + "px";
  };
  ta.oninput = e => { saying = e.target.value; grow(); };
  wrap.append(ta);
  wrap.val = () => (liveField(wrap) || ta).value.trim();
  const send = async () => {
    const text = wrap.val();
    if (!text) { toast("Nothing to send yet."); return; }
    const box = liveField(wrap) || ta;
    saying = ""; box.value = ""; grow();
    const { ok } = await act("say", a.id, text);
    if (!ok) { saying = text; box.value = text; grow(); return; }
    const t = $("body").querySelector(".thread");
    if (t) t.lastElementChild?.scrollIntoView({ behavior: "smooth", block: "nearest" });
  };
  ta.onkeydown = e => {
    if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); send(); }
  };
  // The keyboard takes a moment to arrive; by then the layout has changed under
  // the field, so this runs after it rather than with it.
  ta.addEventListener("focus", () => setTimeout(
    () => (liveField(wrap) || ta).scrollIntoView({ block: "nearest" }), 250));
  box.append(wrap);
  const btns = document.createElement("div"); btns.className = "btns";
  btns.append(button("Send", "pri", send));
  btns.append(button(newJobFor === a.id ? "Never mind" : "⊕ With a workflow", "quiet",
    () => { newJobFor = newJobFor === a.id ? "" : a.id; draw(); }));
  const hint = document.createElement("span"); hint.className = "capsub sendhint";
  hint.style.marginLeft = "auto";
  hint.textContent = "Enter sends · Shift+Enter for a new line";
  btns.append(hint);
  box.append(btns);
  stageBox.append(box);
  // The slot may not exist in a test page or an older shell; the conversation
  // is worth more than the box, so draw what there is.
  if ($("composer")) patch($("composer"), stageBox);
  else body.append(box);
  requestAnimationFrame(grow);
}

// What it has on now: every job that is not closed, in the order that matters,
// with the state said in words next to the colour that means it.
function drawJobs(a, body) {
  const jobs = (a.jobs || []).filter(j => !j.closed)
    .sort((x, y) => (RANK[x.status] ?? 9) - (RANK[y.status] ?? 9));
  if (!jobs.length) {
    const e = document.createElement("div"); e.className = "empty"; e.dataset.k = "nojobs";
    e.innerHTML = `<b>Nothing on ${esc(a.name)}'s list</b>Give it a job from the Work screen. Its finished work is under History.`;
    body.append(e);
    return;
  }
  const card = document.createElement("div"); card.className = "card"; card.dataset.k = "jobslist";
  card.innerHTML = `<div class="label">On its list</div>`;
  for (const j of jobs) card.append(jobBullet(a, j, j2 => {
    switchAgent(a.id); selJob = j2.id; sideView = "job"; sideOpen = true; draw();
  }));
  card.append(stateLegend());
  body.append(card);
}

// Everything this agent has ever been asked to do, newest first, in the same
// pane - so its face stays at the top and you are still looking at the agent
// rather than at a list that could belong to anybody.
function drawHistory(a, body) {
  const jobs = (a.jobs || []).slice();
  if (!jobs.length) {
    const e = document.createElement("div"); e.className = "empty";
    e.innerHTML = `<b>${esc(a.name)} has not been asked for anything yet</b>Give it a job and it will show up here, finished or not.`;
    body.append(e);
    return;
  }
  const spent = jobs.reduce((n, j) => n + (j.spent || 0), 0);
  const closed = jobs.filter(j => j.closed).length;
  const sum = document.createElement("div"); sum.className = "card";
  sum.innerHTML = `<div class="label">All of it</div>
    <div class="kv"><span>jobs</span><span>${jobs.length}</span></div>
    <div class="kv"><span>closed</span><span>${closed}</span></div>
    <div class="kv"><span>cost, all time</span><span>${money(spent)}</span></div>`;
  body.append(sum);

  const card = document.createElement("div"); card.className = "card"; card.style.marginTop = "10px";
  card.innerHTML = `<div class="label">Every job</div>`;
  for (const j of jobs) {
    const row = document.createElement("button");
    row.className = "histrow" + (j.id === selJob ? " on" : "");
    row.dataset.k = "hist:" + j.id;
    row.innerHTML = `<span class="dot ${cls(stateOf(j))}"></span>
      <span class="histmain">
        <span class="histtitle">${esc(j.title)}</span>
        <span class="capsub">${esc(stateOf(j))}${j.workflow ? " · " + esc(j.workflow) : ""}${j.step_no ? " · " + j.step_no + " step" + (j.step_no === 1 ? "" : "s") : ""}</span>
      </span>
      <span class="histmeta">
        <span class="id mono">${j.id}</span>
        <span class="capsub">${esc(when(j.closed || j.updated || j.created))} · ${money(j.spent)}</span>
      </span>`;
    row.onclick = () => { selJob = j.id; sideView = "job"; sideOpen = true; draw(); };
    card.append(row);
  }
  body.append(card);
}

// drawCaps lives in caps.js.

function soon(title, lines) {
  $("headbtns").innerHTML = "";
  $("title").textContent = title;
  $("sub").textContent = "";
  stage().innerHTML = `<div class="soon"><b>Not built yet</b>${lines}</div>`;
}

// A restricted choice is always buttons - that is the rule the whole app runs
// on. A budget is the exception that proves it: the amount is yours, not one of
// three we thought of, so it is the one field here that takes typing.
function choiceRow(label, help, options, currentValue, onPick) {
  const row = document.createElement("div"); row.className = "setrow";
  row.dataset.k = "choice:" + label;
  row.innerHTML = `<div class="setmain"><div class="setname">${label}</div>
    <div class="capsub">${help}</div></div>`;
  const g = document.createElement("div"); g.className = "choice";
  for (const [v, text] of options) {
    g.append(button(text, String(v) === String(currentValue) ? "on" : "quiet", () => onPick(v)));
  }
  row.append(g);
  return row;
}

function amountRow(label, help, current, onSave) {
  const row = document.createElement("div"); row.className = "setrow";
  row.dataset.k = "amount:" + label;
  row.innerHTML = `<div class="setmain"><div class="setname">${label}</div>
    <div class="capsub">${help}</div></div>`;
  const wrap = document.createElement("div"); wrap.className = "amount";
  const inp = document.createElement("input");
  inp.className = "num"; inp.type = "text"; inp.inputMode = "decimal";
  inp.placeholder = "none"; inp.value = current ? current.toFixed(2) : "";
  inp.onkeydown = e => { if (e.key === "Enter") onSave(inp.value.trim() || "none"); };
  wrap.append(inp);
  wrap.append(button("Save", "", () => onSave(inp.value.trim() || "none")));
  if (current) wrap.append(button("Remove", "quiet", () => onSave("none")));
  row.append(wrap);
  return row;
}

// Test material. With developer items shown, anything marked carries a TEST
// badge and a switch to mark or unmark it; with them hidden, none of it is sent
// to the page at all.
const devMode = () => !!(state.settings && state.settings.show_dev);
const devBadge = on => on && devMode() ? `<span class="devbadge">TEST</span>` : "";
function devRow(kind, id, on) {
  const row = document.createElement("div"); row.className = "setrow devrow"; row.dataset.k = "dev:" + kind;
  row.innerHTML = `<div class="setmain"><div class="setname">Test material ${devBadge(on)}</div>
    <div class="capsub">${on ? "Hidden when developer items are off." : "Mark it to hide it when developer items are off."}</div></div>`;
  const sw = document.createElement("button"); sw.className = "switch" + (on ? " on" : "");
  sw.onclick = () => act("dev-mark", "", JSON.stringify({ kind, id, on: !on }));
  row.append(sw);
  return row;
}

// What the Settings page last heard about the door and the runner.
const controlState = { loaded: false, loading: false };

// Who may use this, and what they may reach. Owner-only: the server refuses these
// actions for anybody else, and a member is never sent the list in the first
// place, so this simply is not drawn for them.
//
// It sits on Settings rather than on Businesses because it is about the install
// rather than about any one business, and because everything else only an owner may
// touch is already here.
function peopleCard() {
  const rows = state.people || [];
  const card = document.createElement("div");
  card.className = "card"; card.dataset.k = "people";
  card.innerHTML = `<div class="label">People</div>
    <div class="capsub">Who can sign in from somewhere other than this machine,
    and which businesses each of them sees. Being at this machine needs no
    account.</div>`;

  for (const p of rows) {
    const row = document.createElement("div");
    row.className = "wizitem"; row.dataset.k = "person:" + p.email;
    const sees = p.admin ? "every business"
      : (p.businesses || []).length ? p.businesses.join(", ")
      : "no businesses yet";
    row.innerHTML = `<div class="setname">${esc(p.name || p.email)}
        ${p.admin ? '<span class="tag">owner</span>' : ""}
        ${p.can_sign_in ? "" : '<span class="tag warn">no password yet</span>'}</div>
      <div class="capsub mono">${esc(p.email)}</div>
      <div class="capsub">sees ${esc(sees)}${p.last_seen ? " · last seen " + esc(p.last_seen) : ""}</div>`;

    // Which businesses, as tick boxes: the list of businesses is short and known,
    // and typing names is how somebody grants a business that does not exist.
    if (!p.admin) {
      const picks = document.createElement("div"); picks.className = "choices";
      const chosen = new Set(p.businesses || []);
      for (const b of (state.businesses || [])) {
        const lab = document.createElement("label"); lab.className = "tickrow";
        const box = document.createElement("input");
        box.type = "checkbox"; box.checked = chosen.has(b.name);
        box.onchange = async () => {
          box.checked ? chosen.add(b.name) : chosen.delete(b.name);
          const { ok, why } = await act("people-businesses", p.email,
            JSON.stringify([...chosen]));
          if (!ok) { toast(why || "that did not save"); box.checked = !box.checked; return; }
          draw();
        };
        lab.append(box, Object.assign(document.createElement("span"),
          { textContent: bizName(b) }));
        picks.append(lab);
      }
      if (!(state.businesses || []).length) {
        picks.innerHTML = `<div class="capsub">No businesses yet — make one first.</div>`;
      }
      row.append(picks);
    }

    const btns = document.createElement("div"); btns.className = "btns";
    btns.append(button(p.can_sign_in ? "Change password" : "Set a password",
      p.can_sign_in ? "quiet" : "pri", async () => {
        const pw = prompt(`A password for ${p.name || p.email}.\n\n` +
          `At least 9 characters — a phrase beats clever characters. Setting one ` +
          `ends any session they already have.`);
        if (!pw) return;
        const { ok, why } = await act("people-password", p.email, pw);
        toast(ok ? "Set. Any session they had is ended." : (why || "that did not work"));
        draw();
      }));
    btns.append(button(p.admin ? "Not an owner" : "Make owner", "quiet", async () => {
      if (!p.admin && !confirm(`Make ${p.name || p.email} an owner? They will see ` +
        `every business, and be able to add people and set passwords.`)) return;
      const { ok, why } = await act("people-admin", p.email, p.admin ? "off" : "on");
      if (!ok) toast(why || "that did not work");
      draw();
    }));
    btns.append(button("Remove", "danger", async () => {
      if (!confirm(`Remove ${p.name || p.email}? They are signed out straight away ` +
        `and cannot sign in again. Nothing they made is deleted.`)) return;
      const { ok, why } = await act("people-remove", p.email);
      if (!ok) toast(why || "that did not work");
      draw();
    }));
    row.append(btns);
    card.append(row);
  }

  if (!rows.length) {
    const none = document.createElement("div"); none.className = "capsub";
    none.textContent = "Nobody yet. Until somebody is added there is no sign-in at "
      + "all, and this machine is the only way in.";
    card.append(none);
  }

  const add = document.createElement("div"); add.className = "btns";
  add.append(button("Add somebody", "pri", async () => {
    const email = (prompt("Their email address — this is what they sign in with, " +
      "and it never changes.") || "").trim();
    if (!email) return;
    const name = (prompt("Their name, as you want to see it.") || "").trim();
    if (!name) return;
    const { ok, why } = await act("people-add", "",
      JSON.stringify({ email, name, admin: false, businesses: [] }));
    if (!ok) { toast(why || "that did not work"); return; }
    toast("Added. Set them a password, then tick the businesses they should see.");
    draw();
  }));
  card.append(add);
  return card;
}

// Settings, as tabs rather than as one long page.
//
// Six cards down a scroll put the thing you came for below the fold, and sat the
// two switches that can stop every agent next to the ones that get changed weekly.
// One tab is one subject, and the tab you are on is the only thing that draws - so
// the front door is not asked about, and tailscale is not run, unless you are
// looking at it.
let settingsTab = "spending";

// The tabs and what is behind each, as one list. The row of buttons and the body
// are built from it, so a tab that draws nothing, or a card that no tab reaches,
// cannot happen quietly.
function settingsTabList() {
  return [
    ["spending", "Spending", () => [spendCard(), budgetCard()]],
    ["agents", "Agents", () => [howAgentsCard()]],
    // People is the one tab that is not always there: a member is never sent the
    // list, and for them the tab is as absent as the screen is.
    ["people", "People", () => (state.people ? [peopleCard()] : []), () => !!state.people],
    ["safety", "Keeping it safe", () => [safetyCard()]],
    ["dev", "Developer", () => [devItemsCard()]],
  ].filter(t => !t[3] || t[3]());
}

function drawSettings() {
  $("headbtns").innerHTML = "";
  $("title").textContent = "Settings";
  $("sub").textContent = "What it spends, and how it works";
  const body = stage();
  body.innerHTML = "";

  const tabs = settingsTabList();
  // The People tab can go away underneath you - a member's state has no list -
  // and a tab that is no longer there must not leave the page blank.
  if (!tabs.some(([k]) => k === settingsTab)) settingsTab = tabs[0][0];

  const row = document.createElement("div");
  row.className = "btns"; row.style.margin = "0 0 4px"; row.dataset.k = "settingstabs";
  for (const [k, label] of tabs) {
    row.append(button(label, settingsTab === k ? "on" : "quiet",
      () => { settingsTab = k; draw(); }));
  }
  body.append(row);

  for (const card of tabs.find(([k]) => k === settingsTab)[2]()) {
    card.style.marginTop = "10px";
    body.append(card);
  }
}

function spendCard() {
  const s = state.spend || {}, cfg = state.settings || {};
  const spend = document.createElement("div"); spend.className = "card";
  spend.innerHTML = `<div class="label">Spending</div>
    <div class="kv"><span>today</span><span>${money(s.day)}${s.budget_day ? " of " + money(s.budget_day) : ""}</span></div>
    <div class="kv"><span>this week</span><span>${money(s.week)}${s.budget_week ? " of " + money(s.budget_week) : ""}</span></div>`;
  if (s.budget_week || s.budget_day) {
    const of = s.budget_week || s.budget_day, used = s.budget_week ? s.week : s.day;
    const pct = Math.min(100, Math.round((used / of) * 100));
    spend.innerHTML += `<div class="bar"><i style="width:${pct}%"></i></div>
      <div class="capsub">${pct}% of ${s.budget_week ? "the week" : "today"} spent</div>`;
  } else {
    spend.innerHTML += `<div class="capsub" style="margin-top:8px">No budget set — nothing will warn you. Spending is still counted.</div>`;
  }
  return spend;
}

function budgetCard() {
  const s = state.spend || {}, cfg = state.settings || {};
  const budget = document.createElement("div"); budget.className = "card";
  budget.innerHTML = `<div class="label">Budget</div>`;
  budget.append(amountRow("A day", "Dollars. Leave it empty for no daily limit.",
    s.budget_day, v => act("budget", "day", v)));
  budget.append(amountRow("A week", "The one the weekly report is measured against.",
    s.budget_week, v => act("budget", "week", v)));
  const warn = (s.warn_at || []).map(f => Math.round(f * 100)).join(",");
  budget.append(choiceRow("Knock me at", "Once per threshold, not on every step after it.", [
    ["50,80,100", "50 · 80 · 100%"],
    ["80,100", "80 · 100%"],
    ["100", "100% only"],
    ["", "Never"],
  ], warn, v => act("warn-at", "", v)));
  budget.append(Object.assign(document.createElement("div"), {
    className: "capsub",
    textContent: "A budget warns. It does not stop an agent mid-job — that is what Pause is for.",
  }));
  return budget;
}

function howAgentsCard() {
  const s = state.spend || {}, cfg = state.settings || {};
  const how = document.createElement("div"); how.className = "card";
  how.innerHTML = `<div class="label">How agents work</div>`;
  how.append(choiceRow("When an agent needs you",
    "Waiting keeps the job warm; parking lets the agent get on with the next one.", [
      ["off", "Park it and knock"], ["on", "Stop and wait"],
    ], cfg.wait_at_gate ? "on" : "off", v => act("setting", "wait-at-gate", v)));
  how.append(choiceRow("Agents working at once",
    "Each one is a Claude session, and they share your account.", [
      ["0", "No limit"], ["1", "1"], ["2", "2"], ["3", "3"],
    ], cfg.max_concurrent ?? 0, v => act("setting", "max-concurrent", v)));
  how.append(choiceRow("Give up on a job after",
    "A job that has not finished by here is stuck, not slow.", [
      ["20", "20 steps"], ["40", "40 steps"], ["80", "80 steps"],
    ], cfg.max_steps ?? 40, v => act("setting", "max-steps", v)));
  how.append(choiceRow("Review loops",
    "Overrides every workflow's own cap. A loop is the expensive way to be wrong.", [
      ["workflow", "Each workflow's own"], ["3", "3 rounds"], ["5", "5 rounds"], ["none", "No cap"],
    ], cfg.max_rounds === -1 ? "none" : cfg.max_rounds ? String(cfg.max_rounds) : "workflow",
    v => act("setting", "max-rounds", v)));
  return how;
}

function safetyCard() {
  // The controls that were command-line only. Door status is asked for when this
  // page is drawn rather than carried in every state: it runs tailscale.
  const ctl = document.createElement("div"); ctl.className = "card"; ctl.dataset.k = "controls";
  ctl.innerHTML = `<div class="label">Keeping it safe</div>`;
  const cs = controlState;
  if (!cs.loaded && !cs.loading) {
    cs.loading = true;
    query("control-status").then(r => { Object.assign(cs, r, { loaded: true, loading: false }); draw(); })
      .catch(() => { cs.loading = false; });
  }

  // the front door
  const door = document.createElement("div"); door.className = "setrow"; door.dataset.k = "door";
  const d = cs.door || {};
  door.innerHTML = `<div class="setmain"><div class="setname">The front door</div>
    <div class="capsub">${!cs.loaded ? "Checking…" : !d.available ? "Tailscale is not installed, so nothing outside this machine can reach KnockBot."
      : d.open ? `Open at <span class="mono">${esc(d.url)}/mcp</span> — ChatGPT and other connectors can reach it. The viewer itself never can.`
      : "Closed — nothing outside this machine can reach KnockBot. Agents, routines and this window keep working."}</div></div>`;
  if (cs.loaded && d.available) {
    const db = document.createElement("div"); db.className = "btns"; db.style.marginLeft = "auto";
    db.append(button(d.open ? "Close the door" : "Open the door", d.open ? "" : "pri", async () => {
      if (d.open && !confirm("Close the front door? ChatGPT and any other connector lose their way in until it is opened again.")) return;
      const { ok } = await act("control", d.open ? "door-close" : "door-open");
      if (ok) { cs.loaded = false; draw(); }
    }));
    door.append(db);
  }
  ctl.append(door);

  // the portal - this machine's viewer, on your own devices, over Tailscale
  const port = document.createElement("div"); port.className = "setrow"; port.dataset.k = "portal";
  const pt = cs.portal || {};
  const whoList = (pt.who || []).join(", ");
  port.innerHTML = `<div class="setmain"><div class="setname">Reach it from your own devices</div>
    <div class="capsub">${!cs.loaded ? "Checking…" : !pt.available ? "Tailscale is not installed, so there is nothing to reach it through."
      : pt.on ? `Open at <span class="mono">${esc(pt.url || "")}</span> — sign in to your tailnet on a phone or laptop and it is the same KnockBot. Only ${esc(whoList || "you")} gets in; everyone else gets nothing.${pt.serving ? "" : " <b>Tailscale is not forwarding it yet — turn it off and on again.</b>"}`
      : `Off — KnockBot answers only at this machine. Turning it on puts this window on your phone and laptop through Tailscale's tunnel, for ${esc(whoList || "you")} alone. Nothing goes on the public internet.`}</div></div>`;
  if (cs.loaded && pt.available) {
    const psw = document.createElement("button"); psw.className = "switch" + (pt.on ? " on" : "");
    psw.onclick = async () => {
      const { ok, why } = await act("control", pt.on ? "portal-off" : "portal-on");
      if (ok) { cs.loaded = false; draw(); toast(pt.on ? "Portal closed." : "Portal open — open it on your phone from the tailnet."); }
    };
    port.append(psw);
  }
  ctl.append(port);

  // who may come through the portal
  if (cs.loaded && (cs.portal || {}).on) {
    const pw = document.createElement("div"); pw.className = "setrow"; pw.dataset.k = "portalwho";
    pw.innerHTML = `<div class="setmain"><div class="setname">Who it answers</div>
      <div class="capsub">Tailnet logins, separated by commas. Anyone else on the tailnet is refused exactly as a stranger is. Leave it as <span class="mono">me</span> for this machine's own account.</div></div>`;
    const input = document.createElement("input"); input.className = "inp"; input.style.maxWidth = "320px";
    input.value = whoList; input.placeholder = "me";
    const pb = document.createElement("div"); pb.className = "btns"; pb.style.marginLeft = "auto";
    pb.append(input, button("Save", "", async () => {
      const v = input.value.trim() || "me";
      const { ok, why } = await act("control", "portal-who:" + v);
      if (ok) { cs.loaded = false; draw(); toast("Saved."); }
    }));
    pw.append(pb);
    ctl.append(pw);
  }

  // all work
  const work = document.createElement("div"); work.className = "setrow"; work.dataset.k = "pauseall";
  work.innerHTML = `<div class="setmain"><div class="setname">All work</div>
    <div class="capsub">${cs.paused ? `Paused${cs.why ? " — " + esc(cs.why) : ""}${cs.since ? " since " + esc(when(cs.since)) : ""}. Nothing new starts until you resume.`
      : "Running. Pausing lets jobs finish the step they are on and starts nothing new — not even routines — until you resume."}</div></div>`;
  if (cs.loaded) {
    const wb = document.createElement("div"); wb.className = "btns"; wb.style.marginLeft = "auto";
    wb.append(button(cs.paused ? "Resume everything" : "Pause everything", cs.paused ? "pri" : "", async () => {
      const { ok } = await act("control", cs.paused ? "resume-all" : "pause-all");
      if (ok) { cs.loaded = false; draw(); }
    }));
    work.append(wb);
  }
  ctl.append(work);

  // connectors
  const conn = document.createElement("div"); conn.className = "setrow"; conn.dataset.k = "revoke";
  conn.innerHTML = `<div class="setmain"><div class="setname">Connectors</div>
    <div class="capsub">Disconnecting cuts off every connector that has signed in — ChatGPT included. Each would have to be added again.</div></div>`;
  const rb2 = document.createElement("div"); rb2.className = "btns"; rb2.style.marginLeft = "auto";
  rb2.append(button("Disconnect every connector", "danger", async () => {
    if (!confirm("Disconnect every connector? Every sign-in and token stops working, and each connector has to be added again.")) return;
    await act("control", "revoke-all");
  }));
  conn.append(rb2);
  ctl.append(conn);

  // everything
  const off = document.createElement("div"); off.className = "setrow"; off.dataset.k = "shutdown";
  off.innerHTML = `<div class="setmain"><div class="setname">Shut KnockBot down</div>
    <div class="capsub">Closes the door and stops the service. Agents, jobs and history stay on disk. Opening KnockBot from the menu starts it again.</div></div>`;
  const sb2 = document.createElement("div"); sb2.className = "btns"; sb2.style.marginLeft = "auto";
  sb2.append(button("Shut it down", "danger", async () => {
    if (!confirm("Shut KnockBot down? The door closes and the service stops. This window will lose it; open KnockBot again from the menu to start it.")) return;
    await act("control", "shutdown");
    toast("Shutting down. Open KnockBot from the menu to start it again.");
  }));
  off.append(sb2);
  ctl.append(off);
  return ctl;
}

function devItemsCard() {
  const dev = document.createElement("div"); dev.className = "card"; dev.dataset.k = "devitems";
  dev.innerHTML = `<div class="label">Developer items</div>`;
  const drow = document.createElement("div"); drow.className = "setrow";
  drow.innerHTML = `<div class="setmain"><div class="setname">Show test and developer items</div>
    <div class="capsub">${devMode()
      ? "On — engine self-tests, trial routines and anything marked as test material are shown, with a TEST badge and a switch on each to mark or unmark it."
      : "Off — the app shows only real work. Turn it on to see and mark test material."}</div></div>`;
  const dsw = document.createElement("button"); dsw.className = "switch" + (devMode() ? " on" : "");
  dsw.onclick = () => act("setting", "show-dev", devMode() ? "off" : "on");
  drow.append(dsw);
  dev.append(drow);

  // Separate switch, on purpose. Auditing a real job is not the same wish as
  // wanting the workbench, and one control for both meant turning on trial
  // agents and self-tests to read a step list.
  const on = !!(state.settings && state.settings.show_workings);
  const wrow = document.createElement("div"); wrow.className = "setrow";
  wrow.innerHTML = `<div class="setmain"><div class="setname">Show the workings</div>
    <div class="capsub">${on
      ? "On — every job carries its step log, read back out of its own working copy, so what led to an answer can be read rather than taken on trust."
      : "Off — a job shows where it got to. Turn this on to see each step behind it."}</div></div>`;
  const wsw = document.createElement("button"); wsw.className = "switch" + (on ? " on" : "");
  wsw.onclick = () => act("setting", "show-workings", on ? "off" : "on");
  wrow.append(wsw);
  dev.append(wrow);
  return dev;
}

// ------------------------------------------------------------------- side

// The right-hand pane is GrokBot's agent-screen slot, and what we have instead
// of a screen is the working copy: what this job is, what it has changed, and
// the things you can do to it. Everything about one job lives here, so the
// conversation never has to carry a control panel.
// An agent's desk, in the panel a job uses for its working copy.
//
// It was a dropdown, which is the wrong shape for a folder: a dropdown closes the
// moment you look away from it, and a folder is a place you work in - open a file,
// come back, add another. The panel stays until you close it.
function drawDeskSide(live) {
  const a = agents().find(x => x.id === deskAgent) || agents().find(x => x.id === sel);
  if (!a) { live.innerHTML = `<div class="empty">Pick an agent.</div>`; return; }
  const where = "agent:" + a.id;
  $("sidetitle").textContent = a.name + "'s desk";

  const body = document.createElement("div");
  const what = Object.assign(document.createElement("div"), { className: "capsub",
    textContent: "What it keeps between jobs. A job's own folder is scratch; this is not." });
  // dataset is read-only, so it cannot go in the Object.assign above. Doing that
  // throws, and draw() catches every exception and shows a toast - so the screen
  // half-draws and the only sign is a message that scrolls away.
  what.dataset.k = "deskwhat";
  body.append(what);

  const got = folders.get(where + "|");
  if (!got) {
    folders.set(where + "|", { loading: true });
    query("files-in", where, "").then(r => {
      folders.set(where + "|", { ...r, loading: false }); draw();
    }).catch(() => { folders.set(where + "|", { loading: false, files: [] }); draw(); });
  }

  const list = document.createElement("div");
  list.className = "desklist"; list.dataset.k = "desklist";
  if (!got || got.loading) {
    list.append(Object.assign(document.createElement("div"),
      { className: "capsub", textContent: "Looking…" }));
  } else if (!(got.files || []).length) {
    list.append(Object.assign(document.createElement("div"), { className: "capsub",
      textContent: "Nothing on it yet. It writes here when it learns something worth "
        + "keeping, and you can leave it something." }));
  } else {
    for (const f of got.files) {
      const row = button(f.name + (f.dir ? "/" : ""), "choice", () => {
        if (f.dir) { agentTab = "files"; folderAt.set(where, f.name); sideOpen = false; draw(); return; }
        showFile(where, f.name, true);
      });
      row.append(Object.assign(document.createElement("span"), { className: "capsub",
        textContent: "  " + (f.dir ? "folder" : size(f.size)) + " · " + when(f.when) }));
      list.append(row);
    }
  }
  body.append(list);

  // Two ways in, because they are two different acts. A file that already exists
  // is picked; one that does not yet is typed - and having only the first meant
  // leaving a note for an agent involved opening an editor somewhere else first.
  const row = document.createElement("div"); row.className = "btns"; row.dataset.k = "deskadd";
  const picker = document.createElement("input");
  picker.type = "file"; picker.multiple = true; picker.style.display = "none";
  picker.onchange = () => {
    const files = [...(picker.files || [])];
    picker.value = "";
    if (files.length) dropInto(where, files, "");
  };
  row.append(button("Add files…", "quiet", () => picker.click()), picker);
  row.append(button("New file", "quiet", () => newDeskFile(a, where)));
  body.append(row);

  // And dropped, which is how most things arrive.
  body.className = "deskdrop";
  body.ondragover = e => { e.preventDefault(); body.classList.add("dropping"); };
  body.ondragleave = () => body.classList.remove("dropping");
  body.ondrop = e => {
    e.preventDefault(); body.classList.remove("dropping");
    dropInto(where, [...(e.dataTransfer?.files || [])], "");
  };
  patch(live, body);
}

// A file typed rather than picked: a note, a standing instruction, a list.
//
// Written through the same drop the picker uses, so there is one path onto a
// desk and not two that can disagree about where a file lands or how big it may
// be. Text is encoded properly on the way, because a note with an em dash in it
// is not a reason for base64 to throw.
function newDeskFile(a, where) {
  const wrap = document.createElement("div");
  wrap.className = "modalwrap in"; wrap.dataset.k = "newfile";
  wrap.innerHTML = `<div class="modal pick">
      <div class="modalhead"><span>New file on ${esc(a.name)}'s desk</span></div>
      <div class="pickbody">
        <input class="edit" id="nfname" placeholder="notes.md" spellcheck="false">
        <textarea class="edit nfbody" id="nfbody" rows="14"
          placeholder="Anything you want it to keep and re-read: a standing instruction, a format, a list."></textarea>
      </div>
    </div>`;
  const close = () => { wrap.classList.add("out"); setTimeout(() => wrap.remove(), FADE); };
  wrap.onclick = e => { if (e.target === wrap) close(); };
  const head = wrap.querySelector(".modalhead");
  head.append(button("Save", "pri", async () => {
    const name = wrap.querySelector("#nfname").value.trim();
    const text = wrap.querySelector("#nfbody").value;
    if (!name) { toast("Give it a name — notes.md, say."); return; }
    const { ok } = await act("file-drop", "", JSON.stringify({
      where, sub: "", name, data: utf8base64(text),
    }));
    if (!ok) return;            // act has already said why
    folders.delete(where + "|");
    toast("Saved to the desk.");
    close(); draw();
  }));
  head.append(button("Close", "quiet", close));
  document.body.append(wrap);
  wrap.querySelector("#nfname").focus();
  const esc2 = e => { if (e.key === "Escape") { close(); document.removeEventListener("keydown", esc2); } };
  document.addEventListener("keydown", esc2);
}

// btoa throws on anything outside Latin-1, and this codebase writes em dashes in
// every other sentence.
function utf8base64(text) {
  const bytes = new TextEncoder().encode(text);
  let out = "";
  for (const b of bytes) out += String.fromCharCode(b);
  return btoa(out);
}

// Whether what the side panel is showing belongs to this agent. A desk names its
// agent outright; a job has to be looked up, because `selJob` is matched against
// every agent's jobs and nothing stopped it finding somebody else's.
function sidePanelIsAbout(id) {
  if (sideView === "desk") return !deskAgent || deskAgent === id;
  if (!selJob) return true;
  const owner = agents().find(a => (a.jobs || []).some(j => j.id === selJob));
  return !owner || owner.id === id;
}

function drawSide() {
  $("app").classList.toggle("side", sideOpen);
  if (!sideOpen) return;
  const live = $("sidebody");
  if (sideView === "desk") { drawDeskSide(live); return; }
  const j = agents().flatMap(a => a.jobs || []).find(x => x.id === selJob);
  if (!j) { live.innerHTML = `<div class="empty">Pick a job.</div>`; return; }
  const body = document.createElement("div");
  $("sidetitle").textContent = j.id + " — " + j.title;

  const head = document.createElement("div"); head.dataset.k = "facts";
  head.innerHTML = `<div class="kv"><span>state</span><span><i class="dot ${cls(stateOf(j))}"></i> ${esc(stateOf(j))}${j.closed && j.status !== "done" ? " · was " + esc(j.status) : ""}</span></div>` +
    (j.workflow ? `<div class="kv"><span>workflow</span><span>${esc(j.workflow)}</span></div>` : "") +
    (j.step ? `<div class="kv"><span>step</span><span>${esc(j.step)}${j.round ? " · round " + j.round : ""}</span></div>` : "") +
    `<div class="kv"><span>steps run</span><span>${j.step_no || 0}</span></div>
     <div class="kv"><span>cost</span><span>${money(j.spent)}</span></div>` +
    (j.created ? `<div class="kv"><span>asked for</span><span>${esc(when(j.created))}</span></div>` : "");
  body.append(head);

  if (j.asking) {
    const ask = document.createElement("div"); ask.className = "sideask"; ask.dataset.k = "ask";
    ask.textContent = j.asking;
    body.append(ask);
    // A held question has been written down and not said out loud, so the thread
    // stays quiet about it - and this panel reads the job rather than the thread,
    // so it showed the question and its choices with no hint that they were not
    // in the conversation. Two surfaces disagreeing about whether you have been
    // asked something is worse than either answer on its own.
    //
    // Shown, not hidden: answering from here names the job, so it is unambiguous
    // whichever order you do it in.
    if (j.held) {
      const queued = Object.assign(document.createElement("div"),
        { className: "capsub",
          textContent: "Queued behind another question, so it is not in the " +
            "conversation yet. Answering it here is fine." });
      queued.dataset.k = "queued";
      body.append(queued);
    }
  }

  const btns = document.createElement("div"); btns.className = "btns"; btns.dataset.k = "sidebtns";
  const add = (l, k, f) => btns.append(button(l, k, f));
  if (j.gate_step) {
    add("Approve", "pri", () => act("approve", j.id, j.gate_step));
    add("Refuse", "danger", () => act("refuse", j.id));
  } else if (j.status === "waiting on you") {
    // No options means the answer is words or a yes, and the panel offered
    // nothing at all for it. jobAnswers gives it both, the same ones the card
    // and the conversation get, from the one place that decides what a question
    // looks like.
    jobAnswers(j, btns, add);
  } else if (j.status === "running" || j.status === "waiting") {
    add("Stop", "danger", () => act("stop", j.id));
  } else if (!j.closed) {
    add("Run again", "", () => act("again", j.id));
  }
  if (!j.closed) add("Close", "quiet", () => act("close", j.id));
  if (btns.children.length) body.append(btns);

  // What it actually did, step by step, when the workings are switched on. A
  // job speaks on one updating line, so the latest summary is on screen and the
  // four before it are not - which is the right default and the wrong thing to
  // have no way back from. Read out of the job's own git history on demand.
  if (state.settings && state.settings.show_workings) body.append(stepsCard(j));

  if (j.brief) {
    // The brief grows a "[<who> answered: ... -> ...]" block (older ones say "you") every time you
    // settle a question. Read back as a paragraph it is unreadable; they are
    // the conversation that shaped the job, so they are shown as one.
    const answers = [];
    const asked = j.brief.replace(/\n*\[(?:[^\]\n:]{1,40}) answered:\s*([\s\S]*?)\s*->\s*([\s\S]*?)\]/g,
      (_, q, ans) => { answers.push([q.trim(), ans.trim()]); return ""; }).trim();
    const brief = document.createElement("div"); brief.dataset.k = "brief";
    brief.innerHTML = `<div class="label" style="margin-top:18px">The brief</div>
      <div class="say">${esc(asked)}</div>`;
    body.append(brief);
    if (answers.length) {
      const qa = document.createElement("div"); qa.dataset.k = "answers";
      qa.innerHTML = `<div class="label" style="margin-top:18px">What you settled</div>` +
        answers.map(([q, ans]) => `<div class="qa">
            <div class="capsub">${esc(q.split("\n")[0])}</div>
            <div>${esc(ans)}</div>
          </div>`).join("");
      body.append(qa);
    }
  }

  if (j.files?.length) {
    const files = document.createElement("div"); files.dataset.k = "files";
    files.innerHTML = `<div class="label" style="margin-top:18px">Files</div>`;
    const wrap = document.createElement("div"); wrap.className = "files";
    for (const f of j.files) {
      const b = document.createElement("button"); b.className = "file";
      b.textContent = f;
      b.onclick = () => showFile(j.id, f);
      wrap.append(b);
    }
    files.append(wrap); body.append(files);
  }

  if (j.diff) {
    const d = document.createElement("div"); d.dataset.k = "diff";
    d.innerHTML = `<div class="label" style="margin-top:18px">Changes</div><pre>${esc(j.diff)}</pre>`;
    body.append(d);
  }

  patch(live, body);
}

let lastChatFor = "", lastPlace = "";

function draw() {
  // A row that is being carried must not be swept away by the thirty-second
  // poll. The redraw is not queued either: the drop does its own draw, with the
  // new order already in `state`, so nothing is lost by skipping this one.
  if (reordering()) return;
  try { drawAll(); } catch (err) {
    // A screen that fails silently looks like an application that has stopped
    // listening: every click changes nothing, and nothing says why.
    console.error(err);
    toast("That screen did not draw: " + err.message);
  }
}

// Settings belongs to the owner, all of it: the budget everybody is measured
// against, the front door, the portal, who may sign in, and the switch that stops
// every agent. The server refuses every one of those actions for a member, so the
// button is not there either - a control that is offered and then refused is worse
// than one that was never shown.
//
// Only an explicit false hides it. A state with no `you` at all is an older
// service or a test harness, and guessing "member" there would hide the screen
// from the one person who has always had it.
function ownerNav() {
  const owner = (state.you || {}).admin !== false;
  const gear = document.querySelector('.navbtn[data-v="settings"]');
  if (gear) gear.hidden = !owner;
  if (!owner && view === "settings") view = "work";
}

// The lit item in the nav is whatever is actually on screen. Read off `view`
// every draw rather than set beside each of the eight places that change it:
// seven of them remembered and the eighth did not, and the eighth is the one
// nobody clicks - the restore after the service updates itself and the app
// reloads. That put you on Work with another screen lit, and it was invisible
// for as long as index.html happened to hard-code the screen those restores
// usually landed on. Adding a new first item moved it, and the next reload lit
// the wrong thing for everybody.
function markNav() {
  document.querySelectorAll(".navbtn").forEach(x =>
    x.classList.toggle("on", x.dataset.v === view));
}

function drawAll() {
  // The side panel belongs to the agent on screen.
  //
  // Every agent switch closes it, and this is the guard for the switch that
  // forgets: nine call sites set `sel`, and the panel carries no label saying
  // whose desk or whose job it is showing, so one that slips through reads as
  // this agent's files. Corrected before anything draws, so the desk button's
  // own on/off state agrees with it in the same frame.
  if (sideOpen && !sidePanelIsAbout(sel)) closeAgentPanels();
  ownerNav();
  markNav();
  drawRail();
  if ($("head")) $("head").classList.toggle("chat", view === "work");
  // Settings and Businesses have nothing to list down the side; an empty column
  // there is just a gap between the menu and the page.
  if ($("app")) $("app").classList.toggle("norail",
    view === "settings" || view === "biz" || view === "landing");
  if (view !== "settings") controlState.loaded = false;
  if (view !== "work" && $("headleft")) $("headleft").innerHTML = "";
  STAGE = document.createElement("div");
  // The Desk is the screen you land on; drawLanding is in desk.js. Leaving it
  // is what moves the "since you've been gone" mark, so the else matters as
  // much as the if.
  if (view === "landing") drawLanding(); else leaveDesk();
  if (view === "work") drawWork();
  else if (view === "agents") drawAgent();
  else if (view === "flows") drawFlows();
  else if (view === "caps") drawCaps();
  else if (view === "biz") drawBiz();
  else if (view === "settings") drawSettings();

  // A conversation opens at its newest end, like every conversation. And if you
  // were already at the bottom, an arriving message keeps you there; if you had
  // scrolled up to read something, it leaves you where you were.
  if (view !== "work" && $("composer")) patch($("composer"), document.createElement("div"));
  const pane = $("body");
  const wasAtBottom = pane.scrollHeight - pane.scrollTop - pane.clientHeight < 160;
  const changedAgent = view === "work" && lastChatFor !== sel;
  patch(pane, STAGE);
  // Every other page opens at its top. The pane is one element shared by every
  // screen, so without this an agent's page opened wherever the chat had been
  // scrolled to - the bottom.
  // Deliberately not keyed on agentTab. Changing agent or screen is arriving
  // somewhere new and opens at the top; switching tabs on the agent you are
  // already reading is not, and throwing you back to the top of the page each
  // time is how you lose the thing you were looking at.
  const place = view + ":" + sel + ":" + (typeof bizSel !== "undefined" ? bizSel : "");
  if (view !== "work" && place !== lastPlace) pane.scrollTop = 0;
  lastPlace = place;
  if (view === "work" && (changedAgent || wasAtBottom)) {
    pane.scrollTop = pane.scrollHeight;
    requestAnimationFrame(() => { pane.scrollTop = pane.scrollHeight; });
  }
  if (view === "work") lastChatFor = sel;
  drawSide();
}

// The rail is a column on a desk and a drawer on a phone (see the small-screen
// block at the foot of style.css). Everything below is the drawer: nothing here
// runs on a wide screen, because `narrow` is false and the class it toggles
// styles nothing above the breakpoint.
const narrow = () => matchMedia("(max-width:720px)").matches;
const railOpen = on => $("app").classList.toggle("railopen", on);

document.querySelectorAll(".navbtn").forEach(b => b.onclick = () => {
  view = b.dataset.v; editing = null; draft.field = ""; draw();
  // Picking a section on a phone means "show me that list", so the drawer opens
  // with what was just asked for - except where there is no list to show.
  if (narrow()) railOpen(view !== "settings" && view !== "biz" && view !== "landing");
});
// Everything below listens on the document rather than on the panes themselves.
// The panes are rebuilt - by patch here, by the whole skeleton being replaced in
// the test harnesses - and a listener bound to an element that has since been
// thrown away is a control that silently stops working.
if ($("railtoggle")) $("railtoggle").onclick = () => $("app").classList.toggle("railopen");

document.addEventListener("click", e => {
  const app = $("app");
  if (!app) return;
  // Choosing something is the end of the errand the drawer was opened for.
  if (e.target.closest("#raillist .row")) { railOpen(false); return; }
  // A tap on the conversation behind the scrim dismisses it.
  if (app.classList.contains("railopen") && !e.target.closest("#rail") && e.target.closest("#main")) {
    e.stopPropagation(); railOpen(false);
  }
}, true);

// Rotating a phone, or dragging a window wide again, must not leave the drawer
// latched open over a layout that has a column for it.
addEventListener("resize", () => { if (!narrow()) railOpen(false); });

// The on-screen keyboard. index.html asks for interactive-widget=resizes-content,
// which makes a browser shrink the layout to what is left; where that is not
// honoured the keyboard is simply painted over the page and the composer ends up
// behind it. The visual viewport knows in both cases, so the gap between it and
// the window is the height the composer has to stay clear of - and it is zero
// when the layout already shrank, so the two never fight.
if (window.visualViewport) {
  const vv = window.visualViewport;
  const keyboard = () => {
    const gap = Math.max(0, innerHeight - vv.height - vv.offsetTop);
    // Under 120px that is a browser bar sliding away, not a keyboard. Reacting
    // to it makes the composer hop about while the page is scrolled.
    document.documentElement.style.setProperty("--kb", (gap > 120 ? Math.round(gap) : 0) + "px");
  };
  vv.addEventListener("resize", keyboard);
  vv.addEventListener("scroll", keyboard);
  keyboard();
}

// Swiping the drawer away. A drawer you can only dismiss by aiming at the chat
// behind it is a drawer you tap twice, so dragging it left closes it.
let swipeX = null, swipeY = null;
document.addEventListener("touchstart", e => {
  if (!e.target.closest("#rail")) { swipeX = null; return; }
  const t = e.touches[0]; swipeX = t.clientX; swipeY = t.clientY;
}, { passive: true });
document.addEventListener("touchmove", e => {
  if (swipeX === null) return;
  const t = e.touches[0], dx = t.clientX - swipeX, dy = t.clientY - swipeY;
  // Leftwards, and more sideways than up: scrolling down a long list of agents
  // drifts sideways too, and that must not put the drawer away.
  if (dx < -48 && Math.abs(dx) > Math.abs(dy) * 1.6) { railOpen(false); swipeX = null; }
}, { passive: true });
const swipeEnd = () => { swipeX = null; };
document.addEventListener("touchend", swipeEnd, { passive: true });
document.addEventListener("touchcancel", swipeEnd, { passive: true });
$("closeside").onclick = () => { sideOpen = false; draw(); };
$("refresh").onclick = () => load(true);
// The stream is the fast path, not the only one. A service restart, a laptop
// waking, a dropped connection - the browser reconnects on its own but nothing
// has changed since, so no event arrives and the screen sits there being wrong.
// Catching up on reconnect is the fix; the slow poll is the belt to that brace.
const events = new EventSource("/api/events");
events.addEventListener("change", () => load());
events.addEventListener("hello", () => load(true));
events.onopen = () => load(true);
events.onerror = () => toast("Lost the service — trying again.");
setInterval(() => load(), 30000);
// The first load, then back to wherever the reload interrupted you. After it,
// because restoring a selected agent before there are any agents restores
// nothing.
load().then(takeMyPlaceBack);
