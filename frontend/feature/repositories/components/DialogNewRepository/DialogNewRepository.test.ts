import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'

const createProjectRepositoryMock = vi.fn()
const loadCredentialsMock = vi.fn()
const addRepositoryMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('@/feature/credentials/providers/CredentialsProvider', () => ({
  useCredentials: () => ({
    credentials: ref([{ id: 'c1', name: 'Cred 1' }]),
    isLoading: ref(false),
    loadCredentials: loadCredentialsMock,
  }),
}))

vi.mock('../../providers/RepositoriesProvider', () => ({
  useRepositories: () => ({ addRepository: addRepositoryMock }),
}))

vi.mock('../../../../client', () => ({
  createProjectRepository: (...args: unknown[]) =>
    createProjectRepositoryMock(...args),
}))

import DialogNewRepository from './DialogNewRepository.vue'

async function openDialog() {
  const wrapper = mount(DialogNewRepository, { attachTo: document.body })

  await wrapper.find('button').trigger('click')
  await flushPromises()

  return wrapper
}

describe('DialogNewRepository', () => {
  beforeEach(() => {
    createProjectRepositoryMock.mockReset()
    loadCredentialsMock.mockReset()
    addRepositoryMock.mockReset()
    createProjectRepositoryMock.mockResolvedValue({
      data: { id: 'r1', name: 'Main' },
      error: undefined,
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('does not render the form until opened', () => {
    const wrapper = mount(DialogNewRepository, { attachTo: document.body })

    expect(document.querySelector('form')).toBeNull()
    wrapper.unmount()
  })

  it('loads the credentials and shows the form when opened', async () => {
    const wrapper = await openDialog()

    expect(loadCredentialsMock).toHaveBeenCalled()
    expect(document.querySelector('input[name="name"]')).not.toBeNull()
    expect(document.querySelector('input[name="url"]')).not.toBeNull()

    wrapper.unmount()
  })

  it('does not submit an empty form', async () => {
    const wrapper = await openDialog()

    document
      .querySelector('form')!
      .dispatchEvent(new Event('submit', { cancelable: true, bubbles: true }))

    await new Promise((resolve) => setTimeout(resolve, 300))
    await flushPromises()

    expect(createProjectRepositoryMock).not.toHaveBeenCalled()

    wrapper.unmount()
  })
})
