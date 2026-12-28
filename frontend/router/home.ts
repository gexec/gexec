import type { RouteLocationRaw } from 'vue-router'

/**
 * Where a signed in user lands: the dashboard of the first project, or the
 * project list while there is none yet (a fresh installation, or a user who is
 * not a member of any project).
 */
export function homeRoute(projects: { slug?: string }[]): RouteLocationRaw {
  const slug = projects.at(0)?.slug

  if (!slug) {
    return { name: 'projects' }
  }

  return { name: 'dashboard', params: { project_slug: slug } }
}
