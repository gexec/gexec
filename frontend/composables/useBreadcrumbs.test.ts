import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { reactive } from 'vue'

const route = reactive<{ name: string; params: Record<string, string> }>({
  name: 'Templates',
  params: {},
})

vi.mock('vue-router', () => ({
  useRoute: () => route,
}))

const projectsStore = reactive({
  projects: [] as Array<{ name: string; slug: string }>,
})

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => projectsStore,
}))

import { useBreadcrumbs } from './useBreadcrumbs'

describe('useBreadcrumbs', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    route.name = 'Templates'
    route.params = {}
    projectsStore.projects = []
  })

  it('returns only the route crumb when no project slug is present', () => {
    const { breadcrumbs } = useBreadcrumbs()

    expect(breadcrumbs.value).toEqual([
      { name: 'Templates', url: '/undefined' },
    ])
  })

  it('prepends the matching project when the slug is known', () => {
    route.params = { project_slug: 'demo' }
    projectsStore.projects = [{ name: 'Demo', slug: 'demo' }]

    const { breadcrumbs } = useBreadcrumbs()

    expect(breadcrumbs.value).toEqual([
      { name: 'Demo', url: '/demo' },
      { name: 'Templates', url: '/demo' },
    ])
  })

  it('skips the project crumb when the slug matches no project', () => {
    route.params = { project_slug: 'missing' }

    const { breadcrumbs } = useBreadcrumbs()

    expect(breadcrumbs.value).toEqual([{ name: 'Templates', url: '/missing' }])
  })
})
