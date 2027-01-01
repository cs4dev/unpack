import type { UseQueryResult } from '@tanstack/react-query'
import { type ReactNode, useLayoutEffect, useState } from 'react'

export const cell = 'border-b border-line px-1 py-3 text-left align-top sm:px-2'
export const link = 'text-brand underline underline-offset-4 hover:text-brand-strong hover:decoration-2 cursor-pointer'
export const tag = 'mb-3.5 font-mono text-xs font-bold tracking-[.09em] text-brand-strong uppercase'
export const button =
  'inline-flex min-h-11 items-center rounded-lg border border-brand bg-brand px-4 font-semibold text-white cursor-pointer hover:border-brand-strong hover:bg-brand-strong'
export const note = 'my-4.5 rounded px-4 py-3'
export const warn = `${note} bg-[#fff3d9] text-[#6b4700]`
export const row =
  'flex w-full cursor-pointer flex-col justify-between gap-x-5 gap-y-0.5 border-b border-line px-1.5 py-4 text-left font-medium hover:border-brand hover:bg-brand-soft hover:text-brand lg:flex-row'

// Starts a page that has no address of its own at the top. void: newer browsers return a promise,
// which React would take for a clean-up.
export const useTop = () => useLayoutEffect(() => void window.scrollTo(0, 0), [])

export const Title = ({ children }: { children: ReactNode }) => (
  <h1 className="mb-4 text-[clamp(32px,3.2vw,46px)] leading-[1.12] font-bold tracking-[-.045em] text-balance">{children}</h1>
)

export const Subtitle = ({ children }: { children: ReactNode }) => (
  <h2 className="mt-7 mb-3.5 text-[19px] font-bold tracking-tight">{children}</h2>
)

// Shows that something is loading, or that it failed with a way to try again.
export function Loaded<T>({ query, what, children }: { query: UseQueryResult<T>; what: string; children: (data: T) => ReactNode }) {
  if (query.isPending) return <p role="status">Loading…</p>
  if (query.isError)
    return (
      <div role="alert">
        <p>{what} could not be loaded.</p>
        <button type="button" onClick={() => query.refetch()} className={`${button} mt-3`}>
          Try again
        </button>
      </div>
    )
  return children(query.data)
}

export function Code({ children }: { children: string }) {
  const [result, setResult] = useState('')
  const copy = () =>
    navigator.clipboard.writeText(children).then(
      () => setResult('Copied'),
      () => setResult('Could not copy. Select the text instead.'),
    )
  return (
    <>
      <pre className="rounded-lg bg-soft px-3.5 py-3 font-mono text-[13px] leading-normal wrap-anywhere whitespace-pre-wrap">{children}</pre>
      <p className="mt-1.5 text-[13px]">
        <button type="button" onClick={copy} className={`${link} min-h-11`}>
          Copy SQL
        </button>
        <span role="status" className="ml-3 text-muted">
          {result}
        </span>
      </p>
    </>
  )
}
