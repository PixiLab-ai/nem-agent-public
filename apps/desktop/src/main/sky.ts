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
    x, y, width, height, show: false, frame: false, transparent: true, alwaysOnTop: true,
    focusable: false, skipTaskbar: true, resizable: false, hasShadow: false,
    webPreferences: { sandbox: true, contextIsolation: true, nodeIntegration: false, javascript: false },
  })
  if (!stop) win.setIgnoreMouseEvents(true)
  win.webContents.setWindowOpenHandler(() => ({ action: 'deny' }))
  win.webContents.on('will-navigate', e => {
    e.preventDefault()
    if (e.url === 'nemini-app://stop/') stop?.()
  })
  const head = '<meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="default-src \'none\'; style-src \'unsafe-inline\'"><style>body{margin:0;display:grid;place-items:center;height:100vh;overflow:hidden;font:600 13px system-ui}</style>'
  try { await win.loadURL('data:text/html;charset=utf-8,' + encodeURIComponent(head + html)) }
  catch (error) { win.destroy(); throw error }
  return win
}

export class SkyShare {
  private ticket = ''
  private selected?: Display
  private bar?: BrowserWindow
  private ring?: BrowserWindow
  private frame?: { id: number, image: NativeImage }
  private clearFrame?: ReturnType<typeof setTimeout>
  private clearRing?: ReturnType<typeof setTimeout>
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
    clearTimeout(this.clearRing)
    this.ring?.destroy()
    this.ring = undefined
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
      const b = display.bounds
      const ring = await surface('<div style="width:28px;height:28px;border:3px solid white;border-radius:50%;box-shadow:0 0 0 4px #8a45fe,0 0 0 12px #8a45fe55"></div>',
        b.x + Math.round(r.x * b.width) - 36, b.y + Math.round(r.y * b.height) - 36, 72, 72)
      if (ticket !== this.ticket) { ring.destroy(); return }
      this.ring = ring
      ring.showInactive()
      this.clearRing = setTimeout(() => this.clearMark(), 7000)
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
