import { beforeEach, describe, expect, it, vi } from 'vitest'

type RequestHandler = (request: Request) => Request
type ResponseHandler = (
  response: Response,
  request: Request,
  options: { fetch?: typeof fetch }
) => Promise<Response>

let requestHandler: RequestHandler
let responseHandler: ResponseHandler

vi.mock('../../client/client.gen', () => ({
  client: {
    interceptors: {
      request: {
        use: (fn: RequestHandler) => {
          requestHandler = fn

          return 0
        },
      },
      response: {
        use: (fn: ResponseHandler) => {
          responseHandler = fn

          return 1
        },
      },
    },
  },
}))

import { handleUnauthorized } from './unauthorized'

function makeStore(signedIn = true, renews = true) {
  const store = {
    isAuthenticated: signedIn,
    tokens: signedIn ? { idToken: 'old' } : undefined,
    expireSession: vi.fn(),
    renew: vi.fn(async () => {
      if (renews) {
        store.tokens = { idToken: 'new' }
      }

      return renews
    }),
  }

  return store
}

function outgoing(token = 'old', body = '{"name":"x"}') {
  const request = new Request('https://gexec.test/api/v1/projects', {
    method: 'POST',
    headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'text/plain' },
    body,
  })

  return requestHandler(request)
}

function setup(store: ReturnType<typeof makeStore>, answers: number[]) {
  handleUnauthorized(
    store as unknown as Parameters<typeof handleUnauthorized>[0]
  )

  const sent: Request[] = []
  const send = vi.fn(async (input: RequestInfo | URL) => {
    sent.push(input instanceof Request ? input : new Request(input))

    return new Response('{}', { status: answers.shift() ?? 200 })
  })

  return { sent, send }
}

describe('handleUnauthorized', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('renews once and repeats the request with the new token', async () => {
    const store = makeStore()
    const { sent, send } = setup(store, [200])
    const request = outgoing()

    const answer = await responseHandler(
      new Response('{}', { status: 401 }),
      request,
      { fetch: send }
    )

    expect(answer.status).toBe(200)
    expect(store.renew).toHaveBeenCalledOnce()
    expect(send).toHaveBeenCalledOnce()
    expect(sent[0].headers.get('Authorization')).toBe('Bearer new')
    expect(await sent[0].text()).toBe('{"name":"x"}')
    expect(store.expireSession).not.toHaveBeenCalled()
  })

  it('ends the session when the renewal fails', async () => {
    const store = makeStore(true, false)
    const { send } = setup(store, [200])
    const first = new Response('{}', { status: 401 })

    const answer = await responseHandler(first, outgoing(), { fetch: send })

    expect(answer).toBe(first)
    expect(send).not.toHaveBeenCalled()
    expect(store.expireSession).toHaveBeenCalledOnce()
  })

  it('ends the session when the repeated request is refused again', async () => {
    const store = makeStore()
    const { send } = setup(store, [401])

    const answer = await responseHandler(
      new Response('{}', { status: 401 }),
      outgoing(),
      { fetch: send }
    )

    expect(answer.status).toBe(401)
    expect(send).toHaveBeenCalledOnce()
    expect(store.renew).toHaveBeenCalledOnce()
    expect(store.expireSession).toHaveBeenCalledOnce()
  })

  it('repeats every concurrent request with the renewed token', async () => {
    const store = makeStore()
    const { send } = setup(store, [200, 200, 200])

    const answers = await Promise.all(
      [outgoing(), outgoing(), outgoing()].map((request) =>
        responseHandler(new Response('{}', { status: 401 }), request, {
          fetch: send,
        })
      )
    )

    expect(answers.map((answer) => answer.status)).toEqual([200, 200, 200])
    expect(send).toHaveBeenCalledTimes(3)
    // The renewal itself is single flight in the store.
    expect(store.tokens?.idToken).toBe('new')
    expect(
      send.mock.calls.every(
        ([input]) =>
          (input as Request).headers.get('Authorization') === 'Bearer new'
      )
    ).toBe(true)
  })

  it('only repeats with the current token when it was renewed meanwhile', async () => {
    const store = makeStore()
    store.tokens = { idToken: 'newer' }
    const { sent, send } = setup(store, [200])

    await responseHandler(
      new Response('{}', { status: 401 }),
      outgoing('old'),
      {
        fetch: send,
      }
    )

    expect(store.renew).not.toHaveBeenCalled()
    expect(sent[0].headers.get('Authorization')).toBe('Bearer newer')
  })

  it('leaves other answers and a 401 while signed out alone', async () => {
    const store = makeStore()
    const { send } = setup(store, [])

    for (const status of [200, 403, 404, 500]) {
      const response = new Response('{}', { status })

      expect(await responseHandler(response, outgoing(), { fetch: send })).toBe(
        response
      )
    }

    const signedOut = makeStore(false)
    handleUnauthorized(
      signedOut as unknown as Parameters<typeof handleUnauthorized>[0]
    )

    const response = new Response('{}', { status: 401 })

    expect(await responseHandler(response, outgoing(), { fetch: send })).toBe(
      response
    )
    expect(store.renew).not.toHaveBeenCalled()
    expect(store.expireSession).not.toHaveBeenCalled()
    expect(signedOut.expireSession).not.toHaveBeenCalled()
    expect(send).not.toHaveBeenCalled()
  })
})
