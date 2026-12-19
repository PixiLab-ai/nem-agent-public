// World tap reactions (swarm/src/lib/housing/petPainted.ts), plus quiet House
// poses for idle moments. Only pose changes need timers. CSS moves the art.
import type { Pet } from './usePet'

export const acts = {
  pet:      { ms: 1150, poses: [[0, 'happy']] },
  dance:    { ms: 1400, poses: [[0, 'walk_a'], [350, 'walk_b'], [700, 'walk_a'], [1050, 'happy']] },
  jump:     { ms: 950,  poses: [[0, 'crouch'], [170, 'air'], [740, 'land']] },
  spin:     { ms: 900,  poses: [[0, 'idle']] },
  run:      { ms: 850,  poses: [[0, 'walk_a'], [142, 'walk_b'], [283, 'walk_a'], [425, 'walk_b'], [567, 'walk_a'], [708, 'walk_b']] },
  sit:      { ms: 1500, poses: [[0, 'sit']] },
  surprise: { ms: 950,  poses: [[0, 'surprised']] },
  snack:    { ms: 2300, poses: [[0, 'eat'], [1850, 'happy']] },
  nap:      { ms: 5500, poses: [[0, 'sit'], [350, 'sleep'], [4900, 'sit']] },
} as const

export type PetAct = keyof typeof acts
const choices = {
  tap: ['pet', 'jump', 'spin', 'run', 'sit', 'surprise'],
  speech: ['pet', 'surprise', 'sit', 'spin'],
  idle: ['sit', 'nap', 'snack', 'run'],
} as const
export type Trigger = keyof typeof choices

export function signature(trigger: Trigger, pet: Pet | null): PetAct | undefined {
  if (!pet?.hatchery) return
  if (trigger === 'tap' && (pet.trick === 'jump' || pet.trick === 'spin' || pet.trick === 'dance')) return pet.trick
  if (trigger === 'idle') {
    if (pet.mood === 'hungry') return 'snack'
    if (pet.mood === 'sleepy') return 'nap'
    if (pet.mood === 'bored') return 'run'
  }
}

/** One cooldown across speech and idle. An answer to a tap can't cause a second reaction. */
export function reactionPicker() {
  let last: PetAct | undefined
  let nextAuto = 0
  return (trigger: Trigger, now: number, pet: Pet | null = null): PetAct | undefined => {
    if (trigger !== 'tap' && now < nextAuto) return
    const pool = choices[trigger].filter(name => name !== last)
    const preferred = signature(trigger, pet)
    last = preferred && preferred !== last ? preferred : pool[Math.floor(Math.random() * pool.length)]
    nextAuto = now + 90_000
    return last
  }
}
