import type { Answer, Line } from './api'
import { Subtitle } from './ui'

const width = 420
const top = 20
const base = 170

const size = (text: string) => Number(text.replace(/[^\d.]/g, ''))
const date = (day: string, options: Intl.DateTimeFormatOptions) => new Date(`${day}T00:00Z`).toLocaleDateString('en-GB', { timeZone: 'UTC', ...options })

// The gap between grid lines: 1, 2 or 5 times a power of ten, with at most four lines.
export function gap(most: number) {
  const power = 10 ** Math.floor(Math.log10(Math.max(most, 1) / 3))
  return ([1, 2, 5, 10].find((n) => n * power * 4 >= most) ?? 10) * power
}

// Each day beside the day in the same position of the period before.
export function Chart({ answer, dates }: { answer: Answer; dates?: Line }) {
  const before = answer.days?.filter((d) => d.period === 'before') ?? []
  const after = answer.days?.filter((d) => d.period === 'after') ?? []
  const missing = answer.left_out?.days ?? []
  const groups = Math.max(before.length, after.length + missing.length)
  const most = Math.max(1, ...[...before, ...after].map((d) => size(d.value.text)))
  const y = (n: number) => base - (n / most) * (base - top)
  const step = width / groups
  const weekly = groups <= 7
  const label = (day: string) => date(day, weekly ? { weekday: 'short' } : { day: 'numeric', month: 'short' })
  const name = answer.receipts[0]?.name === 'Completed orders' ? 'Orders' : (answer.receipts[0]?.name ?? '')
  const [now, was] = (dates ?? []).filter((p) => p.kind === 'date').map((p) => p.text)
  const lines: number[] = []
  for (let n = 0; n <= most; n += gap(most)) lines.push(n)
  const marked = after.findIndex((d) => d.day === answer.marker?.day)

  return (
    <>
      <Subtitle>{name} per day</Subtitle>
      <svg viewBox={`-44 0 ${width + 44} 196`} aria-hidden="true" className="w-full text-xs">
        {lines.map((n) => (
          <g key={n}>
            <line x1="0" x2={width} y1={y(n)} y2={y(n)} className="stroke-line" />
            <text x="-6" y={y(n) + 4} textAnchor="end" className="fill-muted">
              {n.toLocaleString('en-SG', n >= 10000 ? { notation: 'compact' } : {})}
            </text>
          </g>
        ))}
        {[before, after].map((list, side) =>
          list.map((d, i) => (
            <rect
              key={d.day}
              x={i * step + step * (side ? 0.5 : 0.13)}
              y={y(size(d.value.text))}
              width={step / 3}
              height={base - y(size(d.value.text))}
              rx={Math.min(2, step / 12)}
              className={side ? 'fill-brand' : 'fill-[#a5a6bd]'}
            >
              <title>{`${date(d.day, { weekday: 'short', day: 'numeric', month: 'short' })}: ${d.value.text}`}</title>
            </rect>
          )),
        )}
        {missing.map((d, i) => (
          <g key={d}>
            <rect x={(after.length + i + 0.1) * step} y={top} width={step * 0.8} height={base - top} rx={Math.min(3, step / 12)} strokeDasharray="4 4" className="fill-none stroke-muted" />
            {weekly &&
              ['Left', 'out'].map((word, n) => (
                <text key={word} x={(after.length + i + 0.5) * step} y={92 + 15 * n} textAnchor="middle" className="fill-muted">
                  {word}
                </text>
              ))}
          </g>
        ))}
        {[...after.map((d) => d.day), ...missing].map(
          (d, i) =>
            i % Math.ceil(groups / 7) === 0 && (
              <text key={d} x={(i + 0.5) * step} y="188" textAnchor="middle" className="fill-muted">
                {label(d)}
              </text>
            ),
        )}
        {answer.marker && marked >= 0 && (
          <text
            x={marked * step + step * 0.13}
            y={Math.min(...[before[marked], after[marked]].map((d) => (d ? y(size(d.value.text)) : base))) - 8}
            className="fill-ink font-semibold"
          >
            {answer.marker.label.map((p) => p.text).join('')}
          </text>
        )}
      </svg>
      <p className="flex flex-wrap items-center gap-x-3.5 text-[13px] text-muted" aria-hidden="true">
        <span>
          <i className="mr-1.5 inline-block size-[11px] rounded-[3px] bg-[#a5a6bd]" />
          {was}
        </span>
        <span>
          <i className="mr-1.5 inline-block size-[11px] rounded-[3px] bg-brand" />
          {now}
        </span>
      </p>
      <table className="sr-only">
        <caption>
          {name} per day. {answer.marker?.label.map((p) => p.text).join('')}
        </caption>
        <tbody>
          {[...before, ...after].map((d) => (
            <tr key={d.period + d.day}>
              <th scope="row">{date(d.day, { weekday: 'long', day: 'numeric', month: 'long' })}</th>
              <td>{d.value.text}</td>
            </tr>
          ))}
          {missing.map((d) => (
            <tr key={d}>
              <th scope="row">{date(d, { weekday: 'long', day: 'numeric', month: 'long' })}</th>
              <td>Left out</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  )
}
