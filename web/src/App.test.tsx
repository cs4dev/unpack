import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { renderToString } from 'react-dom/server'
import { StaticRouter } from 'react-router'
import { afterEach, expect, test, vi } from 'vitest'
import { App } from './App'
import { Door } from './Door'
import { Limit, Unavailable, Working } from './Ask'
import { type Answer, ask, type Line, type Piece, type Reason, type Result, type Step } from './api'
import { gap } from './Chart'
import { cost, period } from './Usage'
import { groupPins, placeLabels } from './labels'
import { quoted, WhyStopped, WhyWorking } from './Why'

const render = (path: string, data: [unknown[], unknown][] = []) => {
  const client = new QueryClient()
  for (const [key, value] of data) client.setQueryData(key, value)
  return renderToString(
    <QueryClientProvider client={client}>
      <StaticRouter location={path}>
        <App />
      </StaticRouter>
    </QueryClientProvider>,
  )
}

const text = (t: string): Piece => ({ kind: 'text', text: t })
const figure = (t: string, receipt = 'total'): Piece => ({ kind: 'figure', text: t, receipt })
const date = (t: string): Piece => ({ kind: 'date', text: t })
const understood: Line = [{ kind: 'name', text: 'completed food orders' }, text(', '), date('23 to 29 Nov'), text(' against '), date('16 to 22 Nov')]
const receipt = {
  id: 'total',
  metric: 'completed_orders',
  name: 'Completed orders',
  summary: 'Orders delivered to the customer.',
  filters: 'Service is food.',
  dates: '23 to 29 Nov 2026, against 16 to 22 Nov 2026',
  data_up_to: 'Sun 29 Nov 2026, 23:59',
  complete: true,
  rows: 2,
  sql: 'SELECT 1;',
  working: [{ label: 'Change', text: '16,210 − 18,420 = −2,210' }],
  table: { rows: [{ name: [text('Total')], before: figure('18,420'), after: figure('16,210'), change: figure('−2,210') }] },
}
const ready: Answer = {
  status: 'ready',
  plan: { kind: 'explain', metric: 'completed_orders', service: 'food', dates: { from: '2026-11-23', to: '2026-11-29' } },
  headline: [text('Three restaurants make up most of the drop')],
  lead: [[text('Tampines had '), figure('16,210'), text(' orders.')], [text('Three restaurants make up '), figure('81%', 'sellers'), text(' of the fall.')]],
  caveat: [text('The data does not say why.')],
  days: [
    { period: 'before', day: '2026-11-16', value: figure('2,310') },
    { period: 'after', day: '2026-11-23', value: figure('2,290') },
  ],
  marker: { day: '2026-11-23', label: [text('Offline from '), date('Mon')], receipt: 'offline_days' },
  sellers: { rows: [{ name: [text('Tampines')], before: figure('18,420'), after: figure('16,210'), change: figure('−2,210') }] },
  checked: [
    { topic: 'delivery time', question: 'Was delivery slower?', scope: [text('Tampines')], before: figure('27 min'), after: figure('28 min'), change: figure('+1 min'), moved: false },
    { topic: 'voucher use', question: 'Were there fewer vouchers?', scope: [text('Tampines')], before: figure('22.1%'), after: figure('12.1%'), change: figure('−10.0 points'), moved: true },
  ],
  passed: ['Every day asked about is complete'],
  receipts: [receipt],
}
const show = (path: string, result: Partial<Result>) =>
  // React marks where one text ends and the next begins; readers do not see that.
  render(path, [[['answer', 'a'], { id: 'a', question: 'Why?', kind: 'answer', understood, ...result }]]).replaceAll('<!-- -->', '')

