import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const updateProjectCredentialMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  updateProjectCredential: (...args: unknown[]) =>
    updateProjectCredentialMock(...args),
}))

import DialogEditCredentials from './DialogEditCredentials.vue'

const loginCredential = {
  id: '1',
  name: 'API key',
  slug: 'api-key',
  kind: 'login' as const,
}

async function openDialog(credential: typeof loginCredential) {
  const wrapper = mount(DialogEditCredentials, {
    props: { credential },
    attachTo: document.body,
  })

  await wrapper
    .find('button[aria-label="Edit credential"]')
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

describe('DialogEditCredentials', () => {
  beforeEach(() => {
    updateProjectCredentialMock.mockReset()
    updateProjectCredentialMock.mockResolvedValue({
      data: { ...loginCredential },
      error: undefined,
    })
  })

  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('does not render the form until opened', () => {
    const wrapper = mount(DialogEditCredentials, {
      props: { credential: loginCredential },
      attachTo: document.body,
    })

    expect(document.querySelector('form')).toBeNull()
    wrapper.unmount()
  })

  it('prefills name/slug/kind but leaves secret fields blank', async () => {
    const wrapper = await openDialog(loginCredential)

    const nameInput =
      document.querySelector<HTMLInputElement>('input[name="name"]')
    const slugInput =
      document.querySelector<HTMLInputElement>('input[name="slug"]')
    const passwordInput = document.querySelector<HTMLInputElement>(
      'input[name="login.password"]'
    )

    expect(nameInput?.value).toBe('API key')
    expect(slugInput?.value).toBe('api-key')
    expect(passwordInput?.value).toBe('')

    wrapper.unmount()
  })

  it('omits untouched secret fields from the update body', async () => {
    const wrapper = await openDialog(loginCredential)

    await submitForm()

    expect(updateProjectCredentialMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', credential_id: '1' },
      body: { name: 'API key', slug: 'api-key', kind: 'login' },
    })
    expect(wrapper.emitted('updated')).toBeTruthy()

    wrapper.unmount()
  })

  it('includes a secret field once the user types a new value', async () => {
    const wrapper = await openDialog(loginCredential)

    const passwordInput = document.querySelector<HTMLInputElement>(
      'input[name="login.password"]'
    )!
    passwordInput.value = 'new-secret'
    passwordInput.dispatchEvent(new Event('input'))
    await flushPromises()

    await submitForm()

    expect(updateProjectCredentialMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', credential_id: '1' },
      body: {
        name: 'API key',
        slug: 'api-key',
        kind: 'login',
        login: { password: 'new-secret' },
      },
    })

    wrapper.unmount()
  })
})
