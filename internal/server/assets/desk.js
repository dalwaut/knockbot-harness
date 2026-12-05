// The Desk — the screen you land on.
//
// Everywhere else in this app answers "what is this agent doing?". This one
// answers the question you actually arrive with: is anything waiting on me, and
// what happened while I was not looking. It is the first thing in the nav and
// the screen the app opens on.
//
// The view is `landing`, not `desk`, on purpose. `sideView === "desk"` already
// means an agent's own folder - its desk - and two switches in one codebase
// reading `"desk"` for two different things is a bug waiting for somebody in a
// hurry. The screen is called The Desk; the code is not.
//
// Nothing new is sent for this screen. Every line below is derived from the
// state the viewer already polls - the jobs on each agent and their timestamps -
// because a field added for one screen is a field that has to survive the
// hand-copied structs between the store and the viewer, and twice it has not.

// Two shapes, the same content. The Board is one column read top to bottom; the
// Hall stands the waiting agents in a queue and puts whoever is at the front at
// your desk. Per viewer and per browser, like everything else about how one
// person likes to look at this.
const DESK_SHAPE = "knockbot:desk-shape";
const DESK_SEEN = "knockbot:desk-seen";
let deskShape = "board";
try { if (localStorage.getItem(DESK_SHAPE) === "hall") deskShape = "hall"; } catch { /* private window */ }
let hallFront = "";              // which job is at the desk, in the Hall
let awaySince = null;            // the moment this visit is measuring "away" from

// -------------------------------------------------------------- what is on it

// Longest-waited first. The thing that has been standing there two hours is the
// thing to answer, and ordering by anything else buries it under whatever
// happened to knock last.
const waitingSince = j =>
  new Date(String(j.updated || j.created || "").replace(" ", "T")).getTime() || Date.now();

const deskWaiting = () => agents()
  .flatMap(a => (a.jobs || []).filter(needsAnswer).map(j => ({ a, j })))
  .sort((x, y) => waitingSince(x.j) - waitingSince(y.j));

// What finished while you were away. Jobs, not chat lines: a job that closed is
// a thing that happened, and it carries its own outcome and the reason it
// stopped. A conversation ticking over is not news.
const deskDone = since => agents()
  .flatMap(a => (a.jobs || []).map(j => ({ a, j })))
  .filter(({ j }) => j.closed && new Date(String(j.closed).replace(" ", "T")) > since)
  .sort((x, y) => String(y.j.closed).localeCompare(String(x.j.closed)))
  .slice(0, 8);

const deskRunning = () => agents()
  .flatMap(a => (a.jobs || []).filter(j => !j.closed &&
    (j.status === "running" || j.status === "waiting")).map(j => ({ a, j })));

// ------------------------------------------------------------------ how long

// Arriving and leaving. The mark is written when you go, never while you are
// here: "since you've been gone" has to keep meaning the same thing for as long
// as you sit reading it, and a mark moved on every draw makes the list empty
// itself under you. A tab that is killed rather than left keeps an older mark,
// which shows a little more history than strictly needed - the safe way round.
function enterDesk() {
  if (awaySince) return;
  let mark = null;
  try { mark = localStorage.getItem(DESK_SEEN); } catch { /* private window */ }
  const d = mark ? new Date(mark) : null;
  // Nothing stored is a first visit, not an infinitely long absence. A day is
  // what "since you've been gone" means when nobody knows.
  awaySince = d && !isNaN(d) ? d : new Date(Date.now() - 24 * 3600e3);
}

function leaveDesk() {
  if (!awaySince) return;
  awaySince = null;
  try { localStorage.setItem(DESK_SEEN, new Date().toISOString()); } catch { /* private window */ }
}
addEventListener("pagehide", leaveDesk);

function spellHours(ms) {
  const mins = Math.round(ms / 60000), hrs = Math.floor(mins / 60);
  if (mins < 2) return "";
  if (mins < 60) return mins + " minutes";
  if (hrs < 48) return hrs + " hour" + (hrs === 1 ? "" : "s");
  return Math.round(hrs / 24) + " days";
}