test('without the site password only the password page shows', () => {
  const at = (session?: { open: boolean }) => {
    const client = new QueryClient()
    if (session) client.setQueryData(['session'], session)
    return renderToString(
      <QueryClientProvider client={client}>
        <Door>the page asked for</Door>
      </QueryClientProvider>,
    )
  }
  expect(at()).toBe('')
  expect(at({ open: true })).toBe('the page asked for')
  const html = at({ open: false })
  expect(html).not.toContain('the page asked for')
  expect(html).toContain('type="password"')
  expect(html).toContain('aria-label="Show password"')
  expect(html).toContain('notes and figures are fictional')
})

test('pages offer to sign out when the site has a password', () => {
  for (const path of ['/ask', '/nowhere']) {
    expect(render(path, [[['session'], { open: true, password: true }]])).toContain('Sign out')
    expect(render(path, [[['session'], { open: true, password: false }]])).not.toContain('Sign out')
  }
})

test('the ask page offers the examples', () => {
  const html = render('/ask')
  expect(html).toContain('maxLength="300"')
  expect(html).toContain('You can ask 10 questions a day.')
  expect(html).toContain('Which restaurants in Punggol grew last week?')
  expect(html).toContain('Warns that data is late')
})

test('an answer links each figure to its receipt and says what it does not prove', () => {
  const html = show('/answers/a', { answer: ready })
  expect(html).toContain('href="/answers/a/receipts/total"')
  expect(html).toContain('What this does not prove.')
  expect(html).toContain('What the drop is made of')
  expect(html).toContain('Offline from Mon')
  expect(html).toMatch(/barely changed<\/h2><p>Delivery time\./)
  expect(html).toMatch(/Also changed in the same period<\/h2><p>Voucher use\./)
})

test('only an answer with figures asks whether it was right', () => {
  const asks = (result: Partial<Result>) => show('/answers/a', result).includes('Was this right?')
  expect(asks({ answer: ready })).toBe(true)
  expect(asks({ answer: { ...ready, plan: { ...ready.plan, kind: 'lookup' } } })).toBe(true)
  expect(asks({ answer: { ...ready, status: 'late' } })).toBe(false)
  expect(asks({ kind: 'refuse', reason: 'No.' })).toBe(false)
})

test('a receipt shows its arithmetic, query and checks', () => {
  const html = show('/answers/a/receipts/total', { answer: ready })
  expect(html).toContain('16,210 completed orders')
  expect(html).toContain('16,210 − 18,420 = −2,210')
  expect(html).toContain('SELECT 1;')
  expect(html).toContain('Every day asked about is complete')
  expect(show('/answers/a/receipts/nope', { answer: ready })).toContain('Page not found')
  expect(show('/answers/a/checked', { answer: ready })).toContain('Two other reasons were checked')
})

test('an answer offers follow-ups, and a follow-up says what it changed and kept', () => {
  const follow_ups = [{ question: 'And the week before?', note: 'Same district, groceries' }]
  const html = show('/answers/a', { answer: ready, follow: true, follow_ups, earlier: [{ id: 'q~food', question: 'The first one?' }], changed: 'groceries instead of food', kept: 'Tampines' })
  for (const part of ['Ask a follow-up', 'aria-label="Your follow-up"', 'And the week before?', 'href="/answers/q~food"', '<b class="text-ink">Changed:</b> groceries instead of food.', 'Kept:</b> Tampines.', 'New question'])
    expect(html).toContain(part)
  expect(show('/answers/a', { answer: ready, changed: 'all' })).toContain('Nothing was kept')
  const alone = show('/answers/a', { answer: ready })
  for (const part of ['Ask a follow-up', 'Kept', '<ol']) expect(alone).not.toContain(part)
})

test('a follow-up that is not clear shows what is remembered and keeps the words', () => {
  const html = show('/answers/a', { kind: 'refuse', reason: 'No.', follow: true, memory: [{ label: 'Number', text: 'completed orders' }], earlier: [{ id: 'q', question: 'Before?' }] })
  for (const part of ['I can’t tell what to change', 'Completed orders', '>Why?</textarea>', 'href="/answers/q"']) expect(html).toContain(part)
  expect(html).not.toContain('This data cannot tell you that')
})

