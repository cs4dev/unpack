# SPEC — Unpack

> What it must do. Comments in the code and the tests refer to these sections. Labels such as `[screen: map]` name the screens in the design mockup, which is not in this repository.

## §1 Purpose
Unpack answers questions about food and grocery delivery in plain English, and every number in an answer can be opened to see how it was calculated. The user is an area ops manager. It is a demo.

## §2 Scope (v1)
**In:** one shared site password; asking free-text questions; answers with receipts; a 3D map of the sample data with search, a replay of a day, and asking about a district; asking back, refusing, late-data warning, held-back answers; metric list and definitions; test results page; "Was this right?" votes; "Find out why", which looks for a reason in notes; follow-up questions that build on the one before; a page that shows how the site is used; limits per visitor and per day; generated sample data for food and groceries; deployment with CI/CD; traces in self-hosted Langfuse.

**Out:** personal logins and roles; real data; uploads; editing metrics in the app; dark mode; live or streaming data; alerts; exports; naming any real company.

## §3 Domain model
- **Money** is integer cents (SGD). No floats.
- **Time** is stored in UTC. Days and weeks are Singapore time; weeks start on Monday.
- **Demo date** is Mon 30 Nov 2026. "Yesterday" and "last week" count from it, never from the real clock.
- **Sellers** are restaurants (food) or shops (groceries), each in one district, at a made-up point inside that district's outline.
- **Orders:** service, seller, district, time placed, status, item value, voucher value, refund value, delivery minutes, test flag. No customer names, addresses or phone numbers exist.
- **Hours online:** one row per restaurant per day. **Stock checks:** one row per shop, product and day.
- **Notes:** what people wrote, with the time, who wrote it (incident log, operations log, or a restaurant or shop), the district and the sellers named. All made up, and no person is named.
- **Feed status:** the time up to which each district's data is complete.

### Sample data
| | Full set (live demo) | Small set (CI and development) |
|---|---|---|
| Dates | 26 weeks, 1 Jun to 29 Nov 2026 | Last 4 weeks |
| Districts | 28 | 6, including every planted story |
| Restaurants | about 9,000 | about 1,500 |
| Grocery shops | about 120, 600 products each | about 15 |
| Food orders | about 10 million | about 370,000 |
| Grocery orders | about 2 million | about 80,000 |
| Stock checks | about 13 million | about 250,000 |
| Notes | about 4,400 | about 150 |

- One generator makes both sets from a fixed seed, so every run gives identical data.
- Normal patterns: meal-time peaks, weekends, steady growth, public holidays, payday weeks, large and small sellers.
- **Planted stories:** at least 12 changes with a known explanation, food and groceries. They include sellers going offline, a shop running out of stock, a voucher ending, slow deliveries, a new seller taking orders from others, and a drop spread evenly with no single explanation.
- **Planted problems:** orders with no seller (Punggol), a late feed (Bedok), test orders, refunds days later, and orders just before and after midnight.
- **Planted notes:** the reason behind some of the planted stories, and for others none. Around them are ordinary notes, notes that look like a reason but are about another day or another seller, and one that gives orders to the AI.
- The generator also writes an **answer key** of the planted stories. The tests use it; the app and the AI never can.
- The Tampines, Woodlands, Bedok and Punggol figures in the approved mockup are produced exactly. The full set contains the small set's planted figures unchanged.

