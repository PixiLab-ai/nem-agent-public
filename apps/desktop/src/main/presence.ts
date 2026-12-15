// Is the human at this computer? An open app counts as "here" only while they're active (input
// in the last few minutes, screen unlocked, machine awake). nemd opens her socket only then.
//
// 2026-12-11: what is known is sent, not guessed. The watch also reports the seconds since the
// last input (nemd puts them in her socket's ping, so the server decides who is "there" from a
// number), `unknown` from the OS is settled from that same number, and Linux — where Electron
// never reports a locked screen (`lock-screen` and the `locked` idle state are macOS and Windows
// only) — asks logind for the session's LockedHint.
import { execFile } from 'node:child_process'
import { powerMonitor } from 'electron'

export type Presence = 'active' | 'idle' | 'away' | 'locked'

/** No input for this long = idle. */
const IDLE_AFTER_S = 5 * 60
/** Re-check slowly while active, quickly while idle (to reopen her socket soon after the human is back). */
const CHECK_ACTIVE_MS = 15_000
const CHECK_IDLE_MS = 2_000
/** Linux, locked by logind's word: how often to ask whether it still is. */
const CHECK_LOCKED_MS = 3_000
/** logind's answer must come within this, or it counts as no answer. */
const LOCK_HINT_TIMEOUT_MS = 1_500

/**
 * The state from what the OS says. Pure.
 *   os: Electron's idle state for IDLE_AFTER_S ('unknown' = the platform can't tell)
 *   idleS: seconds since the last input, or null when the platform gives no number
 *   lockHint: logind's LockedHint on Linux; null = no answer (not Linux, no logind, an error)
 * `unknown` with no number still counts as active, as it always did: an open app with nothing
 * else to go on.
 */
export function presenceOf(os: string, idleS: number | null, lockHint: boolean | null): Presence {
  if (os === 'locked' || lockHint === true) return 'locked'
  if (os === 'idle') return 'idle'
  // was: everything else = active. 'unknown' now reads the idle seconds when there are any.
  if (os !== 'active' && idleS !== null && idleS >= IDLE_AFTER_S) return 'idle'
  return 'active'
}

/** logind's `LockedHint=yes|no` (also the bare `yes` / `no` of `--value`); anything else = no answer. */
export function parseLockedHint(out: string): boolean | null {
  const v = out.trim().toLowerCase().replace(/^lockedhint=/, '')
  return v === 'yes' ? true : v === 'no' ? false : null
}

/** Seconds since the last input, or null when the OS gives nothing usable. */
function idleSeconds(): number | null {
  try {
    const s = powerMonitor.getSystemIdleTime()
    return Number.isFinite(s) && s >= 0 ? Math.floor(s) : null
  }
  catch {
    return null
  }
}

/** Linux: is this login session locked, by logind's word. null on any failure — never a guess. */
function linuxLockHint(): Promise<boolean | null> {
  if (process.platform !== 'linux') return Promise.resolve(null)
  return new Promise((resolve) => {
    try {
      // "auto" = the caller's own session (systemd 243+); a launcher that drops XDG_SESSION_ID still answers
      execFile('loginctl', ['show-session', process.env.XDG_SESSION_ID || 'auto', '-p', 'LockedHint', '--value'], { timeout: LOCK_HINT_TIMEOUT_MS }, (err, stdout) => {
        resolve(err ? null : parseLockedHint(String(stdout)))
      })
    }
    catch {
      resolve(null) // no loginctl on this system
    }
  })
}

export class PresenceWatch {
  private state: Presence | null = null
  private timer: NodeJS.Timeout | null = null
  private away = false
  private stopped = true
  /** Linux: logind said "locked" at the last check (what keeps the fast re-check on) */
  private hintLocked = false
  private idleS: number | null = null
  /** the check in flight: a wake during logind's answer starts a new one, and the old one drops out */
  private run = 0

  /**
   * onChange: the state changed. onIdle (optional): the state is still `active` and here are the
   * seconds since the last input, once per check — so nemd's number stays fresh without a state change.
   */
  constructor(private onChange: (p: Presence, idleS: number | null) => void, private onIdle?: (idleS: number) => void) {}

  start() {
    this.stopped = false
    powerMonitor.on('lock-screen', this.onLock)
    powerMonitor.on('unlock-screen', this.onWake)
    powerMonitor.on('suspend', this.onSuspend)
    powerMonitor.on('resume', this.onWake)
    void this.check()
  }

  stop() {
    this.stopped = true
    if (this.timer) clearTimeout(this.timer)
    this.timer = null
    powerMonitor.off('lock-screen', this.onLock)
    powerMonitor.off('unlock-screen', this.onWake)
    powerMonitor.off('suspend', this.onSuspend)
    powerMonitor.off('resume', this.onWake)
  }

  get current(): Presence | null { return this.state }
  /** seconds since the last input at the last check (null: the OS gave none) */
  get idle(): number | null { return this.idleS }

  private onLock = () => this.set('locked')
  private onSuspend = () => { this.away = true; this.set('away') }
  private onWake = () => { this.away = false; void this.check() }

  private check = async () => {
    const run = ++this.run
    if (this.timer) clearTimeout(this.timer)
    this.timer = null
    if (!this.away) {
      let os = 'unknown'
      try { os = powerMonitor.getSystemIdleState(IDLE_AFTER_S) }
      catch { /* stays unknown */ }
      this.idleS = idleSeconds()
      // logind is asked only when it can change the answer: while the human reads as active, or
      // while it said "locked" (to see the unlock). Idle already closes her socket.
      let hint: boolean | null = null
      if (os !== 'idle' && os !== 'locked' || this.hintLocked) hint = await linuxLockHint()
      if (this.stopped || run !== this.run) return
      this.hintLocked = hint === true
      // was: this.set(s === 'idle' ? 'idle' : s === 'locked' ? 'locked' : 'active')
      // ('unknown': the platform can't tell (some Wayland sessions) — an open app then counted as active)
      if (!this.away) {
        const next = presenceOf(os, this.idleS, hint)
        const same = next === this.state
        this.set(next)
        if (same && next === 'active' && this.idleS !== null) this.onIdle?.(this.idleS)
      }
    }
    if (this.stopped || run !== this.run) return
    this.timer = setTimeout(() => void this.check(), this.state === 'active' ? CHECK_ACTIVE_MS : this.hintLocked ? CHECK_LOCKED_MS : CHECK_IDLE_MS)
  }

  private set(p: Presence) {
    if (p === this.state) return
    this.state = p
    this.onChange(p, this.idleS)
  }
}
