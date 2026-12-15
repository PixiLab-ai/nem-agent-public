import { BrowserWindow, desktopCapturer, dialog, globalShortcut, screen, type Display, type NativeImage } from 'electron'
import type { Nemd } from './nemd'
import type { T } from '../shared/i18n'

interface Request { warm?: boolean, prepare?: boolean, ticket: string, type: string, id: number, frame: number, x: number, y: number }

// Never pick a different display when the shared one disappears.
function geometry(d: Display) {
  return JSON.stringify([d.id, d.bounds, d.scaleFactor, d.rotation])
}
function canControl() {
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

async function snapshot(display: Display) {
  const { width, height } = display.size
  const sources = await desktopCapturer.getSources({
    types: ['screen'], thumbnailSize: { width: Math.round(width * display.scaleFactor), height: Math.round(height * display.scaleFactor) },
  })
  const src = sources.find(s => s.display_id === String(display.id))
    ?? (sources.length === 1 && !sources[0].display_id && screen.getAllDisplays().length === 1 ? sources[0] : undefined)
  if (!src || src.thumbnail.isEmpty()) throw Error('No matching display')
  return src.thumbnail
}

// Verify locally after approval. Even the confirmation image stays local.
function unchanged(before: NativeImage, after: NativeImage, r: Request) {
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
async function pointer(d: Display, x: number, y: number) {
  const b = d.bounds
  const dx = Math.min(b.width - 1, Math.round(x * b.width))
  const dy = Math.min(b.height - 1, Math.round(y * b.height))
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
  private dismiss?: () => void
  private previewID = 0
  private captureID = 0
  private primed?: { at: number, image: Promise<NativeImage | undefined> }
  private clearPrime?: ReturnType<typeof setTimeout>
  private frame?: { id: number, image: NativeImage, moved?: () => boolean }
  private clearFrame?: ReturnType<typeof setTimeout>
  private clearMarker?: ReturnType<typeof setTimeout>
  private esc = false
  get active() { return !!this.ticket }

  private returnPet?: () => void

  constructor(private daemon: Nemd, private t: T, private changed: () => void,
    private guide?: (display: Display, x: number, y: number) => (() => void) | undefined) {}

  async open(win: BrowserWindow, companion: string, ticket: string, name: string) {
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
      const offer = canControl()
      let index = 0
      if (!offer || displays.length !== 1) {
        const { response } = await dialog.showMessageBox(win, { ...picker, buttons: [cancel, ...choices] })
        if (this.ticket !== ticket) return
        index = response - 1
        if (!displays[index] || !win.isVisible()) { this.stop(); return }
      }
      // A missed checkbox used to look like a companion refusing to click.
      // Make both modes explicit, with Cancel still the keyboard default.
      if (offer) {
        const { response } = await dialog.showMessageBox(win, {
          ...picker, buttons: [cancel, this.t('sky.pointOnly'), this.t('sky.request')],
          detail: [choices[index], picker.detail, this.t('sky.allow')].join('\n'),
        })
        if (this.ticket !== ticket) return
        if ((response !== 1 && response !== 2) || !win.isVisible()) { this.stop(); return }
        this.control = response === 2
      }
      const display = this.selected = displays[index]
      if (!screen.getAllDisplays().some(d => geometry(d) === geometry(display))) { this.stop(); return }
      const b = display.workArea
      const mode = this.control ? this.t('sky.control') : this.t('sky.pointOnly')
      const bar = await surface('<a href="nemini-app://stop/" style="text-decoration:none;color:white;background:#992346;padding:8px 16px;border-radius:20px">● ' + mode + ' · ' + this.t('sky.stop') + '</a>',
        b.x + Math.round((b.width - 252) / 2), b.y + 8, 252, 42, this.stop)
      if (this.ticket !== ticket) { bar.destroy(); return }
      this.bar = bar
      bar.on('closed', () => { if (this.ticket === ticket) this.stop() })
      bar.showInactive()
      this.esc = globalShortcut.register('Escape', this.stop)
      if (this.control && !this.esc) {
        this.stop()
        dialog.showErrorBox('NemSky', this.t('sky.shortcut'))
        return
      }
      screen.on('display-removed', this.stop)
      screen.on('display-metrics-changed', this.stop)
      this.changed()
      await this.daemon.call('sky.open', { companion, ticket, display: this.control ? inputBounds(display) : undefined })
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

  private async confirm(display: Display, r: Request, image: NativeImage, moved: () => boolean) {
    const stale = () => this.previewID !== r.id || this.ticket !== r.ticket || moved()
    if (stale() || this.dismiss || !this.esc) return false
    const b = display.workArea
    const y = r.y > .7 ? b.y + 64 : b.y + b.height - 98
    const mark = await pointer(display, r.x, r.y)
    try {
      if (stale()) return false
      const prompt = await surface(`<style>
        section{position:relative;display:flex;gap:13px;align-items:center;padding:11px 18px;background:#201b32;color:white;border:1px solid #736690;border-radius:16px;overflow:hidden}
        kbd{background:#e5deff;color:#341a78;border-radius:7px;padding:6px 10px;font:700 15px system-ui}
        small{display:block;color:#dbd3e8;margin-top:3px;font-size:12px}
        section:after{content:"";position:absolute;inset:auto 0 0;height:3px;background:#ac8bff;transform-origin:left;animation:wait 10s linear forwards}
        @keyframes wait{to{transform:scaleX(0)}}
      </style><section><kbd>F8</kbd><div>${this.t('sky.' + r.type)}<small>${this.t('sky.cancel')}</small></div></section>`,
        b.x + Math.round((b.width - 360) / 2), y, 360, 80)
      try {
        if (stale()) return false
        mark.showInactive()
        prompt.showInactive()
        const approved = await new Promise<boolean>((resolve) => {
          let registered = false
          const finish = (ok: boolean) => {
            this.dismiss = undefined
            if (registered) globalShortcut.unregister('F8')
            clearInterval(poll)
            clearTimeout(timer)
            resolve(ok)
          }
          this.dismiss = () => finish(false)
          const poll = setInterval(() => { if (moved()) finish(false) }, 50)
          const timer = setTimeout(() => finish(false), 10_000)
          registered = globalShortcut.register('F8', () => finish(!moved()))
          if (!registered) {
            finish(false)
            dialog.showErrorBox('NemSky', this.t('sky.shortcut'))
          }
        })
        if (!approved) return false
      }
      finally { prompt.destroy() }
    }
    finally { mark.destroy() }
    // Let the compositor remove the preview before checking the target.
    await new Promise(resolve => setTimeout(resolve, 100))
    if (stale()) return false
    const latest = await snapshot(display)
    return !stale() && unchanged(image, latest, r)
  }

  async handle(r: Request) {
    const display = this.selected
    if (!display || !this.ticket || r.ticket !== this.ticket) return
    if (r.type === 'end') { this.stop(); return }
    const { ticket, id } = r
    const reply = (ok: boolean, jpeg?: string) => {
      if (ticket === this.ticket) return this.daemon.call('sky.reply', { ticket, id, ok, jpeg })
    }
    try {
      if (!screen.getAllDisplays().some(d => geometry(d) === geometry(display))) { this.stop(); return }
      if (r.type === 'cancel') {
        if (this.previewID === id) {
          this.previewID = 0
          this.dismiss?.()
        }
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
        const moved = r.prepare && this.control ? watchMovement() : undefined
        const cached = r.warm && !r.prepare ? this.primed : undefined
        this.primed = undefined
        clearTimeout(this.clearPrime)
        const thumbnail = cached && await cached.image
        if (ticket !== this.ticket || id !== this.captureID) return
        const image = cached && thumbnail && Date.now() - cached.at < 500 ? thumbnail : await snapshot(display)
        if (ticket !== this.ticket || id !== this.captureID) return
        this.frame = { id, image, moved }
        clearTimeout(this.clearFrame)
        this.clearFrame = setTimeout(() => { this.frame = undefined }, 30_000)
        await reply(true, jpeg(image))
        return
      }
      if (!this.frame || this.frame.id !== r.frame) { await reply(false); return }
      const max = r.type === 'crop' ? .8 : 1
      if (![r.x, r.y].every(n => Number.isFinite(n) && n >= 0 && n <= max)) { await reply(false); return }
      if (r.type === 'crop') {
        const image = this.frame.image
        const { width, height } = image.getSize()
        const crop = image.crop({ x: Math.floor(r.x * width), y: Math.floor(r.y * height), width: Math.floor(width / 5), height: Math.floor(height / 5) })
        await reply(true, jpeg(crop))
        return
      }
      if (r.type === 'click' || r.type === 'scroll_up' || r.type === 'scroll_down') {
        const { image, moved } = this.frame
        this.frame = undefined
        if (!this.control || !moved || this.previewID) { await reply(false); return }
        this.previewID = id
        const ok = await this.confirm(display, r, image, moved)
        if (ticket !== this.ticket || this.previewID !== id) return
        this.previewID = 0
        if (ok) await this.daemon.call('sky.reply', { ticket, id, approve: true })
        else await reply(false)
        return
      }
      if (r.type !== 'mark') { await reply(false); return }
      const { image } = this.frame
      this.frame = undefined
      if (r.warm && !unchanged(image, await snapshot(display), r)) { await reply(false); return }
      if (ticket !== this.ticket || this.captureID !== r.frame) return
      const mark = await pointer(display, r.x, r.y)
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
