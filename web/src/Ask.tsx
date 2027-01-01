import { useMutation, useQueryClient } from '@tanstack/react-query'
import { type FormEvent, useEffect, useRef, useState } from 'react'
import { Link, useNavigate } from 'react-router'
import examples from '../../server/internal/ask/saved.json'
import { ask, type Result, type Step } from './api'
import { Layout } from './Layout'
import { button, link, row, Subtitle, Title, useTop } from './ui'

const first = examples[0]?.question ?? ''

// Sends something to the server and hears about each step. Leaving the page stops the work.
export function useSteps<S extends object, R>(onSuccess: (result: R) => void) {
  const [steps, setSteps] = useState<S[]>([])
  const running = useRef<AbortController>(null)
  useEffect(() => () => running.current?.abort(), [])
  const mutation = useMutation<R, Error, { path: string; body: object }>({
    mutationFn: ({ path, body }) => {
      running.current?.abort()
      running.current = new AbortController()
      setSteps([])
      return ask<S, R>(path, body, (s) => setSteps((all) => [...all, s]), running.current.signal)
    },
    onSuccess,
  })
  const cancel = () => {
    running.current?.abort()
    mutation.reset()
  }
  return { ...mutation, steps, cancel }
}

// Sends a question or a choice and opens the result.
export function useAsk() {
  const client = useQueryClient()
  const navigate = useNavigate()
  return useSteps<Step, Result>((result) => {
    client.setQueryData(['answer', result.id], result)
    navigate(`/answers/${result.id}`, { state: { asked: true } })
  })
}

export function AskPage() {
  const [question, setQuestion] = useState(first)
  const asking = useAsk()
  const send = (text: string) => {
    setQuestion(text)
    asking.mutate({ path: '/questions', body: { question: text } })
  }
  if (asking.isPending || asking.isSuccess) return <Working question={question} steps={asking.steps} onCancel={asking.cancel} />
  if (asking.isError && asking.error.message === 'limit') return <Limit />
  if (asking.isError) return <Unavailable question={question} code={asking.error.message} onRetry={() => send(question)} />

  return (
    <Layout title="Ask" width="narrow">
      <Title>What changed in your district?</Title>
      <p className="max-w-[68ch] text-muted">
        Ask about food and grocery orders, GMV (gross merchandise value), vouchers, delivery time, opening hours or stock. Every number comes with a
        receipt.
      </p>
      <QuestionBox label="Your question" value={question} onChange={setQuestion} onSend={send} selectFirst={question === first} />
      <Subtitle>Try a question</Subtitle>
      <div className="border-t border-line">
        {examples.map((e) => (
          <button key={e.id} type="button" onClick={() => send(e.question)} className={row}>
            {e.question}
            <span className="text-sm font-normal text-muted lg:text-right">{e.note}</span>
          </button>
        ))}
      </div>
      <p className="mt-4 text-[13px] text-muted">
        You can ask 10 questions a day. They are read by an AI service and saved to improve the demo, so leave out personal details.
      </p>
    </Layout>
  )
}

// Where a question is typed. Enter sends it, Shift and Enter start a new line.
type Box = { label: string; value: string; placeholder?: string; onChange: (text: string) => void; onSend: (text: string) => void; selectFirst?: boolean }

export function QuestionBox({ label, value, placeholder, onChange, onSend, selectFirst }: Box) {
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (value.trim()) onSend(value)
  }
  return (
    <form
      onSubmit={submit}
      className="mt-5 mb-7 flex items-center gap-2 rounded-xl border border-[#bfbac3] p-1.5 shadow-[0_6px_24px_#4c1b3410] focus-within:border-brand focus-within:ring-1 focus-within:ring-brand lg:p-3"
    >
      <textarea
        aria-label={label}
        placeholder={placeholder}
        rows={1}
        maxLength={300}
        required
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onFocus={(e) => selectFirst && e.target.select()}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) submit(e)
        }}
        className="field-sizing-content min-h-11 min-w-0 flex-1 resize-none border-0 bg-transparent p-2 outline-0 placeholder:text-muted"
      />
      <button type="submit" className={button}>
        Ask
      </button>
    </form>
  )
}

