// Exercise main-process selection and placement without opening a desktop or a socket.
import { strict as assert } from 'node:assert'
import { EventEmitter } from 'node:events'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { runInNewContext } from 'node:vm'
import { transformSync } from 'esbuild'

const code = transformSync(readFileSync(new URL('../src/main/sky.ts', import.meta.url), 'utf8'), { loader: 'ts', format: 'cjs' }).code

function fixture(response, platform = 'linux', allowInput = false, watch = false, extras = false, packaged = false) {
  const callsOfPicker = []
  const keys = new Map()
  const cursor = { x: 40, y: 30 }
  const calls = [], windows = []
  const screen = new EventEmitter()
  screen.getCursorScreenPoint = () => ({ ...cursor })
  screen.dipToScreenRect = (_, b) => ({ x: b.x * 2, y: b.y * 2, width: b.width * 2, height: b.height * 2 })
  const display = (id, x, scaleFactor) => {
    const bounds = { x, y: 120, width: 1600, height: 900 }
    return { id, bounds, nativeOrigin: { x: x * scaleFactor, y: 120 * scaleFactor }, workArea: bounds, size: bounds, scaleFactor, rotation: 0 }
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
    destroy() { this.closed = true; this.emit('closed') }
    isDestroyed() { return !!this.closed }
    setIgnoreMouseEvents(on) { this.transparent = on }
    showInactive() { this.visible = true }
  }
  const image = (width, height, value = desktopCapturer.colour) => ({
    toBitmap: () => Buffer.from([value, value, value, 255]),
    getSize: () => ({ width, height }), isEmpty: () => false,
    resize: ({ width: w }) => image(w, Math.round(height * w / width)),
    crop: rect => { calls.push(['crop', {...rect}]); return image(rect.width, rect.height, value) },
    toJPEG: () => Buffer.from(width + 'x' + height),
  })
  const desktopCapturer = { colour: 27, async getSources(opts) {
    calls.push(['capture', { ...opts.thumbnailSize }])
    return [{ display_id: '42', thumbnail: image(640, 360) }, { display_id: '90', thumbnail: image(3200, 1800) }]
  } }
  const electron = {
    app: { isPackaged: packaged }, BrowserWindow, screen, desktopCapturer,
    globalShortcut: { register: (k, cb) => { keys.set(k, cb); return true }, unregister: k => keys.delete(k) },
    dialog: { showMessageBox: async (_, opts) => {
      assert.equal(opts.defaultId, 0)
      assert.equal(opts.cancelId, 0)
      if (opts.checkboxLabel === 'sky.extra') {
        assert.equal(opts.checkboxChecked, false)
        return { response, checkboxChecked: extras }
      }
      if (!opts.buttons.includes('sky.request')) return { response }
      assert.deepEqual([...opts.buttons], ['dialog.cancel', 'sky.pointOnly', 'sky.request'])
      callsOfPicker.push(opts.detail)
      if (opts.checkboxLabel) assert.equal(opts.checkboxChecked, false)
      return { response: allowInput === 'cancel' ? 0 : allowInput ? 2 : 1, checkboxChecked: watch && !!opts.checkboxLabel }
    }, showErrorBox: () => assert.fail('Unexpected error') },
  }
  const module = { exports: {} }
  runInNewContext(code, { require: name => { assert.equal(name, 'electron'); return electron }, module, clearTimeout, setTimeout, clearInterval, setInterval,
    process: { platform, env: { DISPLAY: ':test', XDG_SESSION_TYPE: 'x11' } } })
  const daemon = { call: async (method, p) => { calls.push([method, { ...p }]) } }
  const share = new module.exports.SkyShare(daemon, k => k, () => {})
  const open = (call = false, purpose) => share.open({ isVisible: () => true }, 'companion', 'grant', 'Companion', call, purpose)
  const ask = (type, id, ticket = 'grant') => share.handle({ type, id, ticket, x: .25, y: .5, frame: 1 })
  return { share, calls, windows, open, ask, screen, desktopCapturer, cursor, keys, callsOfPicker }
}

