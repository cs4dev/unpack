import { useQuery } from '@tanstack/react-query'
import { Fragment, type ReactNode, useState } from 'react'
import { Link, useLocation, useParams } from 'react-router'
import { type Answer, get, type Line, NotFoundError, type Receipt, type Result, type Table, unlessMissing } from './api'
import { Asked, Limit, QuestionBox, Unavailable, useAsk, Working } from './Ask'
import { Chart } from './Chart'
import { Layout } from './Layout'
import { NotFound } from './NotFound'
import { Lede, Sentence } from './Sentence'
import { button, cell, Code, link, Loaded, note, row, Subtitle, Title, warn } from './ui'
import { Vote } from './Vote'
import { useWhy, WhyStopped, WhyWorking } from './Why'

const plain = (line: Line) => line.map((p) => p.text).join('')
const capital = (s: string) => s.charAt(0).toUpperCase() + s.slice(1)
const sellerNames = { food: 'Restaurant', groceries: 'Shop' }
const words = ['No', 'One', 'Two', 'Three', 'Four', 'Five']

// A result never changes, so it is read once.
export function useResult() {
  const { id = '' } = useParams()
  return useQuery({
    queryKey: ['answer', id],
    queryFn: () => get<Result>(`/answers/${encodeURIComponent(id)}`),
    staleTime: Number.POSITIVE_INFINITY,
    retry: unlessMissing,
  })
}

// Shows a page about one result, or why there is none.
function WithResult({ children }: { children: (result: Result) => ReactNode }) {
  const query = useResult()
  if (query.error instanceof NotFoundError) return <NotFound />
  if (query.data) return children(query.data)
  return (
    <Layout title="Answer" width="narrow">
      <Loaded query={query} what="The answer">
        {() => null}
      </Loaded>
    </Layout>
  )
}

export function AnswerPage() {
  return <WithResult>{(result) => <ResultPage key={result.id} result={result} />}</WithResult>
}

function ResultPage({ result }: { result: Result }) {
  const asked = useLocation().state?.asked === true
  const choosing = useAsk()
  const why = useWhy(result.id)
  const { answer } = result
  const choose = (choice: string) => choosing.mutate({ path: `/questions/${encodeURIComponent(result.id)}/choice`, body: { choice } })
  const follow = (question: string) => choosing.mutate({ path: '/questions', body: { question, after: result.id } })
  const sent = choosing.variables?.body
  const asking = sent && 'question' in sent ? String(sent.question) : undefined // a follow-up, not a choice
  const question = asking ?? result.question
  // A question that was refused is not remembered.
  const own = result.kind === 'refuse' ? [] : [{ id: result.id, question: result.question }]
  const earlier = asking ? [...(result.earlier ?? []), ...own] : result.earlier

  if (choosing.isPending) return <Working question={question} earlier={earlier} steps={choosing.steps} onCancel={choosing.cancel} />
  if (choosing.isError && choosing.error.message === 'limit') return <Limit />
  if (choosing.isError)
    return (
      <Unavailable
        question={question}
        code={choosing.error.message}
        onRetry={() => choosing.variables && choosing.mutate(choosing.variables)}
      />
    )
  if (why.isPending) return <WhyWorking question={result.question} steps={why.steps} onCancel={why.cancel} />
  if (why.isError && why.error.message === 'limit') return <Limit />
  if (why.isError)
    return <WhyStopped question={result.question} steps={why.steps} code={why.error.message} onRetry={why.find} onBack={why.cancel} />
  const wide = answer?.status === 'ready' && answer.plan.kind === 'explain'
  return (
    <Layout title={answer ? plain(answer.headline) : result.question} width={wide ? 'normal' : 'narrow'}>
      <Asked question={result.question} earlier={result.earlier} />
      {/* After asking, the result takes the focus, so a screen reader starts here. */}
      <div tabIndex={-1} ref={(el) => void (asked && el?.focus())}>
        {result.kind === 'clarify' && <Clarify result={result} onChoose={choose} />}
        {result.kind === 'refuse' && (result.memory ? <Memory parts={result.memory} /> : <Refusal result={result} />)}
        <Difference result={result} />
        {answer && <AnswerBody result={result} answer={answer} onWhy={why.find} />}
        {result.follow && <FollowUp result={result} onAsk={follow} />}
        {answer?.status === 'ready' && <Vote id={result.id} />}
      </div>
    </Layout>
  )
}

