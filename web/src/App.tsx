import { useLayoutEffect } from 'react'
import { Navigate, Route, Routes, useLocation, useNavigationType } from 'react-router'
import { AnswerPage, CheckedPage, ReceiptPage } from './Answer'
import { AskPage } from './Ask'
import { MapPage } from './Map'
import { MetricPage, Metrics } from './Metrics'
import { NotFound } from './NotFound'
import { TestCasePage, Tests } from './Tests'
import { UsagePage } from './Usage'
import { NotePage, WhyPage, WhyReceiptPage } from './Why'

export function App() {
  const { key, pathname } = useLocation()
  const how = useNavigationType()
  // A page opened by a link starts at the top. Going back keeps the place.
  useLayoutEffect(() => {
    if (how !== 'POP') window.scrollTo(0, 0)
  }, [pathname])
  return (
    <Routes>
      <Route path="/" element={<Navigate to="/ask" replace />} />
      {/* A new key for each visit, so "Ask" in the navigation also starts again from /ask itself. */}
      <Route path="/ask" element={<AskPage key={key} />} />
      <Route path="/answers/:id" element={<AnswerPage />} />
      <Route path="/answers/:id/checked" element={<CheckedPage />} />
      <Route path="/answers/:id/receipts/:receipt" element={<ReceiptPage />} />
      <Route path="/answers/:id/why" element={<WhyPage />} />
      <Route path="/answers/:id/why/notes/:note" element={<NotePage />} />
      <Route path="/answers/:id/why/receipts/:receipt" element={<WhyReceiptPage />} />
      <Route path="/map" element={<MapPage />} />
      <Route path="/metrics" element={<Metrics />} />
      <Route path="/metrics/:id" element={<MetricPage />} />
      <Route path="/tests" element={<Tests />} />
      <Route path="/tests/:id" element={<TestCasePage />} />
      <Route path="/usage" element={<UsagePage />} />
      <Route path="*" element={<NotFound />} />
    </Routes>
  )
}
