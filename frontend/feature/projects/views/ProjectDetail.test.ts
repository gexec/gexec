import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

const showProjectMock = vi.fn()

vi.mock('../../../client', () => ({
  showProject: (...args: unknown[]) => showProjectMock(...args),
}))

vi.mock('../components/ProjectUsersPanel', () => ({
  default: { template: '<div>users-panel</div>', props: ['projectId'] },
}))

vi.mock('../components/ProjectGroupsPanel', () => ({
  default: { template: '<div>groups-panel</div>', props: ['projectId'] },
}))

const routerPushMock = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => ({ params: { project_id: '1' } }),
  useRouter: () => ({ push: routerPushMock }),
}))

import ProjectDetail from './ProjectDetail.vue'

describe('ProjectDetail', () => {
  beforeEach(() => {
    showProjectMock.mockReset()
    routerPushMock.mockReset()
  })

  it('loads and renders the project by id from the route', async () => {
    showProjectMock.mockResolvedValue({
      data: {
        id: '1',
        name: 'Infra',
        slug: 'infra',
        created_at: '2026-01-01T00:00:00Z',
        updated_at: '2026-01-02T00:00:00Z',
      },
      error: undefined,
    })

    const wrapper = mount(ProjectDetail)
    await flushPromises()

    expect(showProjectMock).toHaveBeenCalledWith({ path: { project_id: '1' } })
    expect(wrapper.text()).toContain('Infra')
    expect(wrapper.text()).toContain('infra')
  })

  it('renders the users and groups panels once the project has loaded', async () => {
    showProjectMock.mockResolvedValue({
      data: { id: '1', name: 'Infra', slug: 'infra' },
      error: undefined,
    })

    const wrapper = mount(ProjectDetail)
    await flushPromises()

    expect(wrapper.text()).toContain('users-panel')
    expect(wrapper.text()).toContain('groups-panel')
  })

  it('navigates back to the projects list', async () => {
    showProjectMock.mockResolvedValue({
      data: { id: '1', name: 'Infra', slug: 'infra' },
      error: undefined,
    })

    const wrapper = mount(ProjectDetail)
    await flushPromises()

    await wrapper.find('button').trigger('click')

    expect(routerPushMock).toHaveBeenCalledWith({ name: 'projects' })
  })
})
