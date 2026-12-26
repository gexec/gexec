import { onScopeDispose, ref } from 'vue'
import { streamProjectExecution } from '../../../client'

interface ExecutionEvent {
  type?: 'status' | 'output'
  status?: string
  id?: string
  content?: string
}

const terminalStatuses = new Set(['success', 'failure', 'stopped', 'rejected'])

const reconnectDelay = 1000
const maxRetryAttempts = 5

export function isTerminalStatus(status?: string): boolean {
  return terminalStatuses.has(status ?? '')
}

/**
 * Follows an execution live via server-sent events: its status and its log
 * output. The server replays the stored output on every connection, chunks
 * are deduplicated by id, so a reconnect simply catches up.
 */
export function useExecutionStream() {
  const status = ref('')
  const output = ref('')
  const isConnecting = ref(false)
  const isDone = ref(false)
  const hasFailed = ref(false)

  let controller: AbortController | null = null

  function stop() {
    controller?.abort()
    controller = null
  }

  async function start(projectId: string, executionId: string) {
    stop()

    const current = new AbortController()
    controller = current

    status.value = ''
    output.value = ''
    isDone.value = false
    hasFailed.value = false
    isConnecting.value = true

    const seen = new Set<string>()

    while (!current.signal.aborted && !isDone.value) {
      let errored = false

      try {
        const { stream } = await streamProjectExecution({
          path: { project_id: projectId, execution_id: executionId },
          signal: current.signal,
          sseMaxRetryAttempts: maxRetryAttempts,
          onSseError: () => {
            errored = true
          },
        })

        for await (const raw of stream) {
          const event = raw as ExecutionEvent

          isConnecting.value = false

          if (event.type === 'output') {
            if (event.id && seen.has(event.id)) {
              continue
            }

            if (event.id) {
              seen.add(event.id)
            }

            output.value += event.content ?? ''
          } else if (event.type === 'status') {
            status.value = event.status ?? ''
          } else {
            // The stream sends an empty "done" event as the last one.
            isDone.value = true
          }
        }
      } catch {
        errored = true
      }

      if (current.signal.aborted || isDone.value) {
        break
      }

      if (errored) {
        hasFailed.value = true

        break
      }

      // The server ended the stream without announcing a final status, e.g.
      // because of its maximum stream age, so resume where we left off.
      await new Promise((resolve) => setTimeout(resolve, reconnectDelay))
    }

    isConnecting.value = false
  }

  onScopeDispose(stop)

  return { status, output, isConnecting, isDone, hasFailed, start, stop }
}
