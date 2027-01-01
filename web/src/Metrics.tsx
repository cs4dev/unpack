import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from 'react-router'
import { get, type Metric, type MetricDetail, NotFoundError, unlessMissing } from './api'
import { Layout } from './Layout'
import { NotFound } from './NotFound'
import { cell, Code, link, Loaded, Subtitle, Title } from './ui'

export function Metrics() {
  const query = useQuery({ queryKey: ['metrics'], queryFn: () => get<{ metrics: Metric[] }>('/metrics') })
  return (
    <Layout title="Metrics">
      <Title>Metrics</Title>
      <p className="mb-5 max-w-[68ch] text-muted">
        GMV means gross merchandise value. Each metric is defined once, in code. Answers can only use what is on this list.
      </p>
      <Loaded query={query} what="The metrics">
        {({ metrics }) => (
          <table className="w-full border-collapse text-[13px] lg:text-base">
            <thead className="bg-soft text-[13px] text-muted">
              <tr>
                {['Metric', 'What it counts', 'Owner'].map((h) => (
                  <th key={h} scope="col" className={`${cell} font-semibold`}>
                    {h}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {metrics.map((m) => (
                <tr key={m.id}>
                  <td className={cell}>
                    <Link to={`/metrics/${m.id}`} className={link}>
                      {m.name}
                    </Link>
                  </td>
                  <td className={cell}>{m.counts}</td>
                  <td className={cell}>{m.owner}</td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </Loaded>
    </Layout>
  )
}

export function MetricPage() {
  const { id = '' } = useParams()
  const query = useQuery({
    queryKey: ['metrics', id],
    queryFn: () => get<MetricDetail>(`/metrics/${encodeURIComponent(id)}`),
    retry: unlessMissing,
  })
  if (query.error instanceof NotFoundError) return <NotFound />
  return (
    <Layout title={query.data?.name ?? 'Metric'}>
      <p className="mb-7 border-b border-line pb-4">
        <Link to="/metrics" className={link}>
          All metrics
        </Link>
      </p>
      <Loaded query={query} what="The metrics">
        {(m) => (
          <>
            <Title>{m.name}</Title>
            <p className="max-w-[80ch] text-[17px] leading-relaxed lg:text-xl lg:leading-relaxed">{m.summary}</p>
            <div className="grid gap-x-10 lg:grid-cols-2">
              <section className="min-w-0">
                <Subtitle>Rules</Subtitle>
                <table className="w-full border-collapse text-[13px] lg:text-base">
                  <tbody>
                    {m.rules.map((r) => (
                      <tr key={r.name}>
                        <th scope="row" className={`${cell} pr-3 font-normal`}>
                          {r.name}
                        </th>
                        <td className={cell}>{r.text}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </section>
              <section className="min-w-0">
                <Subtitle>Definition in code</Subtitle>
                <Code>{m.code}</Code>
              </section>
            </div>
          </>
        )}
      </Loaded>
    </Layout>
  )
}
