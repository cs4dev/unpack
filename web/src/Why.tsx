import { useQuery, useQueryClient } from '@tanstack/react-query'
import { type ReactNode, useLayoutEffect, useRef } from 'react'
import { Link, Navigate, useLocation, useNavigate, useParams } from 'react-router'
import { Back, ReceiptView, useResult } from './Answer'
import { get, NotFoundError, type Reason, unlessMissing, type WhyStep } from './api'
import { marks, useSteps } from './Ask'
import { Layout } from './Layout'
import { NotFound } from './NotFound'
import { Sentence } from './Sentence'
import { button, cell, link, Loaded, Subtitle, Title, warn } from './ui'
import { Vote } from './Vote'

const address = (id: string) => `/answers/${encodeURIComponent(id)}/why`
const lead = 'max-w-[68ch] text-[17px] leading-relaxed lg:text-xl lg:leading-relaxed'

// Looks for the reason behind an answer and opens it.
export function useWhy(id: string) {
  const client = useQueryClient()
  const navigate = useNavigate()
  const search = useSteps<WhyStep, Reason>((reason) => {
    client.setQueryData(['why', id], reason)
    navigate(address(id), { state: { asked: true } })
  })
  return { ...search, find: () => search.mutate({ path: address(id), body: {} }) }
}

// The question at the top, with the way back to the answer.
function Asked({ question, children }: { question: string; children?: ReactNode }) {
  return (
    <p className="mb-7 flex flex-wrap items-baseline justify-between gap-x-3 border-b border-line pb-4 text-muted">
      <span className="min-w-0 wrap-anywhere">{question}</span>
      {children}
    </p>
  )
}

const ToNumbers = ({ id, className }: { id: string; className: string }) => (
  <Link to={`/answers/${id}`} className={className}>
    Back to the numbers
  </Link>
)

const Steps = ({ steps, next }: { steps: WhyStep[]; next?: string }) => (
  <ul className="my-5" aria-live="polite">
    {steps.map((s, i) => (
      <li key={i} className="relative py-2.5 pl-7.5 text-muted">
        <span aria-hidden="true" className={`absolute ${marks.done}`} />
        <b className="block font-semibold text-ink">
          <Sentence line={s.done} />
        </b>
        <Sentence line={s.found} />
      </li>
    ))}
    {next && (
      <li className="relative py-2.5 pl-7.5 font-semibold">
        <span aria-hidden="true" className={`absolute ${marks.now}`} />
        {next}
      </li>
    )}
  </ul>
)

// Starts a new page at the top: the button that led here may have been far down.
// void: newer browsers return a promise, which React would take for a clean-up.
const useTop = () => useLayoutEffect(() => void window.scrollTo(0, 0), [])

export function WhyWorking({ question, steps, onCancel }: { question: string; steps: WhyStep[]; onCancel: () => void }) {
  useTop()
  return (
    <Layout title="Looking for the reason" width="narrow">
      <Asked question={steps[0]?.question ?? question} />
      <Title>Looking for the reason</Title>
      <Steps steps={steps} next="Choosing the next step…" />
      <button type="button" onClick={onCancel} className="min-h-11 cursor-pointer rounded-lg border border-line px-4 font-semibold hover:border-muted">
        Cancel
      </button>
    </Layout>
  )
}

type Stopped = { question: string; steps: WhyStep[]; code: string; onRetry: () => void; onBack: () => void }

export function WhyStopped({ question, steps, code, onRetry, onBack }: Stopped) {
  useTop()
  const after = steps.length === 0 ? '' : ` after ${steps.length} ${steps.length === 1 ? 'step' : 'steps'}`
  const back = (
    <button type="button" onClick={onBack} className={`${link} min-h-11`}>
      Back to the numbers
    </button>
  )
  return (
    <Layout title="The search stopped" width="narrow">
      <Asked question={steps[0]?.question ?? question} />
      <div role="alert">
        <Title>The search stopped before it found a reason</Title>
        <p className={lead}>
          {code === 'ai_unavailable' ? 'The AI service stopped responding' : 'Something went wrong'}
          {after}. The numbers in your answer do not depend on it and are still right.
        </p>
      </div>
      <Steps steps={steps} />
      <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
        <button type="button" onClick={onRetry} className={button}>
          Try again
        </button>
        {back}
      </div>
    </Layout>
  )
}

