import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router'
import { type Answer, get, type Result } from './api'
import { Layout } from './Layout'
import { Sentence } from './Sentence'
import { button, link, Loaded, tag } from './ui'

const sample = 'tampines-food-orders'

export function Welcome() {
  const query = useQuery({ queryKey: ['answer', sample], queryFn: () => get<Result>(`/answers/${sample}`), staleTime: Number.POSITIVE_INFINITY })
  return (
    <Layout title="Start" width="wide">
      <div className="grid items-center gap-x-[5%] gap-y-6 lg:-mt-4 lg:grid-cols-[1fr_1.08fr]">
        <div>
          <h1 className="mb-4 text-[clamp(36px,11vw,56px)] leading-[1.03] font-bold tracking-[-.062em] lg:text-[clamp(42px,5.25vw,68px)]">
            Ask a question.
            <br />
            Get an answer
            <br />
            <em className="font-serif font-normal tracking-[-.05em] text-brand">with receipts.</em>
          </h1>
          <p className="max-w-[44ch] text-lg text-muted">
            Ask about food and grocery delivery in plain English. Open any highlighted number to check how it was calculated.
          </p>
          <p className="mt-7 flex flex-wrap items-center gap-x-6 gap-y-3">
            <Link to="/ask" className={`${button} px-6 text-[17px]`}>
              Try the demo
            </Link>
            <Link to="/tests" className={link}>
              How it’s tested
            </Link>
          </p>
        </div>
        <div className="rounded-[22px] bg-[#ffedf5] bg-[radial-gradient(#eac3d5_.9px,transparent_1px)] bg-size-[14px_14px] px-3.5 py-6 lg:px-[9%] lg:py-10">
          <div className="border-t-4 border-brand bg-white px-4 py-5 drop-shadow-[0_12px_15px_#79264619] lg:p-7.5">
            <p className={tag}>Sample answer</p>
            <h2 className="mb-3 text-[21px] leading-tight font-bold tracking-tight lg:text-2xl">Why did food orders drop in Tampines last week?</h2>
            <Loaded query={query} what="The sample answer">
              {(result) => (result.answer?.status === 'ready' ? <Paper answer={result.answer} /> : <p>The sample answer is not ready.</p>)}
            </Loaded>
          </div>
        </div>
      </div>
      <p className="mt-6.5 text-center text-sm text-muted">AI selects the metric, filters and dates. Code writes the SQL and calculates every figure.</p>
    </Layout>
  )
}

function Paper({ answer }: { answer: Answer }) {
  const total = answer.sellers?.rows.at(-1)
  const receipt = answer.receipts[0]
  const share = answer.lead[1]
  if (!total?.before || !total.change || !receipt || !share) return null
  const size = (text: string) => Number(text.replace(/\D/g, ''))
  const [after, before] = answer.receipts[0]?.dates.replaceAll(' 2026', '').split(', against ') ?? []
  const bars = [
    { dates: before, figure: total.before, colour: 'bg-[#a5a6bd]' },
    { dates: after, figure: total.after, colour: 'bg-brand' },
  ]
  return (
    <>
      <p>
        <Sentence line={share} id={sample} /> Their hours online fell too, but the data can’t tell us why.
      </p>
      {bars.map((b) => (
        <div key={b.dates} className="mt-2 grid grid-cols-[92px_1fr_64px] items-center gap-2 text-sm tabular-nums">
          <span>{b.dates}</span>
          <span className={`h-3.5 rounded-xs ${b.colour}`} style={{ width: `${(100 * size(b.figure.text)) / size(total.before?.text ?? '')}%` }} />
          <span>
            <Sentence line={[b.figure]} id={sample} />
          </span>
        </div>
      ))}
      <hr className="my-5.5 border-t-2 border-dashed border-line" />
      <p className={tag}>Receipt · {receipt.name}</p>
      <p className="mb-3">{receipt.summary}</p>
      <b>
        {total.after.text} − {total.before.text} = {total.change.text} orders
      </b>
      <p className="mt-1 mb-3 text-[13px] text-muted">Complete through {receipt.data_up_to}</p>
      <Link to={`/answers/${sample}/receipts/${receipt.id}`} className={link}>
        Open receipt and SQL →
      </Link>
    </>
  )
}