// The question at the top of a page, below the ones it builds on, with a way to start again.
export function Asked({ question, earlier = [], fresh = true }: { question: string; earlier?: Result['earlier']; fresh?: boolean }) {
  return (
    <div className="mb-7 flex flex-col-reverse justify-between gap-x-6 gap-y-3 border-b border-line pb-4 text-muted lg:flex-row">
      {earlier.length === 0 ? (
        <p className="min-w-0 wrap-anywhere">{question}</p>
      ) : (
        <ol className="grid min-w-0 gap-1.5 wrap-anywhere">
          {earlier.map((e) => (
            <li key={e.id}>
              <Link to={`/answers/${e.id}`} className={link}>
                {e.question}
              </Link>
            </li>
          ))}
          <li aria-current="true" className="font-semibold text-ink">
            {question}
          </li>
        </ol>
      )}
      {fresh && (
        <Link to="/ask" className={`${link} shrink-0 self-end lg:self-start`}>
          New question
        </Link>
      )}
    </div>
  )
}

export const marks = {
  done: 'left-2 top-4 h-2.5 w-1.5 rotate-45 border-r-2 border-b-2 border-[#12654d]',
  now: 'left-1 top-4 size-3 rounded-full border-2 border-brand border-t-transparent motion-safe:animate-spin',
  next: 'left-1 top-4 size-3 rounded-full border-2 border-line',
}

type Progress = { question: string; earlier?: Result['earlier']; steps: Step[]; onCancel?: () => void }

export function Working({ question, earlier, steps, onCancel }: Progress) {
  useTop()
  const understood = steps.find((s) => s.step === 'understood')?.understood
  const list = [
    understood ? (
      <>
        Understood as {understood.map((p, i) => (p.kind === 'name' ? <b key={i}>{p.text}</b> : p.text))}
      </>
    ) : (
      'Reading the question'
    ),
    'Measuring the dates asked about',
    'Splitting the change into its parts',
    'Checking that the parts add up to the total',
  ]
  return (
    <Layout title="Checking the numbers" width="narrow">
      <Asked question={question} earlier={earlier} fresh={false} />
      <Title>Checking the numbers</Title>
      <ul className="my-5" role="status">
        {list.map((text, i) => {
          const state = i < steps.length ? 'done' : i === steps.length ? 'now' : 'next'
          return (
            <li key={i} className={`relative py-3 pl-7.5 ${state === 'next' ? 'text-muted' : ''}`}>
              <span aria-hidden="true" className={`absolute ${marks[state]}`} />
              {text}
              <span className="sr-only">{state === 'done' ? ' (done)' : ''}</span>
            </li>
          )
        })}
      </ul>
      {onCancel && (
        <button type="button" onClick={onCancel} className="min-h-11 cursor-pointer rounded-lg border border-line px-4 font-semibold hover:border-muted">
          Cancel
        </button>
      )}
    </Layout>
  )
}

export function Unavailable({ question, code, onRetry }: { question: string; code: string; onRetry: () => void }) {
  const ai = code === 'ai_unavailable'
  return (
    <Layout title={ai ? 'AI unavailable' : 'Something went wrong'} width="narrow">
      <div role="alert">
        <Title>{ai ? 'The AI service is unavailable' : 'Something went wrong'}</Title>
        <p>
          {ai
            ? 'Unpack can’t read new questions right now. Your question is still here. No query was run.'
            : 'The question could not be answered. It is still here.'}
        </p>
      </div>
      <p className="my-4.5 rounded bg-[#fff3d9] px-4 py-3 wrap-anywhere text-[#6b4700]">{question}</p>
      <button type="button" onClick={onRetry} className={button}>
        Try again
      </button>
      <p className="mt-4">
        <Link to="/ask" className={link}>
          Ask something else
        </Link>
      </p>
      <Subtitle>Still available</Subtitle>
      <div className="border-t border-line">
        <Link to="/answers/tampines-food-orders" className={row}>
          Previous Tampines answer and receipts →
        </Link>
        <Link to="/metrics" className={row}>
          Metric definitions →
        </Link>
        <Link to="/tests" className={row}>
          Latest test run →
        </Link>
      </div>
    </Layout>
  )
}

// The visitor, or everyone together, has used up today's questions. What needs no AI still works.
export function Limit() {
  return (
    <Layout title="Daily limit reached" width="narrow">
      <div role="alert">
        <Title>No more questions today</Title>
        <p>This demo allows 10 questions per visitor a day, and has a daily budget for everyone. Both start again at midnight, Singapore time.</p>
      </div>
      <Subtitle>Still available</Subtitle>
      <div className="border-t border-line">
        {examples.slice(0, 2).map((e) => (
          <Link key={e.id} to={`/answers/${e.id}`} className={row}>
            {e.question}
            <span className="text-sm font-normal text-muted">Saved answer</span>
          </Link>
        ))}
        <Link to="/metrics" className={row}>
          Metric definitions
        </Link>
        <Link to="/tests" className={row}>
          Latest test run
        </Link>
      </div>
    </Layout>
  )
}
