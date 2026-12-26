import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const updateProjectEnvironmentMock = vi.fn()
const createProjectEnvironmentSecretMock = vi.fn()
const updateProjectEnvironmentSecretMock = vi.fn()
const deleteProjectEnvironmentSecretMock = vi.fn()
const createProjectEnvironmentValueMock = vi.fn()
const updateProjectEnvironmentValueMock = vi.fn()
const deleteProjectEnvironmentValueMock = vi.fn()
const updateEnvironmentMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../providers/EnvironmentsProvider', () => ({
  useEnvironments: () => ({
    updateEnvironment: updateEnvironmentMock,
  }),
}))

vi.mock('../../../../client', () => ({
  updateProjectEnvironment: (...args: unknown[]) =>
    updateProjectEnvironmentMock(...args),
  createProjectEnvironmentSecret: (...args: unknown[]) =>
    createProjectEnvironmentSecretMock(...args),
  updateProjectEnvironmentSecret: (...args: unknown[]) =>
    updateProjectEnvironmentSecretMock(...args),
  deleteProjectEnvironmentSecret: (...args: unknown[]) =>
    deleteProjectEnvironmentSecretMock(...args),
  createProjectEnvironmentValue: (...args: unknown[]) =>
    createProjectEnvironmentValueMock(...args),
  updateProjectEnvironmentValue: (...args: unknown[]) =>
    updateProjectEnvironmentValueMock(...args),
  deleteProjectEnvironmentValue: (...args: unknown[]) =>
    deleteProjectEnvironmentValueMock(...args),
}))

import DialogEditEnvironment from './DialogEditEnvironment.vue'

const environment = {
  id: 'e1',
  project_id: 'p1',
  name: 'Production',
  slug: 'production',
  secrets: [{ id: 's1', name: 'API_KEY', kind: 'var' as const }],
  values: [
    { id: 'v1', name: 'STAGE', kind: 'var' as const, content: 'production' },
  ],
}

async function openDialog() {
  const wrapper = mount(DialogEditEnvironment, {
    props: { environment },
    attachTo: document.body,
  })

  await wrapper
    .find('button[aria-label="Edit environment"]')
    .trigger('click')
  await flushPromises()

  return wrapper
}

function setInput(selector: string, value: string) {
  const input = document.querySelector<HTMLInputElement>(selector)!
  input.value = value
  input.dispatchEvent(new Event('input'))
}

function click(selector: string) {
  document
    .querySelector<HTMLButtonElement>(selector)!
    .dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true }))
}

async function submitForm() {
  document
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { cancelable: true, bubbles: true }))

  await new Promise((resolve) => setTimeout(resolve, 300))
  await flushPromises()
}

describe('DialogEditEnvironment', () => {
  beforeEach(() => {
    updateProjectEnvironmentMock.mockReset()
    createProjectEnvironmentSecretMock.mockReset()
    updateProjectEnvironmentSecretMock.mockReset()
    deleteProjectEnvironmentSecretMock.mockReset()
    createProjectEnvironmentValueMock.mockReset()
    updateProjectEnvironmentValueMock.mockReset()
    deleteProjectEnvironmentValueMock.mockReset()
    updateEnvironmentMock.mockReset()

    updateProjectEnvironmentMock.mockResolvedValue({
      data: { ...environment },
      error: undefined,
    })
    createProjectEnvironmentSecretMock.mockResolvedValue({
      data: { id: 's2', name: '', kind: 'var' },
      error: undefined,
    })
    updateProjectEnvironmentSecretMock.mockResolvedValue({
      data: { id: 's1', name: 'API_KEY', kind: 'var' },
      error: undefined,
    })
    deleteProjectEnvironmentSecretMock.mockResolvedValue({ error: undefined })
    createProjectEnvironmentValueMock.mockResolvedValue({
      data: { id: 'v2', name: '', kind: 'var', content: '' },
      error: undefined,
    })
    updateProjectEnvironmentValueMock.mockResolvedValue({
      data: { id: 'v1', name: 'STAGE', kind: 'var', content: 'production' },
      error: undefined,
    })
    deleteProjectEnvironmentValueMock.mockResolvedValue({ error: undefined })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('prefills name/slug and renders existing secret/value rows', async () => {
    const wrapper = await openDialog()

    const nameInput =
      document.querySelector<HTMLInputElement>('input[name="name"]')
    expect(nameInput?.value).toBe('Production')

    const secretNameInput = document.querySelector<HTMLInputElement>(
      'input[aria-label="Secret name"]'
    )
    const valueNameInput = document.querySelector<HTMLInputElement>(
      'input[aria-label="Value name"]'
    )
    expect(secretNameInput?.value).toBe('API_KEY')
    expect(valueNameInput?.value).toBe('STAGE')

    wrapper.unmount()
  })

  it('updates a secret and omits content when left blank', async () => {
    const wrapper = await openDialog()

    click('button[aria-label="Save secret"]')
    await flushPromises()

    expect(updateProjectEnvironmentSecretMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', environment_id: 'e1', secret_id: 's1' },
      body: { name: 'API_KEY', kind: 'var', content: undefined },
    })

    wrapper.unmount()
  })

  it('deletes a secret row', async () => {
    deleteProjectEnvironmentSecretMock.mockResolvedValue({ error: undefined })

    const wrapper = await openDialog()

    click('button[aria-label="Delete secret"]')
    await flushPromises()

    expect(deleteProjectEnvironmentSecretMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', environment_id: 'e1', secret_id: 's1' },
    })
    expect(document.body.textContent).not.toContain('API_KEY')

    wrapper.unmount()
  })

  it('adds a new value row', async () => {
    createProjectEnvironmentValueMock.mockResolvedValue({
      data: { id: 'v2', name: 'REGION', kind: 'var', content: 'eu' },
      error: undefined,
    })

    const wrapper = await openDialog()

    setInput('input[aria-label="New value name"]', 'REGION')
    setInput('input[aria-label="New value content"]', 'eu')
    await flushPromises()

    click('button[aria-label="Add value"]')
    await flushPromises()

    expect(createProjectEnvironmentValueMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', environment_id: 'e1' },
      body: { name: 'REGION', kind: 'var', content: 'eu' },
    })

    const valueNameInputs = document.querySelectorAll<HTMLInputElement>(
      'input[aria-label="Value name"]'
    )
    const values = Array.from(valueNameInputs).map((input) => input.value)
    expect(values).toContain('REGION')

    wrapper.unmount()
  })

  it('submits name/slug only on save', async () => {
    const wrapper = await openDialog()

    await submitForm()

    expect(updateProjectEnvironmentMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', environment_id: 'e1' },
      body: { name: 'Production', slug: 'production' },
    })
    expect(wrapper.emitted('updated')).toBeTruthy()

    wrapper.unmount()
  })
})
