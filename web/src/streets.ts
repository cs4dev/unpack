// The flat map of streets and stores. The only file that uses Leaflet; the map page loads it at
// the first "Zoom in".
import { Browser, canvas, circleMarker, divIcon, type LatLngBoundsExpression, latLngBounds, layerGroup, map as createMap, marker, polygon, tileLayer } from 'leaflet'
import 'leaflet/dist/leaflet.css'
import outlines from '../../server/internal/sample/outlines.json'
import { type Anchor, groupPins } from './labels'

// The most important pins come first.
export type Pin = { name: string; lat: number; lon: number; color: string; alone: boolean }

const singapore: LatLngBoundsExpression = [
  [1.15, 103.55],
  [1.5, 104.15],
]
const closest = 18 // sharp on every screen; here all pins stand alone
const reach = 40 // pixels

const ringsOf = (district: string) =>
  ((outlines as unknown as Record<string, [number, number][][]>)[district] ?? []).map((ring) => ring.map(([lon, lat]): [number, number] => [lat / 1e6, lon / 1e6]))

// onMove runs when labels have to move, onPick when a pin is chosen.
export function createStreets(box: HTMLElement, onMove: () => void, onPick: (name: string) => void) {
  const map = createMap(box, {
    attributionControl: false, // the page shows it
    zoomControl: false,
    zoomAnimation: false, // labels could not follow
    minZoom: 11,
    maxZoom: closest,
    maxBounds: singapore,
    renderer: canvas({ padding: 0.5, tolerance: 8 }),
  })
  map.setView([1.35, 103.82], 11)
  // Screens with double density get tiles made for them, with readable names.
  tileLayer(`https://www.onemap.gov.sg/maps/tiles/${Browser.retina ? 'Grey_HD' : 'Grey'}/{z}/{x}/{y}.png`, { detectRetina: true, minZoom: 11, maxZoom: 19 }).addTo(map)
  const border = polygon([], { color: '#20202b', weight: 3, fillColor: '#ffffff', fillOpacity: 0.15, interactive: false }).addTo(map)
  const drawn = layerGroup().addTo(map)
  let pins: Pin[] = []

  function draw() {
    drawn.clearLayers()
    const zoom = map.getZoom()
    const spots = pins.map((p) => ({ ...map.project([p.lat, p.lon], zoom), alone: p.alone }))
    const groups = groupPins(spots, zoom >= closest ? 0 : reach)
    for (const group of groups) {
      const members = group.flatMap((i) => pins[i] ?? [])
      const first = members[0]
      if (!first) continue
      if (first.alone) {
        const pin = marker([first.lat, first.lon], { keyboard: false, zIndexOffset: 1000, icon: divIcon({ className: 'store-pin', iconSize: [18, 18] }) })
        pin.on('click', () => onPick(first.name)).addTo(drawn)
        pin.getElement()?.style.setProperty('background', first.color)
        continue
      }
      if (members.length === 1) {
        circleMarker([first.lat, first.lon], { radius: 7, color: '#5b5c6b', weight: 1.5, fillColor: first.color, fillOpacity: 1, bubblingMouseEvents: false })
          .on('click', () => onPick(first.name))
          .addTo(drawn)
        continue
      }
      const size = 24 + Math.min(12, members.length / 2)
      const area = latLngBounds(members.map((p) => [p.lat, p.lon]))
      marker(area.getCenter(), {
        keyboard: false, // the list has every store
        icon: divIcon({ className: 'store-group', html: String(members.length), iconSize: [size, size] }),
      })
        .on('click', () => {
          const next = Math.max(map.getBoundsZoom(area.pad(0.2)), map.getZoom() + 1)
          map.setView(area.getCenter(), Math.min(next, closest))
        })
        .addTo(drawn)
    }
  }

  map.on('zoomend', draw)
  map.on('move zoomend resize', onMove)

  return {
    // Fills the map with a district.
    show(district: string) {
      const rings = ringsOf(district)
      border.setLatLngs(rings)
      if (rings.length) map.fitBounds(latLngBounds(rings.flat()), { padding: [24, 24], animate: false })
    },
    setPins(next: Pin[]) {
      pins = next
      draw()
      onMove()
    },
    goTo(p: { lat: number; lon: number }) {
      map.setView([p.lat, p.lon], Math.max(map.getZoom(), 16))
    },
    zoomBy(steps: number) {
      map.setZoom(map.getZoom() + steps)
    },
    // Where stores are in the box, in CSS pixels.
    anchors: (names: string[]): Anchor[] =>
      pins.filter((p) => names.includes(p.name)).map((p) => ({ name: p.name, ...pixel(map.latLngToContainerPoint([p.lat, p.lon])) })),
    resize: () => map.invalidateSize({ animate: false }),
    dispose() {
      // Shapes first: one removed after its canvas would still try to paint.
      drawn.clearLayers()
      border.remove()
      map.remove()
    },
  }
}

const pixel = ({ x, y }: { x: number; y: number }) => ({ x, y })

export type StreetMap = ReturnType<typeof createStreets>