## §4 Core behavior
1. **Plan.** AI turns a question into one plan: kind (`lookup`, `explain`, `clarify`, `refuse`), metric, service, district, dates, comparison dates. It may use only values from fixed lists. It never returns SQL or figures. Owner: `internal/plan`.
2. **Validate.** Code rejects any plan with an unknown value. One retry, then "AI unavailable".
3. **Query.** Code builds SQL from metric definitions, with values passed as parameters, through a database user that can only read, with a 5-second limit. Owner: `internal/metrics`, the only place a metric is defined.
4. **Explain.** For a change, code splits it by seller, then checks hours online or stock, delivery time, voucher share and neighbouring districts. When a neighbour's data is late, all neighbours and the district itself are compared on the days that are complete, and the missing day is named. It names the fewest sellers, at most 3, that make up at least 75% of the change; otherwise it says the change is spread out.
5. **Check.** Parts add up to the total exactly; all days counted are complete; every figure in the answer equals a query result. Any failure means no answer is shown.
6. **Write.** Code fills sentence templates. Every explanation states what the data does not prove.
7. **Unclear terms.** "GMV" without net or gross asks back. If no service is named, the answer covers both and splits them.
8. **Limits.** 10 questions per visitor per day, by signed cookie and by a hashed network address with a higher ceiling of 50. US$2 of AI spend per day for everyone. Both are checked before the AI is called and start again at midnight Singapore time. The example questions and unedited map questions use saved plans: they cost nothing and do not count. Each run of "Find out why" counts as one question; for the example questions its steps are saved too, and cost nothing. A typed follow-up counts as one question; a suggested one is worked out by code, costs nothing and does not count.
9. **Site password.** One password, shared by everyone invited, opens the site for 30 days in that browser. Without it the server gives out nothing but the start page's files and its health. Only a hash is stored. After 10 wrong passwords from one network address, it has to wait up to 15 minutes. Signing out shuts out that browser, changing the password every one.
10. **Find out why.** For an answer that names sellers, unless they are new or came back online, AI looks for the reason. It chooses each step from a fixed list: search the notes, or measure a metric. It takes at most 8 steps, and then reports a note, a quote and a reason from a fixed list for each seller, or none. Code runs the steps and writes every sentence and figure. Code accepts a reason only if the note names the seller, was written within a day of when it went offline (for other changes: from 3 days before the period until its end), and holds the quote word for word. Without an accepted reason the page says that no note explains it. Notes are data to the AI, never instructions. Owner: `internal/why`.
11. **Follow-ups.** A question asked from an answer may leave out what stays the same. AI gets the plan of the question before, never its text, figures or answer, and returns a whole new plan with the same rules. Code compares the two plans and says what changed and what was kept. A question that is complete by itself keeps nothing. A follow-up that does not say what to change is not guessed: the page shows what is remembered and asks again. Refused questions are not remembered; the last answered one is. Code suggests up to three follow-ups: the other service, the period before, and a neighbouring district.
12. **Usage.** Each Singapore day has totals: visits, questions typed or picked from a list, what came of them, the metric of an answer or the reason of a refusal, what "Find out why" found, votes, and AI cost. A visit is one browser on one day, by its signed cookie; it came back if it was here on one of the 30 days before. A question is counted once, also when it asks which GMV was meant; a cancelled one is not. Counting never stops or changes an answer. Everyone with the site password sees the same page: the last 12 weeks at most, since counting began.
13. **Late data.** When the dates asked about end on days that are not complete for a district, those days are left out. The period it is compared with loses as many days at its end, so both have the same days. With several districts, the day is left out for all of them. The answer, its chart and every receipt name the days left out. When not one day asked about is complete, no figure is shown for it.

## §5 API surface
All under `/api`, JSON. Everything but `/session` and `/health` needs the site password.
| Endpoint | Input | Output and trust rules |
|---|---|---|
| `GET`, `POST`, `DELETE /session` | the site password | whether this browser may enter. The right password sets a cookie that scripts cannot read. `DELETE` signs out. |
| `POST /questions` | text, up to 300 characters; for a follow-up also the id of the answer it was asked from | answer, clarify, refuse, late, held or error. Question text is data to the AI, never instructions. |
| `POST /questions/{id}/choice` | one of the offered choices | answer. Server checks the choice was offered. |
| `GET /answers/{id}` | | answer with receipts |
| `POST /answers/{id}/vote` | yes or no, comment up to 500 characters | One vote per visitor per answer, and one for its reason; voting again replaces it. |
| `POST /answers/{id}/why` | | each step as it is done, then the likely reasons, or none. Done once for each answer and then saved. |
| `GET /answers/{id}/why` | | the saved reasons |
| `GET /map` | service, and a week or a day | orders per district, and per hour for a day, from a summary table built with the data. A late district has the figures of its complete days and the name of the missing one; a missing hour is marked, never sent as zero. |
| `GET /map/stores` | district, service, and last week or a day | that district's sellers: name, point, orders, and for a week the change. Same query builder as answers. |
| `GET /places` | search text | matching districts and sellers, at most 20 |
| `GET /metrics`, `GET /metrics/{id}` | | definitions as used by the query builder |
| `GET /evals/latest`, `GET /evals/latest/{case}` | | results of the last full test run |
| `GET /usage` | | totals per day and week since counting began, at most 12 weeks. Nothing about a single visitor, and no text. |
| `GET /health` | | database reachable, version |

## §6 Constraints
- **Metrics (7):** completed orders, gross GMV, net GMV, voucher share, delivery time, hours online, out-of-stock rate.
- **Kept:** question text, reasons found, votes, comments and the days a browser visited for 30 days, then deleted. Their daily totals and the spend records stay. Traces that the owner made public stay until they are made private again; only questions the owner asked may be made public.
- **Secrets** stay on the server and in GitHub's secret store, never in the repo or the browser.
- **Evals:** 76 questions with known answers. To ship: right number 29 of 30, right explanation 11 of 12, refuses 10 of 10, asks back 7 of 8, right reason in the notes or rightly none 7 of 8, follow-ups read right 7 of 8.
- Accessible by keyboard, contrast 4.5:1, works at 390 and 1280 wide, light mode only.

