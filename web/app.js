// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 PandaCubGames

// The bundled reference client for the Who Am I game server. The server
// is authoritative: this page only sends intents and renders what it is
// sent (AGENTS.md §0).

"use strict";

const PROTOCOL_VERSION = 1;

// --- Page state ---------------------------------------------------------

const state = {
  ws: null,
  url: "",        // the WebSocket URL of the current connection
  playerID: "",   // our seat, from room_joined
  room: null,     // the latest room_joined/room_update payload
  pending: "",    // which form awaits the server's answer: "create" | "join"
  game: null,     // the running game: players, identities, whose turn
  picking: false, // between pick_for and game_started the game runs without state.game
  lastGame: null, // the ended game, kept so the table stays readable
  viewing: "",    // whose history tab is selected
  everConnected: false, // whether a hello ever arrived on this connection
  history: {},    // per-player history, rebuilt from the message stream
  openQuestions: {}, // question_id -> its history entry, until votes land
};

const $ = (id) => document.getElementById(id);

// show brings one screen to the front and hides the others.
const screens = ["lobby", "waiting", "game", "server-picker", "disconnected"];
function show(name) {
  for (const s of screens) $(s).hidden = s !== name;
}

function setChip(st, text) {
  const chip = $("chip");
  chip.dataset.state = st;
  chip.textContent = text;
}

function fieldError(id, text) {
  const p = $(id);
  p.textContent = text;
  p.hidden = !text;
}

function clearErrors() {
  for (const id of ["create-error", "join-error", "name-error", "start-error", "pick-error", "turn-error"]) {
    fieldError(id, "");
  }
}

// --- Wire ---------------------------------------------------------------

function sendMsg(type, data) {
  if (!state.ws || state.ws.readyState !== WebSocket.OPEN) return;
  state.ws.send(JSON.stringify({ v: PROTOCOL_VERSION, type, data }));
}

