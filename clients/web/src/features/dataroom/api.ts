import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { apiFetch, apiFetchBlob } from '../../lib/api'
import { dataRoomResponseSchema, type DataRoom } from './schemas'

export function dataRoomKey(path: string) {
  return ['dataroom', path] as const
}

export function useDataRoom(path: string, enabled = true) {
  return useQuery({
    queryKey: dataRoomKey(path),
    enabled,
    queryFn: async ({ signal }) => (await apiFetch(path, dataRoomResponseSchema, { signal })).room,
  })
}

/** A mutation that stores the room the server returns. */
export function useDataRoomAction(queryPath: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: async (req: { path: string; method: string; body?: unknown; form?: FormData }) =>
      (await apiFetch(req.path, dataRoomResponseSchema, { method: req.method, body: req.body, form: req.form })).room,
    onSuccess: (room: DataRoom) => {
      qc.setQueryData(dataRoomKey(queryPath), room)
    },
  })
}

export async function downloadDataRoomFile(id: string, name: string) {
  const blob = await apiFetchBlob(`/api/v1/data-room/files/${id}?download=1`)
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}

export function previewDataRoomFile(id: string) {
  return apiFetchBlob(`/api/v1/data-room/files/${id}`)
}
