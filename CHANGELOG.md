# Changelog

All notable changes to the Nemini desktop app. Versions follow [semver](https://semver.org).

## 0.1.0-alpha.10 — 2027-01-01

- **Keep your place in chat.** Opening the changelog from notifications now opens it
  in your browser. Your conversation and unsent message stay in the app. Other public
  Nemini pages, including pricing and privacy, open in your browser too.

## 0.1.0-alpha.9 — 2027-01-01

- **NemSky v0.2.** Stuck on a puzzle? Choose **Play together** to ask for a hint.
  **Guide me** and **Play together** can show you where to click or drag. You make the move.
- **Do it for me.** On a paired desktop, choose a display and confirm one goal, like
  “Turn on French subtitles.” Your companion previews each step and checks the result.
  Move your mouse during a preview to cancel the action, or press **Esc** to stop the task.
- **Extra controls on Linux with X11.** You can also allow right clicks, dragging, Find
  and a short search phrase you put in double quotes. These controls start off for each task.
- **Hatchery pets.** Linked pets bring their hats and shiny colors to your desktop.
  Tap a 2D pet to see a trick they learned, or catch them napping when they're sleepy.

## 0.1.0-alpha.8 — 2026-12-16

- **NemSky (ALPHA).** Share a screen in a voice call or text chat. Your companion can point
  things out and, with your permission, click or scroll. They can pick the wrong spot.
  Move your mouse during the one-second preview to cancel.
- **Live vision** is optional on supported calls. Turn it on when you choose a screen
  so your companion can follow changes as you talk. It starts off each time you share.
- **2D pets on your desktop.** Choose **2D** or **Pixel art** in the Village or House and
  your desktop pet follows suit. Tap a 2D pet for a jump or spin. They sometimes react
  when they speak, grab a snack or take a nap.
- **A page when Nemini can't be reached.** With no connection the window used to stay blank. It
  now says what failed and offers **Try again**, and it opens Nemini by itself as soon as the site
  answers.
- **The window opens where you left it,** at the size it had (maximized too). If the screen it was
  on is gone, it opens centred.
- **The app knows better when you're away.** It now tells the server how long ago you last
  touched the computer, so notifications can go to your phone instead; an idle state the system
  can't name is settled from that number; and on Linux a locked session is noticed within seconds
  on desktops that report it (it used to take up to five minutes).
- **The pet steps back for full-screen windows** (Linux, X11): while a full-screen window is in use
  on the pet's screen — a game, a film — the pet hides, and comes back after. It needs `xprop` and
  `xwininfo` (the x11-utils package); without them the pet stays as before.
- **A log file for crashes.** The app keeps `logs/app.log` on your computer; a crash is written
  there with its details. **Settings → About → Open the logs folder** shows it, to send with a bug
  report. It never holds your key.
- **macOS:** started from the disk image or from Downloads, the app offers once to move itself to
  Applications (from there it can update itself).
- **Two copies of the app:** an older copy no longer stops the background service of a newer one.

## 0.1.0-alpha.7 — 2026-12-08

- **The folder no longer fills with "conflict" copies of their pictures.** A picture, a song or a
  video that was already in the folder could be taken for a different file and kept a second time
  as "… (conflict from …)", and each of those copies then went up to their desktop as a new file,
  with a description written for it. It happened to every picture when the folder was linked
  again, and when a first download was cut short. The app now compares what is in the folder with
  their own file itself: the same file is simply kept, once.
- **A real difference stays on your computer.** When a file in the folder truly differs from
  theirs and the two were never in step, theirs takes its place and yours is kept beside it as a
  conflict copy — in the folder only. It goes to their desktop if you rename or change it. One of
  their own files (personality, avatar…) gets no copy: your version goes to the app's local trash.
- **Rename or move the folder.** Stop the sync, rename or move the folder, choose it again: the
  app picks up where it was, and nothing is downloaded or compared again.
- **The app keeps its place more often** during a long download, and when it is closed in the
  middle of one, so the next start doesn't begin again.
- **Choose the app's language** in Settings → On this computer: your system's, or English, French,
  German, Chinese, Spanish or Japanese — for the app and for Nemini in its window. Nemini
  restarts to change it.
- **Eight more pets can live on your desktop:** the hatchery's hybrids — foxowl, jellyboo,
  woolshroom, dragonbee, mothcat, duckwhale, robosnail and capyfrog. One you bring to live in a
  chat shows up as itself, instead of an egg.

Conflict copies an earlier version left behind are ordinary files: you can delete the ones you
don't want, in the folder or on their desktop (search for "(conflict from").

## 0.1.0-alpha.6 — 2026-11-04

- **Six new pets can live on your desktop:** a hedgehog, a frog, a jellyfish, a bee, a whale and a
  sheep. They hatch at pets.nemini.ai; one you bring to live in a chat now shows up as itself on
  your desktop, instead of an egg.

## 0.1.0-alpha.5 — 2026-10-27

- **Pairing on Windows computers that won't keep the key.** Some Windows computers refuse to store
  it, for example when Windows' saved-credentials store is full; pairing then failed with "the
  system keychain isn't available". The app now keeps the key encrypted for your Windows account
  instead, and pairs. If a computer still refuses, the message says so in plain words, with
  Windows' own reason after it.
- **What you change in the folder reaches their desktop within seconds** on Windows and Linux: the
  app notices a saved, added, renamed or deleted file about two seconds after you're done with it,
  instead of at its next round (up to a minute or two when you're away). On macOS the folder is
  still checked in rounds, as before.

## 0.1.0-alpha.4 — 2026-10-22

- **Keep the pet above other windows, or not:** a new setting in Settings → On this computer (on by
  default). Off, the windows you use cover the pet; on Linux it sits on your desktop, under your
  windows.
- **Start at login can be turned on** on Windows (the box ticked itself straight back off).
- **The Peek eyes stay beside the pet** when it talks, instead of riding on its speech bubble.
- **Inside the window** — the website, which updates on its own, for every version of the app: the
  Nemini logo takes you back to the chat, a day picked from the list opens at once, Light and Dark
  switch instantly, and the files on their computer sort. The website's changelog has the rest
  (v0.20alpha).

## 0.1.0-alpha.3 — 2026-10-19

0.1.0-alpha.2 was built but never published (its Windows build stopped on a test), so this release
carries everything it had.

- **Quit Nemini, in the settings.** Closing the window keeps Nemini running in the background (the
  pet, notifications, the folder sync); the settings now say so, with a **Quit Nemini** button
  that stops all of it. The first time you close the window, a notification says it's still
  running and how to quit. Until now quitting was only in the tray menu, which some desktops don't
  show. Ctrl+Q in the window quits too.
- **The app's own settings window** (tray → Settings…, Ctrl+, — Cmd+, on macOS — the gear in the
  website's sidebar, or its Settings → App, inside the app): their desktop's folder, Peek, the pet
  and start at login on this computer, signing this computer out, the version and a check for
  updates.
- **Your companion's desktop as a folder on this computer:** choose or create an empty folder in
  the settings, and the app downloads their desktop into it, then keeps both in step. For now it's
  mostly an easier way to give them files and to read theirs; later, they'll be able to do more
  with it themselves. What changes on their side shows up in the folder within seconds while
  you're at the computer; what you add, edit, rename or delete in the folder goes to their
  desktop. Their own files (personality, avatar…) come down but stay theirs: a change made to one
  in the folder is undone. When both sides changed the same file, both versions are kept. Many
  files deleted at once wait for your yes; files they delete land in a local trash first; when
  their desktop is full, the folder waits for room. **Sync now** in the settings doesn't wait for
  the next round.
- **Peek** (off by default, in the settings): the pet notices what *kind* of thing you're doing —
  coding, gaming, chatting, watching… and for how long — and teases you about it in its own voice:
  two hours of code, still gaming at 2 am, back in the chat for the tenth time this hour, a report
  card on Sunday or whenever you ask ("Judge me"). The app reads only which app is in front and how
  long it stays there — never a window's title, a web address, a file, the screen or what you
  type. The pet hears the kind of thing and the minutes; a game's name stays on this computer. Two
  small eyes sit on the pet while it's on; the tray pauses it for an hour, the settings forget its
  stats. It keeps quiet in meetings and over anything full screen.
- Development runs keep their own settings, apart from the installed app.

## 0.1.0-alpha.1 — 2026-10-19

The first preview (alpha): expect rough edges; builds are unsigned.

- **The Nemini web app in its own window**, signed in with a key made on the website (Settings →
  Keys) and pasted in the app — no password, no login page. The parts that need a browser
  session open on the website.
- **Your companion's pet on the desktop**: on top of other windows, click-through everywhere but itself. It
  speaks in small bubbles, hops, takes a tap, shows when they're writing and how their last reply
  felt, and opens its card on a right-click. Drag it anywhere; it stays where you drop it.
- **Notifications** for their messages while the window is in the background.
- **Presence**: their live connection is open only while you're active at the computer.
- **Start at login** (off by default), quietly: just the pet and the tray.
- **Updates** downloaded in the background, installed when you quit.
- **Six languages**: English, French, German, Chinese, Spanish, Japanese.
- **Linux** (AppImage, .deb; X11 and, through XWayland, Wayland), **macOS** and **Windows** builds.
