// The main window's size and place, kept across launches (settings.json `window`). Pure geometry:
// main.ts owns the file and the live displays. A saved place is only trusted while enough of the
// window would sit on a display that still exists — a monitor unplugged since must not leave the
// window where nobody can reach it; then only the size is kept and the window opens centred.
//
// Ported from NousResearch/hermes-agent (MIT), apps/desktop/electron/window-state.ts — the
// sanitising, the work-area match and the clamp; see THIRD_PARTY_NOTICES.md.

/** what is kept: the window's normal (not maximized) bounds, and whether it was maximized */
export interface WindowState { width: number, height: number, x?: number, y?: number, maximized?: boolean }
export interface Area { x: number, y: number, width: number, height: number }
/** what the window is made with: x / y only when the saved place is still on a display */
export interface WindowPlace { width: number, height: number, x?: number, y?: number }

/** the window's own floor (mainWindow.ts minWidth / minHeight) */
export const MIN_WIDTH = 380
export const MIN_HEIGHT = 520
export const DEFAULT_WIDTH = 1180
export const DEFAULT_HEIGHT = 820
/** at least this much of the window over a work area, on both axes, before a saved place is trusted */
export const MIN_VISIBLE = 48

const finite = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v)
const clamp = (v: number, lo: number, hi: number) => Math.max(lo, Math.min(v, hi))

/** Raw JSON → a clean state, or undefined for anything else. x / y survive only as a pair. */
export function sanitizeWindowState(raw: unknown): WindowState | undefined {
  if (!raw || typeof raw !== 'object') return undefined
  const r = raw as Record<string, unknown>
  if (!finite(r.width) || !finite(r.height)) return undefined
  const s: WindowState = { width: Math.max(MIN_WIDTH, Math.round(r.width)), height: Math.max(MIN_HEIGHT, Math.round(r.height)) }
  if (finite(r.x) && finite(r.y)) { s.x = Math.round(r.x); s.y = Math.round(r.y) }
  if (r.maximized === true) s.maximized = true
  return s
}

/** The work area that holds the most of `b`, when at least `minVisible` of it shows on both axes. */
export function matchingWorkArea(b: Area, areas: Area[], minVisible = MIN_VISIBLE): Area | null {
  let best: Area | null = null
  let bestArea = 0
  for (const a of areas) {
    const x = Math.min(b.x + b.width, a.x + a.width) - Math.max(b.x, a.x)
    const y = Math.min(b.y + b.height, a.y + a.height) - Math.max(b.y, a.y)
    if (x < minVisible || y < minVisible) continue
    if (x * y > bestArea) { best = a; bestArea = x * y }
  }
  return best
}

/** The size and place to open the window with. `areas` = every display's work area. */
export function windowPlace(state: WindowState | undefined, areas: Area[]): WindowPlace {
  const opts: WindowPlace = { width: state?.width ?? DEFAULT_WIDTH, height: state?.height ?? DEFAULT_HEIGHT }
  if (!state) return opts // never saved: the size the window always had, centred by Electron
  const cap = areas.reduce((m, a) => ({ width: Math.max(m.width, a.width), height: Math.max(m.height, a.height) }), { width: 0, height: 0 })
  if (cap.width && cap.height) {
    opts.width = clamp(opts.width, MIN_WIDTH, Math.max(MIN_WIDTH, cap.width))
    opts.height = clamp(opts.height, MIN_HEIGHT, Math.max(MIN_HEIGHT, cap.height))
  }
  if (state.x !== undefined && state.y !== undefined) {
    const a = matchingWorkArea({ x: state.x, y: state.y, width: opts.width, height: opts.height }, areas)
    if (a) {
      opts.width = clamp(opts.width, Math.min(MIN_WIDTH, a.width), a.width)
      opts.height = clamp(opts.height, Math.min(MIN_HEIGHT, a.height), a.height)
      opts.x = clamp(state.x, a.x, a.x + a.width - opts.width)
      opts.y = clamp(state.y, a.y, a.y + a.height - opts.height)
    }
  }
  return opts
}

/** Trailing debounce: a burst of move / resize events (Linux sends many mid-drag) becomes one run. */
export function debounce(fn: () => void, delayMs: number): { (): void, flush: () => void, cancel: () => void } {
  let timer: ReturnType<typeof setTimeout> | null = null
  const d = () => {
    if (timer) clearTimeout(timer)
    timer = setTimeout(() => { timer = null; fn() }, delayMs)
  }
  d.flush = () => { if (timer) { clearTimeout(timer); timer = null; fn() } }
  d.cancel = () => { if (timer) clearTimeout(timer); timer = null }
  return d
}
