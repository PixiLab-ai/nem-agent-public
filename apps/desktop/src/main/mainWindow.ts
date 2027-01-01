// The main window is the Nemini web app itself, so the whole feature suite is there on day one
// and stays current with every web deploy. It signs in with this computer's key only: no cookie,
// no login page. The key rides every API call the site's own pages make — added here, in the
// main process, so the page never sees it — and the web app, which knows it's in the app by the
// NeminiDesktop token in its User-Agent, asks GET /swarm/me who it is (swarm: lib/desktopApp.ts).
// Model calls work exactly as on the web: the same API, and the server picks the human's own
// provider key or Nemini's lanes.
//
// The sandboxed, isolated window has no Node, preload or <webview>. It stays on app routes.
// Website links and new windows open in the human's browser, where their web session lives.
// Mic and notifications are granted to the Nemini origin only.
import { present } from './inactive'
import { BrowserWindow, screen, type Session, session, shell } from 'electron'
import { originOf, sameSite } from './origin'
import { debounce, windowPlace, type WindowState } from './windowState'

/** Every Nemini API the web app calls lives under this path (swarm, the UI prefs, the memory graph). */
const API_PATH = '/_special/rest/Pixi/api/'

const ALLOWED_PERMISSIONS = new Set([
  'media', // the call (microphone)
  'notifications',
  'clipboard-sanitized-write',
  'fullscreen',
  'pointerLock',
])

export interface MainWindowOptions {
  base: string
  /** the site's locale to open it in (`fr-FR`): the language chosen in the settings, or the system's */
  locale?: string
  userAgentTag: string
  /** this computer's key, or null while it isn't paired */
  key: () => string | null
  /** development: log outside links instead of opening them (`--no-external`) */
  noExternal?: boolean
  /** the site's links into the app itself (`nemini-app://settings`), Ctrl+, and Ctrl+Q: what to do */
  onAppLink?: (what: string) => void
  onSky?: (companion: string, ticket: string, call: boolean, purpose?: 'point' | 'task') => void
  /** the bundled page shown when the site can't be loaded (dist/offline/index.html), and the app's language for it */
  failPage?: string
  lang?: string
  /** the size and place the window had last time (settings.json `window`), and where to keep the new ones */
  saved?: WindowState
  onBounds?: (s: WindowState) => void
}

/** ERR_ABORTED: a load we stopped ourselves (a link sent to the browser) or one replaced by the next. Not a failure. */
const ERR_ABORTED = -3
/** The site is asked again after these waits, the last one repeating, while the "can't be reached" page shows. */
const PROBE_WAITS_MS = [5_000, 10_000, 20_000, 30_000]
/** Saving the window's place waits for a move or a resize to settle. */
const BOUNDS_SAVE_MS = 500

/** what puts the site back in a window: its own retry while the "can't be reached" page shows, a plain reload otherwise */
const reloaders = new WeakMap<BrowserWindow, () => void>()

/** Reload the site in the window (the key came or went): never the bundled error page itself. */
export function reloadSite(win: BrowserWindow) {
  if (win.isDestroyed()) return
  const r = reloaders.get(win)
  if (r) r()
  else win.webContents.reload()
}

/** The chat socket is ws(s)://; for "is it the site" it's the same host as http(s)://. */
function asHttp(url: string): string {
  return url.replace(/^ws(s?):/i, 'http$1:')
}

// The website shares our origin. Its public pages have no chat controls.
// /login is also used by the app layout to recheck the paired key after a 401.
function appPage(url: string, base: string): boolean {
  return sameSite(url, base) && /^\/(?:l\/[^/]+\/)?(?:me(?:\/|$)|login\/?$)/.test(new URL(url).pathname)
}

/**
 * Who asked for this request: only the site's own pages get the key. Never an iframe from
 * elsewhere — a third-party embed must not be able to open her chat as you, which today's cookie
 * rules (SameSite) already prevent on the web.
 */
function fromTheSite(d: Electron.OnBeforeSendHeadersListenerDetails, base: string): boolean {
  if (d.initiatorOrigin) return sameSite(d.initiatorOrigin, base)
  try {
    if (d.frame && !d.frame.isDestroyed()) return sameSite(d.frame.origin, base)
  }
  catch { /* the frame went away mid-request */ }
  const origin = d.requestHeaders.Origin || d.requestHeaders.origin
  return !!origin && sameSite(origin, base)
}

