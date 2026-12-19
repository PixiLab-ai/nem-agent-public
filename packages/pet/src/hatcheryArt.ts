// From the Pets painted manifest, hats and shiny palettes. Pixel anchors follow the desktop sprites.
// Width, height, painted x/y, pixel x/y (32-cell grid), hue rotation, saturation boost.
export const art: Record<string, number[]> = {
  axolotl: [612, 469, 297, 74, 15.5, 3, 120, 0],
  bee: [528, 436, 264, 76, 16, 6, 180, 0],
  blob: [668, 512, 335, 100, 16, 6, 120, 0],
  cactus: [508, 464, 250, 100, 15, 4, 170, 0],
  capybara: [440, 447, 235, 100, 16, 3, 320, 0.05],
  capyfrog: [550, 474, 240, 100, 16, 6, 140, 0],
  cat: [524, 460, 242, 83, 14, 2, 150, 0.42],
  dragon: [508, 437, 205, 92, 12, 3, 190, 0],
  dragonbee: [458, 435, 215, 85, 16, 6, 180, 0],
  duck: [446, 467, 223, 56, 16, 4, 160, 0],
  duckwhale: [430, 477, 208, 102, 14, 8, 150, 0],
  fox: [600, 433, 222, 80, 13, 2, 200, 0],
  foxowl: [562, 478, 264, 106, 16, 3, 200, 0],
  frog: [638, 492, 319, 102, 16, 6, 140, 0],
  ghost: [568, 443, 284, 31, 16, 2, 140, 0.12],
  hedgehog: [474, 456, 237, 48, 16, 5, 190, 0],
  jellyboo: [594, 475, 297, 63, 16, 2, 140, 0.12],
  jellyfish: [504, 437, 252, 25, 16, 2, 140, 0],
  moth: [630, 454, 316, 135, 15, 4, 200, 0],
  mothcat: [540, 434, 270, 83, 15, 2, 150, 0.42],
  mushroom: [456, 437, 228, 26, 16, 2, 210, 0],
  octopus: [568, 441, 285, 29, 16, 3, 140, 0],
  owl: [562, 470, 280, 75, 16, 3, 180, 0],
  penguin: [484, 428, 242, 16, 16, 2, 60, 0.08],
  rabbit: [378, 435, 188, 124, 15, 6, 300, 0.22],
  robosnail: [600, 447, 185, 150, 8, 1, 175, 0.42],
  robot: [468, 451, 232, 100, 16, 3, 175, 0.42],
  sheep: [548, 452, 274, 40, 16, 4, 300, 0.3],
  snail: [570, 442, 185, 132, 8, 1, 200, 0],
  turtle: [628, 492, 314, 80, 18, 4, 150, 0],
  whale: [664, 500, 295, 158, 14, 8, 150, 0],
  woolshroom: [474, 443, 236, 31, 16, 2, 210, 0.12],
}

export const pixelHats = {
  "shell": [
    "..............",
    ".....kkkk.....",
    "...kkWWWWkk...",
    "..kWWWWWWVVk..",
    ".kWWvWWWWWVVk.",
    ".kWWWWWWvWWVk.",
    "kWWWWWWWWWWVVk",
    "kWWkWWkWWkWWVk",
    ".kk.kk.kk.kkk."
  ],
  "toque": [
    "..kkkkkkkkkk..",
    ".kWWWWWWWWWWk.",
    "kWWWWWWWWWWWvk",
    "kWWWWWWWWWWVvk",
    ".kWVVWVVWVVVk.",
    "..kWWWWWWWWk..",
    "..kWVVVVVVWk..",
    "..kVvvvvvvVk..",
    "...kkkkkkkk..."
  ],
  "propeller": [
    "...kkkk.kkkk..",
    "..kBBBBkbbbbk.",
    "...kkkkykkkk..",
    ".....kkyk.....",
    "...kkRRYRkk...",
    "..kRRRRYRRRk..",
    ".kRRRRYYRRRrk.",
    ".kRRRRYYRRRrk.",
    ".kBBBBBBBBBBBk"
  ],
  "crown": [
    "..............",
    "..k...k...k...",
    ".kPk.kpk.kPk..",
    "kPQPkpQpkPQPk.",
    ".kPkgkpkgkPk..",
    ".kkkGkkkGkkkk.",
    "kgGGgGGgGGgGGk",
    "kGgGGgGGgGGgGk",
    ".kkkkkkkkkkkk."
  ],
  "explorer": [
    "...........k..",
    ".....kkkk.kDk.",
    "....kTTTTkDk..",
    "...kTTTTTTDk..",
    "..kTTTTTTTtk..",
    "kkkFFFFFFFFkkk",
    "TTTTTTTTTTTTTT",
    "kttttttttttttk",
    ".kkkkkkkkkkkk."
  ]
}
export const hatColors: Record<string, string> = {
  "k": "#3d2a22",
  "W": "#fffaf2",
  "V": "#ecdcc8",
  "v": "#d6c3a8",
  "R": "#e5484d",
  "r": "#b9363d",
  "Y": "#ffd34d",
  "y": "#e0a92e",
  "B": "#5a8cf2",
  "b": "#3c64c2",
  "P": "#f27ca4",
  "p": "#ffb3cb",
  "G": "#78c46a",
  "g": "#4f9e55",
  "Q": "#fff3c4",
  "T": "#b0784a",
  "t": "#8a5a36",
  "D": "#64401f",
  "F": "#e5484d"
}

// The stage and last branch decide which accessory the pet earned.
export function hatFor(stage?: string, branch?: string): keyof typeof pixelHats | undefined {
  const end = branch?.split('/').pop()
  if (stage === 'grown') return end === 'explorer' ? 'explorer' : 'crown'
  if (stage === 'young') return end === 'playful' ? 'propeller' : 'toque'
  if (stage === 'baby') return 'shell'
}

export function hatStyle(species: string, painted: boolean, portrait: boolean) {
  const [w, h, x, y, px, py] = art[species]
  // Painted pictures sit on the baseline, portraits are centred in the card.
  const side = Math.max(w, h)
  const left = painted ? .5 + (x - w / 2) / side : px / 32
  const top = painted ? ((side - h) * (portrait ? .5 : 1) + y) / side : py / 32
  return { left: left * 100 + '%', top: top * 100 + '%' }
}