// What a follow-up changed and kept of the question before.
const Difference = ({ result: { changed, kept } }: { result: Result }) =>
  (changed || kept) && (
    <p className="mb-5 text-muted">
      {changed && (
        <>
          <b className="text-ink">Changed:</b> {changed}.{' '}
        </>
      )}
      {kept ? (
        <>
          <b className="text-ink">Kept:</b> {kept}.
        </>
      ) : (
        'Nothing was kept from the question before.'
      )}
    </p>
  )

function Memory({ parts }: { parts: NonNullable<Result['memory']> }) {
  return (
    <>
      <Title>I can’t tell what to change</Title>
      <p className="max-w-[68ch] text-[17px] leading-relaxed lg:text-xl lg:leading-relaxed">
        This is what I remember from your last question. Name the part you want to change.
      </p>
      <dl className="my-6 grid max-w-140 grid-cols-[120px_1fr] border-t border-line *:border-b *:border-line *:py-2.5">
        {parts.map((p) => (
          <Fragment key={p.label}>
            <dt className="text-muted">{p.label}</dt>
            <dd className="font-semibold">{capital(p.text)}</dd>
          </Fragment>
        ))}
      </dl>
    </>
  )
}

function FollowUp({ result, onAsk }: { result: Result; onAsk: (question: string) => void }) {
  const [text, setText] = useState(result.memory ? result.question : '')
  return (
    <section className="mt-9">
      {!result.memory && <Subtitle>Ask a follow-up</Subtitle>}
      <QuestionBox label="Your follow-up" placeholder="Type a follow-up" value={text} onChange={setText} onSend={onAsk} />
      {result.follow_ups && (
        <div className="-mt-3 border-t border-line">
          {result.follow_ups.map((f) => (
            <button key={f.question} type="button" onClick={() => onAsk(f.question)} className={row}>
              {f.question}
              <span className="text-sm font-normal text-muted lg:text-right">{f.note}</span>
            </button>
          ))}
        </div>
      )}
    </section>
  )
}

function Clarify({ result, onChoose }: { result: Result; onChoose: (id: string) => void }) {
  return (
    <>
      <Title>Which GMV do you mean?</Title>
      <p className="max-w-[68ch]">
        GMV means gross merchandise value, the total value of items ordered. Teams use it for two different numbers. Pick one to continue.
      </p>
      <div className="mt-5 grid gap-4 lg:grid-cols-2">
        {result.choices?.map((c) => (
          <button
            key={c.id}
            type="button"
            onClick={() => onChoose(c.id)}
            className="cursor-pointer rounded-xl border border-line px-5 py-4.5 text-left hover:border-brand hover:bg-brand-soft"
          >
            <b className="mb-1 block text-[17px]">{c.name}</b>
            {c.text}
          </button>
        ))}
      </div>
    </>
  )
}

function Refusal({ result }: { result: Result }) {
  return (
    <>
      <Title>This data cannot tell you that</Title>
      <p className="max-w-[68ch]">{result.reason}</p>
      <Subtitle>You could ask</Subtitle>
      <div className="border-t border-line">
        {result.suggestions?.map((s) => (
          <Link key={s.id} to={`/answers/${s.id}`} className={row}>
            {s.question}
          </Link>
        ))}
      </div>
    </>
  )
}

