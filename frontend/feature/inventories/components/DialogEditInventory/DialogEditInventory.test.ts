import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'

const updateProjectInventoryMock = vi.fn()
const loadRepositoriesMock = vi.fn()
const loadCredentialsMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('@/feature/repositories/providers/RepositoriesProvider', () => ({
  useRepositories: () => ({
    repositories: ref([{ id: 'r1', name: 'Repo 1' }]),
    loadRepositories: loadRepositoriesMock,
  }),
}))

vi.mock('@/feature/credentials/providers/CredentialsProvider', () => ({
  useCredentials: () => ({
    credentials: ref([{ id: 'c1', name: 'Cred 1' }]),
    loadCredentials: loadCredentialsMock,
  }),
}))

vi.mock('../../../../client', () => ({
  updateProjectInventory: (...args: unknown[]) =>
    updateProjectInventoryMock(...args),
}))

import DialogEditInventory from './DialogEditInventory.vue'

const inventory = {
  id: '1',
  name: 'Main',
  slug: 'main',
  kind: 'static' as const,
  repository_id: 'r1',
  credential_id: 'c1',
  become_id: undefined,
  content: 'all:\n  hosts:\n    localhost',
}

async function openDialog() {
  const wrapper = mount(DialogEditInventory, {
    props: { inventory },
    attachTo: document.body,
  })

  await wrapper.find('button[aria-label="Edit inventory"]').trigger('click')
  await flushPromises()

  return wrapper
}

async function submitForm() {
  document
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { cancelable: true, bubbles: true }))

  await new Promise((resolve) => setTimeout(resolve, 300))
  await flushPromises()
}

describe('DialogEditInventory', () => {
  beforeEach(() => {
    updateProjectInventoryMock.mockReset()
    loadRepositoriesMock.mockReset()
    loadCredentialsMock.mockReset()
    updateProjectInventoryMock.mockResolvedValue({
      data: { ...inventory },
      error: undefined,
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('does not render the form until opened', () => {
    const wrapper = mount(DialogEditInventory, {
      props: { inventory },
      attachTo: document.body,
    })

    expect(document.querySelector('form')).toBeNull()
    wrapper.unmount()
  })

  it('loads repositories/credentials and prefills the form when opened', async () => {
    const wrapper = await openDialog()

    expect(loadRepositoriesMock).toHaveBeenCalled()
    expect(loadCredentialsMock).toHaveBeenCalled()

    const nameInput =
      document.querySelector<HTMLInputElement>('input[name="name"]')

    expect(nameInput?.value).toBe('Main')

    wrapper.unmount()
  })

  it('submits the update', async () => {
    const wrapper = await openDialog()

    await submitForm()

    expect(updateProjectInventoryMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', inventory_id: '1' },
      body: {
        name: 'Main',
        slug: 'main',
        kind: 'static',
        repository_id: 'r1',
        credential_id: 'c1',
        become_id: undefined,
        content: 'all:\n  hosts:\n    localhost',
      },
    })
    expect(wrapper.emitted('updated')).toBeTruthy()

    wrapper.unmount()
  })
})