// handlers is the dispatch table: one entry per server message type.
// Unknown types are ignored, mirroring the server's unknown_type tolerance.
const handlers = {
  hello(d) {
    state.everConnected = true;
    setChip("connected", "Connected · protocol v" + d.protocol + (d.server ? " · server " + d.server : ""));
    show("lobby");
  },

  rooms(d) {
    renderRoomList(d.rooms);
  },

  room_joined(d) {
    state.playerID = d.player_id;
    state.room = d;
    state.pending = "";
    clearErrors();
    renderWaitingRoom();
    show("waiting");
  },

  room_update(d) {
    state.room = { ...state.room, ...d };
    renderWaitingRoom();
    renderCards();
  },

  error(d) {
    routeError(d.code, d.message);
  },

  // --- Game messages ---

  pick_for(d) {
    show("game");
    $("game-room-name").textContent = state.room ? state.room.name : "";
    $("pick-label").textContent = "Pick an identity for " + nameOf(d.player_id) + " — an identity everyone knows:";
    $("pick-panel").hidden = false;
    $("turn-pill").hidden = true;
    // A new game is starting: drop whatever the last one rendered.
    state.picking = true;
    state.lastGame = null;
    state.history = {};
    state.openQuestions = {};
    state.viewing = "";
    clearGameUI();
    setCenter("Picking identities", "Everyone is picking identities…", "");
  },

  game_started(d) {
    const identities = {};
    for (const o of d.others) identities[o.player_id] = o.identity;
    state.history = {};
    state.openQuestions = {};
    state.picking = false;
    state.lastGame = null;
    state.viewing = state.playerID;
    state.game = {
      players: d.players,
      identities,
      turn: d.turn,
      ownIdentity: "",
      done: {},
    };
    $("pick-panel").hidden = true;
    $("game-over").hidden = true;
    setCenter("Around the table", "The game is on",
      d.turn === state.playerID ? "You ask first" : nameOf(d.turn) + " asks first");
    show("game");
    renderCards();
    renderTurn();
    renderHistory();
  },

  turn(d) {
    if (!state.game) return;
    state.game.turn = d.player_id;
    renderCards();
    renderTurn();
  },

  question_asked(d) {
    setCenter(d.asker === state.playerID ? "You ask" : nameOf(d.asker) + " asks",
      "“" + d.text + "”", "Waiting for everyone to vote");
    $("turn-controls").hidden = true;
    const entry = { kind: "question", text: d.text, tally: null };
    state.openQuestions[d.question_id] = entry;
    historyOf(d.asker).push(entry);
    if (d.asker !== state.playerID) {
      const identity = state.game ? state.game.identities[d.asker] : "";
      renderVoteButtons({ question_id: d.question_id }, ["yes", "no", "not_sure"],
        nameOf(d.asker) + " asks: “" + d.text + "”",
        identity ? "You can see " + nameOf(d.asker) + "'s card: " + identity + ". Answer for them." : "");
    }
    renderHistory();
  },

  votes(d) {
    $("vote-controls").hidden = true;
    const entry = state.openQuestions[d.question_id];
    setCenter(nameOf(d.asker) + " asked", entry ? "“" + entry.text + "”" : "",
      d.tally.yes + " yes · " + d.tally.no + " no · " + d.tally.not_sure + " not sure");
    if (entry) {
      entry.tally = d.tally;
      delete state.openQuestions[d.question_id];
    }
    renderHistory();
  },

  guess_made(d) {
    setCenter(d.player_id === state.playerID ? "You guess" : nameOf(d.player_id) + " guesses",
      "“" + d.guess + "”", "Waiting for everyone to vote");
    $("turn-controls").hidden = true;
    historyOf(d.player_id).push({ kind: "guess", guess: d.guess, correct: null });
    if (d.player_id !== state.playerID) {
      const identity = state.game ? state.game.identities[d.player_id] : "";
      renderVoteButtons({ guess_id: d.guess_id }, ["yes", "no"],
        nameOf(d.player_id) + " guesses: “" + d.guess + "”",
        identity ? "You can see " + nameOf(d.player_id) + "'s card: " + identity + ". Is the guess right?" : "");
    }
    renderHistory();
  },

  guess_result(d) {
    $("vote-controls").hidden = true;
    const open = historyOf(d.player_id).findLast((e) => e.kind === "guess" && e.correct === null);
    if (open) {
      open.correct = d.correct;
      open.tally = d.tally;
    }
    setCenter(nameOf(d.player_id) + " guessed", "“" + d.guess + "”",
      (d.correct ? "Right!" : "Wrong") + " (" + d.tally.yes + " yes · " + d.tally.no + " no)");
    if (state.game && d.correct) {
      state.game.done[d.player_id] = true;
      if (d.player_id === state.playerID && d.identity) {
        state.game.ownIdentity = d.identity;
      }
      renderCards();
    }
    renderHistory();
  },

  game_ended(d) {
    const over = $("game-over");
    over.hidden = false;
    const sentence = d.reason === "player_left"
      ? "The game ended because " + nameOf(d.player_id) + " left."
      : "The game is over — everyone has guessed who they are!";
    over.textContent = sentence;
    setCenter("Game over", sentence, "");
    const back = document.createElement("button");
    back.type = "button";
    back.textContent = "Back to the room";
    back.addEventListener("click", () => {
      renderWaitingRoom();
      show("waiting");
    });
    over.appendChild(back);
    $("turn-controls").hidden = true;
    $("vote-controls").hidden = true;
    $("pick-panel").hidden = true;
    $("turn-pill").hidden = true;
    state.picking = false;
    state.lastGame = state.game;
    state.game = null;
  },
};

// historyOf returns one player's history list, creating it on first use.
function historyOf(playerID) {
  if (!state.history[playerID]) state.history[playerID] = [];
  return state.history[playerID];
}

