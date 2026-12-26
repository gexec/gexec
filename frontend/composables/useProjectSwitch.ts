import type { Project } from '../client'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { useRoute, useRouter } from 'vue-router'

// Detail routes only make sense within the project owning the record, so
// switching projects lands on the matching list page instead.
const detailFallbacks: Record<string, string> = {
  'execution-detail': 'executions',
}

export function useProjectSwitch() {
  const route = useRoute()
  const router = useRouter()
  const projectsStore = useProjectsStore()

  async function switchProject(project: Project) {
    projectsStore.selectProject(project)

    if (!Object.hasOwn(route.params, 'project_slug')) {
      return
    }

    const name = String(route.name ?? '')

    await router.push({
      name: detailFallbacks[name] ?? name,
      params: { project_slug: project.slug },
    })
  }

  return { switchProject }
}
