import { describe, expect, it } from 'vitest'
import { homeRoute } from './home'

describe('homeRoute', () => {
  it('opens the dashboard of the first project', () => {
    expect(homeRoute([{ slug: 'first' }, { slug: 'second' }])).toEqual({
      name: 'dashboard',
      params: { project_slug: 'first' },
    })
  })

  it('opens the project list while there is no project', () => {
    expect(homeRoute([])).toEqual({ name: 'projects' })
  })

  it('opens the project list for a project without a slug', () => {
    expect(homeRoute([{}])).toEqual({ name: 'projects' })
  })
})
