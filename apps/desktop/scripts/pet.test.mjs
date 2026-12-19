import { strict as assert } from 'node:assert'
import { readFileSync } from 'node:fs'
import { test } from 'node:test'
import { acts, reactionPicker } from '../../../packages/pet/src/petReactions.ts'
import { PET_SPRITES } from '../../../packages/pet/src/petSprites.ts'

test('speech and idle share a cooldown and a tap still gets one response', () => {
  const pick = reactionPicker()
  const first = pick('speech', 0)
  assert.ok(first)
  for (let ms = 100; ms < 90_000; ms += 1000) {
    assert.equal(pick('speech', ms), undefined)
    assert.equal(pick('idle', ms), undefined)
  }
  const second = pick('idle', 90_000)
  assert.ok(second && second !== first)
  const tap = pick('tap', 91_000)
  assert.ok(tap && tap !== second)
  assert.equal(pick('speech', 91_100), undefined)
  assert.ok(pick('speech', 181_000))
})

test('every desktop species has the local poses for every reaction', () => {
  const poses = new Set(['idle', 'idle_blink', 'happy'])
  for (const act of Object.values(acts)) {
    assert.equal(act.poses[0][0], 0)
    let prev = -1
    for (const [ms, pose] of act.poses) {
      assert.ok(ms > prev && ms < act.ms)
      prev = ms
      poses.add(pose)
    }
  }
  for (const species of Object.keys(PET_SPRITES)) {
    for (const pose of poses) {
      const file = new URL(`../src/overlay/public/pet-painted/${species}/${pose}.webp`, import.meta.url)
      assert.equal(readFileSync(file).toString('ascii', 8, 12), 'WEBP', file.pathname)
    }
  }
})

import { art, hatFor, hatStyle, pixelHats } from '../../../packages/pet/src/hatcheryArt.ts'

test('linked pets bring their tricks and mood, respecting the cooldown', () => {
  const pick = reactionPicker()
  const pet = { hatchery: 'a', trick: 'dance', mood: 'sleepy' }
  assert.equal(pick('tap', 0, pet), 'dance')
  assert.equal(pick('idle', 50, pet), undefined)
  assert.equal(pick('idle', 90000, pet), 'nap')
  assert.equal(pick('idle', 180000, { ...pet, mood: 'hungry' }), 'snack')
  assert.equal(pick('idle', 270000, { ...pet, mood: 'bored' }), 'run')
})

test('both skins have hats for every stage and a head position for every species', () => {
  assert.equal(hatFor('baby'), 'shell')
  assert.equal(hatFor('young', 'playful'), 'propeller')
  assert.equal(hatFor('young', 'foodie'), 'toque')
  assert.equal(hatFor('grown', 'playful/explorer'), 'explorer')
  assert.equal(hatFor('grown', 'foodie/dreamer'), 'crown')
  for (const hat of Object.keys(pixelHats)) {
    const file = new URL('../src/overlay/public/pet-painted/hats/' + hat + '.webp', import.meta.url)
    assert.equal(readFileSync(file).toString('ascii', 8, 12), 'WEBP')
  }
  for (const id of Object.keys(PET_SPRITES)) {
    assert.ok(art[id]?.length === 8)
    for (const painted of [true, false]) for (const portrait of [true, false]) {
      for (const n of Object.values(hatStyle(id, painted, portrait))) assert.ok(parseFloat(n) >= 0 && parseFloat(n) < 100)
    }
  }
})