test('guide and play never offer or grant control even on supported displays', async () => {
  const { open, share, calls, callsOfPicker, windows } = fixture(1, 'win32', true)
  await open(false, 'point')
  assert.equal(callsOfPicker.length, 0)
  assert.equal(calls[0][0], 'sky.open')
  assert.equal(calls[0][1].display, undefined)
  assert.ok(windows[0].html.includes('sky.pointOnly'))
  share.stop()
})

test('a task requires the exact native prompt and never also enables live samples', async t => {
  const { open, share, calls } = fixture(1, 'win32', true, true)
  t.after(() => share.stop())
  await open(true, 'task')
  assert.equal(calls[0][1].watch, false)
  assert.equal(calls[0][1].task, true)
  const msg = { type: 'start_task', ticket: 'grant', task_id: 'episode', id: 1, goal: 'Find the video' }
  await share.handle({ ...msg, type: 'capture', prepare: true })
  assert.equal(calls.at(-1)[1].ok, false)
  await share.handle(msg)
  assert.equal(calls.at(-1)[1].task_id, 'episode')
  assert.equal(calls.at(-1)[1].approve, true)
  await share.handle(msg)
  assert.equal(calls.at(-1)[1].ok, false)
  await share.handle({ ...msg, type: 'capture', prepare: true, task_id: 'different' })
  assert.equal(calls.some(([type]) => type === 'capture'), false)
})

test('X11 tasks offer the same optional gestures in packaged and local builds', async () => {
  for (const [platform, allow, packaged] of [
    ['linux', false, false], ['linux', true, false], ['linux', false, true], ['linux', true, true],
    ['win32', true, false], ['darwin', true, false], ['win32', true, true], ['darwin', true, true],
  ]) {
    const { share, calls, windows, open } = fixture(1, platform, false, false, allow, packaged)
    try {
      await open(false, 'task')
      const available = platform === 'linux' && allow
      assert.equal(calls[0][1].gestures.drag, available)
      assert.equal(calls[0][1].gestures.right_click, available)
      assert.equal(calls[0][1].gestures.find, available)
      assert.equal(calls[0][1].gestures.type_search, available)
      const msg = { ticket: 'grant', task_id: 'episode', x: .3, y: .4 }
      await share.handle({ ...msg, id: 1, type: 'start_task', goal: 'Move the slider' })
      await share.handle({ ...msg, id: 2, type: 'capture', prepare: true })
      await share.handle({ ...msg, id: 3, type: 'drag', frame: 2, end: { x: .75, y: .4 } })
      if (available) {
        assert.equal(calls.at(-1)[1].approve, true)
        assert.ok(windows[1].html.includes('stroke-dasharray'))
        assert.ok(windows[2].html.includes('sky.drag'))
      } else {
        assert.equal(calls.at(-1)[1].ok, false)
        assert.equal(windows.length, 1)
      }
    } finally { share.stop() }
  }
})

test('search previews the exact locally confirmed literal and never presses Enter', async t => {
  const { share, calls, windows, open } = fixture(1, 'linux', false, false, true, true)
  t.after(() => share.stop())
  await open(false, 'task')
  assert.equal(calls[0][1].gestures.type_search, true)
  const msg = { ticket: 'grant', task_id: 'episode', x: .3, y: .4 }
  await share.handle({ ...msg, id: 1, type: 'start_task', goal: 'Find "Café Été" on this page' })
  await share.handle({ ...msg, id: 2, type: 'capture', prepare: true })
  for (const text of ['Other', '<img>', 'Café Été\n', '']) {
    await share.handle({ ...msg, id: 3, type: 'type_search', frame: 2, text })
    assert.equal(calls.at(-1)[1].ok, false)
  }
  assert.equal(windows.length, 1)
  await share.handle({ ...msg, id: 4, type: 'type_search', frame: 2, text: 'Café Été' })
  assert.ok(windows[2].html.includes('<bdi dir="auto">Café Été</bdi>'))
  assert.equal(calls.at(-1)[1].approve, true)
  assert.equal(calls.at(-1)[1].text, undefined)
})