// nameOf resolves a player id to its name from the game roster or, before
// a game runs, the room roster.
function nameOf(playerID) {
  const fromGame = state.game && state.game.players.find((p) => p.player_id === playerID);
  if (fromGame) return fromGame.name;
  const fromRoom = state.room && state.room.players.find((p) => p.player_id === playerID);
  return fromRoom ? fromRoom.name : playerID;
}

function handleMessage(ev) {
  let msg;
  try {
    msg = JSON.parse(ev.data);
  } catch {
    return; // not the server's protocol; nothing to render
  }
  const h = handlers[msg.type];
  if (h) h(msg.data || {});
}

// routeError shows an error reply next to the field it concerns. The
// pending form tells join errors and create errors apart.
function routeError(code, message) {
  const text = message || code;
  switch (code) {
    case "bad_password":
    case "room_not_found":
      fieldError("join-error", text);
      break;
    case "name_taken":
      fieldError(state.pending === "create" ? "create-error" : "join-error", text);
      break;
    case "not_host":
    case "too_few_players":
    case "game_in_progress":
      fieldError("start-error", text);
      break;
    case "not_your_turn":
    case "bad_vote":
    case "no_game":
      fieldError("turn-error", text);
      break;
    default:
      if (!$("game").hidden) {
        fieldError($("pick-panel").hidden ? "turn-error" : "pick-error", text);
        break;
      }
      if (state.pending === "create") fieldError("create-error", text);
      else if (state.pending === "join") fieldError("join-error", text);
      else fieldError("name-error", text);
  }
  state.pending = "";
}

// --- Lobby --------------------------------------------------------------

function playerName() {
  const name = $("player-name").value.trim();
  if (!name) {
    fieldError("name-error", "Enter your name first.");
    return "";
  }
  fieldError("name-error", "");
  return name;
}

function renderRoomList(rooms) {
  const ul = $("room-list");
  ul.textContent = "";
  if (!rooms.length) {
    const li = document.createElement("li");
    li.textContent = "No open rooms. Create one!";
    ul.appendChild(li);
    return;
  }
  for (const r of rooms) {
    const li = document.createElement("li");
    const code = document.createElement("span");
    code.className = "code";
    code.textContent = r.code;
    const name = document.createElement("span");
    name.textContent = r.name + " · " + r.players + (r.players === 1 ? " player" : " players") + (r.has_password ? " · 🔒" : "");
    const btn = document.createElement("button");
    btn.type = "button";
    btn.textContent = "Join";
    btn.addEventListener("click", () => {
      $("join-code").value = r.code;
      if (r.has_password) {
        $("join-password").focus();
        fieldError("join-error", "This room asks for a password.");
      } else {
        $("join-password").value = "";
        $("join-form").requestSubmit();
      }
    });
    li.append(code, name, btn);
    ul.appendChild(li);
  }
}

$("create-form").addEventListener("submit", (ev) => {
  ev.preventDefault();
  clearErrors();
  const name = playerName();
  if (!name) return;
  const roomName = $("create-name").value.trim();
  if (!roomName) {
    fieldError("create-error", "Give the room a name.");
    return;
  }
  const data = { name: roomName, player_name: name };
  const password = $("create-password").value.trim();
  if (password) data.password = password;
  state.pending = "create";
  sendMsg("create_room", data);
});

$("join-form").addEventListener("submit", (ev) => {
  ev.preventDefault();
  clearErrors();
  const name = playerName();
  if (!name) return;
  const code = $("join-code").value.trim().toUpperCase();
  if (!code) {
    fieldError("join-error", "Enter the room's 4-letter code.");
    return;
  }
  const data = { code, player_name: name };
  const password = $("join-password").value.trim();
  if (password) data.password = password;
  state.pending = "join";
  sendMsg("join_room", data);
});

$("find-form").addEventListener("submit", (ev) => {
  ev.preventDefault();
  sendMsg("find_rooms", { query: $("find-query").value.trim() });
});

// --- Waiting room -------------------------------------------------------

