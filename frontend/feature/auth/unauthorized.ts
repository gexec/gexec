import { client } from '../../client/client.gen'
import { useAuthStore } from './store/auth'

/**
 * Signs the user out and sends them to the sign-in page whenever the server
 * answers an API call with 401, i.e. the token is missing, expired or no
 * longer maps to a user. A 401 while not signed in, like a failed login, is
 * left to the caller.
 */
export function handleUnauthorized(authStore: ReturnType<typeof useAuthStore>) {
  return client.interceptors.response.use(async (response) => {
    if (response.status === 401 && authStore.isAuthenticated) {
      await authStore.expireSession()
    }

    return response
  })
}
