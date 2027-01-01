import { useMutation } from '@tanstack/react-query'
import { useState } from 'react'
import { sendVote } from './api'
import { button } from './ui'

const choice =
  'min-h-11 min-w-17 cursor-pointer rounded-lg border border-line px-3.5 text-[15px] font-semibold hover:border-brand hover:bg-brand-soft hover:text-brand-strong'

// The button that had the focus is gone when the comment appears.
const focus = (el: HTMLElement | null) => el?.focus()

// "Was this right?" No is saved at once; the comment after it is optional.
export function Vote({ id }: { id: string }) {
  const [asking, setAsking] = useState(false)
  const [comment, setComment] = useState('')
  const vote = useMutation({ mutationFn: (v: { right: boolean; comment?: string }) => sendVote(id, v), onSuccess: (_, v) => setAsking(!v.right && v.comment === undefined) })
  const thanked = vote.isSuccess && !asking
  return (
    <div className="mt-8 border-t border-line pt-5">
      {asking ? (
        <form
          onSubmit={(e) => {
            e.preventDefault()
            vote.mutate({ right: false, comment })
          }}
        >
          <label>
            <span className="font-semibold">What was wrong? (optional)</span>
            <textarea
              ref={focus}
              value={comment}
              maxLength={500}
              onChange={(e) => setComment(e.target.value)}
              className="my-2 block min-h-18 w-full max-w-140 rounded-lg border border-muted px-3 py-2.5"
            />
          </label>
          <button type="submit" disabled={vote.isPending} className={button}>
            Send
          </button>
        </form>
      ) : (
        !thanked && (
          <div role="group" aria-labelledby="vote" className="flex flex-wrap items-center gap-2.5">
            <span id="vote" className="mr-1.5 font-semibold">
              Was this right?
            </span>
            {[true, false].map((right) => (
              <button key={String(right)} type="button" disabled={vote.isPending} onClick={() => vote.mutate({ right })} className={choice}>
                {right ? 'Yes' : 'No'}
              </button>
            ))}
          </div>
        )
      )}
      <p role="status" className="font-semibold">
        {thanked && 'Thanks. Saved with this answer.'}
      </p>
      {vote.isError && (
        <p role="alert" className="mt-2">
          Your vote could not be saved. Try again.
        </p>
      )}
    </div>
  )
}
