# Unpack

Ask why food or grocery delivery orders moved, in plain English. Every number in the answer has a receipt: open it to see the metric, the filters, the dates and the exact SQL.

**Live demo:** [unpack.cs4dev.io](https://unpack.cs4dev.io). It opens with a password, which I share on request.

Restaurants, shops, orders, notes and figures are made up. The districts and the map are Singapore's.

![Three restaurants that went offline make up most of a 12% drop in Tampines](docs/answer.png)

## The idea

Language models are good at understanding a question and bad at being a calculator. So Unpack splits the work:

1. **Claude picks a plan** from fixed lists: a metric, a service, a district and dates. It never returns SQL or a figure. Anything outside the lists is rejected.
2. **Code does the rest.** It builds the SQL from one definition per metric, runs it as a database user that can only read, looks for causes, and fills in sentence templates.
3. **Code checks the answer.** The parts must equal the total, the days must be complete, and every figure must equal a query result. If not, the answer is held back.

So an instruction hidden in a question cannot reach the database or invent a number.

## Finding out why

Numbers show that three restaurants went offline, not why. **Find out why** sends an agent to look for the reason in about 4,400 notes: messages from restaurants, an incident log and an operations log.

- **Claude chooses each step:** search the notes, measure a metric, or report. It gets 8 steps at most.
- **Code checks the report.** The note must name the restaurant, be written when it happened, and hold the quote word for word. What fails is left out.
- **No note, no reason.** The page then says what was searched and who could know.

One of the notes gives orders to the AI. It is part of the tests.

![Likely a power cut at two restaurants and a broken tablet at the third, each with a quoted note](docs/why.png)

## Asking a follow-up

"What about groceries?" works, because Claude gets the plan of the question before. It does not get the question's text, its figures or its answer.

- **Code says what changed and what was kept** by comparing the two plans, so a misread follow-up shows.
- **Unclear is not guessed.** "What about the other one?" shows what is remembered and asks again.
- **Suggestions use no AI.** Code makes them: the other service, the period before, and a neighbouring district.

## What it does

- **Explains a change:** which sellers it comes from, and whether hours online, stock, delivery time, vouchers or neighbouring districts moved with it. It also says what the data does not prove.
- **Asks back** when "GMV" could mean gross or net.
- **Refuses** what the data cannot answer, and when a district's data is late, counts the complete days and names the one it leaves out, instead of showing a false drop.
- **Shows a map** of 28 districts in 3D, with a replay of one day. Zoom in for streets and about 9,000 made-up stores.
- **Shows its own use:** who came back, what people asked, what it could not answer, votes and AI cost. Only daily totals are kept.
- **Limits cost:** 10 questions a day for each visitor and US$2 a day for everyone. A question costs about US$0.0003, and a search for the reason about US$0.002.

![Order changes by district on a 3D map of Singapore](docs/map.png)

![Zoomed in to streets and stores in Tampines](docs/streets.png)

## How it is tested

The real AI is asked 76 questions with known answers, worked out separately from the app's own code. A version ships only if it gets 29 of 30 numbers, 11 of 12 explanations, all 10 refusals, 7 of 8 questions back, 7 of 8 reasons and 7 of 8 follow-ups right. The last run passed all 76; half of the answers took about a second. The results are on the [test page](https://unpack.cs4dev.io/tests).

The sample data holds 12 million orders with planted stories, such as restaurants going offline or a shop running out of stock. The generator writes the answer key. The web server cannot import it, and a test makes sure of that.

## Built with

Go, PostgreSQL, React with TanStack Query, Tailwind and Preline, three.js, Leaflet over [OneMap](https://www.onemap.gov.sg/), and the Claude API (Claude Haiku 5.5).

| Path | What it holds |
|---|---|
| `server/internal/plan/` | What the AI may return |
| `server/internal/metrics/` | Each metric, defined once, and the query builder |
| `server/internal/answer/` | From plan to answer: measure, check, find causes, write |
| `server/internal/ask/` | The AI call, limits, asking back and refusing |
| `server/internal/why/` | "Find out why": the steps, checking the report, writing the page |
| `server/internal/sample/` | The data generator, its stories and the answer key |
| `server/cmd/evals/` | The 76 test questions and how they are graded |
| `web/src/` | The screens |
| `SPEC.md` | What it must do, criterion by criterion |

The live demo runs in Docker behind Caddy. GitHub Actions tests every change, runs the 76 questions if the AI's part changed, builds the image and deploys it. If the new version is not healthy, the last one comes back by itself.

## Run it

You need Docker, Go 1.26, Node 22.12 or later, and pnpm. The scripts are for macOS and Linux.

```sh
bash scripts/init.sh   # packages, .env with fresh passwords, database, a small data set
bash scripts/run.sh    # builds and starts it
```

Open http://127.0.0.1:8795. The example questions and the map work without an AI key. To type your own questions, put a [Claude API key](https://platform.claude.com/settings/keys) in `ANTHROPIC_API_KEY` in `.env`.

For all 12 million orders, as in the live demo (about a minute and 3 GB):

```sh
set -a; . ./.env; set +a
go run -C server ./cmd/generate -set full
```

To put it on the internet behind a password, set a hash of one in `SITE_PASSWORD_HASH`. `scripts/set-password.sh local` asks for the password and does that; `off` lets everyone in.

## Test it

```sh
set -a; . ./.env; set +a
go test -C server ./...
pnpm -C web typecheck && pnpm -C web test
bash scripts/evals.sh   # asks the real AI, about US$0.03; needs the key and the full data set
```

## Good to know

This is a demo with invented data. Questions you type are read by an AI service and saved to improve the demo, so leave out personal details. A random id in a cookie counts visits. Question text, comments and these ids are deleted after 30 days.

District outlines are from [data.gov.sg](https://data.gov.sg). Map: OneMap © contributors | Singapore Land Authority.

## License

[MIT](LICENSE)
