import { beforeEach, describe, expect, it, vi } from 'vitest'

const streamMock = vi.fn()

vi.mock('../../../client', () => ({
  streamProjectExecution: (...args: unknown[]) => streamMock(...args),
}))

import { isTerminalStatus, useExecutionStream } from './useExecutionStream'

async function* events(...items: unknown[]) {
  for (const item of items) {
    yield item
  }
}

describe('useExecutionStream', () => {
  beforeEach(() => {
    streamMock.mockReset()
  })

  it('requests the stream of the given execution', async () => {
    streamMock.mockResolvedValue({ stream: events({}) })

    await useExecutionStream().start('p1', 'e1')

    expect(streamMock).toHaveBeenCalledWith(
      expect.objectContaining({
        path: { project_id: 'p1', execution_id: 'e1' },
      })
    )
  })

  it('collects output and follows the status until done', async () => {
    streamMock.mockResolvedValue({
      stream: events(
        { type: 'output', id: 'a', content: 'one\n' },
        { type: 'status', status: 'running' },
        { type: 'output', id: 'b', content: 'two\n' },
        { type: 'status', status: 'success' },
        {}
      ),
    })

    const stream = useExecutionStream()
    await stream.start('p1', 'e1')

    expect(stream.output.value).toBe('one\ntwo\n')
    expect(stream.status.value).toBe('success')
    expect(stream.isDone.value).toBe(true)
    expect(stream.isConnecting.value).toBe(false)
    expect(stream.hasFailed.value).toBe(false)
  })

  it('drops chunks it has already seen', async () => {
    streamMock.mockResolvedValue({
      stream: events(
        { type: 'output', id: 'a', content: 'one\n' },
        { type: 'output', id: 'a', content: 'one\n' },
        {}
      ),
    })

    const stream = useExecutionStream()
    await stream.start('p1', 'e1')

    expect(stream.output.value).toBe('one\n')
  })

  it('resumes after the server ended the stream without a final status', async () => {
    vi.useFakeTimers()

    streamMock
      .mockResolvedValueOnce({
        stream: events({ type: 'output', id: 'a', content: 'one\n' }),
      })
      .mockResolvedValueOnce({
        stream: events(
          { type: 'output', id: 'a', content: 'one\n' },
          { type: 'output', id: 'b', content: 'two\n' },
          {}
        ),
      })

    const stream = useExecutionStream()
    const started = stream.start('p1', 'e1')

    await vi.advanceTimersByTimeAsync(1500)
    await started

    vi.useRealTimers()

    expect(streamMock).toHaveBeenCalledTimes(2)
    expect(stream.output.value).toBe('one\ntwo\n')
    expect(stream.isDone.value).toBe(true)
  })

  it('gives up and reports a failure if the stream cannot be opened', async () => {
    streamMock.mockRejectedValue(new Error('forbidden'))

    const stream = useExecutionStream()
    await stream.start('p1', 'e1')

    expect(streamMock).toHaveBeenCalledTimes(1)
    expect(stream.hasFailed.value).toBe(true)
    expect(stream.isConnecting.value).toBe(false)
  })

  it('stops following when asked to', async () => {
    let signal: AbortSignal | undefined

    streamMock.mockImplementation(async (options: { signal: AbortSignal }) => {
      signal = options.signal

      return {
        stream: {
          [Symbol.asyncIterator]: () => ({
            next: () =>
              new Promise<IteratorResult<unknown>>((resolve) =>
                options.signal.addEventListener('abort', () =>
                  resolve({ done: true, value: undefined })
                )
              ),
          }),
        },
      }
    })

    const stream = useExecutionStream()
    const started = stream.start('p1', 'e1')

    await vi.waitFor(() => expect(signal).toBeDefined())

    stream.stop()
    await started

    expect(signal?.aborted).toBe(true)
  })
})

describe('isTerminalStatus', () => {
  it('knows the final statuses', () => {
    for (const status of ['success', 'failure', 'stopped', 'rejected']) {
      expect(isTerminalStatus(status)).toBe(true)
    }

    for (const status of [
      'waiting',
      'starting',
      'running',
      'stopping',
      '',
      undefined,
    ]) {
      expect(isTerminalStatus(status)).toBe(false)
    }
  })
})
