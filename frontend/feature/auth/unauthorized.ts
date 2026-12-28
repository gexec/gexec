import { client } from '../../client/client.gen'
import { useAuthStore } from './store/auth'

/**
 * Handles an API answer 401, i.e. the token ended, was revoked or no longer
 * maps to a user. The token is renewed once, concurrent requests share that
 * renewal, and the request is repeated once with the new token. When the
 * renewal fails or the repeated request is refused again, the session ends and
 * the user signs in again, returning to the page they were on. A 401 while not
 * signed in, like a failed sign in, is left to the caller.
 */
export function handleUnauthorized(authStore: ReturnType<typeof useAuthStore>) {
  // A request is consumed when it is sent, so a copy is kept to send it again.
  const copies = new WeakMap<Request, Request>()

  client.interceptors.request.use((request) => {
    copies.set(request, request.clone())

    return request
  })

  return client.interceptors.response.use(
    async (response, request, options) => {
      if (response.status !== 401 || !authStore.isAuthenticated) {
        return response
      }

      const copy = copies.get(request)

      if (!copy) {
        await authStore.expireSession()

        return response
      }

      copies.delete(request)

      const sent = request.headers.get('Authorization')
      const current = () => `Bearer ${authStore.tokens?.idToken ?? ''}`

      // Another request may have renewed the token while this one was away.
      if (sent !== current() && !authStore.tokens) {
        await authStore.expireSession()

        return response
      }

      if (sent === current() && !(await authStore.renew())) {
        await authStore.expireSession()

        return response
      }

      const headers = new Headers(copy.headers)
      headers.set('Authorization', current())

      const send = options.fetch ?? globalThis.fetch
      const retried = await send(new Request(copy, { headers }))

      if (retried.status === 401) {
        await authStore.expireSession()
      }

      return retried
    }
  )
}
