import { Select } from '@/components/ui/select'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const listProjectGroupsMock = vi.fn()
const attachProjectToGroupMock = vi.fn()
const permitProjectGroupMock = vi.fn()
const deleteProjectFromGroupMock = vi.fn()
const listGroupsMock = vi.fn()

vi.mock('../../../../client', () => ({
  listProjectGroups: (...args: unknown[]) => listProjectGroupsMock(...args),
  attachProjectToGroup: (...args: unknown[]) =>
    attachProjectToGroupMock(...args),
  permitProjectGroup: (...args: unknown[]) => permitProjectGroupMock(...args),
  deleteProjectFromGroup: (...args: unknown[]) =>
    deleteProjectFromGroupMock(...args),
  listGroups: (...args: unknown[]) => listGroupsMock(...args),
}))

vi.mock('@/components/ui/toast', () => ({
  toast: vi.fn(),
}))

import ProjectGroupsPanel from './ProjectGroupsPanel.vue'

function mountPanel() {
  return mount(ProjectGroupsPanel, {
    props: { projectId: 'project-1' },
    attachTo: document.body,
  })
}

describe('ProjectGroupsPanel', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    listProjectGroupsMock.mockResolvedValue({
      data: {
        total: 1,
        limit: 100,
        offset: 0,
        groups: [
          {
            group_id: 'g1',
            project_id: 'project-1',
            perm: 'admin',
            group: { id: 'g1', name: 'Admins', slug: 'admins' },
          },
        ],
      },
    })
    listGroupsMock.mockResolvedValue({
      data: {
        total: 2,
        limit: 100,
        offset: 0,
        groups: [
          { id: 'g1', name: 'Admins', slug: 'admins' },
          { id: 'g2', name: 'Editors', slug: 'editors' },
        ],
      },
    })
  })

  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('loads project groups on mount', async () => {
    mountPanel()
    await flushPromises()

    expect(listProjectGroupsMock).toHaveBeenCalledWith({
      path: { project_id: 'project-1' },
    })
  })

  it('renders the attached group', async () => {
    const wrapper = mountPanel()
    await flushPromises()

    expect(wrapper.text()).toContain('Admins')
  })

  it('only offers unattached groups for attaching', async () => {
    const wrapper = mountPanel()
    await flushPromises()

    const groupSelectTrigger = wrapper
      .findAll('button')
      .find((button) => button.text().includes('Select a group'))
    await groupSelectTrigger!.trigger('pointerdown')
    await flushPromises()

    const options = Array.from(
      document.querySelectorAll('[role="option"]')
    ).map((option) => option.textContent?.trim())

    expect(options).toContain('Editors')
    expect(options).not.toContain('Admins')
  })

  it('detaches a group when the detach button is clicked', async () => {
    deleteProjectFromGroupMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    await wrapper.find('button[aria-label="Detach group"]').trigger('click')
    await flushPromises()

    expect(deleteProjectFromGroupMock).toHaveBeenCalledWith({
      path: { project_id: 'project-1' },
      body: { group: 'g1' },
    })
  })

  it('changes a perm via the row select', async () => {
    permitProjectGroupMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    const rowPermSelect = wrapper.findAllComponents(Select)[0]
    rowPermSelect.vm.$emit('update:modelValue', 'owner')
    await flushPromises()

    expect(permitProjectGroupMock).toHaveBeenCalledWith({
      path: { project_id: 'project-1' },
      body: { group: 'g1', perm: 'owner' },
    })
  })

  it('attaches a selected group with the selected perm', async () => {
    attachProjectToGroupMock.mockResolvedValue({})

    const wrapper = mountPanel()
    await flushPromises()

    const selects = wrapper.findAllComponents(Select)
    const groupSelect = selects[selects.length - 2]
    const permSelect = selects[selects.length - 1]

    groupSelect.vm.$emit('update:modelValue', 'g2')
    await flushPromises()
    permSelect.vm.$emit('update:modelValue', 'owner')
    await flushPromises()

    const attachButton = wrapper
      .findAll('button')
      .find((button) => button.text() === 'Attach')
    await attachButton!.trigger('click')
    await flushPromises()

    expect(attachProjectToGroupMock).toHaveBeenCalledWith({
      path: { project_id: 'project-1' },
      body: { group: 'g2', perm: 'owner' },
    })
  })
})
