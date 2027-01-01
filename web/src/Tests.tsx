import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from 'react-router'
import { type EvalDetail, type EvalRun, get, NotFoundError, unlessMissing } from './api'
import { Layout } from './Layout'
import { NotFound } from './NotFound'
import { cell, link, Loaded, row, Subtitle, tag, Title } from './ui'

const day = (time: string) => new Date(time).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'Asia/Singapore' })
// Rounded up, because the page says "under".
const seconds = (ms: number) => ((Math.floor(ms / 100) + 1) / 10).toFixed(1)
const table = 'w-full border-collapse text-[13px] lg:text-base'

export function Tests() {
  const query = useQuery({ queryKey: ['evals'], queryFn: () => get<EvalRun>('/evals/latest'), retry: unlessMissing })
  return (
    <Layout title="How it’s tested">
      <Loaded query={query} what="The test results">
        {(run) => <Run run={run} />}
      </Loaded>
    </Layout>
  )
}

function Run({ run }: { run: EvalRun }) {
  const failed = run.cases.filter((c) => !c.passed)
  const passed = run.cases.filter((c) => c.passed)
  const right = `${cell} text-right tabular-nums`
  const compared = run.before !== undefined
  return (
    <>
      <p className={tag}>Test run · {day(run.ran_at)}</p>
      <Title>How Unpack is tested</Title>
      <p>
        Every change to how the AI is asked is tested on {run.total} questions with known answers, worked out apart from Unpack’s own code. Failures come first.
      </p>
      <Subtitle>Failed cases</Subtitle>
      {failed.length === 0 && <p>No question failed in this run.</p>}
      {failed.length > 0 && <Cases list={failed} />}
      <Subtitle>
        {run.passed} of {run.total} test questions passed
      </Subtitle>
      <p className="mb-4 text-muted">
        {compared && `The run before passed ${run.before}. `}
        {run.ships ? 'This version is allowed to ship.' : 'This version is not allowed to ship.'}
      </p>
      <table className={table}>
        <thead className="bg-soft text-[13px] text-muted">
          <tr>
            <th scope="col" className={`${cell} font-semibold`}>
              What is tested
            </th>
            {['Passed', ...(compared ? ['Run before'] : []), 'Needed to ship'].map((h) => (
              <th key={h} scope="col" className={`${right} font-semibold`}>
                {h}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {run.groups.map((g) => (
            <tr key={g.id}>
              <th scope="row" className={`${cell} font-normal`}>
                {g.name}
              </th>
              <td className={`${right} whitespace-nowrap`}>{`${g.passed} of ${g.total}`}</td>
              {compared && <td className={`${right} whitespace-nowrap`}>{g.before === undefined ? '–' : `${g.before} of ${g.total}`}</td>}
              <td className={right}>{g.needed}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <details className="mt-6.5">
        <summary className="w-max max-w-full cursor-pointer py-2.5 font-semibold text-brand hover:text-brand-strong">
          See the {passed.length} questions that passed
        </summary>
        <Cases list={passed} />
      </details>
      <Subtitle>Speed and cost</Subtitle>
      <p>
        {`Half of answers took under ${seconds(run.half_ms)} seconds, and 95% took under ${seconds(run.most_ms)} seconds. The average cost was US$${(run.cost_nanousd / 1e9).toFixed(4)} per question.`}
      </p>
      <p className="mt-1 text-[13px] text-muted">Measured on the computer that ran the test, not on this website.</p>
    </>
  )
}

const Cases = ({ list }: { list: EvalRun['cases'] }) => (
  <div className="border-t border-line">
    {list.map((c) => (
      <Link key={c.id} to={`/tests/${c.id}`} className={row}>
        {c.question}
        {c.note && <span className="text-sm font-normal text-muted lg:text-right">{c.note}</span>}
      </Link>
    ))}
  </div>
)

export function TestCasePage() {
  const { id = '' } = useParams()
  const query = useQuery({
    queryKey: ['evals', id],
    queryFn: () => get<EvalDetail>(`/evals/latest/${encodeURIComponent(id)}`),
    retry: unlessMissing,
  })
  if (query.error instanceof NotFoundError) return <NotFound />
  return (
    <Layout title={query.data?.question ?? 'Test question'} width="narrow">
      <p className="mb-7 border-b border-line pb-4">
        <Link to="/tests" className={link}>
          Back to all tests
        </Link>
      </p>
      <Loaded query={query} what="The test question">
        {(c) => (
          <>
            <p className={tag}>{c.passed ? 'Test · Passed' : 'Test · Failed case'}</p>
            <Title>{c.question}</Title>
            <table className={table}>
              <thead className="bg-soft text-[13px] text-muted">
                <tr>
                  <td className={cell} />
                  {['Expected', 'Got'].map((h) => (
                    <th key={h} scope="col" className={`${cell} font-semibold`}>
                      {h}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {c.rows.map((r) => (
                  <tr key={r.label}>
                    <th scope="row" className={`${cell} font-normal`}>
                      {r.label}
                    </th>
                    <td className={cell}>{r.expected}</td>
                    <td className={`${cell} ${r.wrong ? 'bg-[#fdeae4] font-bold' : ''}`}>
                      {r.got}
                      {r.wrong && <span className="sr-only"> (wrong)</span>}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
            {c.verdict && (
              <p className="my-4.5 rounded bg-[#fff3d9] px-4 py-3 text-[#6b4700]">
                <b>{c.verdict}</b> {c.comment}
              </p>
            )}
          </>
        )}
      </Loaded>
    </Layout>
  )
}
