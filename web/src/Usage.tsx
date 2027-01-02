import { useQuery } from '@tanstack/react-query'
import { get, type Tally, type Usage, type UsageDay } from './api'
import { gap } from './Chart'
import { Layout } from './Layout'
import { cell, Loaded, Subtitle, tag, Title } from './ui'

const date = (day: string, options: Intl.DateTimeFormatOptions) => new Date(`${day}T00:00Z`).toLocaleDateString('en-GB', { timeZone: 'UTC', ...options })
const short = (day: string) => date(day, { day: 'numeric', month: 'short' })
const count = (n: number, one: string) => `${n.toLocaleString('en-SG')} ${one}${n === 1 ? '' : 's'}`

// "4 to 10 Jan", "28 Jan to 3 Feb" or "2 Jan"
export const period = (from: string, to: string) =>
  from === to ? short(to) : `${from.slice(0, 7) === to.slice(0, 7) ? Number(from.slice(8)) : short(from)} to ${short(to)}`

export const cost = (nano: number) => (nano > 0 && nano < 1e6 ? 'under 0.001' : (nano / 1e9).toFixed(3))

export function UsagePage() {
  const query = useQuery({ queryKey: ['usage'], queryFn: () => get<Usage>('/usage') })
  return (
    <Layout title="Usage">
      <Loaded query={query} what="The usage">
        {(usage) => <Report usage={usage} />}
      </Loaded>
    </Layout>
  )
}

function Report({ usage }: { usage: Usage }) {
  const { total } = usage
  const early = usage.days.length <= 7 // too little to compare weeks
  const brought = (
    <>
      <b>{count(total.visits, 'visit')}</b> brought <b>{count(total.questions, 'question')}</b>.
    </>
  )
  const votes = total.votes > 0 && (
    <>
      Of {count(total.votes, 'vote')}, <b>{total.right}</b> said the answer was right.
    </>
  )
  const refused = usage.refused.reduce((n, t) => n + t.count, 0)
  return (
    <>
      <p className={tag}>Real use, not sample data</p>
      <Title>How Unpack is used</Title>
      <p className="max-w-[68ch] text-lg">
        {early ? (
          <>
            Counting started on {date(usage.since, { weekday: 'short' })} {date(usage.since, { day: 'numeric', month: 'short', year: 'numeric' })}. So far, {brought}
          </>
        ) : (
          <>
            From {period(usage.from, usage.to)}, {brought} <b>{total.back}</b> of the visits {total.back === 1 ? 'was' : 'were'} by someone who came back. {votes}
          </>
        )}
      </p>
      <Subtitle>Questions per day</Subtitle>
      <Days days={usage.days} />
      {!early && <Weeks weeks={usage.weeks} />}
      <div className="grid gap-x-14 lg:grid-cols-2">
        <Tallies title={early ? 'What came of them' : 'What came of the questions'} list={usage.outcomes} />
        {!early && <Tallies title="What the answers were about" list={usage.about} />}
        <Tallies title={`Why ${refused} could not be answered`} list={usage.refused} />
        {!early && <Tallies title="Finding out why" list={usage.why} />}
      </div>
      {early && (
        <>
          <Subtitle>Was it right?</Subtitle>
          <p>{votes || 'No votes yet.'}</p>
        </>
      )}
      <details className="mt-6.5">
        <summary className="w-max max-w-full cursor-pointer py-2.5 font-semibold text-brand hover:text-brand-strong">How this is counted</summary>
        <dl className="mt-2 grid gap-x-6 gap-y-1 sm:grid-cols-[max-content_1fr] sm:gap-y-2.5">
          {counted.map(([name, text]) => (
            <div key={name} className="contents">
              <dt className="font-semibold">{name}</dt>
              <dd className="mb-2 max-w-[68ch] sm:mb-0">{text}</dd>
            </div>
          ))}
        </dl>
        <p className="mt-4 text-[13px] text-muted">
          Only totals for each day are kept. Question text, comments and the ids of browsers are deleted after 30 days.
        </p>
      </details>
    </>
  )
}

const counted = [
  ['Visit', 'One browser on one day.'],
  ['Came back', 'A visit by a browser that was here on an earlier day, up to 30 days before.'],
  [
    'Question',
    'Typed, or picked from the examples, the map or the suggested follow-ups. Saying which GMV was meant is part of the same question. Cancelled ones are left out, and finding out why is counted apart.',
  ],
  ['AI cost', 'What the AI service charged. Questions picked from a list mostly cost nothing.'],
  ['Not left out', 'Visits by the maker of this demo count too.'],
]

