import { useId, useState, type FormEvent } from 'react'
import { shortDate } from '../../lib/format'
import { useDataRoom, useDataRoomAction, downloadDataRoomFile } from './api'
import type { DataRoom, DataRoomAccess, DataRoomFolder } from './schemas'

function fileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
}

function accessLabel(access: DataRoomAccess): string {
  switch (access) {
    case 'nda':
      return 'People who signed the NDA'
    case 'loi':
      return 'The buyer in due diligence'
    case 'seller_only':
      return 'Only you, unless you grant someone'
    default: {
      const never: never = access
      return never
    }
  }
}

export function DataRoomManage({ productId }: { productId: string }) {
  const path = `/api/v1/studio/products/${productId}/data-room`
  const query = useDataRoom(path)
  if (query.isPending) return <p className="text-slate-500 animate-loading">Loading data room…</p>
  if (query.isLoadingError) return <p role="alert" className="text-red-700">{query.error.message}</p>
  return <Editor productId={productId} path={path} room={query.data} />
}

function Editor({ productId, path, room }: { productId: string; path: string; room: DataRoom }) {
  const action = useDataRoomAction(path)
  const [folderId, setFolderId] = useState(room.folders[0]?.id ?? '')
  const [error, setError] = useState('')
  const folder = room.folders.find((item) => item.id === folderId) ?? room.folders[0]
  const base = `/api/v1/studio/products/${productId}/data-room`

  function run(req: { path: string; method: string; body?: unknown; form?: FormData }, onDone?: () => void) {
    setError('')
    action.mutate(req, { onError: (err) => setError(err.message), onSuccess: onDone })
  }

  return (
    <div className="space-y-6">
      {room.hint && <p role="status" className="rounded-xl border border-amber-200 bg-amber-50 p-4 text-[15px] text-amber-950">{room.hint}</p>}
      {room.ndaMode === 'none' && (
        <p className="rounded-xl bg-slate-50 p-4 text-[15px] text-slate-700">
          Turn on an NDA before a folder can use NDA access. Buyers have nothing to sign otherwise.
        </p>
      )}
      <section className="rounded-2xl border border-slate-200 bg-white p-7">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <h2 className="text-2xl font-bold tracking-tight">Folders</h2>
          <AddFolder disabled={action.isPending} onAdd={(name, onAdded) => run({ path: `${base}/folders`, method: 'POST', body: { name, access: 'seller_only', viewOnly: false } }, onAdded)} />
        </div>
        {room.folders.length === 0 ? (
          <p className="mt-4 text-[15px] text-slate-600">No folders yet. Opening this page again restores the standard set.</p>
        ) : (
          <div className="mt-5 grid gap-6 lg:grid-cols-[16rem_1fr]">
            <ul className="space-y-1">
              {room.folders.map((item, index) => (
                <li key={item.id} className="flex items-center gap-1">
                  <button
                    type="button"
                    onClick={() => setFolderId(item.id)}
                    className={`min-w-0 flex-1 rounded-lg px-3 py-2 text-left text-[15px] ${folder?.id === item.id ? 'bg-slate-100 font-semibold' : 'hover:bg-slate-50'}`}
                  >
                    {item.name}
                  </button>
                  <button type="button" aria-label={`Move ${item.name} up`} disabled={index === 0 || action.isPending} className="px-1 text-slate-500 disabled:opacity-30" onClick={() => move(room.folders, index, -1, (ids) => run({ path: `${base}/folders/order`, method: 'PUT', body: { ids } }))}>↑</button>
                  <button type="button" aria-label={`Move ${item.name} down`} disabled={index === room.folders.length - 1 || action.isPending} className="px-1 text-slate-500 disabled:opacity-30" onClick={() => move(room.folders, index, 1, (ids) => run({ path: `${base}/folders/order`, method: 'PUT', body: { ids } }))}>↓</button>
                </li>
              ))}
            </ul>
            {folder && (
              <FolderEditor
                key={folder.id}
                folder={folder}
                ndaMode={room.ndaMode}
                pending={action.isPending}
                candidates={room.candidates ?? []}
                onPatch={(body) => run({ path: `${base}/folders/${folder.id}`, method: 'PATCH', body })}
                onDelete={() => {
                  if (window.confirm(`Delete the folder “${folder.name}” and its files?`)) {
                    run({ path: `${base}/folders/${folder.id}`, method: 'DELETE' })
                  }
                }}
                onUpload={(file) => {
                  const form = new FormData()
                  form.append('file', file)
                  run({ path: `${base}/folders/${folder.id}/files`, method: 'POST', form })
                }}
                onReplace={(fileId, file) => {
                  const form = new FormData()
                  form.append('file', file)
                  run({ path: `${base}/files/${fileId}/replace`, method: 'POST', form })
                }}
                onDeleteFile={(fileId, name) => {
                  if (window.confirm(`Delete “${name}”?`)) run({ path: `${base}/files/${fileId}`, method: 'DELETE' })
                }}
                onGrant={(userId) => run({ path: `${base}/folders/${folder.id}/grants`, method: 'PUT', body: { userId } })}
                onRevoke={(userId) => run({ path: `${base}/folders/${folder.id}/grants/${userId}`, method: 'DELETE' })}
              />
            )}
          </div>
        )}
        {error && <p role="alert" className="mt-4 text-sm text-red-700">{error}</p>}
      </section>
      <Questions productId={productId} room={room} pending={action.isPending} onRun={run} />
      <Activity room={room} />
    </div>
  )
}

