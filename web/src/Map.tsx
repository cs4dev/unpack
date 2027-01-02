import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query'
import { type CSSProperties, type PointerEvent, type ReactNode, useEffect, useLayoutEffect, useMemo, useReducer, useRef, useState } from 'react'
import { useLocation, useSearchParams } from 'react-router'
import { Limit, Unavailable, useAsk, Working } from './Ask'
import { type DistrictWeek, get, type MapDay, type MapStores, type MapWeek, type Place, type Store } from './api'
import { useFullScreen } from './fullScreen'
import { Layout } from './Layout'
import { type Anchor, type Box, type Label, labelHeight, placeLabels } from './labels'
import type { Bar, MapScene } from './scene'
import type { Pin, StreetMap } from './streets'
import { button, cell, Loaded } from './ui'

type Service = 'food' | 'groceries'
type Show = 'week' | 'day'

// What the map, the side panel and the table show about a district.
type Shown = { name: string; missing: boolean; dataUntil?: string; orders: number; week: DistrictWeek }

const ghost = 'min-h-11 min-w-20 cursor-pointer rounded-lg border border-line bg-white px-4 font-semibold hover:border-muted'
const fieldLabel = 'mb-1.5 block text-[13px] font-semibold text-muted'
const noun = { food: 'food', groceries: 'grocery' }
const step = 650 // milliseconds for each hour of the replay

