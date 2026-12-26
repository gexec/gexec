import { beforeEach, describe, expect, it, vi } from 'vitest'

const route: { name: string; params: Record<string, string> } = {
  name: 'templates',
  params: { project_slug: 'demo' },
}
const push = vi.fn()
const selectProject = vi.fn()

vi.mock('vue-router', () => ({
  useRoute: () => route,
  useRouter: () => ({ push }),
}))

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectProject }),
}))

import { useProjectSwitch } from './useProjectSwitch'

const sandbox = { id: '2', name: 'Sandbox', slug: 'sandbox' }

describe('useProjectSwitch', () => {
  beforeEach(() => {
    push.mockReset()
    selectProject.mockReset()
    route.name = 'templates'
    route.params = { project_slug: 'demo' }
  })

  it('selects the project and stays on the same subpage', async () => {
    await useProjectSwitch().switchProject(sandbox)

    expect(selectProject).toHaveBeenCalledWith(sandbox)
    expect(push).toHaveBeenCalledWith({
      name: 'templates',
      params: { project_slug: 'sandbox' },
    })
  })

  it('falls back to the list page from a detail page', async () => {
    route.name = 'execution-detail'
    route.params = { project_slug: 'demo', execution_id: 'abc' }

    await useProjectSwitch().switchProject(sandbox)

    expect(push).toHaveBeenCalledWith({
      name: 'executions',
      params: { project_slug: 'sandbox' },
    })
  })

  it('only selects the project on admin pages', async () => {
    route.name = 'users'
    route.params = {}

    await useProjectSwitch().switchProject(sandbox)

    expect(selectProject).toHaveBeenCalledWith(sandbox)
    expect(push).not.toHaveBeenCalled()
  })
})
