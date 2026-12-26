import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'

const updateProjectTemplateMock = vi.fn()
const createProjectTemplateSurveyMock = vi.fn()
const updateProjectTemplateSurveyMock = vi.fn()
const deleteProjectTemplateSurveyMock = vi.fn()
const createProjectTemplateVaultMock = vi.fn()
const updateProjectTemplateVaultMock = vi.fn()
const deleteProjectTemplateVaultMock = vi.fn()
const updateTemplateMock = vi.fn()
const loadRepositoriesMock = vi.fn()
const loadInventoriesMock = vi.fn()
const loadEnvironmentsMock = vi.fn()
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

vi.mock('@/feature/inventories/providers/InventoriesProvider', () => ({
  useInventories: () => ({
    inventories: ref([{ id: 'i1', name: 'Inventory 1' }]),
    loadInventories: loadInventoriesMock,
  }),
}))

vi.mock('@/feature/environments/providers/EnvironmentsProvider', () => ({
  useEnvironments: () => ({
    environments: ref([{ id: 'e1', name: 'Environment 1' }]),
    loadEnvironments: loadEnvironmentsMock,
  }),
}))

vi.mock('@/feature/credentials/providers/CredentialsProvider', () => ({
  useCredentials: () => ({
    credentials: ref([{ id: 'c1', name: 'Cred 1' }]),
    loadCredentials: loadCredentialsMock,
  }),
}))

vi.mock('../../providers/TemplatesProvider', () => ({
  useTemplates: () => ({
    updateTemplate: updateTemplateMock,
  }),
}))

vi.mock('../../../../client', () => ({
  updateProjectTemplate: (...args: unknown[]) =>
    updateProjectTemplateMock(...args),
  createProjectTemplateSurvey: (...args: unknown[]) =>
    createProjectTemplateSurveyMock(...args),
  updateProjectTemplateSurvey: (...args: unknown[]) =>
    updateProjectTemplateSurveyMock(...args),
  deleteProjectTemplateSurvey: (...args: unknown[]) =>
    deleteProjectTemplateSurveyMock(...args),
  createProjectTemplateVault: (...args: unknown[]) =>
    createProjectTemplateVaultMock(...args),
  updateProjectTemplateVault: (...args: unknown[]) =>
    updateProjectTemplateVaultMock(...args),
  deleteProjectTemplateVault: (...args: unknown[]) =>
    deleteProjectTemplateVaultMock(...args),
}))

import DialogEditTemplate from './DialogEditTemplate.vue'

const template = {
  id: 't1',
  project_id: 'p1',
  name: 'Deploy',
  slug: 'deploy',
  repository_id: 'r1',
  surveys: [
    {
      id: 's1',
      name: 'size',
      title: 'Size',
      kind: 'enum' as const,
      required: false,
      values: [{ id: 'v1', name: 'small', value: 's' }],
    },
  ],
  vaults: [{ id: 'va1', name: 'main-vault', kind: 'password' as const }],
}

