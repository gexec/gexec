import { Select } from '@/components/ui/select'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const listUserProjectsMock = vi.fn()
const attachUserToProjectMock = vi.fn()
const permitUserProjectMock = vi.fn()
const deleteUserFromProjectMock = vi.fn()
const listProjectsMock = vi.fn()

vi.mock('../../../../client', () => ({
  listUserProjects: (...args: unknown[]) => listUserProjectsMock(...args),
  attachUserToProject: (...args: unknown[]) =>
    attachUserToProjectMock(...args),
  permitUserProject: (...args: unknown[]) => permitUserProjectMock(...args),
  deleteUserFromProject: (...args: unknown[]) =>
    deleteUserFromProjectMock(...args),
  listProjects: (...args: unknown[]) => listProjectsMock(...args),
}))

vi.mock('@/components/ui/toast', () => ({
  toast: vi.fn(),
}))

import UserProjectsPanel from './UserProjectsPanel.vue'

function mountPanel() {
  return mount(UserProjectsPanel, {
    props: { userId: 'user-1' },
    attachTo: document.body,
  })
}

describe('UserProjectsPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listUserProjectsMock.mockResolvedValue({
      data: {
        total: 1,
        limit: 100,
        offset: 0,
        projects: [
          {
            project_id: 'p1',
            user_id: 'user-1',
            perm: 'admin',
            project: { id: 'p1', name: 'Infra', slug: 'infra' },
          },
        ],
      },
    })
    listProjectsMock.mockResolvedValue({
      data: {
        total: 2,
        limit: 100,
        offset: 0,
        projects: [
          { id: 'p1', name: 'Infra', slug: 'infra' },
          { id: 'p2', name: 'Website', slug: 'website' },
        ],
      },
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('loads user projects on mount', async () => {
    mountPanel()
    await flushPromises()

    expect(listUserProjectsMock).toHaveBeenCalledWith({
      path: { user_id: 'user-1' },
    })
  })

  it('renders the attached project', async () => {
    const wrapper = mountPanel()
    await flushPromises()

    expect(wrapper.text()).toContain('Infra')
  })

  it('only offers unattached projects for attaching', async () => {
    const wrapper = mountPanel()
    await flushPromises()

    const projectSelectTrigger = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Select a project'))
    await projectSelectTrigger!.trigger('pointerdown')
    await flushPromises()

    const options = Array.from(
      document.querySelectorAll('[role="option"]')
    ).map((option) => option.textContent?.trim())

    expect(options).toContain('Website')
    expect(options).not.toContain('Infra')
  })

  it('detaches a project when the detach button is clicked', async () => {
    deleteUserFromProjectMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    await wrapper.find('button[aria-label="Detach project"]').trigger('click')
    await flushPromises()

    expect(deleteUserFromProjectMock).toHaveBeenCalledWith({
      path: { user_id: 'user-1' },
      body: { project: 'p1' },
    })
  })

  it('changes a perm via the row select', async () => {
    permitUserProjectMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    const rowPermSelect = wrapper.findAllComponents(Select)[0]
    rowPermSelect.vm.$emit('update:modelValue', 'owner')
    await flushPromises()

    expect(permitUserProjectMock).toHaveBeenCalledWith({
      path: { user_id: 'user-1' },
      body: { project: 'p1', perm: 'owner' },
    })
  })

  it('attaches a selected project with the selected perm', async () => {
    attachUserToProjectMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    const selects = wrapper.findAllComponents(Select)
    const projectSelect = selects[selects.length - 2]
    const permSelect = selects[selects.length - 1]

    projectSelect.vm.$emit('update:modelValue', 'p2')
    await flushPromises()
    permSelect.vm.$emit('update:modelValue', 'owner')
    await flushPromises()

    const attachButton = wrapper
      .findAll('button')
      .find((button) => button.text() === 'Attach')
    await attachButton!.trigger('click')
    await flushPromises()

    expect(attachUserToProjectMock).toHaveBeenCalledWith({
      path: { user_id: 'user-1' },
      body: { project: 'p2', perm: 'owner' },
    })
  })
})