/** The persistent profile of the app's window: no login lives here, only the site's own storage. */
export function siteSession(o: MainWindowOptions): Session {
  const ses = session.fromPartition('persist:nemini')
  // The site (and the server) tell the app from a browser by this token (via "app", app mode).
  if (!ses.getUserAgent().includes(o.userAgentTag)) ses.setUserAgent(`${ses.getUserAgent()} ${o.userAgentTag}`)
  ses.setPermissionRequestHandler((_wc, permission, callback, details) => {
    callback(ALLOWED_PERMISSIONS.has(permission) && sameSite(details.requestingUrl, o.base))
  })
  ses.setPermissionCheckHandler((_wc, permission, requestingOrigin) => {
    return ALLOWED_PERMISSIONS.has(permission) && sameSite(requestingOrigin, o.base)
  })
  // the key, on the site's API calls only (sockets included), from the site's pages only
  ses.webRequest.onBeforeSendHeaders((d, callback) => {
    const key = o.key()
    if (key) {
      const url = asHttp(d.url)
      let path = ''
      try { path = new URL(url).pathname }
      catch { /* not a URL we sign */ }
      if (sameSite(url, o.base) && path.startsWith(API_PATH) && fromTheSite(d, o.base)) {
        d.requestHeaders.Authorization = `Bearer ${key}`
      }
    }
    callback({ requestHeaders: d.requestHeaders })
  })
  return ses
}