test('asking back and refusing show no figure', () => {
  const back = show('/answers/a', { kind: 'clarify', choices: [{ id: 'net_gmv', name: 'Net GMV', text: 'After vouchers.' }] })
  expect(back).toContain('Which GMV do you mean?')
  expect(back).toContain('After vouchers.')
  const no = show('/answers/a', { kind: 'refuse', reason: 'It would be a guess.', suggestions: [{ id: 's', question: 'What about this?' }] })
  expect(no).toContain('It would be a guess.')
  expect(no).toContain('href="/answers/s"')
})

test('late and held-back answers say so', () => {
  const late = show('/answers/a', {
    answer: { ...ready, status: 'late', headline: [text('Yesterday is not complete yet')], lead: [[text('Data stops. A count would mislead.')], [figure('3,870')]] },
  })
  expect(late).toContain('<b>Data stops.</b> A count would mislead.')
  expect(late).toContain('See the receipt')
  const held = show('/answers/a', { answer: { ...ready, status: 'held', headline: [text('We held this answer back')], lead: [[text('They do not add up. They sum to '), figure('9')]] } })
  expect(held).toContain('We held this answer back')
  expect(held).not.toContain('What the drop is made of')
})

test('a chosen meaning can be changed', () => {
  const html = show('/answers/a', { answer: { ...ready, plan: { ...ready.plan, kind: 'lookup' } }, chosen: { name: 'net GMV', from: 'q' } })
  expect(html).toContain('You chose net GMV.')
  expect(html).toContain('href="/answers/q"')
})

const reason: Reason = {
  question: 'Why did these two restaurants go offline?',
  found: true,
  headline: 'Likely a power cut at one of the two',
  lead: [text('This comes from a note.')],
  sellers: [
    { name: 'Prata Corner', change: [figure('640', 'sellers'), text(' fewer orders.')], title: 'Power cut', quote: 'We cannot cook.', note: 7, source: 'Message from the restaurant, Wed 25 Nov, 12:05' },
    { name: 'Kopi Station 2', change: [figure('320', 'sellers'), text(' fewer orders.')] },
  ],
  caveat: 'Notes are what people wrote, not measurements.',
  ruled_out: [{ quote: 'Heavy rain.', source: 'Operations log', why: [text('Delivery time was '), figure('28 min')] }],
  steps: [{ question: 'Why did they go offline?', done: [text('Looked up when')], found: [text('Both on '), date('Wed 25 Nov')] }],
  notes: [{ id: 7, title: 'No power at Prata Corner', from: 'Prata Corner', role: 'message to support', written: 'Wed 25 Nov 2026, 12:05', about: ['Prata Corner'], body: 'No electricity. We cannot cook. <b>Sorry</b>', quotes: ['We cannot cook.'], checks: ['It comes from the restaurant itself'] }],
  receipts: [receipt],
}
test('an answer names the day it leaves out, above the chart and in it', () => {
  const day = (period: 'before' | 'after', day: string, n: string) => ({ period, day, value: figure(n) })
  const html = show('/answers/a', {
    answer: {
      ...ready,
      plan: { ...ready.plan, kind: 'lookup' },
      marker: undefined,
      days: [day('before', '2026-11-21', '4,107'), day('after', '2026-11-28', '3,870')],
      receipts: ready.receipts.map((r) => ({ ...r, left_out: 'Sun 29 Nov 2026.' })),
      left_out: { title: [date('Sun 29 Nov'), text(' is left out.')], text: [text('Data stops.')], days: ['2026-11-29'], counted: [date('23 to 28 Nov'), text(' against '), date('16 to 21 Nov')] },
    },
  })
  for (const part of ['<b>Sun 29 Nov is left out.</b> Data stops.', '<td>Left out</td>', '>Sun</text>', '23 to 28 Nov</span>', 'Sun 29 Nov 2026.', 'All days counted are complete.']) expect(html).toContain(part)
  expect(html).not.toContain('23 to 29 Nov</span>')
})

