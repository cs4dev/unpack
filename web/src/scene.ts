// The 3D drawing. The only file that uses Three.js; the map page loads it when it opens.
import {
  BufferAttribute,
  CanvasTexture,
  Color,
  ExtrudeGeometry,
  Group,
  Mesh,
  MeshBasicMaterial,
  OrthographicCamera,
  PlaneGeometry,
  Raycaster,
  RepeatWrapping,
  Scene,
  Shape,
  SRGBColorSpace,
  Vector2,
  Vector3,
  WebGLRenderer,
} from 'three'
import { Line2 } from 'three/examples/jsm/lines/Line2.js'
import { LineGeometry } from 'three/examples/jsm/lines/LineGeometry.js'
import { LineMaterial } from 'three/examples/jsm/lines/LineMaterial.js'
import outlines from '../../server/internal/sample/outlines.json'
import type { Anchor } from './labels'

// How a district looks: how tall, from 0 to 1, and its colour. Missing data is flat and striped.
export type Bar = { name: string; height: number; color: string; missing: boolean }
export type View = { bars: Bar[]; selected: string; yaw: number; hover: string | null }

type Point = [number, number]

// One unit is one pixel of the basemap at this zoom. The ground is 6 by 4 tiles.
const zoom = 12
const tile = 256
const [firstX, firstY, across, down] = [3226, 2031, 6, 4]
const [width, height] = [across * tile, down * tile]
// The basemap has an inset with far-away islands here. It would look like part of the sea nearby.
const inset = [1080, 561, 295, 200] as const
const sea = '#dfe0e3'

const sinTilt = 0.76 // the camera looks down at about 50 degrees
const cosTilt = Math.sqrt(1 - sinTilt ** 2)

// Longitude and latitude in millionths of a degree to ground units, with the middle at 0, 0.
function toGround([lon, lat]: Point): Point {
  const world = tile * 2 ** zoom
  const y = (1 - Math.asinh(Math.tan((lat / 1e6) * (Math.PI / 180))) / Math.PI) / 2
  return [(lon / 360e6 + 0.5) * world - firstX * tile - width / 2, y * world - firstY * tile - height / 2]
}

const areas = Object.entries(outlines as unknown as Record<string, Point[][]>).map(([name, rings]) => ({ name, rings: rings.map((r) => r.map(toGround)) }))

function inside([x, y]: Point, ring: Point[]) {
  let is = false
  ring.forEach(([ax, ay], i) => {
    const [bx, by] = ring.at(i - 1) as Point
    if (ay > y !== by > y && x < ((bx - ax) * (y - ay)) / (by - ay) + ax) is = !is
  })
  return is
}

// The point farthest from the border, so a label points at the body of a district.
function middle(ring: Point[]): Point {
  const xs = ring.map((p) => p[0])
  const ys = ring.map((p) => p[1])
  const [left, top] = [Math.min(...xs), Math.min(...ys)]
  const [w, h] = [Math.max(...xs) - left, Math.max(...ys) - top]
  let best: Point = [left + w / 2, top + h / 2]
  let most = -1
  for (let i = 1; i < 24; i++)
    for (let j = 1; j < 24; j++) {
      const p: Point = [left + (w * i) / 24, top + (h * j) / 24]
      const room = Math.min(...ring.map((q) => Math.hypot(p[0] - q[0], p[1] - q[1])))
      if (room > most && inside(p, ring)) [best, most] = [p, room]
    }
  return best
}

function stripes() {
  const c = document.createElement('canvas')
  c.width = c.height = 32
  const g = c.getContext('2d')
  if (g) {
    g.fillStyle = '#fff'
    g.fillRect(0, 0, 32, 32)
    g.strokeStyle = '#a9a4b0'
    g.lineWidth = 7
    for (const x of [-32, 0, 32]) {
      g.beginPath()
      g.moveTo(x - 4, 36)
      g.lineTo(x + 36, -4)
      g.stroke()
    }
  }
  const t = new CanvasTexture(c)
  t.wrapS = t.wrapT = RepeatWrapping
  t.repeat.set(1 / 9, 1 / 9)
  t.colorSpace = SRGBColorSpace
  return t
}

