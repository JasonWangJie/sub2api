import { ADMIN_UI_REQUEST_HEADER } from '../adminUIRequest'
import { buildApiUrl } from '../url'

export interface AccountTestRequest {
  model_id: string
  prompt: string
  mode?: string
  reasoning_effort?: string
  image_data_url?: string
  audio_data_url?: string
}

export interface AccountTestEvent {
  type: string
  text?: string
  model?: string
  success?: boolean
  error?: string
  image_url?: string
  audio_url?: string
  video_url?: string
  mime_type?: string
}

export function openAccountTestStream(id: number, request: AccountTestRequest, signal: AbortSignal) {
  return fetch(buildApiUrl(`/admin/accounts/${id}/test`), {
    method: 'POST',
    headers: {
      Authorization: `Bearer ${localStorage.getItem('auth_token')}`,
      'Content-Type': 'application/json',
      [ADMIN_UI_REQUEST_HEADER]: '1'
    },
    body: JSON.stringify(request),
    signal
  })
}

export async function readAccountTestEvents(
  body: ReadableStream<Uint8Array>,
  onEvent: (event: AccountTestEvent) => boolean | void
): Promise<void> {
  const reader = body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''
  let finished = false

  const handleLine = (line: string) => {
    if (!line.startsWith('data:')) return
    let event: AccountTestEvent
    try {
      event = JSON.parse(line.slice(5))
    } catch {
      return
    }
    if (event && typeof event.type === 'string') return onEvent(event)
  }

  try {
    while (true) {
      const { done, value } = await reader.read()
      if (done) {
        finished = true
        handleLine(buffer + decoder.decode())
        return
      }
      buffer += decoder.decode(value, { stream: true })
      const lines = buffer.split('\n')
      buffer = lines.pop() ?? ''
      for (const line of lines) {
        if (handleLine(line) === false) return
      }
    }
  } finally {
    if (!finished) void reader.cancel().catch(() => undefined)
    reader.releaseLock()
  }
}