function AnswerBody({ result, answer, onWhy }: { result: Result; answer: Answer; onWhy: () => void }) {
  const headline = <Title>{plain(answer.headline)}</Title>
  const [first, ...rest] = answer.lead
  const dates = answer.left_out?.counted ?? result.understood
  const leftOut = answer.left_out && (
    <div className={warn}>
      <p>
        <b>{plain(answer.left_out.title)}</b> {plain(answer.left_out.text)}
      </p>
    </div>
  )
  if (answer.status !== 'ready')
    return (
      <>
        {headline}
        {first && (
          <div className={answer.status === 'late' ? warn : `${note} bg-[#fbe9e4]`}>
            <Lede line={first} />
          </div>
        )}
        {rest.map((l) => (
          <p key={plain(l)} className="mb-3 max-w-[68ch]">
            <Sentence line={l} />
          </p>
        ))}
        {leftOut}
        {answer.status === 'late' && <Receipts answer={answer} />}
      </>
    )
  const chosen = result.chosen && (
    <p className="mb-5">
      You chose {result.chosen.name}.{' '}
      <Link to={`/answers/${result.chosen.from}`} className={link}>
        Change
      </Link>
    </p>
  )
  const lead = (
    <p className="max-w-[80ch] text-[17px] leading-relaxed lg:text-xl lg:leading-relaxed">
      {answer.lead.map((l) => (
        <span key={plain(l)}>
          <Sentence line={l} id={result.id} />{' '}
        </span>
      ))}
    </p>
  )
  if (answer.plan.kind === 'lookup')
    return (
      <>
        {headline}
        {chosen}
        {leftOut && lead}
        {leftOut}
        {answer.made_of && <Parts table={answer.made_of} dates={dates} />}
        {answer.services && <Parts table={answer.services} dates={dates} />}
        {answer.days && (
          <div className="max-w-[640px]">
            <Chart answer={answer} dates={dates} />
          </div>
        )}
        <Receipts answer={answer} />
      </>
    )

  const same = answer.checked?.filter((c) => !c.moved) ?? []
  const moved = answer.checked?.filter((c) => c.moved) ?? []
  const change = answer.sellers?.rows.at(-1)?.change?.text ?? ''
  const what = change.startsWith('−') ? 'drop' : change.startsWith('+') ? 'rise' : 'total'
  const numbers = (
    <Link to={`/answers/${result.id}/checked`} className={link}>
      See these numbers
    </Link>
  )
  return (
    <>
      {headline}
      {chosen}
      {lead}
      {leftOut}
      {answer.caveat && (
        <div className={`${warn} flex flex-col justify-between gap-x-7 gap-y-3.5 lg:flex-row lg:items-center`}>
          <p className="max-w-[72ch]">
            <b>What this does not prove.</b> <Sentence line={answer.caveat} id={result.id} />
          </p>
          {result.why && (
            <button type="button" onClick={onWhy} className={`${button} shrink-0 justify-center`}>
              Find out why
            </button>
          )}
        </div>
      )}
      <div className="grid gap-x-10 lg:grid-cols-2">
        {answer.days && (
          <section className="min-w-0">
            <Chart answer={answer} dates={dates} />
          </section>
        )}
        {answer.sellers && (
          <section className="min-w-0">
            <Subtitle>What the {what} is made of</Subtitle>
            <Parts table={answer.sellers} first={answer.plan.service ? sellerNames[answer.plan.service] : 'Seller'} dates={lastWeek(answer) ? undefined : dates} />
          </section>
        )}
      </div>
      {answer.made_of && (
        <>
          <Subtitle>How net GMV is built up</Subtitle>
          <Parts table={answer.made_of} dates={dates} />
        </>
      )}
      {answer.services && (
        <>
          <Subtitle>Food and groceries</Subtitle>
          <Parts table={answer.services} dates={dates} />
        </>
      )}
      {same.length > 0 && (
        <>
          <Subtitle>Also checked, and barely changed</Subtitle>
          <p>
            {topics(same)}. {numbers}
          </p>
        </>
      )}
      {moved.length > 0 && (
        <>
          <Subtitle>Also changed in the same period</Subtitle>
          <p>
            {topics(moved)}. {same.length === 0 && numbers}
          </p>
        </>
      )}
    </>
  )
}

const topics = (list: { topic: string }[]) => capital(new Intl.ListFormat('en-GB').format(list.map((c) => c.topic)))
const lastWeek = (a: Answer) => !a.left_out && a.plan.dates.from === '2026-11-23' && a.plan.dates.to === '2026-11-29'

