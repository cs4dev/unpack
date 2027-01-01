import { useMutation, useQueryClient } from '@tanstack/react-query'
import { type ComponentProps, type FormEvent, type ReactNode, useEffect, useRef, useState } from 'react'
import { Link, useNavigate } from 'react-router'
import examples from '../../server/internal/ask/saved.json'
import { type AskError, ask, type Result, type Step } from './api'
import { Layout } from './Layout'
import { button, link, row, Subtitle, Title } from './ui'

const first = examples[0]?.question ?? ''

// Sends a question or a choice and opens the result. Leaving the page stops the work.
export function useAsk() {
  const [steps, setSteps] = useState<Step[]>([])
  const running = useRef<AbortController>(null)
  const client = useQueryClient()
  const navigate = useNavigate()
  useEffect(() => () => running.current?.abort(), [])
  const mutation = useMutation<Result, AskError | Error, { path: string; body: object }>({
    mutationFn: ({ path, body }) => {
      running.current?.abort()
      running.current = new AbortController()
      setSteps([])
      return ask(path, body, (s) => setSteps((all) => [...all, s]), running.current.signal)
    },
    onSuccess: (result) => {
      client.setQueryData(['answer', result.id], result)
      navigate(`/answers/${result.id}`, { state: { asked: true } })
    },
  })
  const cancel = () => {
    running.current?.abort()
    mutation.reset()
  }
  return { ...mutation, steps, cancel }
}

// What a page with a question field needs. While screen is set, the page shows that instead of itself.
export function useQuestion() {
  const [question, setQuestion] = useState(first)
  const asking = useAsk()
  const send = (text: string) => {
    setQuestion(text)
    asking.mutate({ path: '/questions', body: { question: text } })
  }
  let screen: ReactNode = null
  if (asking.isPending || asking.isSuccess) screen = <Working question={question} steps={asking.steps} onCancel={asking.cancel} />
  else if (asking.isError && asking.error.message === 'limit') screen = <Limit />
  else if (asking.isError) screen = <Unavailable question={question} code={asking.error.message} onRetry={() => send(question)} />

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (question.trim()) send(question)
  }
  const field: ComponentProps<'textarea'> = {
    maxLength: 300,
    required: true,
    value: question,
    onChange: (e) => setQuestion(e.target.value),
    onFocus: (e) => question === first && e.target.select(),
    onKeyDown: (e) => {
      if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) submit(e)
    },
  }
  return { send, submit, field, screen }
}

export function AskPage() {
  const { send, submit, field, screen } = useQuestion()
  if (screen) return screen
  return (
    <Layout title="Ask" width="narrow">
      <Title>What changed in your district?</Title>
      <p className="max-w-[68ch] text-muted">
        Ask about food and grocery orders, GMV (gross merchandise value), vouchers, delivery time, opening hours or stock. Every number comes with a
        receipt.
      </p>
      <form
        onSubmit={submit}
        className="mt-5 mb-7 flex items-center gap-2 rounded-xl border border-[#bfbac3] p-1.5 shadow-[0_6px_24px_#4c1b3410] focus-within:border-brand focus-within:ring-1 focus-within:ring-brand lg:p-3"
      >
        <textarea
          aria-label="Your question"
          rows={1}
          {...field}
          className="field-sizing-content min-h-11 min-w-0 flex-1 resize-none border-0 bg-transparent p-2 outline-0"
        />
        <button type="submit" className={button}>
          Ask
        </button>
      </form>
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

const marks = {
  done: 'left-2 top-4 h-2.5 w-1.5 rotate-45 border-r-2 border-b-2 border-[#12654d]',
  now: 'left-1 top-4 size-3 rounded-full border-2 border-brand border-t-transparent motion-safe:animate-spin',
  next: 'left-1 top-4 size-3 rounded-full border-2 border-line',
}

export function Working({ question, steps, onCancel }: { question: string; steps: Step[]; onCancel?: () => void }) {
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
      <p className="mb-7 border-b border-line pb-4 text-muted">{question}</p>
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