function Days({ days }: { days: UsageDay[] }) {
  return (
    <>
      <Bars days={days} width={1000} className="hidden sm:block" />
      <Bars days={days} width={340} className="sm:hidden" />
      <p className="mt-1 flex flex-wrap items-center gap-x-3.5 text-[13px] text-muted" aria-hidden="true">
        <span>
          <i className="mr-1.5 inline-block size-[11px] rounded-[3px] bg-brand" />
          Typed
        </span>
        <span>
          <i className="mr-1.5 inline-block size-[11px] rounded-[3px] bg-[#a5a6bd]" />
          Picked from a list
        </span>
      </p>
      <table className="sr-only">
        <caption>Questions per day</caption>
        <thead>
          <tr>
            {['Day', 'Typed', 'Picked from a list'].map((h) => (
              <th key={h} scope="col">
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {days.map((d) => (
            <tr key={d.day}>
              <th scope="row">{date(d.day, { weekday: 'long', day: 'numeric', month: 'long' })}</th>
              <td>{d.typed}</td>
              <td>{d.picked}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  )
}

const top = 20
const base = 170

// One bar a day, typed below picked. The first week keeps room for all its days.
function Bars({ days, width, className }: { days: UsageDay[]; width: number; className: string }) {
  const highest = Math.max(1, ...days.map((d) => d.typed + d.picked))
  const unit = Math.max(1, gap(highest)) // a question has no halves
  const most = Math.ceil(highest / unit) * unit
  const y = (n: number) => base - (n / most) * (base - top)
  const step = width / Math.max(7, days.length)
  const bar = Math.min(40, step * 0.64)
  const few = days.length <= 7
  const slots = few ? Array.from({ length: 7 }, (_, i) => new Date(Date.parse(`${days[0]?.day}T00:00Z`) + i * 864e5).toISOString().slice(0, 10)) : days.map((d) => d.day)
  const mondays = slots.filter((d) => new Date(`${d}T00:00Z`).getUTCDay() === 1)
  const named = few ? slots : mondays.filter((_, i) => i % Math.ceil(mondays.length / (width < 500 ? 5 : 12)) === 0)
  return (
    <svg viewBox={`-30 0 ${width + 30} 196`} aria-hidden="true" className={`w-full text-xs ${className}`}>
      {Array.from({ length: most / unit + 1 }, (_, i) => i * unit).map((n) => (
        <g key={n}>
          <line x1="0" x2={width} y1={y(n)} y2={y(n)} className="stroke-line" />
          <text x="-8" y={y(n) + 4} textAnchor="end" className="fill-muted">
            {n}
          </text>
        </g>
      ))}
      {days.map((d, i) => {
        const x = (i + 0.5) * step - bar / 2
        return (
          <g key={d.day}>
            <title>{`${date(d.day, { weekday: 'short' })} ${short(d.day)}: ${d.typed} typed, ${d.picked} picked`}</title>
            {d.typed > 0 && <rect x={x} y={y(d.typed)} width={bar} height={base - y(d.typed)} className="fill-brand" />}
            {d.picked > 0 && (
              <rect x={x} y={y(d.typed + d.picked)} width={bar} height={y(d.typed) - y(d.typed + d.picked) - (d.typed ? 1.5 : 0)} className="fill-[#a5a6bd]" />
            )}
          </g>
        )
      })}
      {named.map((d) => {
        const middle = (slots.indexOf(d) + 0.5) * step
        return (
          <text key={d} x={few ? middle : middle - bar / 2} y="188" textAnchor={few ? 'middle' : width - middle < 40 ? 'end' : 'start'} className="fill-muted">
            {short(d)}
          </text>
        )
      })}
    </svg>
  )
}

function Weeks({ weeks }: { weeks: Usage['weeks'] }) {
  const right = `${cell} text-right tabular-nums`
  return (
    <>
      <Subtitle>Week by week</Subtitle>
      <table className="w-full border-collapse text-[13px] lg:text-base">
        <thead className="bg-soft text-[13px] text-muted">
          <tr>
            <th scope="col" className={`${cell} font-semibold`}>
              Week
            </th>
            {['Visits', 'Came back', 'Questions', 'Voted right', 'AI cost, US$'].map((h) => (
              <th key={h} scope="col" className={`${right} font-semibold`}>
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {weeks.map((w) => (
            <tr key={w.from}>
              <th scope="row" className={`${cell} font-normal whitespace-nowrap`}>
                {period(w.from, w.to)}
              </th>
              <td className={right}>{w.visits}</td>
              <td className={right}>{w.back}</td>
              <td className={right}>{w.questions}</td>
              <td className={`${right} whitespace-nowrap`}>{w.votes ? `${w.right} of ${w.votes}` : '–'}</td>
              <td className={right}>{cost(w.cost_nanousd)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  )
}

// Counts with a bar for their share of all.
function Tallies({ title, list }: { title: string; list: Tally[] }) {
  if (list.length === 0) return null
  const all = list.reduce((n, t) => n + t.count, 0)
  return (
    <section>
      <Subtitle>{title}</Subtitle>
      <dl className="grid gap-3">
        {list.map((t) => (
          <div key={t.label} className="grid grid-cols-[minmax(0,1fr)_auto] gap-x-4 gap-y-1">
            <dt>{t.label}</dt>
            <dd className="font-semibold tabular-nums">{t.count}</dd>
            <dd aria-hidden="true" className="col-span-full h-1.5 overflow-hidden rounded-[3px] bg-[#ececf2]">
              <div className="h-full bg-[#85869f]" style={{ width: `${(100 * t.count) / all}%` }} />
            </dd>
          </div>
        ))}
      </dl>
    </section>
  )
}