test('live samples need a call and a separate grant, even with input enabled', async () => {
  for (const [call, watch] of [[false, true], [true, false]]) {
    const { share, calls, open, ask } = fixture(2, 'linux', true, watch)
    await open(call)
    assert.equal(calls[0][1].watch, false)
    await ask('sample', 2147483649)
    assert.equal(calls.some(([type]) => type === 'capture'), false)
    share.stop()
  }
})

test('live vision sends changes, retains the manual crop and releases in-flight images on stop', async () => {
  const { share, calls, windows, open, ask, desktopCapturer } = fixture(2, 'win32', false, true)
  await open(true)
  assert.equal(calls[0][1].watch, true)
  assert.ok(windows[0].html.includes('sky.live'))
  await ask('capture', 1)
  await ask('sample', 2147483649)
  assert.deepEqual(calls.at(-2), ['capture', { width: 1280, height: 720 }])
  assert.equal(Buffer.from(calls.at(-1)[1].jpeg, 'base64').toString(), '1280x720')
  await ask('sample', 2147483650)
  assert.equal(calls.at(-1)[1].ok, true)
  assert.equal(calls.at(-1)[1].jpeg, undefined)
  desktopCapturer.colour += 90
  await ask('sample', 2147483651)
  assert.ok(calls.at(-1)[1].jpeg)
  await share.handle({ type: 'sample', id: 2147483652, ticket: 'grant', force: true })
  assert.ok(calls.at(-1)[1].jpeg)
  await ask('crop', 2)
  assert.equal(Buffer.from(calls.at(-1)[1].jpeg, 'base64').toString(), '640x360')
  const pending = ask('sample', 2147483653)
  share.stop()
  await pending
  assert.equal(calls.at(-1)[0], 'sky.stop')
})

test('cancel never opens a link or requests a thumbnail', async () => {
  const { open, share, calls, windows } = fixture(0)
  await open()
  assert.equal(share.active, false)
  assert.ok(calls.every(([method]) => method === 'sky.stop'))
  assert.equal(windows.length, 0)
})