function renderWaitingRoom() {
  const room = state.room;
  if (!room) return;
  $("room-code").textContent = room.code;
  $("room-name").textContent = room.name;
  const ul = $("roster");
  ul.textContent = "";
  for (const p of room.players) {
    const li = document.createElement("li");
    const name = document.createElement("span");
    name.textContent = p.name + (p.player_id === state.playerID ? " (you)" : "");
    const role = document.createElement("span");
    role.className = "role";
    role.textContent = !p.connected ? "disconnected" : p.player_id === room.host ? "host" : "joined";
    li.append(name, role);
    if (p.player_id === room.host) li.classList.add("host");
    if (!p.connected) li.classList.add("disconnected");
    ul.appendChild(li);
  }
  $("start-button").hidden = room.host !== state.playerID;
}

$("start-button").addEventListener("click", () => {
  fieldError("start-error", "");
  sendMsg("start_game", {});
});

// --- Game table ---------------------------------------------------------

// Avatar colors by seat index, the same for every player. The first
// four are the mockup's; the rest cover tables of 5 to 8.
const AVATAR_COLORS = [
  ["#4F46E5", "#FFFFFF"],
  ["#F2B8A2", "#1B1E2B"],
  ["#9ED9C3", "#1B1E2B"],
  ["#F7D07A", "#1B1E2B"],
  ["#C4B5FD", "#1B1E2B"],
  ["#93C5FD", "#1B1E2B"],
  ["#FDA4AF", "#1B1E2B"],
  ["#BEF264", "#1B1E2B"],
];

// seatPosition places seat j of n on the table's ellipse, in percent.
// j is the seat's offset from the own seat (0 = own); angle π/2 is the
// bottom of the screen, so the own seat sits at the bottom and the next
// players go clockwise.
function seatPosition(j, n) {
  const a = Math.PI / 2 + (j * 2 * Math.PI) / n;
  return { left: 50 + 38 * Math.cos(a), top: 50 + 34 * Math.sin(a) };
}

// tableHeight grows the table with the player count, so seats never meet.
function tableHeight(n) {
  if (n <= 4) return 440;
  if (n <= 6) return 520;
  if (n <= 8) return 640;
  return 640 + 60 * (n - 8);
}

function initialOf(name) {
  const first = Array.from(name || "?")[0] || "?";
  return first.toUpperCase();
}

function avatarColor(index) {
  return AVATAR_COLORS[index % AVATAR_COLORS.length];
}

// setCenter writes the three lines in the middle of the table; an empty
// string hides that line.
function setCenter(title, main, answer) {
  const parts = { "table-title": title, "table-question": main, "table-answer": answer };
  for (const id of Object.keys(parts)) {
    const el = $(id);
    el.textContent = parts[id];
    el.hidden = !parts[id];
  }
}

// renderCards seats one player per <li> around the table in seat order,
// the own seat at the bottom: everyone else's identity as the server
// sent it, the own card as "?" — the server never sent our identity, so
// there is nothing to leak.
function renderCards() {
  const g = state.game || state.lastGame;
  if (!g) return;
  const n = g.players.length;
  $("table").style.height = tableHeight(n) + "px";
  $("table").classList.toggle("crowded", n > 8);
  const ul = $("seats");
  ul.textContent = "";
  const ownIndex = Math.max(0, g.players.findIndex((p) => p.player_id === state.playerID));
  g.players.forEach((p, i) => {
    const j = (i - ownIndex + n) % n;
    const li = document.createElement("li");
    li.className = "seat";
    const pos = seatPosition(j, n);
    li.style.left = pos.left + "%";
    li.style.top = pos.top + "%";
    li.style.setProperty("--tilt", [-2, 3, -3, 2][j % 4] + "deg");

    const card = document.createElement("span");
    card.className = "seat-card";
    if (p.player_id === state.playerID) {
      li.classList.add("own");
      card.textContent = g.ownIdentity || "?";
    } else {
      card.textContent = g.identities[p.player_id] || "?";
    }

    const avatar = document.createElement("span");
    avatar.className = "avatar";
    avatar.textContent = initialOf(p.name);
    const colors = avatarColor(i);
    avatar.style.background = colors[0];
    avatar.style.color = colors[1];

    const seat = state.room && state.room.players.find((r) => r.player_id === p.player_id);
    const away = !!seat && seat.connected === false;
    const pill = document.createElement("button");
    pill.type = "button";
    pill.className = "name-pill";
    pill.textContent = away ? p.name + " (left)" : p.name + (p.player_id === state.playerID ? " (you)" : "");
    pill.setAttribute("aria-label", "Show " + p.name + "'s question history");
    if (p.player_id === state.viewing) pill.classList.add("selected");
    pill.addEventListener("click", () => selectHistory(p.player_id, true));

    if (p.player_id === g.turn) li.classList.add("turn");
    if (g.done[p.player_id]) li.classList.add("done");
    if (away) li.classList.add("away");
    li.append(card, avatar, pill);
    ul.appendChild(li);
  });
}

