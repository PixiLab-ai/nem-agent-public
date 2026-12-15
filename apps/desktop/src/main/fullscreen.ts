// Is a full-screen window in use on the pet's display? Then the pet steps back until it isn't
// (a game, a film, a presentation: the pet floats above everything and has no business there).
//
// Linux X11 only, for now (2026-12-11): the window in use (_NET_ACTIVE_WINDOW on the root) says so
// itself through _NET_WM_STATE_FULLSCREEN, read with `xprop`, and `xwininfo` gives where it is — the
// two tools most X11 desktops ship (x11-utils on Debian / Ubuntu). Nothing is installed with the app
// for this. Only a window's state and its place are read: never its name, its class or its content.
//
// The rule that matters: ANY doubt = the pet stays as it is. A missing tool, an answer that can't be
// read, a timeout, a session with no X display — each of those reads as "no full-screen window", and
// after a few failures in a row the watch stops asking for the rest of the run.
//
// Windows and macOS: not built (the plan is in the notes) — `supported()` is false there.
//
// The idea — the pet hides while a full-screen app owns its display, and the desktop itself never
// counts — is from NousResearch/hermes-agent (MIT), apps/desktop/electron/hud-game-overlay.ts.
import { execFile } from 'node:child_process'

export interface Box { x: number, y: number, width: number, height: number }

/** How often the window in use is asked, while the pet is on screen. */
export const POLL_MS = 3_000
/** One tool call's limit; past it the answer counts as a failure. */
const TOOL_TIMEOUT_MS = 1_500
/** This many failures in a row and the watch stops for the rest of the run. */
export const GIVE_UP_AFTER = 3

/** `xprop -root _NET_ACTIVE_WINDOW` → the window's id ("0x4e00007"), or null (none, 0x0, unreadable). */
export function parseActiveWindow(out: string): string | null {
  const m = /_NET_ACTIVE_WINDOW\(WINDOW\):\s*window id #\s*(0x[0-9a-fA-F]+)/.exec(out)
  if (!m || /^0x0+$/i.test(m[1])) return null
  return m[1].toLowerCase()
}

/** `xprop -id W _NET_WM_STATE` → is it full-screen. A window with no such property isn't. */
export function parseFullscreen(out: string): boolean {
  const m = /_NET_WM_STATE\(ATOM\)\s*=\s*(.*)/.exec(out)
  return !!m && m[1].split(',').some(a => a.trim() === '_NET_WM_STATE_FULLSCREEN')
}

/** `xwininfo -id W` → where the window is on the X screen (physical pixels), or null. */
export function parseGeometry(out: string): Box | null {
  const n = (re: RegExp) => { const m = re.exec(out); return m ? Number(m[1]) : Number.NaN }
  const b = {
    x: n(/Absolute upper-left X:\s*(-?\d+)/),
    y: n(/Absolute upper-left Y:\s*(-?\d+)/),
    width: n(/^\s*Width:\s*(\d+)/m),
    height: n(/^\s*Height:\s*(\d+)/m),
  }
  return Number.isFinite(b.x) && Number.isFinite(b.y) && b.width > 0 && b.height > 0 ? b : null
}

/**
 * Does the full-screen window sit on the display the pet is on? Pure. `window` is in X pixels,
 * `petCentre` and `displays` in Electron's units; `scale` turns the first into the second (1 on
 * most screens). The window's centre picks its display; a pet on another display stays.
 */
export function sameDisplay(window: Box, petCentre: { x: number, y: number }, displays: Box[], scale = 1): boolean {
  const s = scale > 0 ? scale : 1
  const c = { x: (window.x + window.width / 2) / s, y: (window.y + window.height / 2) / s }
  const holds = (d: Box, p: { x: number, y: number }) => p.x >= d.x && p.x < d.x + d.width && p.y >= d.y && p.y < d.y + d.height
  const of = (p: { x: number, y: number }) => displays.findIndex(d => holds(d, p))
  const w = of(c)
  return w >= 0 && w === of(petCentre)
}

function run(cmd: string, args: string[]): Promise<string | null> {
  return new Promise((resolve) => {
    try {
      execFile(cmd, args, { timeout: TOOL_TIMEOUT_MS, windowsHide: true }, (err, stdout) => resolve(err ? null : String(stdout)))
    }
    catch {
      resolve(null) // the tool isn't there
    }
  })
}

/** Can this session be asked at all: Linux with an X display (XWayland counts: the app runs on it). */
export function supported(): boolean {
  return process.platform === 'linux' && !!process.env.DISPLAY
}

/**
 * The full-screen window in use, if there is one: its place. `null` = none.
 * Throws (a rejected promise) only for "couldn't ask" — the watch counts those.
 */
export async function activeFullscreenWindow(): Promise<Box | null> {
  const root = await run('xprop', ['-root', '_NET_ACTIVE_WINDOW'])
  if (root === null) throw new Error('xprop did not answer')
  const id = parseActiveWindow(root)
  if (!id) return null // nothing in use (the desktop itself)
  const state = await run('xprop', ['-id', id, '_NET_WM_STATE'])
  if (state === null) return null // the window closed between the two calls: not a failure of the tool
  if (!parseFullscreen(state)) return null
  const info = await run('xwininfo', ['-id', id])
  if (info === null) throw new Error('xwininfo did not answer')
  return parseGeometry(info)
}

export interface FullscreenWatchOptions {
  /** is the pet on screen and above the other windows right now: the watch only asks then */
  wanted: () => boolean
  /** the pet's centre and every display's bounds (Electron's units), and the pixels-per-unit of the primary display */
  where: () => { pet: { x: number, y: number }, displays: Box[], scale: number } | null
  /** a full-screen window took / left the pet's display */
  onChange: (covered: boolean) => void
  /** said once, when the watch gives up for this run (for the log) */
  onGiveUp?: (why: string) => void
  /** tests: the question itself */
  ask?: () => Promise<Box | null>
}

/** Polls while wanted; reports only changes; never throws. */
export class FullscreenWatch {
  private timer: NodeJS.Timeout | null = null
  private covered = false
  private failures = 0
  private dead = false
  private busy = false

  constructor(private o: FullscreenWatchOptions) {}

  start() {
    if (this.timer || this.dead || !(this.o.ask || supported())) return
    this.timer = setInterval(() => void this.tick(), POLL_MS)
  }

  stop() {
    if (this.timer) clearInterval(this.timer)
    this.timer = null
    this.set(false)
  }

  /** the pet's window was made again (overlay.ts on Linux): what this watch last said no longer holds for it */
  forget() { this.covered = false }

  /** one look (the timer's; a test calls it directly) */
  async tick() {
    if (this.busy || this.dead) return
    if (!this.o.wanted()) { this.set(false); return }
    this.busy = true
    try {
      const box = await (this.o.ask ?? activeFullscreenWindow)()
      this.failures = 0
      const at = box ? this.o.where() : null
      this.set(!!box && !!at && sameDisplay(box, at.pet, at.displays, at.scale))
    }
    catch (e) {
      this.set(false) // couldn't ask: the pet is as it was before this existed
      if (++this.failures >= GIVE_UP_AFTER) {
        this.dead = true
        if (this.timer) clearInterval(this.timer)
        this.timer = null
        this.o.onGiveUp?.((e as Error).message)
      }
    }
    finally {
      this.busy = false
    }
  }

  private set(covered: boolean) {
    if (covered === this.covered) return
    this.covered = covered
    try { this.o.onChange(covered) }
    catch { /* the pet's window went away */ }
  }
}
