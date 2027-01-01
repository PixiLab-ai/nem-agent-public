import { app, BrowserWindow, desktopCapturer, dialog, globalShortcut, screen, type Display, type NativeImage } from 'electron'
import type { Nemd } from './nemd'
import type { T } from '../shared/i18n'

interface Point { x: number, y: number }
interface Request { text?: string, end?: Point, force?: boolean, warm?: boolean, prepare?: boolean, ticket: string, type: string, id: number, frame: number, x: number, y: number, task_id?: string, goal?: string, step?: number }

// Start the cancellation window only once both local surfaces are visible.
const previewMs = 1000

// Never pick a different display when the shared one disappears.
function geometry(d: Display) {
  return JSON.stringify([d.id, d.bounds, d.scaleFactor, d.rotation])
}
export function canControl() {
  return process.platform === 'win32' || process.platform === 'darwin'
    || (process.platform === 'linux' && process.env.XDG_SESSION_TYPE === 'x11' && !!process.env.DISPLAY)
}

// Physical pixels on X11 and Windows. Quartz uses logical screen points.
function inputBounds(d: Display) {
  if (process.platform === 'darwin') return { ...d.bounds, id: d.id >>> 0 }
  if (process.platform === 'win32') return screen.dipToScreenRect(null, d.bounds)
  const { x, y } = d.nativeOrigin ?? d.bounds
  return { x, y, width: Math.round(d.size.width * d.scaleFactor), height: Math.round(d.size.height * d.scaleFactor) }
}

// OpenSky input-guard.js, sensitive mode. Always compare with the initial
// position so many small movements cannot quietly move the baseline.
function watchMovement() {
  const origin = screen.getCursorScreenPoint()
  return () => {
    const p = screen.getCursorScreenPoint()
    return Math.hypot(p.x - origin.x, p.y - origin.y) > 6
  }
}

async function snapshot(display: Display, limit?: number) {
  const { width, height } = display.size
  const scale = limit ? Math.min(display.scaleFactor, limit / Math.max(width, height)) : display.scaleFactor
  const sources = await desktopCapturer.getSources({
    types: ['screen'], thumbnailSize: { width: Math.round(width * scale), height: Math.round(height * scale) },
  })
  const src = sources.find(s => s.display_id === String(display.id))
    ?? (sources.length === 1 && !sources[0].display_id && screen.getAllDisplays().length === 1 ? sources[0] : undefined)
  if (!src || src.thumbnail.isEmpty()) throw Error('No matching display')
  const image = src.thumbnail
  if (limit) {
    const size = image.getSize()
    if (Math.max(size.width, size.height) > limit)
      return image.resize(size.width > size.height ? { width: limit } : { height: limit })
  }
  return image
}

// Compare a small local thumbnail against the last uploaded one so gradual
// changes add up. Disregard tiny colour fluctuations and cursor movement.
function sceneChanged(old: Uint8Array | undefined, now: Uint8Array) {
  if (!old || old.length !== now.length) return true
  // A pair of digits changing in a progress label can affect fewer than
  // twenty pixels in the reduced image.
  const threshold = Math.max(1, now.length / 4 * .0002)
  let changed = 0
  for (let i = 0; i < now.length; i += 4) {
    const delta = Math.abs(old[i] - now[i]) + Math.abs(old[i+1] - now[i+1]) + Math.abs(old[i+2] - now[i+2])
    if (delta > 48 && ++changed >= threshold) return true
  }
  return false
}

// Verify locally after the cancellation countdown. Even the confirmation image stays local.
function unchanged(before: NativeImage, after: NativeImage, r: Point & { end?: Point }) {
  if (r.end && !unchanged(before, after, r.end)) return false
  const { width, height } = before.getSize()
  const size = after.getSize()
  if (size.width !== width || size.height !== height || width < 48 || height < 48) return false
  const area = {
    x: Math.max(0, Math.min(width - 48, Math.round(width * r.x) - 24)),
    y: Math.max(0, Math.min(height - 48, Math.round(height * r.y) - 24)),
    width: 48, height: 48,
  }
  return before.crop(area).toBitmap().equals(after.crop(area).toBitmap())
}