// Throws when the browser cannot draw in 3D. onLost runs when it stops being able to.
export function createScene(canvas: HTMLCanvasElement, onLost: () => void) {
  const renderer = new WebGLRenderer({ canvas, antialias: true })
  const scene = new Scene()
  const background = new Color('#e9ebef')
  scene.background = background
  const camera = new OrthographicCamera()
  camera.near = 1
  camera.far = 6000
  camera.position.set(0, 3000 * sinTilt, 3000 * cosTilt)
  camera.lookAt(0, 0, 0)
  const map = new Group()
  scene.add(map)
  const trash: { dispose(): void }[] = []
  const keep = <T extends { dispose(): void }>(x: T) => {
    trash.push(x)
    return x
  }

  // The basemap is faint and lies under everything. Tiles that fail leave plain ground.
  const paper = document.createElement('canvas')
  paper.width = width
  paper.height = height
  const ground = keep(new CanvasTexture(paper))
  ground.colorSpace = SRGBColorSpace
  ground.anisotropy = 8
  const g = paper.getContext('2d')
  if (g) {
    g.fillStyle = '#e9ebef'
    g.fillRect(0, 0, width, height)
  }
  const floor = new Mesh(keep(new PlaneGeometry(width, height).rotateX(-Math.PI / 2)), keep(new MeshBasicMaterial({ map: ground, depthWrite: false })))
  floor.renderOrder = -1 // painted first, so a flat district is never hidden by it
  map.add(floor)

  const pattern = keep(stripes())
  const thin = keep(new LineMaterial({ color: '#ffffff', linewidth: 1 }))
  const thick = keep(new LineMaterial({ color: '#20202b', linewidth: 3 }))
  const districts = areas.map(({ name, rings }) => {
    const shapes = rings.map((r) => new Shape(r.map(([x, y]) => new Vector2(x, -y))))
    const solid = keep(new ExtrudeGeometry(shapes, { depth: 1, bevelEnabled: false }).rotateX(-Math.PI / 2))
    // Walls are darker than roofs, by the way they face.
    const normals = solid.getAttribute('normal')
    const shades = new Float32Array(normals.count * 3)
    for (let i = 0; i < normals.count; i++) shades.fill(Math.abs(normals.getY(i)) > 0.5 ? 1 : (0.77 + 0.06 * normals.getX(i)) ** 2.2, i * 3, i * 3 + 3)
    solid.setAttribute('color', new BufferAttribute(shades, 3))
    const material = keep(new MeshBasicMaterial({ vertexColors: true, polygonOffset: true, polygonOffsetFactor: 1, polygonOffsetUnits: 1 }))
    const block = new Group()
    const body = new Mesh(solid, material)
    body.name = name
    const edges = rings.map((r) => new Line2(keep(new LineGeometry().setPositions([...r, r[0] as Point].flatMap(([x, y]) => [x, 1, y]))), thin))
    block.add(body, ...edges)
    map.add(block)
    return { name, block, body, material, edges, points: rings.flat(), middle: middle(rings[0] as Point[]) }
  })

  let view: View | null = null
  let gone = false

  function draw(next: View): Anchor[] {
    view = next
    const size = renderer.getSize(new Vector2())
    if (!size.x || !size.y) return []
    map.rotation.y = -next.yaw
    const [c, s] = [Math.cos(next.yaw), Math.sin(next.yaw)]
    // What must fit on the screen, seen from the camera.
    const seen = districts.flatMap((d) => d.points.map(([x, y]): Point => [x * c - y * s, -(x * s + y * c) * sinTilt]))
    const xs = seen.map((p) => p[0])
    const ys = seen.map((p) => p[1])
    const [left, right, low, high] = [Math.min(...xs), Math.max(...xs), Math.min(...ys), Math.max(...ys)]
    const scale = Math.min((size.x * 0.91) / (right - left), (size.y * 0.79) / (high - low))
    const [x, y] = [(left + right) / 2, (low + high) / 2]
    Object.assign(camera, { left: x - size.x / 2 / scale, right: x + size.x / 2 / scale, top: y + (size.y * 0.56) / scale, bottom: y - (size.y * 0.44) / scale })
    camera.updateProjectionMatrix()

    const tallest = Math.min(size.x * 0.066, size.y * 0.12) / scale / cosTilt
    for (const d of districts) {
      const bar = next.bars.find((b) => b.name === d.name)
      d.block.visible = true
      d.block.scale.y = Math.max(0.01, (bar?.height ?? 0) * tallest)
      d.material.color.set(bar?.color ?? '#f0eef3')
      if (d.name === next.hover) d.material.color.multiplyScalar(0.85)
      const striped = bar?.missing ? pattern : null
      if (d.material.map !== striped) {
        d.material.map = striped
        d.material.needsUpdate = true
      }
      const on = d.name === next.selected
      for (const e of d.edges) {
        e.material = on ? thick : thin
        e.renderOrder = on ? 2 : 1
      }
    }
    renderer.render(scene, camera)
    return districts.map((d) => {
      const p = map.localToWorld(new Vector3(d.middle[0], d.block.scale.y, d.middle[1])).project(camera)
      return { name: d.name, x: ((p.x + 1) / 2) * size.x, y: ((1 - p.y) / 2) * size.y }
    })
  }

  const again = () => !gone && view && draw(view)
  for (let i = 0; i < across * down; i++) {
    const [tx, ty] = [i % across, Math.floor(i / across)]
    const img = new Image()
    img.crossOrigin = 'anonymous'
    img.onload = () => {
      if (gone || !g) return
      g.save()
      g.beginPath()
      g.rect(0, 0, width, height)
      g.rect(...inset)
      g.clip('evenodd')
      g.globalAlpha = 0.39
      g.drawImage(img, tx * tile, ty * tile)
      g.restore()
      g.fillStyle = sea
      g.fillRect(...inset)
      background.set(sea)
      ground.needsUpdate = true
      again()
    }
    img.src = `https://www.onemap.gov.sg/maps/tiles/Grey/${zoom}/${firstX + tx}/${firstY + ty}.png`
  }

  const lost = (e: Event) => {
    e.preventDefault()
    onLost()
  }
  canvas.addEventListener('webglcontextlost', lost)
  const ray = new Raycaster()

  return {
    draw,
    resize(w: number, h: number) {
      renderer.setPixelRatio(Math.min(window.devicePixelRatio, 2))
      renderer.setSize(w, h, false)
    },
    // The district at a point of the canvas, in CSS pixels.
    pick(x: number, y: number): string | null {
      const size = renderer.getSize(new Vector2())
      ray.setFromCamera(new Vector2((x / size.x) * 2 - 1, 1 - (y / size.y) * 2), camera)
      return ray.intersectObjects(districts.map((d) => d.body))[0]?.object.name ?? null
    },
    dispose() {
      gone = true
      canvas.removeEventListener('webglcontextlost', lost)
      for (const x of trash) x.dispose()
      renderer.dispose()
      renderer.forceContextLoss() // browsers allow only a few at a time
    },
  }
}

export type MapScene = ReturnType<typeof createScene>
