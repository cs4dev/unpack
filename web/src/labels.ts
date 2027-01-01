// Where a label points to, in CSS pixels.
export type Anchor = { name: string; x: number; y: number }

export type Label = { name: string; text: string; x: number; y: number; width: number; anchor: Anchor }

export const labelHeight = 26

export type Box = { x: number; y: number; width: number; height: number }

// Places labels near their districts, most important first, without overlaps. The first one is
// the selected one and always gets a place. Corners and boxes with other things in them stay free.
export function placeLabels(wanted: { name: string; text: string; width: number }[], anchors: Anchor[], w: number, h: number, busy: Box[] = []): Label[] {
  const out: Label[] = []
  for (const { name, text, width } of wanted) {
    const anchor = anchors.find((a) => a.name === name)
    if (!anchor || out.length >= (w < 550 ? 2 : 4)) continue
    const first = out.length === 0
    if (!first && (anchor.x < 0 || anchor.x > w || anchor.y < 0 || anchor.y > h)) continue
    const x = Math.max(6, Math.min(w - width - 6, anchor.x - width / 2))
    const tries = anchor.y > h * 0.63 ? [23, -49, -80, 55] : [-49, 23, -80, 55]
    const y = tries
      .map((d) => anchor.y + d)
      .find(
        (y) =>
          y > 5 &&
          y < h - 46 &&
          !(y < 48 && x < 125) && // "Sample data"
          !(y < 60 && x + width > w - 74) && // full screen
          !busy.some((b) => x < b.x + b.width && x + width > b.x && y < b.y + b.height && y + labelHeight > b.y) &&
          !out.some((l) => x < l.x + l.width + 5 && x + width + 5 > l.x && Math.abs(y - l.y) < labelHeight + 5),
      )
    if (y === undefined && !first) continue
    out.push({ name, text, x, y: y ?? 60, width, anchor })
  }
  return out
}

// Groups pins that are closer than reach to a more important one. They come in order of importance,
// and the result holds their indexes in the same order. A pin that stays alone is in no group.
export function groupPins(pins: { x: number; y: number; alone: boolean }[], reach: number): number[][] {
  const groups: number[][] = []
  const taken = new Set<number>()
  pins.forEach((p, i) => {
    if (taken.has(i)) return
    const group = [i]
    if (!p.alone)
      for (let j = i + 1; j < pins.length; j++) {
        const q = pins[j]
        if (q && !q.alone && !taken.has(j) && Math.hypot(p.x - q.x, p.y - q.y) < reach) {
          taken.add(j)
          group.push(j)
        }
      }
    groups.push(group)
  })
  return groups
}
