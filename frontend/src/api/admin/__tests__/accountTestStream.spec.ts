import { describe, expect, it, vi } from 'vitest'
import { readAccountTestEvents } from '../accountTestStream'

describe('account test events', () => {
  it('reads split UTF-8 output and a completion without a trailing newline', async () => {
    const encoder = new TextEncoder()
    const first = encoder.encode('data: {"type":"content","text":"')
    const multibyte = encoder.encode('糖果')
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(first)
        controller.enqueue(multibyte.slice(0, 1))
        controller.enqueue(multibyte.slice(1))
        controller.enqueue(encoder.encode('"}\r\n\r\ndata: {"type":"test_complete","success":true}'))
        controller.close()
      }
    })
    const onEvent = vi.fn()
    await readAccountTestEvents(stream, onEvent)

    expect(onEvent.mock.calls).toEqual([
      [{ type: 'content', text: '糖果' }],
      [{ type: 'test_complete', success: true }]
    ])
    expect(stream.locked).toBe(false)
  })

  it('stops reading and cancels the stream after a terminal event', async () => {
    const cancel = vi.fn()
    const stream = new ReadableStream<Uint8Array>({
      start(controller) {
        controller.enqueue(new TextEncoder().encode('data: {"type":"error","error":"interrupted"}\n\n'))
      },
      cancel
    })
    await readAccountTestEvents(stream, () => false)

    expect(cancel).toHaveBeenCalledOnce()
    expect(stream.locked).toBe(false)
  })
})