function move(folders: DataRoomFolder[], index: number, delta: number, send: (ids: string[]) => void) {
  const ids = folders.map((folder) => folder.id)
  const next = index + delta
  const [id] = ids.splice(index, 1)
  if (id) ids.splice(next, 0, id)
  send(ids)
}

function AddFolder({ onAdd, disabled }: { onAdd: (name: string, onAdded: () => void) => void; disabled: boolean }) {
  const [name, setName] = useState('')
  const id = useId()
  return (
    <form
      className="flex gap-2"
      onSubmit={(event) => {
        event.preventDefault()
        const trimmed = name.trim()
        if (!trimmed) return
        onAdd(trimmed, () => setName((current) => (current.trim() === trimmed ? '' : current)))
      }}
    >
      <label htmlFor={id} className="sr-only">New folder name</label>
      <input id={id} value={name} onChange={(event) => setName(event.target.value)} maxLength={80} placeholder="New folder" className="rounded-lg border border-slate-300 px-3 py-2 text-[15px]" />
      <button type="submit" disabled={disabled || name.trim() === ''} className="rounded-lg bg-ink px-3 py-2 text-sm font-semibold text-white disabled:bg-slate-200 disabled:text-slate-500">Add</button>
    </form>
  )
}

function FolderEditor({
  folder, ndaMode, pending, candidates, onPatch, onDelete, onUpload, onReplace, onDeleteFile, onGrant, onRevoke,
}: {
  folder: DataRoomFolder
  ndaMode: DataRoom['ndaMode']
  pending: boolean
  candidates: { userId: string; displayName: string; reason: string }[]
  onPatch: (body: { name?: string; access?: DataRoomAccess; viewOnly?: boolean }) => void
  onDelete: () => void
  onUpload: (file: File) => void
  onReplace: (fileId: string, file: File) => void
  onDeleteFile: (fileId: string, name: string) => void
  onGrant: (userId: string) => void
  onRevoke: (userId: string) => void
}) {
  const [name, setName] = useState(folder.name)
  const [buyerId, setBuyerId] = useState('')
  const uploadId = useId()
  const granted = new Set((folder.grants ?? []).map((grant) => grant.userId))
  const choices = candidates.filter((person) => !granted.has(person.userId))
  return (
    <div>
      <form
        className="flex flex-wrap items-end gap-2"
        onSubmit={(event: FormEvent) => {
          event.preventDefault()
          if (name.trim() && name.trim() !== folder.name) onPatch({ name: name.trim() })
        }}
      >
        <label className="text-sm font-medium">
          Name
          <input value={name} onChange={(event) => setName(event.target.value)} maxLength={80} className="mt-1 block rounded-lg border border-slate-300 px-3 py-2" />
        </label>
        <button type="submit" disabled={pending || name.trim() === '' || name.trim() === folder.name} className="rounded-lg px-3 py-2 text-sm font-semibold ring-1 ring-slate-300 disabled:opacity-40">Rename</button>
      </form>
      <div className="mt-4 flex flex-wrap items-end gap-4">
        <label className="text-sm font-medium">
          Who can open it
          <select
            value={folder.access}
            disabled={pending}
            onChange={(event) => onPatch({ access: event.target.value as DataRoomAccess })}
            className="mt-1 block rounded-lg border border-slate-300 px-3 py-2"
          >
            <option value="seller_only">Only you</option>
            <option value="nda" disabled={ndaMode === 'none'}>After an NDA</option>
            <option value="loi">During due diligence</option>
          </select>
        </label>
        <label className="flex items-center gap-2 text-sm">
          <input type="checkbox" checked={folder.viewOnly} disabled={pending} onChange={(event) => onPatch({ viewOnly: event.target.checked })} />
          View only
        </label>
        <button type="button" onClick={onDelete} className="text-sm font-semibold text-red-700">Delete folder</button>
      </div>
      <p className="mt-2 text-sm text-slate-500">{accessLabel(folder.access)}. {folder.viewOnly ? 'View only is a deterrent: downloading is refused, but a buyer can still save what the browser shows.' : 'Buyers can download these files.'}</p>
      <div className="mt-4">
        <label htmlFor={uploadId} className="text-sm font-medium">Upload a file</label>
        <input
          id={uploadId}
          type="file"
          className="mt-1 block text-sm"
          onChange={(event) => {
            const file = event.target.files?.[0]
            event.target.value = ''
            if (file) onUpload(file)
          }}
        />
      </div>
      <ul className="mt-4 divide-y divide-slate-200">
        {folder.files.map((file) => (
          <li key={file.id} className="py-3">
            <div className="flex flex-wrap items-center gap-3">
              <p className="min-w-0 flex-1 font-medium">{file.name}</p>
              <p className="font-mono text-sm text-slate-500">{fileSize(file.size)} · {shortDate(file.createdAt)}</p>
              <button type="button" className="text-sm font-semibold text-brand-700" onClick={() => downloadDataRoomFile(file.id, file.name).catch((err: unknown) => window.alert(err instanceof Error ? err.message : 'Download failed.'))}>Download</button>
              <label className="text-sm font-semibold text-brand-700">
                Replace
                <input type="file" className="sr-only" onChange={(event) => {
                  const next = event.target.files?.[0]
                  event.target.value = ''
                  if (next) onReplace(file.id, next)
                }} />
              </label>
              <button type="button" className="text-sm font-semibold text-red-700" onClick={() => onDeleteFile(file.id, file.name)}>Delete</button>
            </div>
            {(file.versions ?? []).length > 0 && (
              <ul className="mt-1 text-sm text-slate-500">
                {(file.versions ?? []).map((old) => (
                  <li key={old.id}>Earlier version · {old.name} · {shortDate(old.createdAt)}</li>
                ))}
              </ul>
            )}
          </li>
        ))}
      </ul>
      <div className="mt-6">
        <h3 className="font-semibold">People with access</h3>
        <ul className="mt-2 space-y-1 text-[15px]">
          {(folder.grants ?? []).map((grant) => (
            <li key={grant.userId} className="flex items-center justify-between gap-3">
              <span>{grant.displayName}</span>
              <button type="button" className="text-sm font-semibold text-red-700" onClick={() => onRevoke(grant.userId)}>Remove</button>
            </li>
          ))}
          {(folder.grants ?? []).length === 0 && <li className="text-slate-500">No one has been added by hand.</li>}
        </ul>
        {choices.length > 0 && (
          <form
            className="mt-3 flex gap-2"
            onSubmit={(event) => {
              event.preventDefault()
              if (buyerId) onGrant(buyerId)
            }}
          >
            <label className="text-sm">
              Grant access
              <select value={buyerId} onChange={(event) => setBuyerId(event.target.value)} className="mt-1 block rounded-lg border border-slate-300 px-3 py-2">
                <option value="">Choose a buyer</option>
                {choices.map((person) => <option key={person.userId} value={person.userId}>{person.displayName} · {person.reason}</option>)}
              </select>
            </label>
            <button type="submit" disabled={!buyerId || pending} className="self-end rounded-lg bg-ink px-3 py-2 text-sm font-semibold text-white disabled:bg-slate-200">Grant</button>
          </form>
        )}
      </div>
    </div>
  )
}