test('single display offers both modes directly, cancel never grants control', async t => {
  for (const allow of ['cancel', false, true]) {
    const { share, calls, open, screen, callsOfPicker } = fixture(1, 'linux', allow)
    t.after(() => share.stop())
    const display = screen.getAllDisplays()[0]
    screen.getAllDisplays = () => [display]
    await open()
    assert.equal(callsOfPicker.length, 1)
    assert.ok(callsOfPicker[0].includes('1600×900'))
    assert.equal(share.active, allow !== 'cancel')
    assert.equal(calls.some(([type, p]) => type === 'sky.open' && !!p.display), allow === true)
  }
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

test('a read-only path stays on the negative-origin display and verifies both endpoints', async t => {
  const { share, open, calls, windows, ask, desktopCapturer } = fixture(2)
  t.after(() => share.stop())
  await open(false, 'point')
  assert.equal(calls[0][1].gestures.path, true)
  const mark = (id, x) => share.handle({ type: 'mark', ticket: 'grant', frame: id - 1, id, x: 0, y: 1, warm: true, end: { x, y: 0 } })
  await ask('capture', 1)
  await mark(2, 1)
  const path = windows[1]
  assert.equal(path.transparent, true)
  assert.ok(path.html.includes('translate(0 899) rotate('))
  assert.ok(path.html.includes('translate(1599 0) rotate('))
  assert.equal(path.opts.x, -1600)
  assert.equal(path.opts.y, 120)
  assert.equal(path.opts.x + path.opts.width, 0)
  assert.equal(calls.filter(([op]) => op === 'crop').length, 4)
  assert.equal(calls.at(-1)[1].ok, true)
  await ask('capture', 3)
  assert.ok(path.closed)
  desktopCapturer.colour++
  await mark(4, 1)
  assert.equal(calls.at(-1)[1].ok, false)
  await ask('capture', 5)
  await mark(6, -1)
  assert.equal(calls.at(-1)[1].ok, false)
  assert.equal(windows.length, 2)
  assert.ok(!calls.some(([, p]) => p?.approve))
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

for (const platform of ['darwin', 'win32', 'linux']) {
  test(platform + ' previews one action under the share grant without any keypress', async t => {
    const { share, calls, windows, open, ask, keys, cursor } = fixture(2, platform, true)
    t.after(() => share.stop())
    await open()
    const d = calls[0][1].display
    assert.deepEqual({ ...d }, platform === 'darwin'
      ? { x: -1600, y: 120, width: 1600, height: 900, id: 90 }
      : { x: -3200, y: 240, width: 3200, height: 1800 })
    await share.handle({ type: 'capture', id: 1, ticket: 'grant', prepare: true })
    cursor.x += 60 // free to move during vision, before the preview appears
    const pending = ask('click', 2)
    await new Promise(resolve => setImmediate(resolve))
    assert.ok(windows[1].transparent && windows[2].transparent)
    assert.match(windows[2].html, /animation:wait 1000ms/)
    assert.equal(calls.some(c => c[1].approve), false)
    assert.equal(keys.has('F8'), false)
    await pending
    assert.equal(keys.has('F8'), false)
    assert.equal(calls.at(-1)[1].approve, true)
    await ask('click', 3)
    assert.equal(calls.at(-1)[1].ok, false)
    assert.equal(calls.filter(c => c[1].approve).length, 1)
  })
}

for (const cause of ['view only', 'stop', 'movement', 'changed target']) {
  test('never approve after ' + cause, async t => {
    const { share, calls, open, ask, keys, cursor, desktopCapturer } = fixture(2, 'linux', cause !== 'view only')
    t.after(() => share.stop())
    await open()
    await share.handle({ type: 'capture', id: 1, ticket: 'grant', prepare: true })
    const pending = ask('scroll_down', 2)
    await new Promise(resolve => setImmediate(resolve))
    if (cause === 'stop') keys.get('Escape')()
    if (cause === 'movement') cursor.x += 20
    if (cause === 'changed target') desktopCapturer.colour++
    await pending
    assert.equal(keys.has('F8'), false)
    assert.equal(calls.some(c => c[1].approve), false)
    if (cause === 'movement') assert.equal(calls.at(-1)[1].reason, 'moved')
    if (cause === 'changed target') assert.equal(calls.at(-1)[1].reason, 'changed')
  })
}

test('caption prime stays local, only a point uses it and a changed patch refuses the arrow', async t => {
  const { share, calls, open, windows, desktopCapturer } = fixture(2, 'linux', true)
  t.after(() => share.stop())
  await open()
  const send = (type, id, fields = {}) => share.handle({ type, id, ticket: 'grant', x: .25, y: .5, ...fields })
  await send('prime', 1)
  await send('prime', 1)
  assert.deepEqual(calls.map(c => c[0]), ['sky.open', 'capture'])
  await send('capture', 2, { warm: true })
  assert.equal(calls.filter(c => c[0] === 'capture').length, 1)
  assert.ok(calls.at(-1)[1].jpeg)
  desktopCapturer.colour++
  await send('mark', 3, { warm: true, frame: 2 })
  assert.equal(calls.at(-1)[1].ok, false)
  assert.equal(windows.length, 1)
  await send('prime', 1)
  await send('capture', 4, { prepare: true, warm: true })
  assert.equal(calls.filter(c => c[0] === 'capture').length, 4)
})

test('interruption cancels the exact preview, keeps the share without sending input', async t => {
  const { share, calls, open, ask, keys } = fixture(2, 'linux', true)
  t.after(() => share.stop())
  await open()
  await share.handle({ type: 'capture', ticket: 'grant', id: 1, prepare: true })
  const pending = ask('click', 2)
  await new Promise(resolve => setImmediate(resolve))
  await ask('cancel', 99)
  assert.equal(share.previewID, 2)
  await ask('cancel', 2)
  await pending
  assert.equal(keys.has('F8'), false)
  assert.equal(share.active, true)
  await ask('capture', 3)
  assert.equal(calls.at(-1)[1].id, 3)
  assert.equal(calls.some(c => c[1].approve), false)
})

test('withdrawal during the final check cancels the input', async t => {
  const { share, calls, open, ask, keys, desktopCapturer } = fixture(2, 'darwin', true)
  t.after(() => share.stop())
  await open()
  await share.handle({ type: 'capture', ticket: 'grant', id: 1, prepare: true })
  const getSources = desktopCapturer.getSources
  let checked = false
  desktopCapturer.getSources = async opts => {
    checked = true
    assert.equal(keys.has('F8'), false)
    await ask('cancel', 2)
    return getSources(opts)
  }
  await ask('click', 2)
  assert.equal(checked, true)
  assert.equal(share.active, true)
  assert.equal(calls.some(c => c[1].approve), false)
})

test('a live marker visits the point once and returns the pet when the next frame is requested', async t => {
  const { share, calls, open, ask } = fixture(2)
  t.after(() => share.stop())
  const visits = []
  share.guide = (display, x, y) => {
    visits.push([display.id, x, y])
    return () => visits.push('home')
  }
  await open()
  await ask('capture', 1)
  await share.handle({ type: 'mark', ticket: 'grant', frame: 1, id: 2, x: .3, y: .4, warm: true })
  assert.equal(calls.at(-1)[1].ok, true)
  assert.deepEqual(visits, [[90, .3, .4]])
  await ask('capture', 3)
  assert.equal(visits[1], 'home')
  share.guide = () => { throw new Error('overlay unavailable') }
  await share.handle({ type: 'mark', ticket: 'grant', frame: 3, id: 4, x: .3, y: .4, warm: true })
  assert.equal(calls.at(-1)[1].ok, true)
  assert.ok(share.active)
})

test('the pet respects reduced motion and its own display, restores home and yields to dragging', () => {
  const source = readFileSync(new URL('../src/main/overlay.ts', import.meta.url), 'utf8')
  const js = transformSync(source, { loader: 'ts', format: 'cjs' }).code
  const area = { x: -1600, y: 120, width: 1600, height: 900 }
  const display = { id: 42, workArea: area, bounds: area }
  const motion = { prefersReducedMotion: true, shouldRenderRichAnimation: true }
  const electron = { screen: { getDisplayNearestPoint: () => display }, systemPreferences: { getAnimationSettings: () => motion } }
  const module = { exports: {} }
  let now = 0, tick
  runInNewContext(js, {
    module, require: name => { assert.equal(name, 'electron'); return electron }, process: { platform: 'linux' },
    Date: { now: () => now }, setInterval: f => { tick = f; return 1 }, clearInterval: () => { tick = undefined },
  })
  const home = [-300, 480], frames = []
  let position = home
  const pet = Object.assign(Object.create(module.exports.Overlay.prototype), {
    shown: true, o: { onTop: true }, send: (_, frame) => frames.push(frame),
    win: { isDestroyed: () => false, getPosition: () => position, setPosition: (x, y) => { position = [x, y] } },
  })
  assert.equal(pet.guide(display, .25, .5), undefined)
  motion.prefersReducedMotion = false
  assert.equal(pet.guide({ ...display, id: 99 }, .25, .5), undefined)
  assert.equal(tick, undefined)
  const restore = pet.guide(display, .25, .5)
  now += 1000
  tick()
  assert.equal(tick, undefined)
  assert.deepEqual(position, [-1176, 304])
  assert.equal(Math.abs(frames.at(-1).angle), Math.PI)
  restore()
  assert.deepEqual(position, home)
  assert.equal(frames.at(-1).angle, undefined)
  const old = pet.guide(display, .8, .2)
  now += 1000
  tick()
  pet.endGuide(false)
  const atDrag = position
  old()
  assert.deepEqual(position, atDrag)
  assert.notDeepEqual(position, home)
})
