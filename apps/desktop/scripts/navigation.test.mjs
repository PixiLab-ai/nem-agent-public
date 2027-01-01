import { strict as assert } from 'node:assert'
import { EventEmitter } from 'node:events'
import { test } from 'node:test'
import { fileURLToPath } from 'node:url'
import { runInNewContext } from 'node:vm'
import { buildSync } from 'esbuild'

// Use the main window's actual listeners without opening an app or a browser.
const code = buildSync({
  entryPoints: [fileURLToPath(new URL('../src/main/mainWindow.ts', import.meta.url))],
  bundle: true, platform: 'node', format: 'cjs', write: false, external: ['electron'],
}).outputFiles[0].text
const site = 'https://nemini.example'
const chat = site + '/l/fr-FR/me'

function fixture() {
  const opened = [], loaded = [], links = [], sky = []
  const wc = new EventEmitter()
  wc.getURL = () => loaded.at(-1)
  wc.setWindowOpenHandler = fn => { wc.popup = fn }
  class BrowserWindow extends EventEmitter {
    webContents = wc
    async loadURL(url) { loaded.push(url) }
    isDestroyed() { return false }
  }
  const electron = {
    BrowserWindow, screen: { getAllDisplays: () => [] },
    shell: { openExternal: url => opened.push(url) },
    session: { fromPartition: () => ({
      getUserAgent: () => '', setUserAgent() {}, setPermissionRequestHandler() {}, setPermissionCheckHandler() {},
      webRequest: { onBeforeSendHeaders() {} },
    }) },
  }
  const module = { exports: {} }
  runInNewContext(code, {
    module, require: name => { assert.equal(name, 'electron'); return electron },
    process: { argv: [], platform: 'linux' }, URL, clearTimeout, setTimeout,
  })
  module.exports.createMainWindow({
    base: site, locale: 'fr-FR', userAgentTag: 'NeminiDesktop/test', key: () => null,
    onAppLink: link => links.push(link), onSky: (...args) => sky.push(args),
  })
  const navigate = (url, event = 'will-navigate', isMainFrame = true) => {
    let blocked = false
    wc.emit(event, { url, isMainFrame, preventDefault() { blocked = true } })
    return blocked
  }
  return { wc, opened, loaded, links, sky, navigate }
}

test('tray changelog and public links open once in the browser without unloading chat', () => {
  const { navigate, opened, loaded } = fixture()
  const pages = ['/changelog/v0.3.8.3', '/l/en-US/changelog', '/l/ja-JP/terms', '/features?via=chat#top',
    '/privacy', '/@example', '/', '/pricing', '/media', '/me-too'].map(path => site + path)
  for (const url of pages) assert.equal(navigate(url), true, url)
  assert.deepEqual(opened, pages)
  assert.deepEqual(loaded, [chat])
})

test('localized chat routes and key rechecks stay inside, redirects respect the main frame', () => {
  const { navigate, opened, wc } = fixture()
  for (const path of ['/me', '/me/', '/me/settings/app', '/l/en-US/me/computer?path=/docs', '/l/de-DE/me#chat', '/login?return_to=/me', '/l/fr-FR/login']) {
    for (const event of ['will-navigate', 'will-redirect']) assert.equal(navigate(site + path, event), false, path)
  }
  const url = site + '/l/es-ES/changelog/v0.3.8.3'
  assert.equal(navigate(url, 'will-redirect', false), false)
  assert.equal(navigate(url, 'will-redirect'), true)
  assert.equal(navigate('https://outside.example/help'), true)
  assert.equal(wc.popup({ url: site + '/me/settings/app' }).action, 'deny')
  assert.deepEqual(opened, [url, 'https://outside.example/help', site + '/me/settings/app'])
})

test('same-document routing returns to the previous app view, with a fallback after replaceState', () => {
  const { wc, opened, loaded } = fixture()
  let back = 0
  const settings = chat + '/settings/app'
  wc.navigationHistory = { getActiveIndex: () => 1, getEntryAtIndex: () => ({ url: settings }), goBack: () => back++ }
  wc.emit('did-navigate-in-page', {}, settings, true)
  wc.emit('did-navigate-in-page', {}, site + '/privacy', false)
  assert.deepEqual(opened, [])
  wc.emit('did-navigate-in-page', {}, site + '/changelog', true)
  assert.equal(back, 1)
  assert.deepEqual(loaded, [chat])
  wc.navigationHistory.getActiveIndex = () => 0
  wc.emit('did-navigate-in-page', {}, site + '/features', true)
  assert.deepEqual(opened, [site + '/changelog', site + '/features'])
  assert.deepEqual(loaded, [chat, settings])
})

test('settings and NemSky still use native handlers', () => {
  const { navigate, links, sky, opened } = fixture()
  const id = '11111111-2222-3333-4444-555555555555'
  assert.equal(navigate('nemini-app://settings'), true)
  assert.equal(navigate('nemini-app://sky/' + id + '/' + id + '/call/point'), true)
  assert.deepEqual(links, ['settings'])
  assert.deepEqual(sky, [[id, id, true, 'point']])
  assert.deepEqual(opened, [])
})