function jpeg(image: NativeImage) {
  const size = image.getSize()
  if (Math.max(size.width, size.height) > 1440)
    image = image.resize(size.width > size.height ? { width: 1440 } : { height: 1440 })
  for (const q of [80, 60, 40]) {
    const bytes = image.toJPEG(q)
    if (bytes.length > 0 && bytes.length <= 512 * 1024) return bytes.toString('base64')
  }
  throw Error('Frame too large')
}

// Scriptless local surfaces. No page preload, remote text or network resources.
async function surface(html: string, x: number, y: number, width: number, height: number, stop?: () => void) {
  const win = new BrowserWindow({
    x, y, width, height, show: false, frame: false, transparent: true, backgroundColor: '#00000000', alwaysOnTop: true,
    focusable: false, skipTaskbar: true, resizable: false, hasShadow: false,
    webPreferences: { sandbox: true, contextIsolation: true, nodeIntegration: false, javascript: false },
  })
  if (!stop) win.setIgnoreMouseEvents(true)
  win.webContents.setWindowOpenHandler(() => ({ action: 'deny' }))
  win.webContents.on('will-navigate', e => {
    e.preventDefault()
    if (e.url === 'nemini-app://stop/') stop?.()
  })
  const head = '<meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src \'none\'; style-src \'unsafe-inline\'"><style>html,body{background:transparent}body{margin:0;display:grid;place-items:center;height:100vh;overflow:hidden;font:600 13px system-ui}</style>'
  try { await win.loadURL('data:text/html;charset=utf-8,' + encodeURIComponent(head + html)) }
  catch (error) { win.destroy(); throw error }
  return win
}

// The tip stays on the pixel. Flip the tail inward at display edges, and
// keep the whole window in bounds so the window manager cannot nudge the tip.
async function pointer(d: Display, x: number, y: number, end?: Point) {
  const b = d.bounds
  const dx = Math.min(b.width - 1, Math.round(x * b.width))
  const dy = Math.min(b.height - 1, Math.round(y * b.height))
  if (end) {
    // Limit the transparent surface to the two endpoints, even on a
    // display whose origin is negative. Coordinates here are logical DIPs.
    const ex = Math.min(b.width - 1, Math.round(end.x * b.width))
    const ey = Math.min(b.height - 1, Math.round(end.y * b.height))
    const left = Math.max(0, Math.min(dx, ex) - 18)
    const top = Math.max(0, Math.min(dy, ey) - 18)
    const width = Math.min(b.width, Math.max(dx, ex) + 19) - left
    const height = Math.min(b.height, Math.max(dy, ey) + 19) - top
    const angle = Math.atan2(ey - dy, ex - dx) * 180 / Math.PI
    const html = `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="${height}" viewBox="0 0 ${width} ${height}">
      <g transform="translate(${dx-left} ${dy-top}) rotate(${angle})" stroke-linejoin="round" stroke-linecap="round">
        <path d="M0 0 H${Math.hypot(ex-dx, ey-dy)}" stroke="#291647" stroke-width="6"/>
        <path d="M0 0 H${Math.hypot(ex-dx, ey-dy)}" stroke="#cdb6ff" stroke-width="3" stroke-dasharray="6 6"/>
        <circle r="8" fill="#7841ef" stroke="white" stroke-width="2.5"/>
      </g>
      <path transform="translate(${ex-left} ${ey-top}) rotate(${angle})" d="M0 0 L-14 -9 L-10 0 L-14 9 Z"
        stroke="white" stroke-width="2.25" stroke-linejoin="round" fill="#5923c6"/>
    </svg>`
    return surface(html, b.x + left, b.y + top, width, height)
  }
  const left = Math.max(0, Math.min(dx - 42, b.width - 84))
  const top = Math.max(0, Math.min(dy - 42, b.height - 84))
  const sx = b.width - dx < 40 ? -1 : 1
  const sy = b.height - dy < 40 ? -1 : 1
  const html = `<style>
    svg { display:block; pointer-events:none }
    path { filter:drop-shadow(0 1px 2px #160936aa) }
    circle { opacity:0 }
    @media (prefers-reduced-motion:no-preference) {
      circle { animation:ping .65s ease-out 2; transform-origin:0 0 }
      @keyframes ping { from { transform:scale(.3);opacity:.95 } to { transform:scale(1);opacity:0 } }
    }
  </style>
  <svg width="84" height="84" viewBox="0 0 84 84" xmlns="http://www.w3.org/2000/svg">
    <defs><linearGradient id="ink" x1="0" x2="0.75" y1="0" y2="1">
      <stop stop-color="#b39bff"/><stop offset="0.65" stop-color="#7841ef"/><stop offset="1" stop-color="#5923c6"/>
    </linearGradient></defs>
    <g transform="translate(${dx - left} ${dy - top}) scale(${sx} ${sy})">
      <circle r="23" stroke="#996bff" stroke-width="2.5" fill="none"/>
      <path d="M0 0 L28 14 Q30 15 28 16 L17 18 L23 28 Q24 30 22 31 L19 33 Q17 34 16 32 L10 21 L4 29 Q2 31 2 28 Z"
        stroke="white" stroke-width="2.25" stroke-linejoin="round" fill="url(#ink)"/>
    </g>
  </svg>`
  return surface(html, b.x + left, b.y + top, 84, 84)
}

