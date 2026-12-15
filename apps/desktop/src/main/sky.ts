import { BrowserWindow, desktopCapturer, dialog, globalShortcut, screen, type Display, type NativeImage } from 'electron'
import type { Nemd } from './nemd'
import type { T } from '../shared/i18n'

interface Request { ticket: string, type: string, id: number, frame: number, x: number, y: number }

// Never pick a different display when the shared one disappears.
function geometry(d: Display) {
  return JSON.stringify([d.id, d.bounds, d.scaleFactor, d.rotation])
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
  private frame?: { id: number, image: NativeImage }
  private clearFrame?: ReturnType<typeof setTimeout>
  private clearMarker?: ReturnType<typeof setTimeout>
  private esc = false
  get active() { return !!this.ticket }

  constructor(private daemon: Nemd, private t: T, private changed: () => void) {}

  async open(win: BrowserWindow, companion: string, ticket: string, name: string) {
    if (this.active) return
    this.ticket = ticket
    const displays = screen.getAllDisplays()
    const choices = displays.map((d, i) => this.t('sky.display', { n: i + 1 }) + ' · ' + (d.label || d.size.width + '×' + d.size.height))
    try {
      const { response } = await dialog.showMessageBox(win, {
        type: 'question', buttons: [this.t('dialog.cancel'), ...choices], defaultId: 0, cancelId: 0,
        message: this.t('sky.question', { name }), detail: this.t('sky.detail'), noLink: true,
      })
      if (this.ticket !== ticket) return
      if (!response || !win.isVisible()) { this.stop(); return }
      const display = this.selected = displays[response - 1]
      const b = display.workArea
      const bar = await surface('<a href="nemini-app://stop/" style="text-decoration:none;color:white;background:#992346;padding:8px 16px;border-radius:20px">● NemSky · ' + this.t('sky.stop') + '</a>',
        b.x + Math.round((b.width - 252) / 2), b.y + 8, 252, 42, this.stop)
      if (this.ticket !== ticket) { bar.destroy(); return }
      this.bar = bar
      bar.on('closed', () => { if (this.ticket === ticket) this.stop() })
      bar.showInactive()
      this.esc = globalShortcut.register('Escape', this.stop)
      screen.on('display-removed', this.stop)
      screen.on('display-metrics-changed', this.stop)
      this.changed()
      await this.daemon.call('sky.open', { companion, ticket })
      if (this.ticket !== ticket) void this.daemon.call('sky.stop', { ticket }).catch(() => {})
    }
    catch {
      if (this.ticket === ticket) {
        this.stop()
        dialog.showErrorBox('NemSky', this.t('sky.failed'))
      }
    }
  }

  stop = () => {
    const ticket = this.ticket
    if (!ticket) return
    this.ticket = ''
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
    clearTimeout(this.clearMarker)
    this.marker?.destroy()
    this.marker = undefined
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
      if (r.type === 'capture') {
        this.frame = undefined
        this.clearMark()
        const { width, height } = display.size
        const sources = await desktopCapturer.getSources({
          types: ['screen'], thumbnailSize: { width: Math.round(width * display.scaleFactor), height: Math.round(height * display.scaleFactor) },
        })
        if (ticket !== this.ticket) return
        const src = sources.find(s => s.display_id === String(display.id))
          ?? (sources.length === 1 && !sources[0].display_id && screen.getAllDisplays().length === 1 ? sources[0] : undefined)
        if (!src || src.thumbnail.isEmpty()) throw Error('No matching display')
        this.frame = { id, image: src.thumbnail }
        clearTimeout(this.clearFrame)
        this.clearFrame = setTimeout(() => { this.frame = undefined }, 30_000)
        await reply(true, jpeg(src.thumbnail))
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
      if (r.type !== 'mark') { await reply(false); return }
      this.frame = undefined
      const mark = await pointer(display, r.x, r.y)
      if (ticket !== this.ticket) { mark.destroy(); return }
      this.marker = mark
      mark.showInactive()
      this.clearMarker = setTimeout(() => this.clearMark(), 7000)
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
