import { Select } from '@/components/ui/select'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const listGroupProjectsMock = vi.fn()
const attachGroupToProjectMock = vi.fn()
const permitGroupProjectMock = vi.fn()
const deleteGroupFromProjectMock = vi.fn()
const listProjectsMock = vi.fn()

vi.mock('../../../../client', () => ({
  listGroupProjects: (...args: unknown[]) => listGroupProjectsMock(...args),
  attachGroupToProject: (...args: unknown[]) =>
    attachGroupToProjectMock(...args),
  permitGroupProject: (...args: unknown[]) => permitGroupProjectMock(...args),
  deleteGroupFromProject: (...args: unknown[]) =>
    deleteGroupFromProjectMock(...args),
  listProjects: (...args: unknown[]) => listProjectsMock(...args),
}))

vi.mock('@/components/ui/toast', () => ({
  toast: vi.fn(),
}))

import GroupProjectsPanel from './GroupProjectsPanel.vue'

function mountPanel() {
  return mount(GroupProjectsPanel, {
    props: { groupId: 'group-1' },
    attachTo: document.body,
  })
}

describe('GroupProjectsPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listGroupProjectsMock.mockResolvedValue({
      data: {
        total: 1,
        limit: 100,
        offset: 0,
        projects: [
          {
            project_id: 'p1',
            group_id: 'group-1',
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

  it('loads group projects on mount', async () => {
    mountPanel()
    await flushPromises()

    expect(listGroupProjectsMock).toHaveBeenCalledWith({
      path: { group_id: 'group-1' },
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
    deleteGroupFromProjectMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    await wrapper.find('button[aria-label="Detach project"]').trigger('click')
    await flushPromises()

    expect(deleteGroupFromProjectMock).toHaveBeenCalledWith({
      path: { group_id: 'group-1' },
      body: { project: 'p1' },
    })
  })

  it('changes a perm via the row select', async () => {
    permitGroupProjectMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    const rowPermSelect = wrapper.findAllComponents(Select)[0]
    rowPermSelect.vm.$emit('update:modelValue', 'owner')
    await flushPromises()

    expect(permitGroupProjectMock).toHaveBeenCalledWith({
      path: { group_id: 'group-1' },
      body: { project: 'p1', perm: 'owner' },
    })
  })

  it('attaches a selected project with the selected perm', async () => {
    attachGroupToProjectMock.mockResolvedValue({})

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

    expect(attachGroupToProjectMock).toHaveBeenCalledWith({
      path: { group_id: 'group-1' },
      body: { project: 'p2', perm: 'owner' },
    })
  })
})
