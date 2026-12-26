import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'

const updateProjectRepositoryMock = vi.fn()
const loadCredentialsMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('@/feature/credentials/providers/CredentialsProvider', () => ({
  useCredentials: () => ({
    credentials: ref([{ id: 'c1', name: 'Cred 1' }]),
    loadCredentials: loadCredentialsMock,
  }),
}))

vi.mock('../../../../client', () => ({
  updateProjectRepository: (...args: unknown[]) =>
    updateProjectRepositoryMock(...args),
}))

import DialogEditRepository from './DialogEditRepository.vue'

const repository = {
  id: '1',
  name: 'Main',
  slug: 'main',
  url: 'https://example.com/repo.git',
  branch: 'main',
  credential_id: 'c1',
}

async function openDialog() {
  const wrapper = mount(DialogEditRepository, {
    props: { repository },
    attachTo: document.body,
  })

  await wrapper
    .find('button[aria-label="Edit repository"]')
    .trigger('click')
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

describe('DialogEditRepository', () => {
  beforeEach(() => {
    updateProjectRepositoryMock.mockReset()
    loadCredentialsMock.mockReset()
    updateProjectRepositoryMock.mockResolvedValue({
      data: { ...repository },
      error: undefined,
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('does not render the form until opened', () => {
    const wrapper = mount(DialogEditRepository, {
      props: { repository },
      attachTo: document.body,
    })

    expect(document.querySelector('form')).toBeNull()
    wrapper.unmount()
  })

  it('loads credentials and prefills the form when opened', async () => {
    const wrapper = await openDialog()

    expect(loadCredentialsMock).toHaveBeenCalled()

    const nameInput =
      document.querySelector<HTMLInputElement>('input[name="name"]')
    const urlInput =
      document.querySelector<HTMLInputElement>('input[name="url"]')

    expect(nameInput?.value).toBe('Main')
    expect(urlInput?.value).toBe('https://example.com/repo.git')

    wrapper.unmount()
  })

  it('submits the update', async () => {
    const wrapper = await openDialog()

    await submitForm()

    expect(updateProjectRepositoryMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', repository_id: '1' },
      body: {
        name: 'Main',
        slug: 'main',
        url: 'https://example.com/repo.git',
        branch: 'main',
        credential_id: 'c1',
      },
    })
    expect(wrapper.emitted('updated')).toBeTruthy()

    wrapper.unmount()
  })
})