export class SkyShare {
  private ticket = ''
  private selected?: Display
  private bar?: BrowserWindow
  private marker?: BrowserWindow
  private control = false
  private task?: { win: BrowserWindow, name: string, display: string, id?: string, goal?: string, extra: boolean }
  private taskTimer?: ReturnType<typeof setTimeout>
  private watch = false
  private sampling = false
  private thumbnail?: Uint8Array
  private dismiss?: () => void
  private previewID = 0
  private captureID = 0
  private primed?: { at: number, image: Promise<NativeImage | undefined> }
  private clearPrime?: ReturnType<typeof setTimeout>
  private frame?: { id: number, image: NativeImage, prepared: boolean }
  private clearFrame?: ReturnType<typeof setTimeout>
  private clearMarker?: ReturnType<typeof setTimeout>
  private esc = false
  get active() { return !!this.ticket }

  private returnPet?: () => void

  constructor(private daemon: Nemd, private t: T, private changed: () => void,
    private guide?: (display: Display, x: number, y: number) => (() => void) | undefined) {}

  async open(win: BrowserWindow, companion: string, ticket: string, name: string, call = false, purpose?: 'point' | 'task') {
    if (this.active) return
    this.ticket = ticket
    const displays = screen.getAllDisplays()
    const choices = displays.map((d, i) => this.t('sky.display', { n: i + 1 }) + ' · ' + (d.label || d.size.width + '×' + d.size.height))
    try {
      const picker = {
        type: 'question' as const, defaultId: 0, cancelId: 0, noLink: true,
        message: this.t('sky.question', { name }), detail: this.t('sky.detail'),
      }
      const cancel = this.t('dialog.cancel')
      // The page can narrow a share to pointing. Only a native choice can ever add input.
      const task = purpose === 'task'
      if (task && !canControl()) { this.stop(); return }
      const offer = !purpose && canControl()
      // Offer live observation once, on the last native consent dialog.
      // Neither the page nor the server can preselect it.
      const liveChoice = call && !task ? { checkboxLabel: this.t('sky.watch'), checkboxChecked: false } : {}
      // Extra inputs are available only in the unpackaged Linux trial.
      // No bundled desktop, task goal or server flag can opt the owner in.
      const trial = task && process.platform === 'linux' && !app.isPackaged
      let extra = false
      let index = 0
      if (!offer || displays.length !== 1) {
        const { response, checkboxChecked } = await dialog.showMessageBox(win, {
          ...picker, ...(!offer ? liveChoice : {}), buttons: [cancel, ...choices],
          ...(trial ? { checkboxLabel: this.t('sky.extra'), checkboxChecked: false } : {}),
        })
        if (this.ticket !== ticket) return
        index = response - 1
        if (!displays[index] || !win.isVisible()) { this.stop(); return }
        extra = trial && checkboxChecked === true
        this.watch = !task && !offer && call && checkboxChecked === true
      }
      // A missed checkbox used to look like a companion refusing to click.
      // Make both modes explicit, with Cancel still the keyboard default.
      if (offer) {
        const { response, checkboxChecked } = await dialog.showMessageBox(win, {
          ...picker, ...liveChoice, buttons: [cancel, this.t('sky.pointOnly'), this.t('sky.request')],
          detail: [choices[index], picker.detail, this.t('sky.allow')].join('\n'),
        })
        if (this.ticket !== ticket) return
        if ((response !== 1 && response !== 2) || !win.isVisible()) { this.stop(); return }
        this.control = response === 2
        this.watch = call && checkboxChecked === true
      }
      const display = this.selected = displays[index]
      if (task) this.task = { win, name, display: choices[index], extra }
      if (!screen.getAllDisplays().some(d => geometry(d) === geometry(display))) { this.stop(); return }
      const b = display.workArea
      const mode = task ? this.t('sky.task') : (this.watch ? this.t('sky.live') + ' · ' : '') + (this.control ? this.t('sky.control') : this.t('sky.pointOnly'))
      const barWidth = this.watch ? 350 : 252
      const bar = await surface('<a href="nemini-app://stop/" style="text-decoration:none;color:white;background:#992346;padding:8px 16px;border-radius:20px">● ' + mode + ' · ' + this.t('sky.stop') + '</a>',
        b.x + Math.round((b.width - barWidth) / 2), b.y + 8, barWidth, 42, this.stop)
      if (this.ticket !== ticket) { bar.destroy(); return }
      this.bar = bar
      bar.on('closed', () => { if (this.ticket === ticket) this.stop() })
      bar.showInactive()
      this.esc = globalShortcut.register('Escape', this.stop)
      if ((task || this.control) && !this.esc) {
        this.stop()
        dialog.showErrorBox('NemSky', this.t('sky.shortcut'))
        return
      }
      screen.on('display-removed', this.stop)
      screen.on('display-metrics-changed', this.stop)
      this.changed()
      await this.daemon.call('sky.open', { companion, ticket, watch: this.watch, task, gestures: { path: purpose === 'point', right_click: extra, drag: extra, find: extra, type_search: extra }, display: task || this.control ? inputBounds(display) : undefined })
      if (this.ticket !== ticket) void this.daemon.call('sky.stop', { ticket }).catch(() => {})
    }
    catch {
      if (this.ticket === ticket) {
        const message = this.t(this.control ? 'sky.permission' : 'sky.failed')
        this.stop()
        dialog.showErrorBox('NemSky', message)
      }
    }
  }

