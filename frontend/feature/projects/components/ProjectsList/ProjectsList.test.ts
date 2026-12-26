import { createPinia, setActivePinia } from 'pinia'
import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('../../../../client', () => ({
  listProjects: vi.fn(),
  deleteProject: vi.fn(),
  updateProject: vi.fn(),
}))

const routerPushMock = vi.fn()

vi.mock('vue-router', () => ({
  useRouter: () => ({ push: routerPushMock }),
}))

import { useProjectsStore } from '../../store/projects'
import ProjectsList from './ProjectsList.vue'

const projects = [
  {
    id: '1',
    name: 'Infra',
    slug: 'infra',
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-02T00:00:00Z',
  },
]

describe('ProjectsList', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    routerPushMock.mockReset()
  })

  it('renders details, edit and delete actions for each row', () => {
    const store = useProjectsStore()
    store.projects = projects

    const wrapper = mount(ProjectsList)

    expect(
      wrapper.findAll('button[aria-label="View project details"]')
    ).toHaveLength(1)
    expect(wrapper.findAll('button[aria-label="Edit project"]')).toHaveLength(
      1
    )
    expect(
      wrapper.findAll('button[aria-label="Delete project"]')
    ).toHaveLength(1)
  })

  it('navigates to the project detail page when "details" is clicked', async () => {
    const store = useProjectsStore()
    store.projects = projects

    const wrapper = mount(ProjectsList)

    await wrapper
      .find('button[aria-label="View project details"]')
      .trigger('click')

    expect(routerPushMock).toHaveBeenCalledWith({
      name: 'project-detail',
      params: { project_id: '1' },
    })
  })
})