const showWhy = (path: string, change: Partial<Reason> = {}) =>
  render(`/answers/a/why${path}`, [
    [['answer', 'a'], { id: 'a', question: 'Why?', kind: 'answer', understood, answer: ready, why: true }],
    [['why', 'a'], { ...reason, ...change }],
  ]).replaceAll('<!-- -->', '')

test('only an answer that has something to look for offers to find out why', () => {
  expect(show('/answers/a', { answer: ready, why: true })).toContain('>Find out why</button>')
  expect(show('/answers/a', { answer: ready })).not.toContain('Find out why')
})

test('a reason quotes its note, says what it does not prove and what was ruled out', () => {
  const html = showWhy('')
  for (const part of [reason.headline, '640 fewer orders.', '“We cannot cook.”', 'href="/answers/a/why/notes/7"', 'No note gives a reason.', 'not measurements', 'Looked at, and ruled out', 'href="/answers/a/why/receipts/total"', 'See the 1 steps it took', 'Was this right?', 'href="/answers/a"'])
    expect(html).toContain(part)
  expect(showWhy('/receipts/total')).toContain('16,210 − 18,420 = −2,210')
  expect(showWhy('/receipts/total')).toContain('href="/answers/a/why"')
  expect(showWhy('/receipts/nope')).toContain('Page not found')
})

test('a note opens in full, with the quoted words marked', () => {
  const html = showWhy('/notes/7')
  expect(html).toMatch(/No electricity\. <mark[^>]*>We cannot cook\.<\/mark> &lt;b&gt;Sorry/)
  for (const part of ['<b>Prata Corner</b>, message to support', 'It comes from the restaurant itself', 'Back to the reason']) expect(html).toContain(part)
  expect(showWhy('/notes/8')).toContain('Page not found')
  expect(quoted('ab cd', ['ab ', 'b cd'])).toEqual([{ text: 'ab cd', quoted: true }])
})

test('without a reason the page says what was searched and who could know', () => {
  const html = showWhy('', { found: false, headline: 'No note says why', ask: 'the two restaurants', ruled_out: undefined })
  for (const part of ['No note says why', 'What was searched', 'Looked up when: Both on Wed 25 Nov', 'Who could know:</b> the two restaurants.']) expect(html).toContain(part)
  expect(html).not.toContain('Was this right?')
  expect(html).not.toContain('What this does not prove')
})

test('a search shows each step, and when cut short what was done', () => {
  const nothing = () => {}
  const now = inRouter(<WhyWorking question="Q?" steps={reason.steps} onCancel={nothing} />)
  for (const part of ['Why did they go offline?', 'Looked up when', 'Choosing the next step…', 'Cancel']) expect(now).toContain(part)
  const cut = inRouter(<WhyStopped question="Q?" steps={reason.steps} code="ai_unavailable" onRetry={nothing} onBack={nothing} />)
  for (const part of ['The AI service stopped responding after 1 step.', 'still right', 'Looked up when', 'Try again', 'Back to the numbers']) expect(cut).toContain(part)
  expect(inRouter(<WhyStopped question="Q?" steps={[]} code="failed" onRetry={nothing} onBack={nothing} />)).toContain('Something went wrong. The numbers')
})

const inRouter = (page: React.ReactNode) =>
  renderToString(
    <QueryClientProvider client={new QueryClient()}>
      <StaticRouter location="/ask">{page}</StaticRouter>
    </QueryClientProvider>,
  ).replaceAll('<!-- -->', '')

test('the working page shows how the question was understood', () => {
  const html = inRouter(<Working question="Why?" steps={[{ step: 'understood', understood }]} onCancel={() => {}} />)
  expect(html).toContain('Understood as <b>completed food orders</b>, 23 to 29 Nov')
  expect(html).toContain('Cancel')
})

