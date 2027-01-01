import { Link } from 'react-router'
import type { Line, Piece } from './api'

// A figure that opens its receipt. Without an id the receipt is on the same page already.
function Part({ piece, id }: { piece: Piece; id?: string }) {
  if (piece.kind !== 'figure') return piece.text
  if (!id) return <b className="whitespace-nowrap tabular-nums">{piece.text}</b>
  return (
    <Link
      to={`/answers/${id}/receipts/${piece.receipt}`}
      title="See the receipt"
      className="rounded-[5px] border-b-2 border-brand bg-brand-soft px-1 font-bold whitespace-nowrap tabular-nums hover:bg-brand hover:text-white"
    >
      {piece.text}
    </Link>
  )
}

export const Sentence = ({ line, id }: { line: Line; id?: string }) => line.map((p, i) => <Part key={i} piece={p} id={id} />)

// The first sentence in bold, then the rest.
export function Lede({ line }: { line: Line }) {
  const at = line.findIndex((p) => p.kind === 'text' && p.text.includes('. '))
  const piece = line[at]
  if (!piece) return <b>{<Sentence line={line} />}</b>
  const cut = piece.text.indexOf('. ') + 1
  return (
    <>
      <b>
        <Sentence line={[...line.slice(0, at), { ...piece, text: piece.text.slice(0, cut) }]} />
      </b>
      <Sentence line={[{ ...piece, text: piece.text.slice(cut) }, ...line.slice(at + 1)]} />
    </>
  )
}