// What a total is made of. The last row is the total. Columns are named after the dates, when given.
function Parts({ table, first = '', dates }: { table: Table; first?: string; dates?: Line }) {
  const [after, before] = (dates ?? []).filter((p) => p.kind === 'date').map((p) => p.text)
  const compared = table.rows.some((r) => r.before)
  const right = `${cell} text-right tabular-nums`
  return (
    <table className="w-full border-collapse text-[13px] lg:text-base">
      <thead className="bg-soft text-[13px] text-muted">
        <tr>
          <th scope="col" className={`${cell} font-semibold`}>
            {first || <span className="sr-only">Part</span>}
          </th>
          {compared && (
            <th scope="col" className={`${right} font-semibold`}>
              {before ?? 'Before'}
            </th>
          )}
          <th scope="col" className={`${right} font-semibold`}>
            {after ?? 'Last week'}
          </th>
          {compared && (
            <th scope="col" className={`${right} font-semibold`}>
              Change
            </th>
          )}
        </tr>
      </thead>
      <tbody>
        {table.rows.map((r, i) => (
          <tr key={plain(r.name)} className={table.rows.length > 1 && i === table.rows.length - 1 ? '*:font-bold' : '*:font-normal'}>
            <th scope="row" className={cell}>
              {plain(r.name)}
            </th>
            {compared && <td className={`${right} whitespace-nowrap`}>{r.before?.text ?? '–'}</td>}
            <td className={`${right} whitespace-nowrap`}>{r.after.text}</td>
            {compared && <td className={`${right} whitespace-nowrap`}>{r.change?.text ?? '–'}</td>}
          </tr>
        ))}
      </tbody>
    </table>
  )
}

// The receipts behind a short answer, on the same page.
function Receipts({ answer }: { answer: Answer }) {
  const tables = [answer.made_of, answer.services].flatMap((t) => t?.rows.map((r) => r.after) ?? [])
  const used = new Set([...answer.headline, ...answer.lead.flat(), ...tables].map((p) => p.receipt))
  const list = answer.receipts.filter((r) => used.has(r.id))
  return (
    <details className="mt-6.5">
      <summary className="w-max max-w-full cursor-pointer py-2.5 font-semibold text-brand hover:text-brand-strong">
        See the {list.length > 1 ? 'receipts' : 'receipt'}
      </summary>
      {list.map((r) => (
        <Card key={r.id} receipt={r} />
      ))}
    </details>
  )
}

