import { Link } from 'react-router'
import { useQuestion } from './Ask'
import { SignOut } from './SignOut'
import { filled, SampleData, Start, wide } from './Start'
import { link } from './ui'

export function Welcome() {
  const { submit, field, screen } = useQuestion()
  if (screen) return screen
  return (
    <Start title="Why did it move?" intro="Ask in plain English.">
      <form onSubmit={submit}>
        <label htmlFor="question" className="mb-1.5 block font-semibold">
          Your question
        </label>
        <textarea id="question" rows={2} {...field} className="block w-full resize-none rounded-lg border border-[#8b8a97] bg-white p-3" />
        <button type="submit" className={filled}>
          Ask
        </button>
        <Link to="/map" className={`${wide} text-brand-strong hover:bg-brand-soft`}>
          Explore the map
        </Link>
        <p className="mt-4 flex gap-5.5">
          <Link to="/metrics" className={`${link} py-2`}>
            Metrics
          </Link>
          <Link to="/tests" className={`${link} py-2`}>
            How it’s tested
          </Link>
        </p>
        <SampleData> Questions are read by an AI service and saved, so leave out personal details.</SampleData>
        <p className="mt-1 text-[13px]">
          <SignOut />
        </p>
      </form>
    </Start>
  )
}
