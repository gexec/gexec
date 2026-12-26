import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'

const listProjectCredentialsMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  listProjectCredentials: (...args: unknown[]) =>
    listProjectCredentialsMock(...args),
}))

import CredentialsProvider from './CredentialsProvider.vue'
import { useCredentials } from './context'

function mountWithContext() {
  let context!: NonNullable<ReturnType<typeof useCredentials>>

  const Consumer = defineComponent({
    setup() {
      context = useCredentials()
      return () => h('div')
    },
  })

  mount(CredentialsProvider, {
    slots: {
      default: () => h(Consumer),
    },
  })

  return context
}

describe('CredentialsProvider', () => {
  beforeEach(() => {
    listProjectCredentialsMock.mockReset()
  })

  it('starts with an empty, non-loading state', () => {
    const { credentials, isLoading } = mountWithContext()

    expect(credentials.value).toEqual([])
    expect(isLoading.value).toBe(false)
  })

  it('loads credentials for the selected project', async () => {
    listProjectCredentialsMock.mockResolvedValue({
      data: { credentials: [{ id: '1', name: 'Prod' }], total: 1 },
      error: undefined,
    })

    const { credentials, loadCredentials } = mountWithContext()

    await loadCredentials()

    expect(listProjectCredentialsMock).toHaveBeenCalledWith({
      path: { project_id: 'p1' },
    })
    expect(credentials.value).toHaveLength(1)
  })

  it('prepends a new credential', () => {
    const { credentials, addCredentials } = mountWithContext()

    addCredentials({ id: '1', name: 'Prod' })

    expect(credentials.value).toEqual([{ id: '1', name: 'Prod' }])
  })

  it('updates an existing credential by id', () => {
    const { credentials, addCredentials, updateCredentials } =
      mountWithContext()

    addCredentials({ id: '1', name: 'Prod' })
    updateCredentials({ id: '1', name: 'Renamed' })

    expect(credentials.value).toEqual([{ id: '1', name: 'Renamed' }])
  })

  it('removes a credential by id', () => {
    const { credentials, addCredentials, removeCredentials } =
      mountWithContext()

    addCredentials({ id: '1', name: 'Prod' })
    removeCredentials('1')

    expect(credentials.value).toEqual([])
  })
})