// renderTurn sets the turn pill and shows the ask-and-guess controls
// only on the own turn. It leaves the middle of the table alone, so the
// last result stays readable.
function renderTurn() {
  const g = state.game;
  if (!g) return;
  const pill = $("turn-pill");
  pill.textContent = g.turn === state.playerID ? "Your turn" : nameOf(g.turn) + " is asking";
  pill.hidden = false;
  $("turn-controls").hidden = g.turn !== state.playerID;
}

// renderVoteButtons fills the "Your vote" panel — the question or guess,
// the asker's-card hint, and one button per allowed vote on the open
// question or guess; the chosen vote is sent once and the panel closes.
function renderVoteButtons(target, votes, question, hint) {
  const box = $("vote-controls");
  $("vote-question").textContent = question || "";
  const hintLine = $("vote-hint");
  hintLine.textContent = hint || "";
  hintLine.hidden = !hint;
  const buttons = $("vote-buttons");
  buttons.textContent = "";
  const labels = { yes: "Yes", no: "No", not_sure: "Not sure" };
  const classes = { yes: "vote-yes", no: "vote-no", not_sure: "vote-not-sure" };
  for (const v of votes) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = classes[v];
    btn.textContent = labels[v];
    btn.addEventListener("click", () => {
      sendMsg("vote", { ...target, vote: v });
      box.hidden = true;
    });
    buttons.appendChild(btn);
  }
  box.hidden = false;
}

// selectHistory switches the history to one player's tab; a click from
// a name pill at the table also brings the section into view.
function selectHistory(playerID, fromTable) {
  state.viewing = playerID;
  renderHistory();
  renderCards();
  if (fromTable) $("history").scrollIntoView({ block: "nearest" });
}

