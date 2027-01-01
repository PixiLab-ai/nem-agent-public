# Security

## Reporting a vulnerability

Please report it privately through GitHub's private vulnerability reporting: the repository's
**Security** tab → **Report a vulnerability**. Please don't open a public issue. We answer there.

Only the latest release is supported; fixes ship as new releases, which installed apps pick up on
their own.

## How the app handles your account

- **Your key.** You create it on the Nemini website (Settings → App) and paste it into the app
  once. The background service (`nemd`) keeps it in the system keychain — Keychain on macOS,
  Credential Manager on Windows, the Secret Service on Linux — never in a settings file.
- **The window** is the Nemini web app, sandboxed and isolated from the rest of the app. The app
  adds the key to the window's calls to the Nemini API, only for requests from Nemini's own pages,
  and only towards the site the key was made for. The page's scripts never see the key.
- **What the key can't do.** Creating or revoking keys, changing model providers, webhooks,
  billing, and exporting or deleting your data need a browser session on the website. A stolen
  key can't lock you out or take over those.
- **No open ports.** The app and `nemd` talk over a channel only your user account can open (a
  Unix socket, a named pipe on Windows). Nothing listens on the network.
- **Presence.** Your companion's live connection is open only while you're active at the computer — not while
  it's idle, locked or asleep. While it is open, the app tells the server how many seconds ago you
  last touched the keyboard or the mouse (a number, nothing about what you did), so the server
  knows whether to notify your phone instead. On Linux the app asks the system whether your
  session is locked (`loginctl`, the lock flag only).
- **The pet and full-screen windows** (Linux, X11). To step back while a full-screen window is in
  use on its screen, the app reads whether the window in use is full screen and where it is —
  never its title, its app or its content. Nothing of it leaves your computer.
- **Logs.** The app keeps a log file on your computer (`logs/app.log` in its data folder, next to
  `nemd.log`; Settings → About → Open the logs folder): what it prints while running, and the
  details of a crash. It never holds your key or a page's content, and it is never sent anywhere —
  you choose whether to send it with a bug report.
- **Their desktop's folder** (nothing until you choose a folder in the app's settings): the app
  downloads their Nemini desktop into that folder and sends what you add, change, rename or
  delete in it — that folder only, never anything outside it. Their own files (personality,
  avatar…) only come down. Files they delete go to a local trash first; many deletes at once wait
  for your yes. Choosing **Stop syncing** keeps the files and stops the sync.
- **NemSky screen sharing** is optional on supported sites. After you pick a display, Nemini
  can request a still image and a crop to answer a question or mark a control. The system may
  generate thumbnails of all displays locally. Only the chosen display is sent over the paired
  connection. During a call, a partial caption can prepare an image locally for half a second.
  Once speech recognition returns a screen request, Nemini can send an image for analysis
  during the pause after speech. Continuing to speak can discard the result but cannot recall
  a sent image. The app keeps a requested still in memory for up to 30 seconds. Text derived from
  it can reach your configured chat provider and appear in conversation history. Use the
  sharing bar or tray to stop. Sharing ends on disconnect.
- **Live vision** starts off each time you share. If you turn it on during a supported
  voice call, Nemini can automatically send images of the selected display up to once
  a second, including any visible notifications. It checks less often when the call
  goes quiet. Stop sharing to end live vision. You choose separately whether to allow
  clicks and scrolling.
- **Click and scroll** is optional on Windows, macOS and Linux with X11. Choosing it in
  the picker authorizes requested navigation until sharing stops. One request can include
  several clicks and scrolls. A request to reach a section may scroll more than once.
  Each left click or short scroll has its own one-second preview. Move the mouse
  during the preview to cancel, or press Escape to end sharing. Speaking again can cancel
  a pending preview during a call. Nemini checks the target before input and requests
  a fresh screen image afterwards to check the outcome. Recognition can be wrong.
  Choose **Point only** to keep input off. **Guide me** and **Play together** can show a
  pointer or trace a drag on your display. You control the mouse in both modes.
- **Do it for me** asks you to confirm the display and one goal in the desktop app.
  Your companion can then click and scroll for up to five actions or 30 seconds,
  whichever comes first. The app previews each action and sends a fresh image to
  check the result. Move your mouse during a preview to cancel the action. Press
  **Esc** or use **Stop** to end the task. Screen recognition can make mistakes.
- **Extra controls on Linux with X11** start off for each task. If you enable them,
  your companion can also right-click, drag, open Find and enter a short search phrase
  you enclosed in double quotes in the approved goal. The app previews the phrase
  and checks that the active field is an empty search box using the desktop's
  accessibility service. It never uses the clipboard or presses Enter.
- **Peek** (off by default; the app's settings). It reads which app is in front, how long it stays
  there and whether it's full screen — never a window's title, a web address, a file name, the
  screen, the clipboard or what you type. On your computer the app turns that into a kind of thing
  (coding, gaming, chatting…) and keeps 7 days of minutes per kind (in your user's app data, only
  your user can read it). The server gets only the kind and the minutes (what's in front now and
  for how long, today's minutes per kind, minutes past 1 am), keeps them in memory for 15 minutes
  for the pet's lines, and never stores them. A game's name never leaves your computer. The tray
  pauses it; **Forget my stats** deletes the minutes on your computer and tells the server to
  forget too; turning it off does the same on the server.
- **What the server records about a key**: when it was last used, from which IP address, and its
  User-Agent (the app's version and your operating system). You see it in Settings → App.
- **Revoking.** Remove the key in Settings → App on the website: its connections close at once,
  and the app shows itself unpaired. Unpairing in the app forgets the key on that computer.
- **The installed app** can't be reused as a general-purpose Node.js runtime (Electron fuses), loads
  only its own code, and has no developer tools.