function Questions({
  productId, room, pending, onRun,
}: {
  productId: string
  room: DataRoom
  pending: boolean
  onRun: (req: { path: string; method: string; body?: unknown }) => void
}) {
  const files = room.folders.flatMap((folder) => folder.files)
  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 className="text-2xl font-bold tracking-tight">Questions</h2>
      {room.questions.length === 0 && <p className="mt-2 text-[15px] text-slate-600">Buyers ask these once diligence is underway.</p>}
      <ul className="mt-4 space-y-4">
        {room.questions.map((question) => (
          <li key={question.id} className="rounded-xl bg-slate-50 p-4">
            <p className="text-sm text-slate-500">{question.askerName} · {question.status}{question.folderName ? ` · ${question.folderName}` : ''}</p>
            <p className="mt-1 whitespace-pre-wrap">{question.question}</p>
            {question.answer && <p className="mt-3 whitespace-pre-wrap">{question.answer}</p>}
            {question.status !== 'closed' && (
              <AnswerForm
                files={files}
                pending={pending}
                onSend={(answer, fileIds) => onRun({
                  path: `/api/v1/studio/products/${productId}/data-room/questions/${question.id}/answer`,
                  method: 'POST',
                  body: { answer, fileIds },
                })}
                onClose={() => onRun({
                  path: `/api/v1/studio/products/${productId}/data-room/questions/${question.id}/close`,
                  method: 'POST',
                })}
              />
            )}
          </li>
        ))}
      </ul>
    </section>
  )
}