// How long this one has been standing there. Short, because it sits beside a
// name and is read at a glance, not measured.
function waitedFor(j) {
  const mins = Math.round((Date.now() - waitingSince(j)) / 60000);
  if (mins < 1) return "just now";
  if (mins < 60) return mins + "m";
  const hrs = Math.floor(mins / 60);
  return hrs < 48 ? hrs + "h " + (mins % 60) + "m" : Math.round(hrs / 24) + "d";
}
const waitedLong = j => Date.now() - waitingSince(j) > 3600e3;

const count = n => ["Nothing", "One", "Two", "Three", "Four", "Five", "Six",
  "Seven", "Eight", "Nine", "Ten"][n] || String(n);

// ------------------------------------------------------------------ one knock

// An agent standing at your desk with a question, and the buttons to settle it.
//
// The buttons are the app's own: `jobAnswers` for a question and the same
// Approve/Refuse a gate has everywhere else. This screen must never grow a
// second idea of what answering looks like - that is how the gate card and the
// side panel drifted apart the first time.
function knock(a, j, big) {
  const el = document.createElement("div");
  el.className = "knock" + (big ? " big" : "") + arriving(`[data-k="knock:${j.id}"]`);
  el.dataset.k = "knock:" + j.id;

  const face = document.createElement("div");
  face.className = "knockface";
  face.innerHTML = icon(a.id, big ? 44 : 34, look(a), moodOf(a));
  el.append(face);

  const body = document.createElement("div");
  body.className = "knockbody";
  // The question in the agent's own words. A job with no question on it is at a
  // gate, and then its title is what it wants to do next.
  body.innerHTML = `<div class="knockhead">
      <span class="knockwho">${esc(a.name)}</span>
      <span class="knockbiz">· ${esc(a.biz)}</span>
      <span class="knockwaited${waitedLong(j) ? " long" : ""}">waiting ${waitedFor(j)}</span>
    </div>
    <p class="knockask">${esc(j.asking || j.title)}</p>` +
    (j.asking && j.title ? `<div class="knockjob"><span class="mono">${esc(j.id)}</span> ${esc(j.title)}</div>` : "") +
    (j.held ? `<div class="knockheld">Queued behind your other question — answering it here is fine</div>` : "");

  const btns = document.createElement("div");
  btns.className = "btns knockbtns";
  const add = (l, k, f) => btns.append(button(l, k, f));
  if (j.gate_step) {
    add("Approve", "pri", () => act("approve", j.id, j.gate_step));
    add("Refuse", "danger", () => act("refuse", j.id));
  } else {
    jobAnswers(j, btns, add);
  }
  // Anything this screen will not do is one click away in the conversation,
  // which is where a typed reply, the files and the workings already live.
  add("Open", "quiet", () => openAgentChat(a.id, j.id));
  body.append(btns);
  el.append(body);
  return el;
}

// ------------------------------------------------------------- quiet sections

function quietLine(key, dotCls, left, text, sub) {
  const row = document.createElement("div");
  row.className = "deskline"; row.dataset.k = key;
  row.innerHTML = `<span class="deskwhen mono">${esc(left)}</span>
    <span class="dot ${dotCls}"></span>
    <span class="deskwhat">${esc(text)}${sub ? `<span class="desksub">${esc(sub)}</span>` : ""}</span>`;
  return row;
}

// The time it happened, or the day if it was not today. The away window can be
// days long, and a column of bare clock times across a midnight says four things
// happened this morning when three of them happened yesterday.
const clock = t => {
  const d = new Date(String(t).replace(" ", "T"));
  if (isNaN(d)) return "";
  return d.toDateString() === new Date().toDateString()
    ? d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })
    : d.toLocaleDateString(undefined, { day: "numeric", month: "short" });
};

function deskSection(title, rows, empty) {
  const sec = document.createElement("section");
  sec.className = "desksec"; sec.dataset.k = "sec:" + title;
  sec.innerHTML = `<h3 class="label">${esc(title)}</h3>`;
  if (!rows.length) {
    sec.innerHTML += `<p class="deskempty">${esc(empty)}</p>`;
    return sec;
  }
  for (const r of rows) sec.append(r);
  return sec;
}