// renderHistory rebuilds the tabs — one per player, in seat order — and
// the selected player's detail box: their questions with the vote
// tallies and their guesses with the results, rebuilt entirely from the
// question_asked, votes, guess_made and guess_result messages seen in
// this game.
function renderHistory() {
  const g = state.game || state.lastGame;
  if (!g) return;
  const tabs = $("history-tabs");
  tabs.textContent = "";
  g.players.forEach((p, i) => {
    const tab = document.createElement("button");
    tab.type = "button";
    tab.className = "history-tab";
    tab.setAttribute("role", "tab");
    const selected = p.player_id === state.viewing;
    if (selected) tab.classList.add("selected");
    tab.setAttribute("aria-selected", selected ? "true" : "false");
    const dot = document.createElement("span");
    dot.className = "dot";
    dot.textContent = initialOf(p.name);
    const colors = avatarColor(i);
    dot.style.background = colors[0];
    dot.style.color = colors[1];
    tab.append(dot, document.createTextNode(p.player_id === state.playerID ? "You" : p.name));
    tab.addEventListener("click", () => selectHistory(p.player_id, false));
    tabs.appendChild(tab);
  });

  const viewed = g.players.find((p) => p.player_id === state.viewing) || g.players[0];
  if (!viewed) return;
  const own = viewed.player_id === state.playerID;
  const identity = own ? g.ownIdentity : g.identities[viewed.player_id];
  $("history-title").textContent = own
    ? viewed.name + " (you)"
    : viewed.name + (identity ? " · " + identity : "");
  const entries = state.history[viewed.player_id] || [];
  const questions = entries.filter((e) => e.kind === "question").length;
  const guesses = entries.length - questions;
  $("history-count").textContent =
    questions + (questions === 1 ? " question" : " questions") +
    " · " + guesses + (guesses === 1 ? " guess" : " guesses");

  const ul = $("history-list");
  ul.textContent = "";
  const addEntry = (head, sub) => {
    const li = document.createElement("li");
    const headLine = document.createElement("span");
    headLine.className = "entry-head";
    headLine.textContent = head;
    const subLine = document.createElement("span");
    subLine.className = "entry-sub";
    subLine.textContent = sub;
    li.append(headLine, subLine);
    ul.appendChild(li);
  };
  if (!entries.length) {
    addEntry("No questions yet", own ? "Ask one on your turn." : "Waiting for their turn.");
  }
  for (const e of entries) {
    if (e.kind === "question") {
      addEntry("“" + e.text + "”", e.tally
        ? e.tally.yes + " yes · " + e.tally.no + " no · " + e.tally.not_sure + " not sure"
        : "Votes still open");
    } else {
      addEntry("Guess: “" + e.guess + "”", e.correct === null
        ? "Votes still open"
        : e.correct ? "Right" : "Wrong");
    }
  }
}

$("pick-form").addEventListener("submit", (ev) => {
  ev.preventDefault();
  fieldError("pick-error", "");
  const identity = $("pick-text").value.trim();
  if (!identity) {
    fieldError("pick-error", "Pick something — an identity everyone knows.");
    return;
  }
  sendMsg("pick_identity", { identity });
  $("pick-text").value = "";
  setCenter("Picking identities", "Waiting for the others to pick…", "");
});

$("ask-form").addEventListener("submit", (ev) => {
  ev.preventDefault();
  fieldError("turn-error", "");
  const text = $("ask-text").value.trim();
  if (!text) return;
  sendMsg("ask", { text });
  $("ask-text").value = "";
});

$("guess-form").addEventListener("submit", (ev) => {
  ev.preventDefault();
  fieldError("turn-error", "");
  const name = $("guess-text").value.trim();
  if (!name) return;
  sendMsg("guess", { name });
  $("guess-text").value = "";
});

// --- Connection ---------------------------------------------------------

// connect opens the WebSocket. A connection that closes after it ever
// said hello shows the disconnected screen: the seat does not survive a
// drop (no server-side reconnect yet), so the page only offers a reload.
// A connection that never got that far falls back to asking for a server
// address — that is the Pages copy's normal path.
function connect(url) {
  setChip("connecting", "Connecting…");
  state.everConnected = false;
  state.url = url;
  const ws = new WebSocket(url);
  state.ws = ws;
  ws.addEventListener("message", (ev) => {
    if (ws === state.ws) handleMessage(ev);
  });
  ws.addEventListener("close", () => {
    if (ws !== state.ws) return;
    setChip("disconnected", "Disconnected");
    if (state.everConnected) {
      show("disconnected");
    } else {
      show("server-picker");
    }
  });
}

// clearGameUI empties everything the last game rendered — the seats,
// the history and the middle of the table — so the previous room's
// identities and questions cannot show in the next one.
function clearGameUI() {
  $("seats").textContent = "";
  $("history-tabs").textContent = "";
  $("history-list").textContent = "";
  $("history-title").textContent = "";
  $("history-count").textContent = "";
  setCenter("", "", "");
}