function Card({ receipt: r, passed }: { receipt: Receipt; passed?: string[] | null }) {
  const term = 'text-muted'
  return (
    <div className="mt-3 min-w-0 border border-t-4 border-line border-t-brand px-3 py-4.5 text-sm shadow-[0_8px_28px_#26173b0a] lg:px-6 lg:py-5.5 lg:text-base">
      <p className="mb-4.5 font-mono text-[13px] font-bold tracking-widest text-brand-strong uppercase">Receipt</p>
      <dl className="grid grid-cols-[74px_minmax(0,1fr)] gap-x-3.5 gap-y-2 lg:grid-cols-[120px_1fr]">
        <dt className={term}>Metric</dt>
        <dd>
          <b>{r.name}</b>
          {r.summary && (
            <>
              <br />
              {r.summary}{' '}
              <Link to={`/metrics/${r.metric}`} className={link}>
                Full definition
              </Link>
            </>
          )}
        </dd>
        <dt className={term}>Filters</dt>
        <dd>{r.filters}</dd>
        <dt className={term}>Dates</dt>
        <dd>{r.dates}</dd>
        {r.left_out && (
          <>
            <dt className={term}>Left out</dt>
            <dd>{r.left_out}</dd>
          </>
        )}
        <dt className={term}>Data up to</dt>
        <dd>
          {r.data_up_to}. {!r.complete ? 'Later data is missing.' : r.left_out ? 'All days counted are complete.' : 'Complete.'}
        </dd>
      </dl>
      <hr className="my-4.5 border-t-2 border-dashed border-line" />
      <p className="mb-2 font-bold">Query</p>
      <Code>{r.sql}</Code>
      <p className="text-[13px] text-muted">{r.rows === 1 ? 'The query gives 1 row.' : `The query gives ${r.rows.toLocaleString('en-SG')} rows.`}</p>
      {passed && passed.length > 0 && (
        <>
          <hr className="my-4.5 border-t-2 border-dashed border-line" />
          <p className="font-bold">Checks</p>
          <ul>
            {passed.map((p) => (
              <li key={p} className="relative py-2 pl-7.5">
                <span aria-hidden="true" className="absolute top-3 left-2 h-2.5 w-1.5 rotate-45 border-r-2 border-b-2 border-[#12654d]" />
                {p}
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  )
}

export const Back = ({ id, to = 'answer' }: { id: string; to?: 'answer' | 'reason' }) => (
  <p className="mb-7 border-b border-line pb-4">
    <Link to={`/answers/${id}${to === 'reason' ? '/why' : ''}`} className={link}>
      Back to the {to}
    </Link>
  </p>
)

export function ReceiptPage() {
  const { receipt: wanted } = useParams()
  return (
    <WithResult>
      {(result) => {
        const receipt = result.answer?.receipts.find((r) => r.id === wanted)
        if (!receipt) return <NotFound />
        return <ReceiptView receipt={receipt} result={result} back={<Back id={result.id} />} passed={result.answer?.passed} />
      }}
    </WithResult>
  )
}

export function ReceiptView({ receipt, result, back, passed }: { receipt: Receipt; result: Result; back: ReactNode; passed?: string[] | null }) {
  const rows = receipt.table?.rows ?? []
  // One row, or a last row that adds the others up, is the figure itself.
  const total = rows.find((r) => plain(r.name) === 'Total')
  const name = receipt.name.charAt(0).toLowerCase() + receipt.name.slice(1)
  const title = total ? `${total.after.text.replace(' hours', '')} ${name}` : receipt.name
  return (
    <Layout title={title}>
      {back}
      <div className="grid gap-x-10 gap-y-7 lg:grid-cols-[minmax(0,1fr)_minmax(0,1.5fr)]">
        <div className="min-w-0">
          <Title>{title}</Title>
          {total?.before && total.change && (
            <p className="text-[17px] lg:text-xl">
              {total.before.text} before. Change: {total.change.text}.
            </p>
          )}
          {rows.length > 1 && (
            <div className="mt-5">
              <Parts table={{ rows }} first={receipt.id === 'services' ? 'Service' : sellerNames[result.answer?.plan.service ?? 'food']} dates={result.answer?.left_out?.counted ?? result.understood} />
            </div>
          )}
          {receipt.working && (
            <>
              <Subtitle>The arithmetic</Subtitle>
              <table className="w-full border-collapse text-[13px] tabular-nums lg:text-base">
                <tbody>
                  {receipt.working.map((w) => (
                    <tr key={w.text}>
                      <th scope="row" className={`${cell} font-normal`}>
                        {w.label}
                      </th>
                      <td className={`${cell} text-right`}>{w.text}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </>
          )}
          <Subtitle>Who did what</Subtitle>
          <p className="text-muted">
            AI read the question and chose the metric, district and dates. Code wrote the query, did the arithmetic and filled in every number.
          </p>
        </div>
        <Card receipt={receipt} passed={passed} />
      </div>
    </Layout>
  )
}

export function CheckedPage() {
  return (
    <WithResult>
      {(result) => {
        const checked = result.answer?.checked ?? []
        if (!result.answer || checked.length === 0) return <NotFound />
        const title = checked.length === 1 ? 'One other reason was checked' : `${words[checked.length] ?? checked.length} other reasons were checked`
        const used = new Set(checked.map((c) => c.after.receipt))
        return (
          <Layout title={title}>
            <Back id={result.id} />
            <Title>{title}</Title>
            <p>
              {checked.some((c) => c.moved)
                ? 'The ones that changed in the same period are marked. The data does not say whether they played a part.'
                : 'None moved enough to explain the change.'}
            </p>
            <table className="mt-5 w-full border-collapse text-[13px] lg:text-base">
              <thead className="bg-soft text-[13px] text-muted">
                <tr>
                  {['Checked', 'Before', lastWeek(result.answer) ? 'Last week' : 'After', 'Change'].map((h, i) => (
                    <th key={h} scope="col" className={`${cell} font-semibold ${i ? 'text-right' : ''}`}>
                      {h}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {checked.map((c) => (
                  <tr key={c.question}>
                    <th scope="row" className={`${cell} font-normal`}>
                      {c.question} {c.moved && <b>Changed</b>}
                      <span className="block text-[13px] text-muted">{plain(c.scope)}</span>
                    </th>
                    {[c.before, c.after, c.change].map((p, i) => (
                      <td key={i} className={`${cell} text-right tabular-nums`}>
                        {p.text}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
            <p className="mt-4 text-muted">Weather and local events are not in the data, so they were not checked.</p>
            <details className="mt-6.5">
              <summary className="w-max max-w-full cursor-pointer py-2.5 font-semibold text-brand hover:text-brand-strong">
                See the receipts for these numbers
              </summary>
              {result.answer.receipts
                .filter((r) => used.has(r.id))
                .map((r) => (
                  <Card key={r.id} receipt={r} />
                ))}
            </details>
          </Layout>
        )
      }}
    </WithResult>
  )
}
