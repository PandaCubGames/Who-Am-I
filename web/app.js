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
  for (const id of ["create-error", "join-error", "name-error", "start-error"]) {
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
};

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
    default:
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
