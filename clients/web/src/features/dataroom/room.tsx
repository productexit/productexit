import { useState } from 'react'
import { useAuth } from '../auth/auth-context'
import { ApiError } from '../../lib/api'
import { useDataRoom, useDataRoomAction } from './api'
import { DataRoomBrowser } from './browser'
import type { DataRoom } from './schemas'

function RoomBody({
  path, room, askPath, answerPath, canAnswer, canClose,
}: {
  path: string
  room: DataRoom
  askPath: string
  answerPath: (questionId: string) => string
  canAnswer: boolean
  canClose: boolean
}) {
  const action = useDataRoomAction(path)
  const [error, setError] = useState('')
  function fail(err: unknown) {
    setError(err instanceof Error ? err.message : 'Something went wrong.')
  }
  return (
    <DataRoomBrowser
      room={room}
      pending={action.isPending}
      error={error}
      onAsk={room.canAsk ? (question, folderId, onSent) => {
        setError('')
        action.mutate({ path: askPath, method: 'POST', body: { question, folderId } }, { onError: fail, onSuccess: onSent })
      } : undefined}
      onAnswer={canAnswer ? (questionId, answer, fileIds) => {
        setError('')
        action.mutate({ path: answerPath(questionId), method: 'POST', body: { answer, fileIds } }, { onError: fail })
      } : undefined}
      onClose={canClose ? (questionId) => {
        setError('')
        action.mutate({ path: `${askPath}/${questionId}/close`, method: 'POST' }, { onError: fail })
      } : undefined}
    />
  )
}

function ConnectedRoom({
  path, askPath, answerPath, canAnswer, canClose, enabled = true,
}: {
  path: string
  askPath: string
  answerPath: (questionId: string) => string
  canAnswer: boolean
  canClose: boolean
  enabled?: boolean
}) {
  const query = useDataRoom(path, enabled)
  if (!enabled || (query.isError && query.error instanceof ApiError && query.error.status === 404)) return null
  if (query.isPending) return <p className="text-slate-500 animate-loading">Loading data room…</p>
  if (query.isLoadingError) return <p role="alert" className="text-red-700">{query.error.message}</p>
  return <RoomBody path={path} room={query.data} askPath={askPath} answerPath={answerPath} canAnswer={canAnswer} canClose={canClose} />
}

/** Shown to a signed-in buyer. A 404 means nothing is shared, so the section stays hidden. */
export function ListingDataRoom({ listingId, isSeller }: { listingId: string; isSeller: boolean }) {
  const auth = useAuth()
  const path = `/api/v1/listings/${listingId}/data-room`
  return (
    <ConnectedRoom
      path={path}
      askPath={`${path}/questions`}
      answerPath={(id) => `${path}/questions/${id}/answer`}
      canAnswer={false}
      canClose
      enabled={auth.status === 'authenticated' && !isSeller}
    />
  )
}

export function DealDataRoom({ dealId, role }: { dealId: string; role: 'buyer' | 'seller' | 'staff' }) {
  const path = `/api/v1/deals/${dealId}/data-room`
  return (
    <ConnectedRoom
      path={path}
      askPath={`${path}/questions`}
      answerPath={(id) => `${path}/questions/${id}/answer`}
      canAnswer={role === 'seller'}
      canClose={role !== 'staff'}
    />
  )
}