export function createMainWindow(o: MainWindowOptions): BrowserWindow {
  const ses = siteSession(o)
  // was: width 1180, height 820, centred, every time. Now the size and place it had last time, when that
  // place is still on a display (windowState.ts); never saved = those same numbers, centred.
  let place = windowPlace(undefined, [])
  try { place = windowPlace(o.saved, screen.getAllDisplays().map(d => d.workArea)) }
  catch { /* no display list: the defaults */ }
  const win = new BrowserWindow({
    width: place.width,
    height: place.height,
    ...(place.x !== undefined && place.y !== undefined ? { x: place.x, y: place.y } : {}),
    minWidth: 380,
    minHeight: 520,
    show: false,
    title: 'Nemini',
    backgroundColor: '#1a1626',
    autoHideMenuBar: true,
    webPreferences: {
      session: ses,
      sandbox: true,
      contextIsolation: true,
      nodeIntegration: false,
      webviewTag: false,
      spellcheck: true,
    },
  })
  // was: win.once('ready-to-show', () => present(win))
  win.once('ready-to-show', () => {
    present(win)
    if (o.saved?.maximized) win.maximize()
  })

  // The window's size and place, kept for next time: the normal bounds (what it goes back to from
  // maximized), never a full-screen or minimized moment.
  if (o.onBounds) {
    const keep = debounce(() => {
      if (win.isDestroyed() || win.isFullScreen() || win.isMinimized()) return
      try {
        const b = win.getNormalBounds()
        o.onBounds?.({ x: b.x, y: b.y, width: b.width, height: b.height, ...(win.isMaximized() ? { maximized: true } : {}) })
      }
      catch { /* the window is going away */ }
    }, BOUNDS_SAVE_MS)
    // 'move' and 'resize' fire on every system ('moved' / 'resized' are macOS and Windows only)
    for (const ev of ['move', 'resize', 'maximize', 'unmaximize'] as const) win.on(ev as 'move', keep)
    win.on('close', () => keep.flush())
    win.on('closed', () => keep.cancel())
  }

  // The window used to accept the entire site, including the tray's changelog link.
  // Only steer the top-level page. Embedded frames keep their own redirects.
  // openOnWebsite uses a new window for paths that require a browser session.
  const external = (url: string, how: string) => {
    if (!/^https?:\/\//i.test(url) && !/^mailto:/i.test(url)) return
    let where = 'mailto'
    try { const u = new URL(url); where = u.origin + u.pathname }
    catch { /* mailto: or malformed */ }
    if (o.noExternal) {
      console.log(`[nem] outside the window (${how}), not opened (--no-external): ${where}`)
      return
    }
    console.log(`[nem] outside the window (${how}), opening in the browser: ${originOf(url) || 'mailto'}`)
    void shell.openExternal(url)
  }
  // The site's own links into the app (its Settings › App page, in the app: nemini-app://settings)
  // never navigate: the app opens what they name.
  const appLink = (url: string): boolean => {
    const m = /^nemini-app:\/*([a-z-]+)/i.exec(url)
    if (!m) return false
    // the "can't be reached" page's Retry (src/offline): only while that page shows
    if (m[1].toLowerCase() === 'retry') { if (failed) retry(); return true }
    o.onAppLink?.(m[1].toLowerCase())
    return true
  }
  win.webContents.on('will-navigate', (e) => {
    const sky = /^nemini-app:\/\/sky\/([0-9a-f-]{36})\/([0-9a-f-]{36})(\/call)?(?:\/(point|task))?$/.exec(e.url)
    if (sky && e.isMainFrame && sameSite(win.webContents.getURL(), o.base)) {
      e.preventDefault()
      o.onSky?.(sky[1], sky[2], !!sky[3], sky[4] as 'point' | 'task' | undefined)
      return
    }
    if (appLink(e.url)) { e.preventDefault(); return }
    if (e.isMainFrame && !appPage(e.url, o.base)) { e.preventDefault(); external(e.url, 'navigate') }
  })
  // Ctrl+, (Cmd+, on macOS): the app's settings, as in other desktop apps
  win.webContents.on('before-input-event', (e, input) => {
    if (input.type === 'keyDown' && input.key === ',' && (process.platform === 'darwin' ? input.meta : input.control) && !input.alt && !input.shift) {
      e.preventDefault()
      o.onAppLink?.('settings')
    }
    // Ctrl+Q quits (Linux, Windows; macOS has ⌘Q in its app menu)
    if (input.type === 'keyDown' && process.platform !== 'darwin' && input.control && !input.alt && !input.shift && input.key.toLowerCase() === 'q') {
      e.preventDefault()
      o.onAppLink?.('quit')
    }
  })
  win.webContents.on('will-redirect', (e) => {
    if (e.isMainFrame && !appPage(e.url, o.base)) { e.preventDefault(); external(e.url, 'redirect') }
  })
  win.webContents.setWindowOpenHandler(({ url }) => {
    if (!appLink(url)) external(url, 'new window')
    return { action: 'deny' }
  })
  win.webContents.on('will-attach-webview', e => e.preventDefault())

  // --- when the site can't be loaded (2026-12-11) ---------------------------------------------
  // The window is the live site, so offline, a name that doesn't resolve or a refused connection
  // left it blank, with nothing to press. Now the bundled page (src/offline) says what failed and
  // offers Retry, and the app asks the site again by itself and opens it when it answers.
  // was: `${o.base}/me` alone
  const home = o.locale ? `${o.base}/l/${o.locale}/me` : `${o.base}/me`
  let failed = false
  let wanted = home // what Retry loads: the page that failed, when it was the site's
  let probe: NodeJS.Timeout | null = null
  let tries = 0
  const stopProbe = () => { if (probe) clearTimeout(probe); probe = null }
  const load = (url: string) => { win.loadURL(url).catch(() => { /* did-fail-load says it, with the reason */ }) }
  function retry() {
    stopProbe()
    if (!win.isDestroyed()) load(wanted)
  }
  const askAgain = () => {
    stopProbe()
    probe = setTimeout(() => {
      probe = null
      if (win.isDestroyed() || !failed) return
      // any answer under 500 means the site is there again (a network error rejects instead)
      ses.fetch(wanted, { method: 'HEAD', cache: 'no-store' })
        .then((r) => { if (!win.isDestroyed() && failed) { if (r.status < 500) retry(); else askAgain() } })
        .catch(() => { if (!win.isDestroyed() && failed) askAgain() })
    }, PROBE_WAITS_MS[Math.min(tries++, PROBE_WAITS_MS.length - 1)])
  }
  win.webContents.on('did-fail-load', (_e, code, description, url, isMainFrame) => {
    if (!isMainFrame || code === ERR_ABORTED) return
    if (!/^https?:/i.test(url)) return // our own bundled page: there is nothing behind it to fall back to
    console.error(`[nem] the window couldn't load ${originOf(url) || 'the site'}: ${description} (${code})`)
    if (!o.failPage) return
    if (sameSite(url, o.base)) wanted = url
    if (!failed) tries = 0
    failed = true
    let site = o.base
    try { site = new URL(o.base).host }
    catch { /* shown as given */ }
    win.loadFile(o.failPage, { query: { lang: o.lang || 'en', site, why: description, code: String(code) } })
      .then(() => { if (failed) askAgain() })
      .catch(() => { /* the bundled page is missing: the window stays as it was before this existed */ })
  })
  // Router links can change the path with pushState or replaceState, which
  // skip will-navigate. Return to the app view that was open before the link.
  let lastApp = home
  const checkPage = (url: string) => {
    if (!sameSite(url, o.base)) return
    if (appPage(url, o.base)) { lastApp = url; return }
    external(url, 'history')
    const history = win.webContents.navigationHistory
    const index = history.getActiveIndex()
    if (index > 0 && history.getEntryAtIndex(index - 1)?.url === lastApp) history.goBack()
    else load(lastApp)
  }
  win.webContents.on('did-navigate-in-page', (_e, url, isMainFrame) => {
    if (isMainFrame) checkPage(url)
  })
  win.webContents.on('did-navigate', (_e, url) => {
    if (!/^https?:/i.test(url)) return
    // the site loaded: the error page is behind us
    failed = false
    wanted = home
    stopProbe()
    checkPage(url)
  })
  win.on('closed', stopProbe)
  reloaders.set(win, () => { if (failed) retry(); else win.webContents.reload() })

  load(home)
  return win
}