// Shows a page about one reason. Without a search there is none, and the answer offers to start one.
function WithReason({ children }: { children: (reason: Reason, id: string) => ReactNode }) {
  const { id = '' } = useParams()
  const query = useQuery({
    queryKey: ['why', id],
    queryFn: () => get<Reason>(address(id)),
    staleTime: Number.POSITIVE_INFINITY,
    retry: unlessMissing,
  })
  if (query.error instanceof NotFoundError) return <Navigate to={`/answers/${encodeURIComponent(id)}`} replace />
  if (query.data) return children(query.data, id)
  return (
    <Layout title="The reason" width="medium">
      <Loaded query={query} what="The reason">
        {() => null}
      </Loaded>
    </Layout>
  )
}

export const WhyPage = () => <WithReason>{(reason, id) => <ReasonView key={id} reason={reason} id={id} />}</WithReason>

function ReasonView({ reason, id }: { reason: Reason; id: string }) {
  const asked = useLocation().state?.asked === true
  const top = useRef<HTMLDivElement>(null)
  // After a search, the result takes the focus, so a screen reader starts here.
  useLayoutEffect(() => {
    if (asked) top.current?.focus()
  }, [asked])
  const steps = reason.steps.map((s, i) => (
    <li key={i} className="py-1">
      <Sentence line={s.done} />: <Sentence line={s.found} id={`${id}/why`} />
    </li>
  ))
  return (
    <Layout title={reason.headline} width={reason.found ? 'medium' : 'narrow'}>
      <Asked question={reason.question}>
        <ToNumbers id={id} className={`${link} shrink-0`} />
      </Asked>
      <div tabIndex={-1} ref={top}>
        <Title>{reason.headline}</Title>
        <p className={lead}>
          <Sentence line={reason.lead} />
        </p>
        {reason.found ? (
          <>
            <Found reason={reason} id={id} />
            <details className="mt-6.5">
              <summary className="w-max max-w-full cursor-pointer py-2.5 font-semibold text-brand hover:text-brand-strong">
                See the {reason.steps.length} steps it took
              </summary>
              <ol className="mt-3 list-decimal pl-5">{steps}</ol>
            </details>
            <Vote id={`${id}~why`} />
          </>
        ) : (
          <>
            <Subtitle>What was searched</Subtitle>
            <ul className="mb-5 list-disc pl-5">{steps}</ul>
            <p>
              <b>Who could know:</b> {reason.ask}.
            </p>
            <p className="mt-6">
              <ToNumbers id={id} className={button} />
            </p>
          </>
        )}
      </div>
    </Layout>
  )
}