test('when the AI is unavailable the question is kept and other pages are offered', () => {
  const html = inRouter(<Unavailable question="My question?" code="ai_unavailable" onRetry={() => {}} />)
  for (const part of ['The AI service is unavailable', 'My question?', 'Try again', 'href="/answers/tampines-food-orders"', 'href="/metrics"'])
    expect(html).toContain(part)
})

test('at the daily limit, saved answers and metrics are offered', () => {
  const html = inRouter(<Limit />)
  for (const part of ['No more questions today', 'midnight, Singapore time', 'href="/answers/tampines-food-orders"', 'href="/answers/woodlands-grocery-orders"', 'href="/metrics"'])
    expect(html).toContain(part)
})

test('the test page puts failures first and shows whether the version may ship', () => {
  const run = {
    ran_at: '2026-12-31T20:00:00Z', passed: 1, total: 2, before: 2, ships: false, half_ms: 1118, most_ms: 2152, cost_nanousd: 339688,
    groups: [{ id: 'number', name: 'Gives the right number', passed: 1, total: 2, needed: 2, before: 2 }],
    cases: [{ id: 'bad', question: 'Failed?', passed: false, note: 'Wrong dates' }, { id: 'good', question: 'Passed?', passed: true }],
  }
  const html = render('/tests', [[['evals'], run]]).replaceAll('<!-- -->', '')
  for (const part of ['1 Jan 2027', 'href="/tests/bad"', 'Wrong dates', '1 of 2 test questions passed', 'The run before passed 2.', 'is not allowed to ship', 'under 1.2 seconds', 'under 2.2 seconds', 'US$0.0003'])
    expect(html).toContain(part)
  expect(html.indexOf('Failed?')).toBeLessThan(html.indexOf('Passed?'))
  const clean = render('/tests', [[['evals'], { ...run, before: undefined, ships: true, cases: run.cases.slice(1) }]])
  expect(clean).toContain('No question failed in this run.')
  expect(clean).not.toContain('Run before')
})

test('a failed test question shows what was expected and what went wrong', () => {
  const rows = [{ label: 'Dates', expected: 'Sat 28 to Sun 29 Nov', got: 'Mon 23 to Sun 29 Nov', wrong: true }]
  const html = render('/tests/bad', [[['evals', 'bad'], { id: 'bad', question: 'Q?', passed: false, verdict: 'Misread.', comment: 'Why.', rows }]])
  for (const part of ['Failed case', 'Sat 28 to Sun 29 Nov', '(wrong)', 'Misread.', 'href="/tests"']) expect(html).toContain(part)
})

afterEach(() => vi.unstubAllGlobals())

// Sends the reply in pieces that do not match its lines, as a network may.
const reply = (body: string, status = 200) => {
  const bytes = new TextEncoder().encode(body)
  const stream = new ReadableStream({
    start(c) {
      for (let i = 0; i < bytes.length; i += 7) c.enqueue(bytes.slice(i, i + 7))
      c.close()
    },
  })
  vi.stubGlobal('fetch', async () => new Response(stream, { status }))
  const steps: Step[] = []
  return { steps, result: ask<Step, Result>('/questions', {}, (s) => steps.push(s), new AbortController().signal) }
}

test('a reply is read step by step', async () => {
  const good = reply('{"step":"understood"}\n{"step":"measured"}\n{"result":{"id":"−2,210"}}\n')
  expect(await good.result).toEqual({ id: '−2,210' })
  expect(good.steps.map((s) => s.step)).toEqual(['understood', 'measured'])
  await expect(reply('{"step":"understood"}\n{"error":"failed"}\n').result).rejects.toThrow('failed')
  await expect(reply('{"step":"understood"}\n').result).rejects.toThrow('failed')
  await expect(reply('{"error":"ai_unavailable"}', 503).result).rejects.toThrow('ai_unavailable')
  await expect(reply('<html>bad gateway', 502).result).rejects.toThrow('failed')
})

test('the chart has round grid lines', () => {
  expect([3150, 420, 7, 1, 98000].map(gap)).toEqual([1000, 200, 2, 0.5, 50000])
})