  stop = () => {
    const ticket = this.ticket
    if (!ticket) return
    this.ticket = ''
    this.previewID = this.captureID = 0
    this.dismiss?.()
    clearTimeout(this.clearPrime)
    this.primed = undefined
    this.control = false
    clearTimeout(this.taskTimer)
    this.task = undefined
    this.watch = false
    this.thumbnail = undefined
    this.selected = this.frame = undefined
    clearTimeout(this.clearFrame)
    this.clearMark()
    screen.off('display-removed', this.stop)
    screen.off('display-metrics-changed', this.stop)
    if (this.esc) globalShortcut.unregister('Escape')
    this.esc = false
    this.bar?.destroy()
    this.bar = undefined
    this.changed()
    void this.daemon.call('sky.stop', { ticket }).catch(() => {})
  }

  private clearMark() {
    try { this.returnPet?.() } catch { /* the overlay may already be gone */ }
    this.returnPet = undefined
    clearTimeout(this.clearMarker)
    this.marker?.destroy()
    this.marker = undefined
  }

  private async preview(display: Display, r: Request, image: NativeImage): Promise<string> {
    const stale = () => this.previewID !== r.id || this.ticket !== r.ticket
    if (stale() || this.dismiss || !this.esc) return 'cancel'
    const b = display.workArea
    const duration = r.text ? 2200 : previewMs
    const height = r.text ? 156 : 80
    const y = r.y > .7 ? b.y + 64 : b.y + b.height - height - 18
    // The text has already passed the same literal allowlist as the daemon.
    const literal = r.text ? `<bdi dir="auto">${r.text.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;')}</bdi>` : ''
    const mark = await pointer(display, r.x, r.y, r.end)
    try {
      if (stale()) return 'cancel'
      const prompt = await surface(`<style>
        section{position:relative;display:grid;gap:4px;padding:12px 18px;background:#201b32;color:white;border:1px solid #736690;border-radius:16px;overflow:hidden;text-align:center}
        small{color:#dbd3e8;font-size:12px}
        bdi{max-width:310px;font:13px/1.35 system-ui;color:#ede2ff;overflow-wrap:anywhere;white-space:pre-wrap}
        section:after{content:"";position:absolute;inset:auto 0 0;height:3px;background:#ac8bff;transform-origin:left;animation:wait ${duration}ms linear forwards}
        @keyframes wait{to{transform:scaleX(0)}}
      </style><section>${this.t('sky.' + r.type)}${literal}<small>${this.t('sky.cancel')}</small></section>`,
        b.x + Math.round((b.width - 360) / 2), y, 360, height)
      try {
        if (stale()) return 'cancel'
        const moved = watchMovement()
        mark.showInactive()
        prompt.showInactive()
        const reason = await new Promise<string>((resolve) => {
          const finish = (why: string) => {
            this.dismiss = undefined
            clearInterval(poll)
            clearTimeout(timer)
            resolve(why)
          }
          this.dismiss = () => finish('cancel')
          const poll = setInterval(() => { if (moved()) finish('moved') }, 40)
          const timer = setTimeout(() => finish(moved() ? 'moved' : ''), duration)
        })
        if (reason) return reason
        prompt.destroy()
        mark.destroy()
        // Check the target after both click-through surfaces have disappeared.
        await new Promise(resolve => setTimeout(resolve, 100))
        if (stale()) return 'cancel'
        const latest = await snapshot(display)
        if (stale()) return 'cancel'
        if (moved()) return 'moved'
        return unchanged(image, latest, r) ? '' : 'changed'
      }
      finally { if (!prompt.isDestroyed()) prompt.destroy() }
    }
    finally { if (!mark.isDestroyed()) mark.destroy() }
  }