// resetSession clears everything a room or game left behind, so the
// next connection starts from a clean lobby.
function resetSession() {
  state.playerID = "";
  state.room = null;
  state.pending = "";
  state.game = null;
  state.picking = false;
  state.lastGame = null;
  state.viewing = "";
  state.history = {};
  state.openQuestions = {};
  for (const id of ["vote-controls", "turn-controls", "pick-panel", "game-over", "turn-pill"]) {
    $(id).hidden = true;
  }
  // A password typed for one room must never travel to another room or,
  // after a server switch, to another server.
  $("join-password").value = "";
  $("create-password").value = "";
  clearGameUI();
  clearErrors();
}

// leaveRoom leaves by closing the connection — the server treats a
// closed socket as the player leaving — and reconnects to the same
// server for a fresh lobby. No protocol message is sent.
function leaveRoom() {
  // The picking phase counts as a running game: the server already
  // treats it as one, and leaving can end it for everyone else.
  if ((state.game || state.picking) && !confirm("Leave the game? Your seat stays empty until the game ends.")) {
    return;
  }
  const old = state.ws;
  state.ws = null;
  if (old) old.close(1000);
  resetSession();
  show("lobby");
  connect(state.url);
}

$("leave-room-button").addEventListener("click", leaveRoom);
$("leave-game-button").addEventListener("click", leaveRoom);

// wsURL turns what the player typed into the address to dial: a ws:// or
// wss:// URL is used as given, http(s):// swaps the scheme, and a bare
// host gets wss:// — or ws:// for plain-HTTP localhost-style hosts — and
// the /ws path.
function wsURL(input) {
  if (/^wss?:\/\//.test(input)) return input;
  if (/^https?:\/\//.test(input)) {
    const u = new URL(input);
    u.protocol = u.protocol === "https:" ? "wss:" : "ws:";
    if (u.pathname === "/") u.pathname = "/ws";
    return u.href;
  }
  const host = input.replace(/\/+$/, "");
  const plain = /^(localhost|127\.|\[::1\]|0\.0\.0\.0)/.test(host);
  return (plain ? "ws://" : "wss://") + host + "/ws";
}

$("server-form").addEventListener("submit", (ev) => {
  ev.preventDefault();
  const input = $("server-address").value.trim();
  if (!input) {
    fieldError("server-error", "Enter the server's address.");
    return;
  }
  fieldError("server-error", "");
  let url;
  try {
    url = wsURL(input);
    new URL(url); // reject input no WebSocket could dial
  } catch {
    fieldError("server-error", "That does not look like a server address.");
    return;
  }
  localStorage.setItem("whoami-server", input);
  connect(url);
});

$("reload-button").addEventListener("click", () => location.reload());

// Served by the game server itself, the page connects to /ws on its own
// origin. Served from anywhere else (GitHub Pages, a local file), it asks
// for a server address and remembers the last one.
// A server query parameter wins: a shared link like ?server=192.168.0.5:8080
// points the page (above all the Pages copy) at a chosen server, and is
// remembered like a typed address. Without it, a page served by the game
// server dials /ws on its own origin, and a copy served from anywhere else
// (GitHub Pages, a file) asks for an address and remembers the last one.
const paramServer = new URLSearchParams(location.search).get("server");
if (paramServer) {
  $("server-address").value = paramServer;
  let url = "";
  try {
    url = wsURL(paramServer.trim());
    new URL(url);
  } catch {
    fieldError("server-error", "The link's server address does not look right.");
    show("server-picker");
  }
  if (url) {
    localStorage.setItem("whoami-server", paramServer.trim());
    connect(url);
  }
} else {
  $("server-address").value = localStorage.getItem("whoami-server") || "";
  if (location.protocol === "http:" || location.protocol === "https:") {
    const wsScheme = location.protocol === "https:" ? "wss:" : "ws:";
    connect(wsScheme + "//" + location.host + "/ws");
  } else {
    show("server-picker");
  }
}