test('an unknown address shows "not found" with a way back', () => {
  const html = render('/nope')
  expect(html).toContain('Page not found')
  expect(html).toContain('href="/"')
})

const orders = {
  id: 'completed_orders',
  name: 'Completed orders',
  counts: 'Orders delivered to the customer',
  owner: 'Operations',
  summary: 'Counted on the day they were placed.',
  rules: [{ name: 'Left out', text: 'Cancelled orders and test orders' }],
}

test('the metrics page lists metrics and links to each, from the navigation', () => {
  expect(render('/ask')).toContain('href="/metrics"')
  const html = render('/metrics', [[['metrics'], { metrics: [orders] }]])
  expect(html).toContain('href="/metrics/completed_orders"')
  expect(html).toContain('Orders delivered to the customer')
  expect(html).toContain('Sample data')
})

test('a metric page shows its rules and its code', () => {
  const html = render('/metrics/completed_orders', [[['metrics', 'completed_orders'], { ...orders, code: 'CREATE VIEW x' }]])
  expect(html).toContain('Cancelled orders and test orders')
  expect(html).toContain('CREATE VIEW x')
  expect(html).toContain('Copy SQL')
  expect(html).toContain('href="/metrics"')
})

const week = {
  week: { from: '2026-11-23', to: '2026-11-29' },
  districts: [
    { name: 'Bedok', days: 6, counted: 'Mon 23 to Sat 28 Nov', left_out: 'Sun 29 Nov is left out', orders: 21060, before: 20116, change: '+4.7%', data_until: '2026-11-29T18:00:00+08:00', moved: false, question: 'How did food orders change in Bedok last week?' },
    { name: 'Tampines', days: 7, orders: 16210, before: 18420, change: '−12.0%', moved: true, question: 'Why did food orders drop in Tampines last week?' },
  ],
}
const hours = (late: number) => Array.from({ length: 24 }, (_, h) => (h < late ? h * 10 : null))
const sunday = { day: '2026-11-29', districts: [{ name: 'Bedok', data_until: '2026-11-29T18:00:00+08:00', hours: hours(18) }, { name: 'Tampines', hours: hours(24) }] }
const stores = { complete: true, unassigned: 243, stores: [{ name: 'Gone', lat: 1.35, lon: 103.94, orders: 0, before: 830 }, { name: 'Grew', lat: 1.36, lon: 103.95, orders: 90, before: 1 }] }
const mapAt = (query: string) =>
  render(`/map${query}`, [[['map', 'food'], week], [['map', 'food', '2026-11-29'], sunday], [['map', 'food', 'stores', 'Tampines', undefined], stores]]).replaceAll('<!-- -->', '')

test('the map page has every figure in a table, its labels and the question to ask', () => {
  const html = mapAt('')
  for (const part of ['<td class="border-b border-line px-1 py-3 text-left align-top sm:px-2 text-right tabular-nums">16,210</td>', '−12.0%', 'Gone', '−830', 'Why did food orders drop in Tampines last week?', 'Sample data', 'OneMap © contributors | Singapore Land Authority', 'not live orders', 'aria-keyshortcuts="F"'])
    expect(html).toContain(part)
  expect(html).not.toContain('Grew') // it moved the other way
  expect(html).toContain('href="/map"')
})

test('a late district names the missing day in the week, and has no figure in the hour', () => {
  const late = mapAt('?district=Bedok')
  for (const part of ['<b>21,060</b> completed food orders from Mon 23 to Sat 28 Nov, <b>+4.7%</b> against the same days the week before', '<b>Sun 29 Nov is left out.</b> Data stops at 18:00 that day.', 'Mon 23 to Sat 28 Nov. Sun 29 Nov is left out</span>'])
    expect(late).toContain(part)
  const day = mapAt('?district=Bedok&show=day')
  expect(day).toContain('No data from 18:00.')
  expect(day).toContain('>190</td>') // Tampines at 19:00
  expect(day).toContain('Sun 29 Nov, 19:00')
  expect(day).toContain('>Play</button>')
})

