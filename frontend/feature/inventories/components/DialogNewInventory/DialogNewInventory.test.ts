import { Select } from '@/components/ui/select'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'

const createProjectInventoryMock = vi.fn()
const loadRepositoriesMock = vi.fn()
const loadCredentialsMock = vi.fn()
const addInventoryMock = vi.fn()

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

vi.mock('../../providers/InventoriesProvider', () => ({
  useInventories: () => ({
    addInventory: addInventoryMock,
  }),
}))

vi.mock('../../../../client', () => ({
  createProjectInventory: (...args: unknown[]) =>
    createProjectInventoryMock(...args),
}))

import DialogNewInventory from './DialogNewInventory.vue'

async function openDialog() {
  const wrapper = mount(DialogNewInventory, { attachTo: document.body })

  await wrapper.find('button').trigger('click')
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

describe('DialogNewInventory', () => {
  beforeEach(() => {
    createProjectInventoryMock.mockReset()
    loadRepositoriesMock.mockReset()
    loadCredentialsMock.mockReset()
    addInventoryMock.mockReset()

    createProjectInventoryMock.mockResolvedValue({
      data: { id: '1', name: 'Main' },
      error: undefined,
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('loads repositories and credentials when opened', async () => {
    await openDialog()

    expect(loadRepositoriesMock).toHaveBeenCalled()
    expect(loadCredentialsMock).toHaveBeenCalled()
  })

  it('creates an inventory with the selected repository and credential', async () => {
    const wrapper = await openDialog()

    const nameInput =
      document.querySelector<HTMLInputElement>('input[name="name"]')!
    nameInput.value = 'Production hosts'
    nameInput.dispatchEvent(new Event('input'))

    const slugInput =
      document.querySelector<HTMLInputElement>('input[name="slug"]')!
    slugInput.value = 'production-hosts'
    slugInput.dispatchEvent(new Event('input'))
    await flushPromises()

    // Select order in the template: kind, repository_id, credential_id, become_id
    const selects = wrapper.findAllComponents(Select)
    selects[1].vm.$emit('update:modelValue', 'r1')
    selects[2].vm.$emit('update:modelValue', 'c1')
    await flushPromises()

    await submitForm()

    expect(createProjectInventoryMock).toHaveBeenCalledWith({
      path: { project_id: 'p1' },
      body: expect.objectContaining({
        name: 'Production hosts',
        slug: 'production-hosts',
        kind: 'static',
        repository_id: 'r1',
        credential_id: 'c1',
        become_id: undefined,
      }),
    })
    expect(addInventoryMock).toHaveBeenCalledWith({ id: '1', name: 'Main' })

    wrapper.unmount()
  })
})