function Found({ reason, id }: { reason: Reason; id: string }) {
  return (
    <>
      <div className="mt-7 border-b border-line">
        {reason.sellers.map((s) => (
          <section key={s.name} className="grid gap-x-10 gap-y-3 border-t border-line py-6 lg:grid-cols-[minmax(0,230px)_minmax(0,1fr)]">
            <div>
              <h2 className="mb-1 text-[19px] font-bold tracking-tight">{s.name}</h2>
              <p className="text-[13px] text-muted tabular-nums">{s.change.map((p) => p.text).join('')}</p>
            </div>
            {s.note ? (
              <div>
                <h3 className="mb-2 text-[19px] font-bold tracking-tight text-brand-strong">{s.title}</h3>
                <blockquote className="mb-2 max-w-[60ch] text-[17px] leading-[1.55] text-pretty whitespace-pre-line lg:text-lg">“{s.quote}”</blockquote>
                <p className="text-sm text-muted">
                  {s.source}.{' '}
                  <Link to={`${address(id)}/notes/${s.note}`} aria-label={`Open the note about ${s.name}`} className={link}>
                    Open the note
                  </Link>
                </p>
              </div>
            ) : (
              <p className="text-muted">No note gives a reason.</p>
            )}
          </section>
        ))}
      </div>
      <div className={`${warn} mt-7`}>
        <b>What this does not prove.</b> {reason.caveat}
      </div>
      {reason.ruled_out && (
        <>
          <Subtitle>Looked at, and ruled out</Subtitle>
          <table className="w-full border-collapse text-[13px] lg:text-base">
            <thead className="bg-soft text-[13px] text-muted">
              <tr>
                <th scope="col" className={`${cell} w-1/2 font-semibold lg:w-[46%]`}>
                  Note
                </th>
                <th scope="col" className={`${cell} font-semibold`}>
                  Why not
                </th>
              </tr>
            </thead>
            <tbody>
              {reason.ruled_out.map((r) => (
                <tr key={r.quote + r.source}>
                  <td className={cell}>
                    “{r.quote}”<span className="block text-[13px] text-muted">{r.source}</span>
                  </td>
                  <td className={cell}>
                    <Sentence line={r.why} id={`${id}/why`} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </>
      )}
    </>
  )
}

// Splits a note into the parts that are quoted on the reason page and the parts that are not.
export function quoted(body: string, quotes: string[]) {
  const on = Array.from(body, () => false)
  for (const q of quotes) {
    const from = body.indexOf(q)
    if (from >= 0) on.fill(true, from, from + q.length)
  }
  const parts: { text: string; quoted: boolean }[] = []
  for (let i = 0; i < body.length; i++) {
    const last = parts.at(-1)
    if (last && last.quoted === on[i]) last.text += body[i]
    else parts.push({ text: body.charAt(i), quoted: on[i] ?? false })
  }
  return parts
}

export function NotePage() {
  const { note: wanted } = useParams()
  return (
    <WithReason>
      {(reason, id) => {
        const note = reason.notes?.find((n) => String(n.id) === wanted)
        if (!note) return <NotFound />
        const rule = <hr className="my-4.5 border-t-2 border-dashed border-line" />
        return (
          <Layout title={note.title} width="narrow">
            <Back id={id} to="reason" />
            <Title>{note.title}</Title>
            <div className="mt-3 min-w-0 border border-t-4 border-line border-t-brand px-3 py-4.5 text-sm shadow-[0_8px_28px_#26173b0a] lg:px-6 lg:py-5.5 lg:text-base">
              <p className="mb-4.5 font-mono text-[13px] font-bold tracking-widest text-brand-strong uppercase">Note</p>
              <dl className="grid grid-cols-[74px_minmax(0,1fr)] gap-x-3.5 gap-y-2 lg:grid-cols-[120px_1fr]">
                <dt className="text-muted">From</dt>
                <dd>
                  <b>{note.from}</b>, {note.role}
                </dd>
                <dt className="text-muted">Written</dt>
                <dd>{note.written}</dd>
                <dt className="text-muted">About</dt>
                <dd>{note.about.join(', ')}</dd>
              </dl>
              {rule}
              <blockquote className="max-w-[60ch] text-[17px] leading-[1.55] whitespace-pre-line">
                {quoted(note.body, note.quotes).map((p, i) =>
                  p.quoted ? (
                    <mark key={i} className="bg-brand-soft box-decoration-clone px-0.5 py-px text-inherit">
                      {p.text}
                    </mark>
                  ) : (
                    p.text
                  ),
                )}
              </blockquote>
              {rule}
              <p className="font-bold">Why this note counts</p>
              <ul className="mt-2">
                {note.checks.map((c) => (
                  <li key={c} className="relative py-2 pl-7.5">
                    <span aria-hidden="true" className="absolute top-3 left-2 h-2.5 w-1.5 rotate-45 border-r-2 border-b-2 border-[#12654d]" />
                    {c}
                  </li>
                ))}
              </ul>
            </div>
          </Layout>
        )
      }}
    </WithReason>
  )
}

// The receipt of a figure that was measured during the search.
export function WhyReceiptPage() {
  const { receipt: wanted } = useParams()
  const result = useResult()
  return (
    <WithReason>
      {(reason, id) => {
        const receipt = reason.receipts?.find((r) => r.id === wanted)
        if (!receipt) return <NotFound />
        if (!result.data)
          return (
            <Layout title={receipt.name}>
              <Loaded query={result} what="The receipt">
                {() => null}
              </Loaded>
            </Layout>
          )
        return <ReceiptView receipt={receipt} result={result.data} back={<Back id={id} to="reason" />} />
      }}
    </WithReason>
  )
}
