// Exercise main-process selection and placement without opening a desktop or a socket.
import { strict as assert } from 'node:assert'
import { EventEmitter } from 'node:events'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { runInNewContext } from 'node:vm'
import { transformSync } from 'esbuild'

const code = transformSync(readFileSync(new URL('../src/main/sky.ts', import.meta.url), 'utf8'), { loader: 'ts', format: 'cjs' }).code

function fixture(response) {
  const calls = [], windows = []
  const screen = new EventEmitter()
  const display = (id, x, scaleFactor) => {
    const bounds = { x, y: 120, width: 1600, height: 900 }
    return { id, bounds, workArea: bounds, size: bounds, scaleFactor, rotation: 0 }
  }
  screen.getAllDisplays = () => [display(42, 0, 1), display(90, -1600, 2)]
  class BrowserWindow extends EventEmitter {
    constructor(opts) {
      super()
      this.opts = opts
      this.webContents = Object.assign(new EventEmitter(), { setWindowOpenHandler() {} })
      windows.push(this)
    }
    loadURL(url) { this.html = decodeURIComponent(url) }
    destroy() { this.emit('closed') }
    setIgnoreMouseEvents(on) { this.transparent = on }
    showInactive() { this.visible = true }
  }
  const image = (width, height) => ({
    getSize: () => ({ width, height }), isEmpty: () => false,
    resize: ({ width: w }) => image(w, Math.round(height * w / width)),
    crop: rect => { calls.push(['crop', {...rect}]); return image(rect.width, rect.height) },
    toJPEG: () => Buffer.from(width + 'x' + height),
  })
  const desktopCapturer = { async getSources(opts) {
    calls.push(['capture', { ...opts.thumbnailSize }])
    return [{ display_id: '42', thumbnail: image(640, 360) }, { display_id: '90', thumbnail: image(3200, 1800) }]
  } }
  const electron = {
    BrowserWindow, screen, desktopCapturer,
    globalShortcut: { register: () => true, unregister() {} },
    dialog: { showMessageBox: async () => ({ response }), showErrorBox: () => assert.fail('Unexpected error') },
  }
  const module = { exports: {} }
  runInNewContext(code, { require: name => { assert.equal(name, 'electron'); return electron }, module, clearTimeout, setTimeout })
  const daemon = { call: async (method, p) => { calls.push([method, { ...p }]) } }
  const share = new module.exports.SkyShare(daemon, k => k, () => {})
  const open = () => share.open({ isVisible: () => true }, 'companion', 'grant', 'Companion')
  const ask = (type, id, ticket = 'grant') => share.handle({ type, id, ticket, x: .25, y: .5, frame: 1 })
  return { share, calls, windows, open, ask, screen, desktopCapturer }
}

test('cancel never opens a link or requests a thumbnail', async () => {
  const { open, share, calls, windows } = fixture(0)
  await open()
  assert.equal(share.active, false)
  assert.ok(calls.every(([method]) => method === 'sky.stop'))
  assert.equal(windows.length, 0)
})

test('selected display, cached crop and click-through pointer with mixed DPI and a negative origin', async t => {
  const { open, share, calls, windows, ask, screen } = fixture(2)
  t.after(() => share.stop())
  await open()
  await ask('capture', 1, 'another grant')
  assert.deepEqual(calls.map(c => c[0]), ['sky.open'])
  assert.ok(windows[0].visible)
  await ask('capture', 1)
  assert.deepEqual(calls[1], ['capture', { width: 3200, height: 1800 }])
  assert.equal(Buffer.from(calls[2][1].jpeg, 'base64').toString(), '1440x810')
  await ask('crop', 2)
  assert.deepEqual(calls[3], ['crop', { x: 800, y: 900, width: 640, height: 360 }])
  await ask('mark', 3)
  assert.ok(windows[1].transparent)
  assert.equal(windows[1].opts.x + 42, -1200)
  assert.equal(windows[1].opts.y + 42, 570)
  assert.equal(calls.at(-1)[1].ok, true)
  screen.emit('display-metrics-changed')
  assert.equal(share.active, false)
  assert.equal(calls.at(-1)[0], 'sky.stop')
})

test('the arrow flips at the bottom right and never spills onto another display', async t => {
  const { open, share, windows, ask } = fixture(2)
  t.after(() => share.stop())
  await open()
  await ask('capture', 1)
  await share.handle({ type: 'mark', id: 2, ticket: 'grant', frame: 1, x: 1, y: 1 })
  const marker = windows[1]
  assert.equal(marker.opts.x + marker.opts.width, 0)
  assert.equal(marker.opts.y + marker.opts.height, 1020)
  assert.ok(marker.html.includes('translate(83 83) scale(-1 -1)'))
})

test('Stop while the OS picker is pending drops the late image', async () => {
  const { open, share, calls, windows, ask, desktopCapturer } = fixture(2)
  await open()
  let release
  desktopCapturer.getSources = () => new Promise(resolve => { release = resolve })
  const capture = ask('capture', 1)
  windows[0].webContents.emit('will-navigate', { url: 'nemini-app://stop/', preventDefault() {} })
  release([])
  await capture
  assert.equal(share.active, false)
  assert.deepEqual(calls.map(c => c[0]), ['sky.open', 'sky.stop'])
})