function whileAway() {
  return deskSection("While you were away", deskDone(awaySince).map(({ a, j }) =>
    quietLine("done:" + j.id, cls(j.status), clock(j.closed),
      j.title, a.name + (j.note ? " · " + j.note : ""))),
    "Nothing finished while you were away.");
}

function stillGoing() {
  return deskSection("Still going", deskRunning().map(({ a, j }) =>
    quietLine("run:" + j.id, cls(stateOf(j)), "",
      j.title, a.name + (j.step ? " · " + j.step : "") + " · " + money(j.spent))),
    "Nothing is running.");
}

// --------------------------------------------------------------- the two shapes

function boardShape(waiting) {
  const sec = deskSection("At your desk", waiting.map(({ a, j }) => knock(a, j)),
    "Nobody is waiting on you.");
  return [sec];
}

// The Hall. They queue, nearer is larger and brighter, and whoever is at the
// front is at your desk with their question open. Answering one takes it out of
// the line and the next steps forward on its own, because the list is redrawn
// from what is still waiting.
function hallShape(waiting) {
  const out = [];
  const front = waiting.find(w => w.j.id === hallFront) || waiting[0];
  if (waiting.length) {
    const line = document.createElement("div");
    line.className = "corridor"; line.dataset.k = "corridor";
    const size = [60, 48, 42, 38], fade = [1, .58, .46, .38];
    waiting.forEach(({ a, j }, i) => {
      const who = document.createElement("button");
      who.className = "inline" + (j === front.j ? " front" : "");
      who.dataset.k = "inline:" + j.id;
      who.style.opacity = j === front.j ? 1 : (fade[i] || .34);
      who.title = a.name + " — waiting " + waitedFor(j);
      who.innerHTML = `<span class="stand">${icon(a.id, size[i] || 36, look(a), moodOf(a))}</span>
        <span class="inlinenm">${esc(a.name)}</span>
        <span class="inlinewt${waitedLong(j) ? " long" : ""}">${esc(waitedFor(j))}</span>`;
      who.onclick = () => { hallFront = j.id; draw(); };
      line.append(who);
    });
    out.push(line);
    out.push(knock(front.a, front.j, true));
  } else {
    out.push(deskSection("At your desk", [], "Nobody is waiting on you."));
  }
  return out;
}

// ------------------------------------------------------------------ the screen

function drawLanding() {
  enterDesk();
  const waiting = deskWaiting();
  const away = spellHours(Date.now() - awaySince.getTime());
  const spent = money(state.spend?.week);

  $("title").textContent = "The Desk";
  $("sub").textContent = waiting.length
    ? "Longest has been waiting " + waitedFor(waiting[0].j)
    : "Nothing is waiting on you";

  // Which shape, in the header rather than on the page: it is about how you
  // like to look at this, not about anything on it.
  $("headbtns").innerHTML = "";
  for (const [id, label] of [["board", "Board"], ["hall", "Hall"]]) {
    $("headbtns").append(button(label, deskShape === id ? "" : "quiet", () => {
      deskShape = id;
      try { localStorage.setItem(DESK_SHAPE, id); } catch { /* private window */ }
      draw();
    }));
  }

  const body = stage();
  const page = document.createElement("div");
  page.className = "desk";

  const head = document.createElement("div");
  head.className = "deskhead"; head.dataset.k = "deskhead";
  head.innerHTML = `<h1 class="deskgreet">${waiting.length
    ? `<span class="count">${count(waiting.length)}</span> ${waiting.length === 1 ? "is" : "are"} waiting.`
    : "Nothing is waiting."}</h1>` +
    `<p class="desksince">${away ? `You were away ${esc(away)}. ` : ""}${esc(spent)} this week.</p>`;
  page.append(head);

  for (const part of (deskShape === "hall" ? hallShape : boardShape)(waiting)) page.append(part);
  page.append(whileAway());
  page.append(stillGoing());

  const foot = document.createElement("p");
  foot.className = "deskfoot"; foot.dataset.k = "deskfoot";
  foot.textContent = waiting.length
    ? "Everything else is under Work."
    : "That is everything. Nothing needs you.";
  page.append(foot);

  body.append(page);
}