const count = (n: number) => n.toLocaleString('en-SG')
const signed = (n: number) => (n > 0 ? '+' : n < 0 ? '−' : '') + count(Math.abs(n))
const clock = (hour: number) => `${String(hour).padStart(2, '0')}:00`
const inSingapore = (options: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat('en-GB', { timeZone: 'Asia/Singapore', ...options })
const time = (at: string) => inSingapore({ hour: '2-digit', minute: '2-digit' }).format(new Date(at))
const day = (at: string) => inSingapore({ weekday: 'short', day: 'numeric', month: 'short' }).format(new Date(at)).replace(',', '')

const [grey, pink, teal, pale] = [
  [224, 220, 230],
  [215, 15, 100],
  [22, 122, 132],
  [244, 226, 235],
] as const
const mix = (a: readonly number[], b: readonly number[], t: number) => `rgb(${a.map((x, i) => Math.round(x + ((b[i] ?? 0) - x) * Math.min(1, t))).join(',')})`

const change = (d: DistrictWeek) => (d.before && d.orders !== undefined ? (d.orders - d.before) / d.before : 0)
const moved = (s: Store) => (s.orders !== undefined && s.before !== undefined ? s.orders - s.before : undefined)
const figure = (d: Shown, show: Show) => (d.missing ? (show === 'week' ? 'Incomplete' : 'No data') : show === 'week' ? `${d.week.change ?? count(d.orders)}${d.week.left_out ? `, ${d.week.days} of 7 days` : ''}` : count(d.orders))

export function MapPage() {
  const [params, setParams] = useSearchParams()
  const service: Service = params.get('service') === 'groceries' ? 'groceries' : 'food'
  const show: Show = params.get('show') === 'day' ? 'day' : 'week'
  const [hour, setHour] = useState(19)
  const [playing, setPlaying] = useState(false)
  const zoomed = params.get('zoom') === '1'
  const [store, setStore] = useState<{ name: string; move: boolean } | null>(null) // move: bring it into view
  const [search, setSearch] = useState('')
  const [draft, setDraft] = useState({ to: '', text: '' })
  const [flat, setFlat] = useState(false) // 3D does not work here
  const [tableOpen, setTableOpen] = useState(false)
  const stage = useRef<HTMLDivElement>(null)
  const icon = useRef<HTMLButtonElement>(null)
  const { full, toggle, leave } = useFullScreen(stage, icon)
  const asking = useAsk()

  const week = useQuery({ queryKey: ['map', service], queryFn: () => get<MapWeek>(`/map?service=${service}`), placeholderData: keepPreviousData })
  const sunday = week.data?.week.to
  const hours = useQuery({
    queryKey: ['map', service, sunday],
    queryFn: () => get<MapDay>(`/map?service=${service}&day=${sunday}`),
    enabled: show === 'day' && !!sunday,
    placeholderData: keepPreviousData,
  })
  const districts = week.data?.districts ?? []
  const selected = districts.find((d) => d.name === params.get('district'))?.name ?? 'Tampines'

  const choose = (next: { service?: Service; show?: Show; district?: string; zoom?: '0' | '1' }) => {
    if (next.service || next.show) setPlaying(false)
    setParams({ service, show, district: selected, zoom: zoomed ? '1' : '0', ...next }, { replace: true })
  }

  const go = (p: Place) => {
    setStore(p.kind === 'district' ? null : { name: p.name, move: true })
    // A store is only on the street map, so go in to show it.
    choose({ district: p.district, ...(p.kind !== 'district' && { service: p.kind, zoom: '1' }) })
  }
  const pick = (name: string) => {
    setSearch(name)
    setStore(null)
    choose({ district: name })
  }

  useEffect(() => {
    if (!playing) return
    const timer = setTimeout(() => (hour < 23 ? setHour(hour + 1) : setPlaying(false)), step)
    return () => clearTimeout(timer)
  }, [playing, hour])

  const ofDay = show === 'day' ? sunday : undefined
  const stores = useQuery({
    queryKey: ['map', service, 'stores', selected, ofDay],
    queryFn: () => get<MapStores>(`/map/stores?service=${service}&district=${encodeURIComponent(selected)}${ofDay ? `&day=${ofDay}` : ''}`),
    enabled: !!week.data && (zoomed || (show === 'week' && !!districts.find((d) => d.name === selected)?.moved)),
  })
  const fail = () => {
    setFlat(true)
    setTableOpen(true)
  }

  // "Map" in the navigation also leaves the pages shown while asking.
  const { key } = useLocation()
  const cancel = useRef(asking.cancel)
  useEffect(() => cancel.current(), [key])

  if (asking.isPending || asking.isSuccess) return <Working question={draft.text} steps={asking.steps} onCancel={asking.cancel} />
  if (asking.isError && asking.error.message === 'limit') return <Limit />
  const send = (question: string) => asking.mutate({ path: '/questions', body: { question } })
  if (asking.isError) return <Unavailable question={draft.text} code={asking.error.message} onRetry={() => send(draft.text)} />

  // After a switch the old figures stay in the picture for a moment, but never under the new name.
  const waiting = week.isPlaceholderData || (show === 'day' && (!hours.data || hours.isPlaceholderData))
  const shown: Shown[] = waiting
    ? []
    : districts.map((d) => {
        if (show === 'week') return { name: d.name, missing: d.orders === undefined, dataUntil: d.data_until, orders: d.orders ?? 0, week: d }
        const at = hours.data?.districts.find((x) => x.name === d.name)
        const n = at?.hours[hour]
        return { name: d.name, missing: n == null, dataUntil: at?.data_until, orders: n ?? 0, week: d }
      })
  // One scale for the whole day, so the hours can be compared.
  const most = Math.max(1, ...(show === 'week' ? shown.map((d) => d.orders) : (hours.data?.districts ?? []).flatMap((d) => d.hours.map((n) => n ?? 0))))
  const now = shown.find((d) => d.name === selected)
  // Stays in place while new figures load, so the map keeps its position.
  const streets = zoomed && (
    <Streets
      district={selected}
      title={now ? `${selected}  ${figure(now, show)}` : selected}
      show={show}
      stores={stores.data?.stores}
      chosen={store}
      onChoose={(name) => setStore({ name, move: false })}
      onZoomOut={() => choose({ zoom: '0' })}
      onFail={fail}
    />
  )

  return (
    <Layout title="Map" width="map">
      <h1 className="mb-2 text-[clamp(30px,3vw,40px)] leading-[1.12] font-bold tracking-[-.045em]">See where orders moved</h1>
      <p className="text-muted">{zoomed && !flat ? 'Drag to move the map, and choose a store to see its orders.' : 'Drag to turn the map, and choose a district to ask about it.'}</p>
      <div ref={stage} tabIndex={-1} className={full ? 'fixed inset-0 z-50 flex flex-col overflow-auto overscroll-contain bg-white px-3 py-3 lg:px-5.5 lg:py-4' : ''}>
        <div className={`mb-3.5 flex shrink-0 flex-wrap items-end gap-x-4.5 gap-y-3 ${full ? 'max-lg:-order-2' : 'mt-4.5'}`}>
          <Search text={search} onText={setSearch} onGo={go} />
          <Segment legend="Service" value={service} options={[['food', 'Food'], ['groceries', 'Groceries']]} onChange={(v) => choose({ service: v })} />
          <Segment legend="Show" value={show} options={[['week', 'Last week’s change'], ['day', 'Replay Sunday']]} onChange={(v) => choose({ show: v })} />
        </div>
        <Loaded<unknown> query={show === 'day' && week.data ? hours : week} what="The map">
          {() => (
            <>
              <div className={`overflow-hidden rounded-xl border border-line ${flat ? '' : 'grid lg:grid-cols-[minmax(0,1fr)_320px]'} ${full ? 'shrink-0 lg:min-h-127 lg:flex-1' : ''}`}>
                {!flat && (
                  <Picture
                    shown={shown}
                    most={most}
                    show={show}
                    selected={selected}
                    streets={streets}
                    full={full}
                    icon={icon}
                    onFull={toggle}
                    onZoom={() => choose({ zoom: '1' })}
                    onPick={pick}
                    onFail={fail}
                  />
                )}
                <div className={`p-4 lg:p-5.5 ${flat ? '' : 'border-line max-lg:border-t lg:border-l'}`}>
                  {flat && <p className="mb-4 text-muted">The map can’t be shown in this browser. The same figures are in the table below.</p>}
                  {now && (
                    <Details
                      district={now}
                      service={service}
                      show={show}
                      hour={hour}
                      quiet={playing}
                      stores={stores.data?.stores ?? []}
                      question={draft.to === now.week.question ? draft.text : now.week.question}
                      onEdit={(text) => setDraft({ to: now.week.question, text })}
                      onAsk={async (text) => {
                        setDraft({ to: now.week.question, text })
                        setPlaying(false)
                        await leave()
                        send(text)
                      }}
                    />
                  )}
                </div>
              </div>
              {show === 'day' && (
                <div className={`flex shrink-0 flex-wrap items-center gap-x-4 gap-y-1 ${full ? 'max-lg:-order-1 max-lg:mb-2.5 lg:mt-3.5' : 'mt-3.5'}`}>
                  <button
                    type="button"
                    className={ghost}
                    onClick={() => {
                      if (!playing && hour === 23) setHour(0)
                      setPlaying(!playing)
                    }}
                  >
                    {playing ? 'Pause' : 'Play'}
                  </button>
                  <input
                    type="range"
                    min={0}
                    max={23}
                    value={hour}
                    aria-label="Hour of the day"
                    aria-valuetext={clock(hour)}
                    onChange={(e) => {
                      setPlaying(false)
                      setHour(Number(e.target.value))
                    }}
                    className="min-h-8 flex-1 accent-brand max-lg:order-1 max-lg:basis-full"
                  />
                  <output className="min-w-33 tabular-nums">
                    {sunday && day(sunday)}, {clock(hour)}
                  </output>
                </div>
              )}
              <details open={tableOpen} onToggle={(e) => setTableOpen(e.currentTarget.open)} className="mt-3.5 shrink-0">
                <summary className="min-h-11 cursor-pointer py-2 font-semibold">See these figures as a table</summary>
                <Table shown={shown} show={show} selected={selected} onPick={pick} />
              </details>
              {zoomed && (
                <details className="mt-2 shrink-0">
                  <summary className="min-h-11 cursor-pointer py-2 font-semibold">See the stores in {selected} as a list</summary>
                  <Loaded query={stores} what="The list of stores">
                    {(list) => (
                      <StoreList
                        list={list}
                        service={service}
                        when={show === 'day' && sunday ? `on ${day(sunday)}` : now?.week.counted ? `from ${now.week.counted}` : 'last week'}
                        chosen={store?.name}
                        onChoose={(name) => {
                          setStore({ name, move: true })
                          stage.current?.querySelector('[data-picture]')?.scrollIntoView({ block: 'nearest' })
                        }}
                      />
                    )}
                  </Loaded>
                </details>
              )}
            </>
          )}
        </Loaded>
      </div>
      <p className="mt-4.5 text-[13px] text-muted">This is a replay of sample data, not live orders.</p>
    </Layout>
  )
}

// Lists what matches while typing. Choosing one, or Enter for the first, goes there.
function Search({ text, onText, onGo }: { text: string; onText: (text: string) => void; onGo: (p: Place) => void }) {
  const [open, setOpen] = useState(false)
  const [at, setAt] = useState(-1) // the one marked with the arrow keys
  const client = useQueryClient()
  const wanted = text.trim()
  const matching = {
    queryKey: ['places', wanted],
    queryFn: () => get<{ places: Place[] }>(`/places?q=${encodeURIComponent(wanted)}`),
  }
  const places = useQuery({ ...matching, enabled: wanted !== '', placeholderData: keepPreviousData })
  const found = wanted ? (places.data?.places ?? []) : []
  const listed = open && found.length > 0
  const take = (p: Place) => {
    onText(p.name)
    setOpen(false)
    setAt(-1)
    onGo(p)
  }
  const enter = async () => {
    const marked = listed ? found[at] : undefined
    if (marked) return take(marked)
    if (!wanted) return
    // The list may still be for fewer letters, so wait for the right one. A failure shows above the field.
    const list = (await client.fetchQuery(matching).catch(() => null))?.places ?? []
    const first = list.find((p) => p.name.toLowerCase() === wanted.toLowerCase()) ?? list[0]
    if (first) take(first)
  }
  const mark = (i: number) => {
    setOpen(true)
    setAt(i)
    document.getElementById(`place-${i}`)?.scrollIntoView({ block: 'nearest' })
  }
  return (
    <form
      className="relative basis-full lg:flex-1 lg:basis-0"
      onSubmit={(e) => {
        e.preventDefault()
        void enter()
      }}
    >
      <label htmlFor="place" className={fieldLabel}>
        Find a district or store
        <span role="status" className="ml-2 font-normal text-brand">
          {wanted && places.isSuccess && !places.isPlaceholderData && !found.length && 'Nothing found'}
          {places.isError && 'Search does not work right now'}
        </span>
      </label>
      <input
        id="place"
        type="search"
        role="combobox"
        aria-expanded={listed}
        aria-controls="places"
        aria-autocomplete="list"
        aria-activedescendant={listed && found[at] ? `place-${at}` : undefined}
        autoComplete="off"
        maxLength={100}
        placeholder="Try Yishun or Prata Corner"
        value={text}
        onChange={(e) => {
          onText(e.target.value)
          setOpen(true)
          setAt(-1)
        }}
        onBlur={() => setOpen(false)}
        onKeyDown={(e) => {
          if (!found.length) return
          if (e.key === 'ArrowDown') mark((at + 1) % found.length)
          else if (e.key === 'ArrowUp') mark(at <= 0 ? found.length - 1 : at - 1)
          else if (e.key === 'Escape' && listed) {
            setOpen(false)
            e.stopPropagation() // closes the list, not full screen
          } else return
          e.preventDefault()
        }}
        className="h-11.5 w-full rounded-lg border border-[#bfbac3] bg-white px-3 placeholder:text-muted"
      />
      <ul id="places" role="listbox" aria-label="Districts and stores" hidden={!listed} className="absolute inset-x-0 top-full z-20 mt-1 max-h-72 overflow-auto rounded-lg border border-line bg-white py-1 shadow-lg">
        {found.map((p, i) => (
          <li
            key={p.kind + p.name}
            id={`place-${i}`}
            role="option"
            aria-selected={i === at}
            onMouseDown={(e) => e.preventDefault()} // keeps the field in use until the click
            onClick={() => take(p)}
            className="flex min-h-11 cursor-pointer items-center justify-between gap-3 px-3 hover:bg-brand-soft aria-selected:bg-brand-soft"
          >
            <span>{p.name}</span>
            <span className="text-sm text-muted">{p.kind === 'district' ? 'District' : p.district}</span>
          </li>
        ))}
      </ul>
    </form>
  )
}

function Segment<T extends string>({ legend, value, options, onChange }: { legend: string; value: T; options: [T, string][]; onChange: (v: T) => void }) {
  return (
    <fieldset className="max-lg:basis-full">
      <legend className={fieldLabel}>{legend}</legend>
      <div className="flex overflow-hidden rounded-lg border border-line">
        {options.map(([v, text]) => (
          <button
            key={v}
            type="button"
            aria-pressed={v === value}
            onClick={() => onChange(v)}
            className="min-h-11 flex-auto cursor-pointer px-1.5 text-sm whitespace-nowrap -outline-offset-3 not-aria-pressed:hover:bg-brand-soft not-aria-pressed:hover:text-brand-strong aria-pressed:bg-brand aria-pressed:font-semibold aria-pressed:text-white lg:px-3.5 lg:text-base"
          >
            {text}
          </button>
        ))}
      </div>
    </fieldset>
  )
}

type PictureProps = {
  shown: Shown[]
  most: number
  show: Show
  selected: string
  streets: ReactNode
  full: boolean
  icon: React.RefObject<HTMLButtonElement | null>
  onFull: () => void
  onZoom: () => void
  onPick: (name: string) => void
  onFail: () => void
}

// The 3D drawing with its labels and buttons. Zoomed in, the streets take its place.
function Picture({ shown, most, show, selected, streets, full, icon, onFull, onZoom, onPick, onFail }: PictureProps) {
  const box = useRef<HTMLDivElement>(null)
  const canvas = useRef<HTMLCanvasElement>(null)
  const [scene, setScene] = useState<MapScene | null>(null)
  const [size, setSize] = useState({ w: 0, h: 0 })
  const [yaw, setYaw] = useState(-0.09)
  const [hover, setHover] = useState<string | null>(null)
  const [anchors, setAnchors] = useState<Anchor[]>([])
  const drag = useRef<{ x: number; yaw: number; moved: boolean } | null>(null)

  const fail = useRef(onFail)
  useEffect(() => {
    let made: MapScene | undefined
    let left = false
    import('./scene')
      .then(({ createScene }) => {
        if (left || !canvas.current) return
        made = createScene(canvas.current, () => fail.current())
        setScene(made)
      })
      .catch(() => !left && fail.current())
    return () => {
      left = true
      made?.dispose()
    }
  }, [])
  useEffect(() => {
    if (!box.current) return
    const watch = new ResizeObserver(([e]) => e && setSize({ w: Math.round(e.contentRect.width), h: Math.round(e.contentRect.height) }))
    watch.observe(box.current)
    return () => watch.disconnect()
  }, [])

  const bars: Bar[] = shown.map((d) => {
    const c = change(d.week)
    const color = d.missing ? '#f0eef3' : show === 'day' ? mix(pale, pink, d.orders / most) : mix(grey, c < 0 ? pink : teal, Math.abs(c) * 10)
    return { name: d.name, height: d.missing ? 0 : d.orders / most, color, missing: d.missing }
  })
  const look = JSON.stringify(bars) // redrawn only when something looks different
  useLayoutEffect(() => {
    if (!scene || !size.w || !size.h || look === '[]') return
    scene.resize(size.w, size.h)
    setAnchors(scene.draw({ bars: JSON.parse(look), selected, yaw, hover }))
  }, [scene, size, look, selected, yaw, hover])

  const at = (e: PointerEvent<HTMLCanvasElement>) => {
    const b = e.currentTarget.getBoundingClientRect()
    return scene?.pick(e.clientX - b.left, e.clientY - b.top) ?? null
  }
  const small = size.w < 550
  const rank = (d: Shown) => (d.missing ? 0 : show === 'week' ? Math.abs(change(d.week)) : d.orders)
  const first = (d: Shown) => (d.name === selected ? 3 : d.name === hover ? 2 : d.missing || (show === 'week' && d.week.left_out) ? 1 : 0)
  const wanted = (anchors.length ? [...shown] : [])
    .sort((a, b) => first(b) - first(a) || rank(b) - rank(a))
    .map((d) => {
      const text = `${d.name}  ${figure(d, show)}`
      return { name: d.name, text, width: textWidth(text, small ? 11 : 13) + 18 + (d.name === selected ? (small ? 64 : 76) : 0) }
    })
  const labels = streets ? [] : placeLabels(wanted, anchors, size.w, size.h)

  return (
    <div className="flex min-w-0 flex-col bg-[#e9ebef]">
      <div ref={box} data-picture className={`relative isolate min-h-0 flex-none overflow-hidden lg:flex-1 ${full ? 'h-[clamp(286px,42dvh,520px)] lg:h-auto lg:min-h-105' : 'h-[clamp(274px,70vw,448px)] lg:h-auto lg:min-h-121.5'}`}>
        <canvas
          ref={canvas}
          role="img"
          aria-label={`3D map of ${shown.length} districts. The same figures are in the table below.`}
          style={{ cursor: hover ? 'pointer' : 'grab' }}
          className={`absolute inset-0 size-full touch-pan-y ${streets ? 'invisible' : ''}`}
          onPointerDown={(e) => {
            drag.current = { x: e.clientX, yaw, moved: false }
            e.currentTarget.setPointerCapture(e.pointerId)
          }}
          onPointerMove={(e) => {
            const d = drag.current
            if (!d) return setHover(e.pointerType === 'mouse' ? at(e) : null)
            const dx = e.clientX - d.x
            if (Math.abs(dx) > 4) d.moved = true
            if (d.moved) {
              setHover(null)
              setYaw(d.yaw + dx * 0.008)
            }
          }}
          onPointerUp={(e) => {
            const hit = drag.current && !drag.current.moved ? at(e) : null
            drag.current = null
            if (hit) onPick(hit)
          }}
          onPointerCancel={() => {
            drag.current = null
          }}
          onPointerLeave={() => setHover(null)}
        />
        {!scene && !streets && <p className="absolute inset-0 grid place-items-center text-muted">Loading the map…</p>}
        {labels.map((l) => (
          <Tag key={l.name} label={l} selected={l.name === selected} small={small} onPick={onPick} onZoom={onZoom} />
        ))}
        {streets}
        <span className="pointer-events-none absolute top-2 left-2 rounded bg-white/95 px-2 py-1.5 font-mono text-[10px] font-bold tracking-[.09em] text-brand-strong uppercase lg:top-3.5 lg:left-3.5 lg:text-xs">
          Sample data
        </span>
        <button
          ref={icon}
          type="button"
          onClick={onFull}
          aria-keyshortcuts="F"
          aria-label={full ? 'Exit full screen' : 'Full screen'}
          title={full ? 'Exit full screen (F)' : 'Full screen (F)'}
          className={`absolute top-2 right-2 flex h-11 min-w-11 cursor-pointer items-center gap-2 rounded-md border border-line bg-white/95 px-2.5 text-[13px] font-semibold hover:border-muted lg:top-2.5 lg:right-2.5 lg:h-9 ${full ? '[@media(hover:hover)_and_(pointer:fine)]:hidden' : ''}`}
        >
          <svg width="14" height="14" viewBox="0 0 14 14" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
            <path d="M1 5V1h4M9 1h4v4M13 9v4H9M5 13H1V9" />
          </svg>
          F
        </button>
        <span className="pointer-events-none absolute right-0 bottom-0 bg-white/95 px-1.5 py-0.5 text-right text-[10px] text-muted lg:text-[11px]">
          {streets && (
            <>
              <b className="font-semibold text-ink">Stores and their positions are made up</b>
              <br />
            </>
          )}
          OneMap © contributors | Singapore Land Authority
        </span>
      </div>
      <Legend of={legends[streets ? 'streets' : 'districts'][show]} />
    </div>
  )
}

const fall = 'linear-gradient(90deg,#d70f64,#e0dce6,#167a84)'
const rise = 'linear-gradient(90deg,#f4e2eb,#d70f64)'
const legends = {
  districts: {
    week: { text: 'Height = orders · Colour = weekly change', from: '≤ −10%', to: '≥ +10%', colors: fall },
    day: { text: 'Height and colour = orders this hour', from: 'Fewer', to: 'More', colors: rise },
  },
  streets: {
    week: { text: 'Colour = weekly change in a store’s orders', from: 'Biggest drop', to: 'Biggest rise', colors: fall },
    day: { text: 'Colour = a store’s orders in the whole day', from: 'Fewer', to: 'More', colors: rise },
  },
}

function Legend({ of: l }: { of: { text: string; from: string; to: string; colors: string } }) {
  return (
    <div className="flex h-16.5 flex-wrap content-center items-center justify-center gap-x-2 gap-y-0.5 border-t border-line bg-white text-xs lg:h-12 lg:gap-2.5 lg:text-[13px]">
      <b className="font-semibold max-lg:w-full max-lg:text-center">{l.text}</b>
      {l.from}
      <i className="h-2.25 w-16.5 rounded-xs lg:w-27.5" style={{ background: l.colors }} />
      {l.to}
    </div>
  )
}

type StreetsProps = {
  district: string
  title: string
  show: Show
  stores?: Store[]
  chosen: { name: string; move: boolean } | null
  onChoose: (name: string) => void
  onZoomOut: () => void
  onFail: () => void
}

const closer = 'flex size-11 cursor-pointer items-center justify-center border border-line bg-white/95 text-xl leading-none font-semibold hover:border-muted lg:size-9'

// The selected district with its streets and stores.
function Streets({ district, title, show, stores, chosen, onChoose, onZoomOut, onFail }: StreetsProps) {
  const box = useRef<HTMLDivElement>(null)
  const [map, setMap] = useState<StreetMap | null>(null)
  const [size, setSize] = useState({ w: 0, h: 0 })
  const [, moveLabels] = useReducer((n: number) => n + 1, 0)
  const tell = useRef({ onChoose, onFail })
  useEffect(() => {
    tell.current = { onChoose, onFail }
  })
  useEffect(() => {
    let made: StreetMap | undefined
    let left = false
    import('./streets')
      .then(({ createStreets }) => {
        if (left || !box.current) return
        made = createStreets(box.current, moveLabels, (name) => tell.current.onChoose(name))
        setMap(made)
      })
      .catch(() => !left && tell.current.onFail())
    return () => {
      left = true
      made?.dispose()
    }
  }, [])
  useEffect(() => {
    if (!box.current) return
    const watch = new ResizeObserver(([e]) => e && setSize({ w: Math.round(e.contentRect.width), h: Math.round(e.contentRect.height) }))
    watch.observe(box.current)
    return () => watch.disconnect()
  }, [])
  useEffect(() => {
    if (size.w) map?.resize()
  }, [map, size])
  const ready = size.w > 0
  useEffect(() => {
    if (ready) map?.show(district)
  }, [map, ready, district])

  const pins: Pin[] = useMemo(() => {
    const weight = (s: Store) => Math.abs(moved(s) ?? s.orders ?? 0)
    const most = Math.max(1, ...(stores ?? []).map(weight))
    return (stores ?? []).map((s, i) => {
      const t = Math.sqrt(weight(s) / most) // otherwise one big store leaves all others grey
      const color = s.orders === undefined ? '#8d8798' : show === 'day' ? mix(pale, pink, t) : mix(grey, (moved(s) ?? 0) < 0 ? pink : teal, t)
      return { name: s.name, lat: s.lat, lon: s.lon, color, alone: s.name === chosen?.name || (i < 3 && weight(s) > 0) }
    })
  }, [stores, show, chosen?.name])
  useEffect(() => map?.setPins(pins), [map, pins])
  const target = chosen?.move ? pins.find((p) => p.name === chosen.name) : undefined
  const [lat, lon] = [target?.lat, target?.lon]
  useEffect(() => {
    if (ready && chosen?.move && lat !== undefined && lon !== undefined) map?.goTo({ lat, lon })
  }, [map, ready, chosen, lat, lon])

  const small = size.w < 550
  const font = small ? 11 : 13
  const wanted = pins
    .filter((p) => p.alone)
    .sort((a, b) => Number(b.name === chosen?.name) - Number(a.name === chosen?.name))
    .flatMap((p) => stores?.find((s) => s.name === p.name) ?? [])
    .map((s) => {
      const text = `${s.name}  ${s.name === chosen?.name ? inFull(s) : brief(s)}`
      return { name: s.name, text, width: textWidth(text, font) + 18 }
    })
  const seen = (map?.anchors(wanted.map((l) => l.name)) ?? []).filter((a) => a.x > 0 && a.x < size.w && a.y > 0 && a.y < size.h)
  const titleWidth = textWidth(title, font) + 18 + (small ? 68 : 80)
  const busy: Box[] = [
    { x: 0, y: 0, width: titleWidth + 24, height: 86 },
    { x: size.w - 64, y: 0, width: 64, height: 160 },
    { x: size.w - 270, y: size.h - 42, width: 270, height: 42 },
  ]
  const labels = placeLabels(wanted.filter((l) => seen.some((a) => a.name === l.name)), seen, size.w, size.h, busy)
  const told = stores?.find((s) => s.name === chosen?.name)

  return (
    <>
      <div ref={box} role="application" aria-label={`Street map of ${district}. The arrow keys move it. The stores are also in the list below.`} className="absolute inset-0 isolate bg-[#e9ebef] font-sans -outline-offset-3" />
      {labels.map((l) => (
        <Tag key={l.name} label={l} selected={l.name === chosen?.name} small={small} onPick={onChoose} />
      ))}
      <div className={`absolute top-11 left-2 flex h-6.5 rounded-[5px] bg-ink font-[650] whitespace-pre text-white lg:top-13 lg:left-3.5 ${small ? 'text-[11px]' : 'text-[13px]'}`}>
        <span className="self-center px-2.5">{title}</span>
        <button type="button" onClick={onZoomOut} aria-label="Zoom out to all districts" className="relative cursor-pointer rounded-r border-l border-white/35 px-2.5 after:absolute after:inset-x-0 after:-inset-y-2.5 hover:bg-brand">
          Zoom out
        </button>
      </div>
      <div className="absolute top-15 right-2 flex flex-col lg:top-14 lg:right-2.5">
        <button type="button" aria-label="Closer" title="Closer" onClick={() => map?.zoomBy(1)} className={`${closer} rounded-t-md border-b-0`}>
          +
        </button>
        <button type="button" aria-label="Farther away" title="Farther away" onClick={() => map?.zoomBy(-1)} className={`${closer} rounded-b-md`}>
          −
        </button>
      </div>
      <p role="status" className="sr-only">
        {told && `${told.name}: ${inFull(told)}`}
      </p>
    </>
  )
}

const brief = (s: Store) => {
  const by = moved(s)
  return s.orders === undefined ? 'Incomplete' : by === undefined ? count(s.orders) : signed(by)
}
const inFull = (s: Store) => {
  if (s.orders === undefined) return 'Incomplete'
  const by = moved(s)
  return `${count(s.orders)} ${s.orders === 1 ? 'order' : 'orders'}${by === undefined ? '' : `, ${by === 0 ? 'no change' : signed(by)}`}`
}

function StoreList({ list, service, when, chosen, onChoose }: { list: MapStores; service: Service; when: string; chosen?: string; onChoose: (name: string) => void }) {
  const compared = list.stores.some((s) => s.before !== undefined)
  const one = service === 'food' ? 'Restaurant' : 'Shop'
  return (
    <>
      <table className="mt-2 w-full border-collapse text-sm sm:text-base">
        <thead>
          <tr>
            <th className={`${cell} bg-soft`}>{one}</th>
            <th className={`${cell} bg-soft text-right`}>Orders {when}</th>
            {compared && <th className={`${cell} bg-soft text-right`}>Change</th>}
          </tr>
        </thead>
        <tbody>
          {list.stores.map((s) => (
            <tr key={s.name} className={s.name === chosen ? 'bg-brand-soft' : ''}>
              <td className={cell}>
                <button type="button" aria-current={s.name === chosen || undefined} onClick={() => onChoose(s.name)} className="cursor-pointer text-left text-brand underline underline-offset-4 hover:text-brand-strong">
                  {s.name}
                </button>
              </td>
              <td className={`${cell} text-right tabular-nums`}>{s.orders === undefined ? 'Incomplete' : count(s.orders)}</td>
              {compared && <td className={`${cell} text-right tabular-nums`}>{signed(moved(s) ?? 0)}</td>}
            </tr>
          ))}
        </tbody>
      </table>
      {list.unassigned > 0 && (
        <p className="mt-2 text-sm text-muted">
          {count(list.unassigned)} more orders arrived without a {one.toLowerCase()}, so they are not in this list.
        </p>
      )}
    </>
  )
}

let pen: CanvasRenderingContext2D | null | undefined
function textWidth(text: string, size: number) {
  if (typeof document === 'undefined') return text.length * size * 0.6 // in tests
  pen ??= document.createElement('canvas').getContext('2d')
  if (!pen) return text.length * size * 0.6
  pen.font = `650 ${size}px ${getComputedStyle(document.body).fontFamily}`
  return Math.ceil(pen.measureText(text).width) + 2
}

// A label over the picture, with a line to its place. Only the zoom button is for the keyboard:
// every district and store can be chosen in a table.
function Tag({ label: l, selected, small, onPick, onZoom }: { label: Label; selected: boolean; small: boolean; onPick: (name: string) => void; onZoom?: () => void }) {
  const middle = l.y + labelHeight / 2
  const line: CSSProperties = { left: l.anchor.x, top: Math.min(middle, l.anchor.y), height: Math.abs(middle - l.anchor.y) }
  const look = selected ? 'border-ink bg-ink text-white' : 'border-[#adb0bc] bg-white'
  return (
    <>
      <i aria-hidden="true" className="pointer-events-none absolute w-px bg-ink" style={line} />
      <i aria-hidden="true" className="pointer-events-none absolute size-2 -translate-1/2 rounded-full border border-ink bg-white" style={{ left: l.anchor.x, top: l.anchor.y }} />
      <div className={`absolute flex overflow-visible rounded-[5px] border font-[650] whitespace-pre ${look} ${small ? 'text-[11px]' : 'text-[13px]'}`} style={{ left: l.x, top: l.y, width: l.width, height: labelHeight }}>
        <button type="button" tabIndex={-1} aria-hidden="true" onClick={() => onPick(l.name)} className="flex-1 cursor-pointer text-center">
          {l.text}
        </button>
        {selected && onZoom && (
          <button
            type="button"
            onClick={onZoom}
            aria-label={`Zoom in to ${l.name}`}
            className={`relative cursor-pointer rounded-r border-l border-white/35 after:absolute after:inset-x-0 after:-inset-y-2.5 hover:bg-brand ${small ? 'w-16' : 'w-19'}`}
          >
            Zoom in
          </button>
        )}
      </div>
    </>
  )
}

type DetailsProps = {
  district: Shown
  service: Service
  show: Show
  hour: number
  quiet: boolean
  stores: Store[]
  question: string
  onEdit: (text: string) => void
  onAsk: (text: string) => void
}

function Details({ district: d, service, show, hour, quiet, stores, question, onEdit, onAsk }: DetailsProps) {
  const direction = Math.sign(change(d.week))
  const top = show === 'week' && d.week.moved ? stores.filter((s) => Math.sign(moved(s) ?? 0) === direction).slice(0, 3) : []
  return (
    <>
      <div aria-live={quiet ? 'off' : 'polite'}>
        <h2 className="mb-1 text-[26px] leading-tight font-bold tracking-[-.04em]">{d.name}</h2>
        {d.missing ? (
          <p className="my-4 rounded bg-[#fff3d9] px-4 py-3 text-[#6b4700]">
            {show === 'day'
              ? d.dataUntil
                ? `No data from ${time(d.dataUntil)}. This district’s feed is late.`
                : 'No data for this hour.'
              : `Incomplete${d.dataUntil ? `: data stops at ${time(d.dataUntil)} on ${day(d.dataUntil)}` : ''}. A count now would be too low.`}
          </p>
        ) : show === 'day' ? (
          <p className="mb-5">
            <b>{count(d.orders)}</b> completed {noun[service]} orders, placed from {clock(hour)} to {clock(hour).replace(':00', ':59')}
          </p>
        ) : (
          <>
            <p className="mb-5">
              <b>{count(d.orders)}</b> completed {noun[service]} orders {d.week.counted ? `from ${d.week.counted}` : 'last week'}
              {d.week.change && (
                <>
                  , <b>{d.week.change}</b> against the {d.week.counted ? 'same days the ' : ''}week before
                </>
              )}
            </p>
            {d.week.left_out && d.dataUntil && (
              <p className="my-4 rounded bg-[#fff3d9] px-4 py-3 text-[#6b4700]">
                <b>{d.week.left_out}.</b> Data stops at {time(d.dataUntil)} {d.week.days === 6 ? 'that day' : `on ${day(d.dataUntil)}`}.
              </p>
            )}
          </>
        )}
        {top.length > 0 && (
          <table className="mb-5 w-full border-collapse text-sm">
            <thead>
              <tr>
                <th className={`${cell} bg-soft`}>{service === 'food' ? 'Restaurant' : 'Shop'}</th>
                <th className={`${cell} bg-soft text-right`}>Change</th>
              </tr>
            </thead>
            <tbody>
              {top.map((s) => (
                <tr key={s.name}>
                  <td className={cell}>{s.name}</td>
                  <td className={`${cell} text-right tabular-nums`}>{signed(moved(s) ?? 0)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>
      <form
        onSubmit={(e) => {
          e.preventDefault()
          if (question.trim()) onAsk(question)
        }}
      >
        <label htmlFor="about" className="text-sm font-bold">
          Ask about {d.name}
        </label>
        <textarea
          id="about"
          required
          maxLength={300}
          value={question}
          onChange={(e) => onEdit(e.target.value)}
          className="mt-1.5 block min-h-23 w-full resize-y rounded-lg border border-[#bfbac3] px-3 py-2.5 leading-snug"
        />
        <button type="submit" className={`${button} mt-2.5 w-full justify-center`}>
          Ask
        </button>
      </form>
    </>
  )
}

function Table({ shown, show, selected, onPick }: { shown: Shown[]; show: Show; selected: string; onPick: (name: string) => void }) {
  return (
    <table className="mt-2 w-full border-collapse text-sm sm:text-base">
      <thead>
        <tr>
          <th className={`${cell} bg-soft`}>District</th>
          <th className={`${cell} bg-soft text-right`}>{show === 'week' ? 'Orders last week' : 'Orders this hour'}</th>
          {show === 'week' && <th className={`${cell} bg-soft text-right`}>Change</th>}
        </tr>
      </thead>
      <tbody>
        {shown.map((d) => (
          <tr key={d.name} className={d.name === selected ? 'bg-brand-soft' : ''}>
            <td className={cell}>
              <button type="button" aria-current={d.name === selected || undefined} onClick={() => onPick(d.name)} className="cursor-pointer text-left text-brand underline underline-offset-4 hover:text-brand-strong">
                {d.name}
              </button>
              {show === 'week' && d.week.left_out && (
                <span className="block text-[13px] text-muted">
                  {d.week.counted}. {d.week.left_out}
                </span>
              )}
            </td>
            <td className={`${cell} text-right tabular-nums`}>{d.missing ? (show === 'week' ? 'Incomplete' : 'No data') : count(d.orders)}</td>
            {show === 'week' && <td className={`${cell} text-right tabular-nums`}>{d.week.change}</td>}
          </tr>
        ))}
      </tbody>
    </table>
  )
}
