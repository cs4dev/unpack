import { Route, Routes, useLocation } from 'react-router'
import { AnswerPage, CheckedPage, ReceiptPage } from './Answer'
import { AskPage } from './Ask'
import { MapPage } from './Map'
import { MetricPage, Metrics } from './Metrics'
import { NotFound } from './NotFound'
import { TestCasePage, Tests } from './Tests'
import { Welcome } from './Welcome'

export function App() {
  const { key } = useLocation()
  return (
    <Routes>
      <Route path="/" element={<Welcome />} />
      {/* A new key for each visit, so "Ask" in the navigation also starts again from /ask itself. */}
      <Route path="/ask" element={<AskPage key={key} />} />
      <Route path="/answers/:id" element={<AnswerPage />} />
      <Route path="/answers/:id/checked" element={<CheckedPage />} />
      <Route path="/answers/:id/receipts/:receipt" element={<ReceiptPage />} />
      <Route path="/map" element={<MapPage />} />
      <Route path="/metrics" element={<Metrics />} />
      <Route path="/metrics/:id" element={<MetricPage />} />
      <Route path="/tests" element={<Tests />} />
      <Route path="/tests/:id" element={<TestCasePage />} />
      <Route path="*" element={<NotFound />} />
    </Routes>
  )
}