  async handle(r: Request) {
    const display = this.selected
    if (!display || !this.ticket || r.ticket !== this.ticket) return
    if (r.type === 'end') { this.stop(); return }
    const { ticket, id } = r
    const reply = (ok: boolean, jpeg?: string, reason?: string) => {
      if (ticket === this.ticket) return this.daemon.call('sky.reply', { ticket, id, ok, jpeg, reason })
    }
    try {
      if (!screen.getAllDisplays().some(d => geometry(d) === geometry(display))) { this.stop(); return }
      if (r.type === 'start_task') {
        const task = this.task
        if (!task || !this.esc || task.id || !r.task_id || !r.goal || !task.win.isVisible()) { await reply(false); return }
        task.id = r.task_id
        task.goal = r.goal
        // The native dialog displays the immutable goal received from this
        // ticket. No page content, simulated key or socket can approve it.
        const { response } = await dialog.showMessageBox(task.win, {
          type: 'question', defaultId: 0, cancelId: 0, noLink: true,
          buttons: [this.t('dialog.cancel'), this.t('sky.taskStart')],
          message: this.t('sky.taskGrant', { name: task.name }),
          detail: [task.display, r.goal, ...(task.extra ? [this.t('sky.extra')] : []), this.t('sky.taskLimits')].join('\n\n'),
        })
        if (this.ticket !== ticket || this.task !== task) return
        if (response !== 1 || !task.win.isVisible()) { await reply(false); return }
        this.control = true
        this.taskTimer = setTimeout(this.stop, 30_000)
        await this.daemon.call('sky.reply', { ticket, id, approve: true, task_id: task.id })
        return
      }
      if (this.task && (!this.control || r.task_id !== this.task.id)) { await reply(false); return }
      if (r.type === 'cancel') {
        if (this.previewID === id) {
          this.previewID = 0
          this.dismiss?.()
        }
        return
      }
      if (r.type === 'sample') {
        if (!this.watch || this.previewID || this.marker || this.sampling) { await reply(false); return }
        this.sampling = true
        const capture = this.captureID
        try {
          const image = await snapshot(display, 1280)
          if (ticket !== this.ticket) return
          if (this.previewID || this.marker || this.captureID !== capture) { await reply(false); return }
          const now = image.resize({ width: 320, height: 180, quality: 'good' }).toBitmap()
          if (!r.force && !sceneChanged(this.thumbnail, now)) { await reply(true); return }
          const data = jpeg(image)
          this.thumbnail = now
          await reply(true, data)
        }
        catch { await reply(false) }
        finally { this.sampling = false }
        return
      }
      if (r.type === 'prime') {
        // A voice hint only warms a local thumbnail. No reply, no marker
        // changes, no frame ID or approval. Keep at most one for half a second.
        if (this.primed || this.previewID || this.marker) return
        this.primed = { at: Date.now(), image: snapshot(display).catch(() => undefined) }
        this.clearPrime = setTimeout(() => { this.primed = undefined }, 500)
        return
      }
      if (r.type === 'capture') {
        this.captureID = id
        this.frame = undefined
        this.clearMark()
        const prepared = !!r.prepare && this.control
        const cached = r.warm && !r.prepare ? this.primed : undefined
        this.primed = undefined
        clearTimeout(this.clearPrime)
        const thumbnail = cached && await cached.image
        if (ticket !== this.ticket || id !== this.captureID) return
        const image = cached && thumbnail && Date.now() - cached.at < 500 ? thumbnail : await snapshot(display)
        if (ticket !== this.ticket || id !== this.captureID) return
        this.frame = { id, image, prepared }
        clearTimeout(this.clearFrame)
        this.clearFrame = setTimeout(() => { this.frame = undefined }, 30_000)
        await reply(true, jpeg(image))
        return
      }
      if (!this.frame || this.frame.id !== r.frame) { await reply(false); return }
      const max = r.type === 'crop' ? .8 : 1
      if (![r.x, r.y].every(n => Number.isFinite(n) && n >= 0 && n <= max)) { await reply(false); return }
      const extended = r.type === 'drag' || r.type === 'right_click' || r.type === 'find' || r.type === 'type_search'
      if (r.type === 'type_search') {
        const quoted = this.task?.goal?.split('"')
        if (!r.text || r.text.trim() !== r.text || !/^[\p{L}\p{N} -]{1,80}$/u.test(r.text)
          || quoted?.length !== 3 || quoted[1] !== r.text) { await reply(false); return }
      } else if (r.text) { await reply(false); return }
      if (extended && (!this.task?.extra || !this.control || !r.task_id || (r.type === 'drag' && !r.end))) { await reply(false); return }
      if (r.end && ((r.type !== 'drag' && (r.type !== 'mark' || !r.warm || this.control || this.task))
        || ![r.end.x, r.end.y].every(n => Number.isFinite(n) && n >= 0 && n <= 1)
        || (r.end.x === r.x && r.end.y === r.y))) { await reply(false); return }
      if (r.type === 'crop') {
        const image = this.frame.image
        const { width, height } = image.getSize()
        const crop = image.crop({ x: Math.floor(r.x * width), y: Math.floor(r.y * height), width: Math.floor(width / 5), height: Math.floor(height / 5) })
        await reply(true, jpeg(crop))
        return
      }
      if (extended || r.type === 'click' || r.type === 'scroll_up' || r.type === 'scroll_down') {
        const { image, prepared } = this.frame
        this.frame = undefined
        if (!this.control || !prepared || this.previewID) { await reply(false, undefined, 'stale'); return }
        this.previewID = id
        const reason = await this.preview(display, r, image)
        if (ticket !== this.ticket || this.previewID !== id) return
        this.previewID = 0
        if (!reason) await this.daemon.call('sky.reply', { ticket, id, approve: true, ...(this.task ? { task_id: this.task.id } : {}) })
        else await reply(false, undefined, reason)
        return
      }
      if (r.type !== 'mark') { await reply(false); return }
      const { image } = this.frame
      this.frame = undefined
      if (r.warm && !unchanged(image, await snapshot(display), r)) { await reply(false); return }
      if (ticket !== this.ticket || this.captureID !== r.frame) return
      const mark = await pointer(display, r.x, r.y, r.end)
      if (ticket !== this.ticket || this.captureID !== r.frame) { mark.destroy(); return }
      this.marker = mark
      mark.showInactive()
      this.clearMarker = setTimeout(() => this.clearMark(), 7000)
      if (r.warm) {
        try { this.returnPet = this.guide?.(display, r.x, r.y) } catch { /* the marker works without the pet */ }
      }
      await reply(true)
    }
    catch {
      if (ticket === this.ticket) {
        this.stop()
        dialog.showErrorBox('NemSky', this.t('sky.failed'))
      }
    }
  }
}
