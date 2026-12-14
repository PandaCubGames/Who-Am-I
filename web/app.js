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
  playerID: "",   // our seat, from room_joined
  room: null,     // the latest room_joined/room_update payload
  pending: "",    // which form awaits the server's answer: "create" | "join"
  game: null,     // the running game: players, identities, whose turn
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
    setChip("connected", "connected · v" + d.protocol);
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
    $("table-center").textContent = "Everyone is picking identities…";
  },

  game_started(d) {
    const identities = {};
    for (const o of d.others) identities[o.player_id] = o.identity;
    state.game = {
      players: d.players,
      identities,
      turn: d.turn,
      ownIdentity: "",
      done: {},
    };
    $("pick-panel").hidden = true;
    $("game-over").hidden = true;
    $("table-center").textContent = "The game is on. " + nameOf(d.turn) + " goes first.";
    show("game");
    renderCards();
    renderTurn();
  },

  turn(d) {
    if (!state.game) return;
    state.game.turn = d.player_id;
    renderCards();
    renderTurn();
  },

  question_asked(d) {
    $("table-center").textContent = nameOf(d.asker) + " asks: “" + d.text + "”";
    $("turn-controls").hidden = true;
    if (d.asker !== state.playerID) {
      renderVoteButtons({ question_id: d.question_id }, ["yes", "no", "not_sure"]);
    }
  },

  votes(d) {
    $("vote-controls").hidden = true;
    $("table-center").textContent = nameOf(d.asker) + "’s question: " +
      d.tally.yes + " yes · " + d.tally.no + " no · " + d.tally.not_sure + " not sure";
  },

  guess_made(d) {
    $("table-center").textContent = nameOf(d.player_id) + " guesses they are “" + d.guess + "”";
    $("turn-controls").hidden = true;
    if (d.player_id !== state.playerID) {
      renderVoteButtons({ guess_id: d.guess_id }, ["yes", "no"]);
    }
  },

  guess_result(d) {
    $("vote-controls").hidden = true;
    const who = nameOf(d.player_id);
    const verdict = d.correct ? "right" : "wrong";
    $("table-center").textContent = who + "’s guess “" + d.guess + "” was " + verdict +
      " (" + d.tally.yes + " yes · " + d.tally.no + " no)";
    if (state.game && d.correct) {
      state.game.done[d.player_id] = true;
      if (d.player_id === state.playerID && d.identity) {
        state.game.ownIdentity = d.identity;
      }
      renderCards();
    }
  },

  game_ended(d) {
    const over = $("game-over");
    over.hidden = false;
    if (d.reason === "player_left") {
      over.textContent = "The game ended because " + nameOf(d.player_id) + " left.";
    } else {
      over.textContent = "The game is over — everyone has guessed who they are!";
    }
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
    state.game = null;
  },
};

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
    li.textContent = p.name + (p.player_id === state.playerID ? " (you)" : "");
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

// renderCards draws one card per player in seat order: everyone else's
// identity as the server sent it, the own card as "?" — the server never
// sent our identity, so there is nothing to leak.
function renderCards() {
  const g = state.game;
  if (!g) return;
  const ul = $("cards");
  ul.textContent = "";
  for (const p of g.players) {
    const li = document.createElement("li");
    const identity = document.createElement("span");
    identity.className = "identity";
    if (p.player_id === state.playerID) {
      identity.textContent = g.ownIdentity || "?";
    } else {
      identity.textContent = g.identities[p.player_id] || "?";
    }
    const who = document.createElement("span");
    who.className = "who";
    who.textContent = p.name + (p.player_id === state.playerID ? " (you)" : "");
    li.append(identity, who);
    if (p.player_id === g.turn) li.classList.add("turn");
    if (g.done[p.player_id]) li.classList.add("done");
    li.addEventListener("click", () => showHistory(p.player_id));
    ul.appendChild(li);
  }
}

// renderTurn shows the ask-and-guess controls only on the own turn.
function renderTurn() {
  const g = state.game;
  if (!g) return;
  $("turn-controls").hidden = g.turn !== state.playerID;
  if (g.turn === state.playerID) {
    $("table-center").textContent = "Your turn: ask a yes/no question, or guess who you are.";
  }
}

// renderVoteButtons offers one button per allowed vote on the open
// question or guess; the chosen vote is sent once and the buttons close.
function renderVoteButtons(target, votes) {
  const box = $("vote-controls");
  box.textContent = "";
  const labels = { yes: "Yes", no: "No", not_sure: "Not sure" };
  for (const v of votes) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.textContent = labels[v];
    btn.addEventListener("click", () => {
      sendMsg("vote", { ...target, vote: v });
      box.hidden = true;
    });
    box.appendChild(btn);
  }
  box.hidden = false;
}

// showHistory is filled in with the history panel; until then a card
// click does nothing.
let showHistory = () => {};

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
  $("table-center").textContent = "Waiting for the others to pick…";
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

function connect(url) {
  setChip("connecting", "connecting…");
  const ws = new WebSocket(url);
  state.ws = ws;
  ws.addEventListener("message", handleMessage);
  ws.addEventListener("close", () => {
    setChip("disconnected", "disconnected");
    show("disconnected");
  });
}

$("reload-button").addEventListener("click", () => location.reload());

// Served by the game server itself: connect to /ws on our own origin.
// (The Pages copy, served from elsewhere, asks for an address instead —
// that screen arrives with the connection task.)
const wsScheme = location.protocol === "https:" ? "wss:" : "ws:";
connect(wsScheme + "//" + location.host + "/ws");
