// Reads JSON from the server. A missing page is told apart from a failure.
export class NotFoundError extends Error {}

// The site password was changed, or the month is over. Loading the page again asks for it.
const checkDoor = (res: Response) => {
  if (res.status === 401) location.reload()
}

export async function get<T>(path: string): Promise<T> {
  const res = await fetch(`/api${path}`)
  checkDoor(res)
  if (res.status === 404) throw new NotFoundError(path)
  if (!res.ok) throw new Error(`${path} failed: ${res.status}`)
  return res.json()
}

export const unlessMissing = (failures: number, error: Error) => !(error instanceof NotFoundError) && failures < 3

// Lets the browser in for 30 days. The error's message is the server's code, or "failed".
export async function signIn(password: string) {
  const res = await fetch('/api/session', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ password }) })
  if (!res.ok) throw new Error((await res.json().catch(() => ({}))).error ?? 'failed')
}

export async function signOut() {
  const res = await fetch('/api/session', { method: 'DELETE' })
  if (!res.ok) throw new Error('failed')
}

// Says whether an answer was right. A later vote replaces the earlier one.
export async function sendVote(id: string, vote: { right: boolean; comment?: string }) {
  const res = await fetch(`/api/answers/${encodeURIComponent(id)}/vote`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(vote),
  })
  checkDoor(res)
  if (!res.ok) throw new Error('failed')
}

// A question could not be answered. The code comes from the server, or is "failed".
export class AskError extends Error {}

// Sends a question, a choice or a search for the reason. The reply has one JSON object per line:
// each step as it is done, then the result.
export async function ask<S extends object, R>(path: string, body: object, onStep: (step: S) => void, signal: AbortSignal): Promise<R> {
  const res = await fetch(`/api${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    signal,
  })
  checkDoor(res)
  if (!res.ok || !res.body) {
    const reply = await res.json().catch(() => ({}))
    throw new AskError(reply.error ?? 'failed')
  }
  const reader = res.body.pipeThrough(new TextDecoderStream()).getReader()
  for (let rest = ''; ; ) {
    const { done, value } = await reader.read()
    const lines = (rest + (value ?? '')).split('\n')
    rest = lines.pop() ?? ''
    for (const line of lines) {
      const message: S | { result: R } | { error: string } = JSON.parse(line)
      if ('result' in message) return message.result
      if ('error' in message) throw new AskError(message.error)
      onStep(message)
    }
    if (done) throw new AskError('failed') // cut off before the result
  }
}

export type Metric = {
  id: string
  name: string
  counts: string
  owner: string
  summary: string
  rules: { name: string; text: string }[]
}

export type MetricDetail = Metric & { code: string }

// The last full test run. Costs are in billionths of a US dollar.
export type EvalCase = { id: string; question: string; passed: boolean; note?: string; verdict?: string; comment?: string }
export type EvalDetail = EvalCase & { rows: { label: string; expected: string; got: string; wrong: boolean }[] }
export type EvalRun = {
  ran_at: string
  passed: number
  total: number
  before?: number
  ships: boolean
  groups: { id: string; name: string; passed: number; total: number; needed: number; before?: number }[]
  half_ms: number
  most_ms: number
  cost_nanousd: number
  cases: EvalCase[]
}

// A sentence is made of pieces. A figure names the receipt behind it.
export type Piece = { kind: 'text' | 'name' | 'date' | 'figure'; text: string; receipt?: string }
export type Line = Piece[]
export type Row = { name: Line; before?: Piece; after: Piece; change?: Piece }
export type Table = { rows: Row[] }
export type Checked = { topic: string; question: string; scope: Line; before: Piece; after: Piece; change: Piece; moved: boolean }
export type Receipt = {
  id: string
  metric: string
  name: string
  summary: string
  filters: string
  dates: string
  data_up_to: string
  left_out?: string
  complete: boolean
  rows: number
  sql: string
  working?: { label: string; text: string }[]
  table?: Table
}
export type Answer = {
  status: 'ready' | 'late' | 'held'
  plan: { kind: 'lookup' | 'explain'; metric: string; service?: 'food' | 'groceries'; dates: { from: string; to: string } }
  headline: Line
  lead: Line[]
  caveat?: Line
  days?: { period: 'before' | 'after'; day: string; value: Piece }[]
  marker?: { day: string; label: Line; receipt: string }
  sellers?: Table
  services?: Table
  made_of?: Table
  checked?: Checked[]
  passed: string[] | null
  receipts: Receipt[]
  // The days that are not counted because a district's data is late, and the dates that are.
  left_out?: { title: Line; text: Line; days: string[]; counted: Line }
}
export type Result = {
  id: string
  question: string
  kind: 'answer' | 'clarify' | 'refuse'
  understood?: Line
  answer?: Answer
  choices?: { id: string; name: string; text: string }[]
  chosen?: { name: string; from: string }
  reason?: string
  suggestions?: { id: string; question: string }[]
  why?: boolean // whether "Find out why" can look for a reason
  follow?: boolean // whether a follow-up can build on this
  follow_ups?: { question: string; note: string }[]
  // For a follow-up: the questions before it, and what it changed and kept of the last one, or what
  // is remembered when it does not say what to change.
  earlier?: { id: string; question: string }[]
  changed?: string
  kept?: string
  memory?: { label: string; text: string }[]
}
export type Step = { step: 'understood' | 'measured' | 'split'; understood?: Line }

// What "Find out why" found. Only the first step has the question.
export type WhyStep = { question?: string; done: Line; found: Line }
export type Note = {
  id: number
  title: string
  from: string
  role: string
  written: string
  about: string[]
  body: string
  quotes: string[]
  checks: string[]
}
export type Reason = {
  question: string
  found: boolean
  headline: string
  lead: Line
  sellers: { name: string; change: Line; title?: string; quote?: string; note?: number; source?: string }[]
  caveat?: string
  ruled_out?: { quote: string; source: string; why: Line }[]
  steps: WhyStep[]
  ask?: string
  notes?: Note[]
  receipts?: Receipt[]
}

// The map. Orders are for the complete days of the week: 7, or fewer when a district's data is late.
// Without a complete day there are none. An hour without data is null.
export type DistrictWeek = {
  name: string
  days: number
  counted?: string
  left_out?: string
  data_until?: string
  orders?: number
  before?: number
  change?: string
  moved: boolean
  question: string
}
export type MapWeek = { week: { from: string; to: string }; districts: DistrictWeek[] }
export type MapDay = { day: string; districts: { name: string; data_until?: string; hours: (number | null)[] }[] }
// Without complete data a store has a position only. In a single day there is nothing before.
export type Store = { name: string; lat: number; lon: number; orders?: number; before?: number }
export type MapStores = { complete: boolean; stores: Store[]; unassigned: number }
export type Place = { kind: 'district' | 'food' | 'groceries'; name: string; district: string }

// How the site was used: totals only. The latest week comes first. Costs are in billionths of a US dollar.
export type Tally = { label: string; count: number }
export type UsageDay = { day: string; typed: number; picked: number }
export type UsageWeek = { from: string; to: string; visits: number; back: number; questions: number; votes: number; right: number; cost_nanousd: number }
export type Usage = {
  since: string
  from: string
  to: string
  total: UsageWeek
  days: UsageDay[]
  weeks: UsageWeek[]
  outcomes: Tally[]
  about: Tally[]
  refused: Tally[]
  why: Tally[]
}