test('labels do not overlap, and the selected district always has one', () => {
  const anchors = [{ name: 'a', x: 300, y: 200 }, { name: 'b', x: 310, y: 205 }, { name: 'c', x: 305, y: 198 }, { name: 'd', x: 302, y: 202 }, { name: 'away', x: -50, y: 10 }]
  const wanted = ['a', 'away', 'b', 'c', 'd'].map((name) => ({ name, text: name, width: 120 }))
  const placed = placeLabels(wanted, anchors, 800, 500)
  expect(placed[0]?.name).toBe('a')
  expect(placed.map((l) => l.name)).not.toContain('away')
  expect(new Set(placed.map((l) => l.y)).size).toBe(placed.length)
  expect(placeLabels([{ name: 'away', text: '', width: 120 }], anchors, 390, 100)).toHaveLength(1)
  expect(placeLabels(wanted, anchors, 390, 500).length).toBeLessThanOrEqual(2)
})

test('zoomed in, the stores are in a list and the map says they are made up', () => {
  const html = mapAt('?zoom=1')
  for (const part of ['Stores and their positions are made up', 'See the stores in Tampines as a list', '>Grew</button>', '+89', '243 more orders arrived without a restaurant', 'aria-label="Zoom out to all districts"'])
    expect(html).toContain(part)
  expect(mapAt('')).not.toContain('are made up')
})

test('near pins are grouped, except important ones and at the closest zoom', () => {
  const pins = [[0, 0, true], [5, 0, false], [10, 0, false], [100, 0, false], [44, 0, false]].map(([x, y, alone]) => ({ x, y, alone }) as { x: number; y: number; alone: boolean })
  expect(groupPins(pins, 40)).toEqual([[0], [1, 2, 4], [3]])
  expect(groupPins(pins, 0)).toEqual([[0], [1], [2], [3], [4]])
})

test('the usage page compares weeks only once there is more than one', () => {
  const day = (i: number) => new Date(Date.UTC(2027, 0, 2 + i)).toISOString().slice(0, 10)
  const at = (n: number, votes = 0) => {
    const week = { from: day(0), to: day(n - 1), visits: 6, back: 1, questions: 19, votes, right: votes, cost_nanousd: 2_000_000 }
    const usage = {
      since: day(0), from: day(0), to: day(n - 1), total: week, weeks: [week],
      days: Array.from({ length: n }, (_, i) => ({ day: day(i), typed: i, picked: 1 })),
      outcomes: [{ label: 'Answered', count: 16 }, { label: 'Could not be answered', count: 3 }],
      about: [{ label: 'Completed orders', count: 16 }], refused: [{ label: 'Not about delivery orders', count: 3 }], why: [],
    }
    return render('/usage', [[['usage'], usage]]).replaceAll('<!-- -->', '')
  }
  const early = at(3)
  expect(early).toContain('Real use, not sample data')
  expect(early).toContain('Counting started on Sat 2 Jan 2027. So far, <b>6 visits</b> brought <b>19 questions</b>.')
  expect(early).toContain('No votes yet.')
  expect(early).toContain('Why 3 could not be answered')
  expect(early).toContain('>8 Jan</text>') // room for the whole week
  expect(early).not.toContain('Week by week')
  const later = at(30, 4)
  expect(later).toContain('From 2 to 31 Jan, <b>6 visits</b>')
  expect(later).toContain('<b>1</b> of the visits was by someone who came back. Of 4 votes, <b>4</b> said')
  expect(later).toContain('Week by week')
  expect(later).toContain('4 of 4')
  expect(later).not.toContain('Finding out why</h2>')
  expect(period('2027-01-28', '2027-02-03')).toBe('28 Jan to 3 Feb')
  expect([cost(0), cost(300_000), cost(24_000_000)]).toEqual(['0.000', 'under 0.001', '0.024'])
})