function AnswerForm({
  files, pending, onSend, onClose,
}: {
  files: { id: string; name: string }[]
  pending: boolean
  onSend: (answer: string, fileIds: string[]) => void
  onClose: () => void
}) {
  const [answer, setAnswer] = useState('')
  const [picked, setPicked] = useState<string[]>([])
  const id = useId()
  return (
    <form
      className="mt-3 space-y-2"
      onSubmit={(event) => {
        event.preventDefault()
        if (answer.trim()) onSend(answer.trim(), picked)
      }}
    >
      <label htmlFor={id} className="text-sm font-medium">Answer</label>
      <textarea id={id} value={answer} onChange={(event) => setAnswer(event.target.value)} rows={3} maxLength={8000} className="mt-1 w-full rounded-lg border border-slate-300 px-3 py-2" />
      {files.length > 0 && (
        <ul>
          {files.map((file) => (
            <li key={file.id}>
              <label className="text-sm">
                <input type="checkbox" className="mr-2" checked={picked.includes(file.id)} onChange={(event) => setPicked(event.target.checked ? [...picked, file.id] : picked.filter((item) => item !== file.id))} />
                {file.name}
              </label>
            </li>
          ))}
        </ul>
      )}
      <div className="flex gap-3">
        <button type="submit" disabled={pending || answer.trim() === ''} className="rounded-lg bg-ink px-3 py-1.5 text-sm font-semibold text-white disabled:bg-slate-200">Send answer</button>
        <button type="button" onClick={onClose} className="text-sm font-semibold text-slate-600">Close question</button>
      </div>
    </form>
  )
}

function Activity({ room }: { room: DataRoom }) {
  const rows = room.activity ?? []
  return (
    <section className="rounded-2xl border border-slate-200 bg-white p-7">
      <h2 className="text-2xl font-bold tracking-tight">Who looked</h2>
      {rows.length === 0 ? (
        <p className="mt-2 text-[15px] text-slate-600">No one has opened a file yet.</p>
      ) : (
        <div className="relative mt-4 overflow-x-auto">
          <table className="w-full text-left text-[15px]">
            <thead className="text-sm text-slate-500">
              <tr className="border-b border-slate-200">
                <th className="py-2 font-normal">Buyer</th>
                <th className="py-2 font-normal">Files viewed</th>
                <th className="py-2 font-normal">Downloads</th>
                <th className="py-2 font-normal">Last visit</th>
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => (
                <tr key={row.userId} className="border-b border-slate-100">
                  <td className="py-2 font-medium">{row.displayName}</td>
                  <td className="py-2 font-mono">{row.filesViewed}</td>
                  <td className="py-2 font-mono">{row.downloads}</td>
                  <td className="py-2">{row.lastVisit ? shortDate(row.lastVisit) : '—'}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  )
}