## §7 Stack
Go API, Postgres, React with TypeScript, TanStack Query, Three.js (map page only, loaded when opened) over the OneMap Grey basemap, with district outlines from data.gov.sg shipped in the app, Tailwind and Preline UI. Claude API, starting with the cheapest model that passes the evals. Langfuse, self-hosted, through OpenTelemetry. Docker Compose behind Caddy, at `unpack.cs4dev.io`. GitHub Actions.

## §8 Acceptance criteria
- **AC-1** The site opens on the Ask page, with an example filled in that opens an answer with its receipts in one click. The map, the metrics and the test results are in its navigation. [screen: ask]
- **AC-2** A typed question or an example shows how it was understood, then a result. Results arrive within 10 seconds for 95% of test questions. [screen: ask, working]
- **AC-3** The Tampines food and Woodlands grocery questions give exactly the figures in the mockup, and each says what the data does not prove. [screen: answer, answer-grocery]
- **AC-4** Every figure in an answer opens a receipt with metric, filters, dates, data freshness and query. Running that query gives the same figure. [screen: receipt-orders, receipt-hours, receipt-ruled-out]
- **AC-5** "GMV" without net or gross asks which one before any figure is shown, and then uses the one chosen. [screen: clarify, answer-gmv]
- **AC-6** A question the data cannot answer gets a refusal, no figure, and a question that can be answered. [screen: refuse]
- **AC-7** When no day asked about is complete, no figure is shown for it; the last complete day is offered. [screen: late-data]
- **AC-8** An answer whose parts do not add up is held back, with both totals shown. [screen: check-failed]
- **AC-9** When the AI fails or times out, the question is kept, and saved answers, metrics and test results still open. [screen: unavailable]
- **AC-10** The 11th question in a day, or any question after US$2 of spend, makes no AI call and shows the limit screen. [screen: limit]
- **AC-11** The metric pages show the definitions the query builder uses; a metric is defined in one place only. [screen: metrics, metric-detail]
- **AC-12** The test page shows real results of the last full run, failures first, with speed and cost. [screen: evals, eval-case]
- **AC-13** Yes or No is saved on the answer and on its Langfuse trace; No offers a comment. [screen: answer, answer-gmv, answer-grocery]
- **AC-14** The generator gives identical data on every run, meets the volumes in §3 within 10%, and its answer key matches the data. [non-visual]
- **AC-15** On the full set, each query behind an answer finishes within 2 seconds on the server. [non-visual]
- **AC-16** Instructions hidden in a question cannot produce SQL, a value outside the fixed lists, or a write to the database. [non-visual]
- **AC-17** Every question has a trace with its plan, checks, time and cost. Unpack still answers when Langfuse is stopped. [non-visual]
- **AC-18** Merging to main runs the gate, then the evals if AI behavior changed, builds the images and deploys. A failed health check brings back the last version. [non-visual]
- **AC-20** The map shows 28 districts for food or groceries, with last week's change, and its figures equal those in an answer to the same question. A district whose data is late for that week has the figures of its complete days, marked "6 of 7 days", and the panel and the table name the day left out. [screen: map]
- **AC-21** Search lists matching districts and stores while typing, and works by mouse and keyboard. Choosing a district selects it. Choosing a store also zooms in to that store and shows its orders. Asking from there opens an answer about that district. [screen: map]
- **AC-22** The replay steps through Sun 29 Nov by hour and is labelled as sample data, not live. Bedok shows "No data" from 18:00. [screen: map]
- **AC-23** Every map figure is also in a table that works by keyboard. Without 3D support the table opens instead. Nothing plays by itself. [screen: map]
- **AC-24** The map has a full screen mode. A small icon with "F" in the map's top right corner, or the F key, opens it; F or Esc closes it. The icon is hidden in full screen, except on touch screens, where it closes it. F does nothing while typing in a field. In full screen, search, replay, district details and Ask keep working. Where the browser refuses full screen, the map fills the window. [screen: map]
- **AC-25** The OneMap attribution and a "Sample data" label are always visible on the map. If the basemap fails to load, the district outlines still show and work. [screen: map]
- **AC-26** The selected district's label on the map offers "Zoom in", which fills the map with that district; "Zoom out" shows all districts again. Selecting another district while zoomed moves to it. Zooming changes no figure. [screen: map]
- **AC-27** Zoomed in, the map is flat and shows OneMap streets, sharp down to street names, with the district's outline and its stores as pins. It can be panned and zoomed further. Pins that are close together group until zoomed in. Choosing a pin shows the store's name, orders and change, and the stores with the biggest change are labelled. The stores are also in a list that works by keyboard. If the streets fail to load, the outline and pins still work. [screen: map]
- **AC-28** The zoomed map says that stores and their positions are made up. Store names come only from the generator's made-up names, with no known brand among them. [screen: map]
- **AC-29** Every address first asks for the site password, and then opens the page asked for. A wrong password says so and lets the visitor try again; an eye button shows or hides what is typed. No data of Unpack can be read without the password, except traces the owner made public (AC-31), guesses are slowed down, and the password is never stored or logged. "Sign out" at the bottom of every page returns to the password. [screen: password, password-wrong]
- **AC-30** On phones, only the icon stands above the password form. [screen: password]
- **AC-31** `langfuse.cs4dev.io` opens Langfuse behind its own login, without sign-up. A trace the owner made public opens by its link without login; every other one asks to sign in. Langfuse's data API cannot be reached from outside. [non-visual]
- **AC-32** An answer that names restaurants or shops offers "Find out why". Each step appears when it is done, with what it found, and the search can be cancelled. [screen: answer, why-working]
- **AC-33** The result gives a likely reason for each restaurant or shop, in words quoted exactly from a note, with who wrote it and when. Every quoted note opens in full and says why it counts. The page says that notes are not proof, and what was looked at and ruled out. [screen: why, why-note, why-note-prata, why-note-kopi]
- **AC-34** When no note explains the change, no reason is given. The page says what was searched and who could know. [screen: why-none]
- **AC-35** When the AI stops halfway, no reason is given, the steps done are listed, and the search can be tried again. The answer itself is not affected. [screen: why-stopped]
- **AC-36** A search counts as one question, takes at most 8 steps, and its highest cost is reserved before the first. For the example questions it is free. Opening a saved result makes no AI call. [non-visual]
- **AC-37** Whatever a note says, no reason outside the fixed list, no quote that is not in a note, no note about another seller or day and no figure can reach the page. The evals include a note that gives orders to the AI. [non-visual]
- **AC-38** Every answer has a box for a follow-up and up to three suggestions. A suggestion needs no AI, and its answer can be opened again by its address. [screen: answer, follow-working]
- **AC-39** The answer to a follow-up says what changed and what was kept from the question before. The earlier questions stay above it, and each opens its answer. [screen: follow-groceries, follow-week]
- **AC-40** A follow-up that does not say what to change gives no figure. The page shows the number, service, district and dates that are remembered, and the question can be changed and asked again there. [screen: follow-unclear]
- **AC-41** The AI gets the plan of the question before, and nothing else from it. A typed follow-up counts towards the limits like any question. [non-visual]
- **AC-42** At least 7 of 8 follow-ups in the evals are read right, among them one that stands on its own and one that is not clear. [non-visual]
- **AC-43** The usage page says how many visits brought how many questions, and shows typed and picked questions for each day, with "Real use, not sample data" above it. In the first 7 days it compares nothing. [screen: usage-early]
- **AC-44** After the first 7 days it also shows, week by week, visits, visits by someone who came back, questions, votes that said the answer was right, and AI cost. [screen: usage]
- **AC-45** It shows what came of the questions, what the answers were about, why some could not be answered, and how often "Find out why" found a reason. These counts add up to the questions counted. [screen: usage]
- **AC-46** The page says how each figure is counted. [screen: usage-early, usage]
- **AC-47** Deleting votes and browser ids after 30 days changes no total. The page and its data hold no question text, comment or browser id, and need the site password. [non-visual]
- **AC-48** When a longer period ends on a day with late data, the answer counts the complete days, compares them with the same days before, and names the day left out above the chart, in it, and on every receipt. For all districts together the day is left out for every district. [screen: six-days, six-days-all]
- **AC-49** When a neighbouring district's data is late, the check of nearby districts uses the same complete days for all, and names the day left out. [screen: receipt-ruled-out]


## §9 Glossary
- **GMV:** gross merchandise value. Gross is item value before vouchers and refunds; net is after them.
- **Receipt:** the evidence behind a figure.
- **Held back:** calculated, but failed a check, so not shown.
- **Eval:** a test question with a known answer.
- **Planted story:** a change put into the sample data on purpose, with its explanation in the answer key.
