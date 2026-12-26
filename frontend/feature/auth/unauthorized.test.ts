import { beforeEach, describe, expect, it, vi } from 'vitest'

let responseHandler: (response: Response) => Promise<Response>

vi.mock('../../client/client.gen', () => ({
  client: {
    interceptors: {
      response: {
        use: (fn: typeof responseHandler) => {
          responseHandler = fn

          return 1
        },
      },
    },
  },
}))

import { handleUnauthorized } from './unauthorized'

function authStore(isAuthenticated: boolean) {
  return {
    isAuthenticated,
    expireSession: vi.fn(),
  } as unknown as Parameters<typeof handleUnauthorized>[0]
}

describe('handleUnauthorized', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('expires the session on a 401 while signed in', async () => {
    const store = authStore(true)
    handleUnauthorized(store)

    const response = new Response('{}', { status: 401 })

    expect(await responseHandler(response)).toBe(response)
    expect(store.expireSession).toHaveBeenCalledOnce()
  })

  it('leaves a 401 alone while not signed in, e.g. a failed login', async () => {
    const store = authStore(false)
    handleUnauthorized(store)

    await responseHandler(new Response('{}', { status: 401 }))

    expect(store.expireSession).not.toHaveBeenCalled()
  })

  it('ignores other error statuses', async () => {
    const store = authStore(true)
    handleUnauthorized(store)

    for (const status of [200, 403, 404, 500]) {
      await responseHandler(new Response('{}', { status }))
    }

    expect(store.expireSession).not.toHaveBeenCalled()
  })
})
