# Proposal

> Answers #26 (`fix(web): match the web client to the approved mockup`). The issue already exists, so no new one is opened (AGENTS.md, "Work on an issue starts with a proposal"). Implementation starts once the owner approves this proposal.

## Why

The bundled web client shipped in #25 (issue #8) plays a full game, but it looks and is laid out like a bare prototype — flat rectangular cards in a row, a blue turn ring, small vote buttons, a hidden history panel — instead of the owner-approved design mockup. Issue #26 asks for the page to match that mockup now, while the page is still small and before other clients copy its look.

## What Changes

All changes are in `web/` (`index.html`, `style.css`, `app.js`). No server, protocol or existing-test changes. Exactly the seven items the owner approved on #26:

1. **Design language.** The mockup's look: `#F4F5FA` page, white rounded cards, indigo `#4F46E5` primary, pill-shaped chips and buttons, 44px touch targets (52px vote buttons), and the mockup's fonts — Space Grotesk for headings, Inter for body text, JetBrains Mono for room codes. **Owner decision:** the fonts are loaded at runtime from Google Fonts (`fonts.googleapis.com` / `fonts.gstatic.com`), from both the embedded page and the Pages copy. This is the page's one external request; the page still renders, with system fallback fonts, when Google Fonts cannot be reached (offline LAN play).
2. **Round table.** The game screen seats the players around a drawn round table (a brown ellipse). Each seat is a tilted identity card (your own dark with "?", the others cream with their identity) above a colored avatar circle above a clickable name pill. The latest question or guess and its result sit in the middle of the table. Any number of players (2 to 8 and more) is spread around the ellipse, with your own seat at the bottom.
3. **Turn marker.** An orange `#EA7A1F` ring around the current player's avatar, and an orange "Your turn" / "<name> is asking" pill next to the room title, replacing the blue ring.
4. **Vote panel.** An orange-framed "Your vote" panel: the question in large text, the asker's identity the voter can see ("You can see <asker>'s card: <identity>. Answer for them."), and big colored buttons — green Yes, red No, neutral Not sure. On a guess vote the panel shows the guess instead of a question.
5. **Question history.** An always-visible "Question history" section with one pill tab per player (avatar dot and name, the selected tab indigo) and a detail box for the selected player. Clicking a name pill at the table selects that player's tab. The hidden click-to-open panel and its Close button go away.
6. **Connection chip.** Shows the protocol and server versions from `hello`, e.g. "Connected · protocol v1 · server 0.1.0", in the mockup's chip colors (green when connected, amber when connecting, red when disconnected).
7. **Leave buttons.** "Leave" in the waiting room and "Leave game" at the table. Client-side only: the page closes its WebSocket and returns to a fresh lobby. Protocol v1 has no leave message and this change adds none; the server already treats a closed connection as the player leaving.

**Out of scope:**
- Keeping the seat on reconnect. The mockup's "Your room and seat are kept" banner needs a server-side protocol change and stays its own issue; the page keeps its honest "Disconnected — reload" screen.
- Lobby and protocol shape changes. The shipped lobby follows the real protocol (room name, optional password, room list); the mockup's simpler lobby and its message names (`room_state`, `leave_room`, `rejoin`) were placeholders and are not adopted. The lobby only takes the new look.
- The mockup's "Messages on the wire" and "How it connects" panels. They explain the mockup itself and are not part of the client.

## Capabilities

### New Capabilities

_None._

### Modified Capabilities

- `web-client`: the bundled browser page. The capability is introduced by the `add-web-client` change, which shipped in #25 but is not archived yet, so `openspec/specs/web-client/` does not exist today. This change only adds requirements to it (look, round table, turn marker, vote panel, history tabs, version chip, leave buttons) and modifies none of the existing ones, so it archives cleanly before or after `add-web-client` (see `design.md`).

## Impact

- **Code:** `web/index.html`, `web/style.css`, `web/app.js` only. New Go tests in a new file, `internal/server/web_design_test.go`, read the embedded page and pin the new markup and tokens; no existing test is touched.
- **Docs:** one sentence each in AGENTS.md §0, CONTRIBUTING.md and README.md saying the page's only external resource is the optional Google Fonts stylesheet (AGENTS.md's "no dependencies" wording would otherwise read as broken), a README mention of the Leave buttons, and CHANGELOG entries.
- **APIs / protocol:** none. The page keeps sending only protocol v1 types; Leave sends no message.
- **Dependencies:** no Go module and no JS library. One runtime stylesheet link to Google Fonts (owner decision above); nothing is vendored or embedded for it.
- **Systems:** browsers opening the page now contact Google's font servers, which can see the visitor's IP address. Both the embedded page and the GitHub Pages copy are affected the same way.