async function openDialog() {
  const wrapper = mount(DialogEditTemplate, {
    props: { template },
    attachTo: document.body,
  })

  await wrapper.find('button[aria-label="Edit template"]').trigger('click')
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

describe('DialogEditTemplate', () => {
  beforeEach(() => {
    updateProjectTemplateMock.mockReset()
    createProjectTemplateSurveyMock.mockReset()
    updateProjectTemplateSurveyMock.mockReset()
    deleteProjectTemplateSurveyMock.mockReset()
    createProjectTemplateVaultMock.mockReset()
    updateProjectTemplateVaultMock.mockReset()
    deleteProjectTemplateVaultMock.mockReset()
    updateTemplateMock.mockReset()
    loadRepositoriesMock.mockReset()
    loadInventoriesMock.mockReset()
    loadEnvironmentsMock.mockReset()
    loadCredentialsMock.mockReset()

    updateProjectTemplateMock.mockResolvedValue({
      data: { ...template },
      error: undefined,
    })
    updateProjectTemplateSurveyMock.mockResolvedValue({
      data: {
        id: 's1',
        name: 'size',
        title: 'Size',
        kind: 'enum',
        required: false,
        values: [{ id: 'v1', name: 'small', value: 's' }],
      },
      error: undefined,
    })
    deleteProjectTemplateSurveyMock.mockResolvedValue({ error: undefined })
    createProjectTemplateVaultMock.mockResolvedValue({
      data: { id: 'va2', name: 'new-vault', kind: 'password' },
      error: undefined,
    })
    deleteProjectTemplateVaultMock.mockResolvedValue({ error: undefined })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('prefills scalar fields and renders existing survey/vault rows', async () => {
    const wrapper = await openDialog()

    const nameInput = document.querySelector<HTMLInputElement>(
      'input[name="name"]'
    )
    expect(nameInput?.value).toBe('Deploy')

    const surveyNameInput = document.querySelector<HTMLInputElement>(
      'input[aria-label="Survey name"]'
    )
    const vaultNameInput = document.querySelector<HTMLInputElement>(
      'input[aria-label="Vault name"]'
    )
    expect(surveyNameInput?.value).toBe('size')
    expect(vaultNameInput?.value).toBe('main-vault')
    expect(document.body.textContent).toContain('small = s')

    wrapper.unmount()
  })

  it('saves a survey row including its enum values', async () => {
    const wrapper = await openDialog()

    click('button[aria-label="Save survey"]')
    await flushPromises()

    expect(updateProjectTemplateSurveyMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', template_id: 't1', survey_id: 's1' },
      body: {
        name: 'size',
        title: 'Size',
        description: undefined,
        kind: 'enum',
        required: false,
        values: [{ id: 'v1', name: 'small', value: 's' }],
      },
    })

    wrapper.unmount()
  })

  it('deletes a survey row', async () => {
    const wrapper = await openDialog()

    click('button[aria-label="Delete survey"]')
    await flushPromises()

    expect(deleteProjectTemplateSurveyMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', template_id: 't1', survey_id: 's1' },
    })
    expect(document.body.textContent).not.toContain('main-vault size')

    wrapper.unmount()
  })

  it('adds a new vault row', async () => {
    const wrapper = await openDialog()

    setInput('input[aria-label="New vault name"]', 'new-vault')
    await flushPromises()

    click('button[aria-label="Add vault"]')
    await flushPromises()

    expect(createProjectTemplateVaultMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', template_id: 't1' },
      body: {
        name: 'new-vault',
        kind: 'password',
        credential_id: undefined,
        script: undefined,
      },
    })

    const vaultNameInputs = document.querySelectorAll<HTMLInputElement>(
      'input[aria-label="Vault name"]'
    )
    const names = Array.from(vaultNameInputs).map((input) => input.value)
    expect(names).toContain('new-vault')

    wrapper.unmount()
  })

  it('deletes a vault row', async () => {
    const wrapper = await openDialog()

    click('button[aria-label="Delete vault"]')
    await flushPromises()

    expect(deleteProjectTemplateVaultMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', template_id: 't1', vault_id: 'va1' },
    })
    expect(document.body.textContent).not.toContain('main-vault')

    wrapper.unmount()
  })

  it('submits scalar fields only on the main save, without surveys/vaults', async () => {
    const wrapper = await openDialog()

    await submitForm()

    expect(updateProjectTemplateMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', template_id: 't1' },
      body: expect.not.objectContaining({ surveys: expect.anything() }),
    })
    expect(updateProjectTemplateMock).toHaveBeenCalledWith({
      path: { project_id: 'p1', template_id: 't1' },
      body: expect.not.objectContaining({ vaults: expect.anything() }),
    })
    expect(wrapper.emitted('updated')).toBeTruthy()

    wrapper.unmount()
  })
})
