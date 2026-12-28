import { useProjectsStore } from '@/feature/projects/store/projects'
import {
  Archive,
  Book,
  CalendarSync,
  FolderGit2,
  Key,
  LayoutDashboard,
  ListTodo,
  Users,
  Variable,
  Group,
  History,
  Play,
  Server,
  OctagonAlert,
  KeyRound,
} from 'lucide-vue-next'
import { computed, unref, type Component } from 'vue'

// A link of the navigation. A link with a labelKey shows the translation of
// that key instead of its name.
export interface NavigationLink {
  name: string
  url: string
  icon: Component
  labelKey?: string
}

export function useNavigationLinks() {
  const projectsStore = useProjectsStore()

  const links = computed<{
    project: NavigationLink[]
    admin: NavigationLink[]
  }>(() => {
    const selectedProjectSlug = unref(projectsStore.selectedProject)?.slug || ''

    return {
      project: [
        {
          name: 'Dashboard',
          url: `/${selectedProjectSlug}`,
          icon: LayoutDashboard,
        },
        {
          name: 'Schedules',
          url: `/${selectedProjectSlug}/schedules`,
          icon: CalendarSync,
        },
        {
          name: 'Templates',
          url: `/${selectedProjectSlug}/templates`,
          icon: ListTodo,
        },
        {
          name: 'Inventories',
          url: `/${selectedProjectSlug}/inventories`,
          icon: Archive,
        },
        {
          name: 'Environments',
          url: `/${selectedProjectSlug}/environments`,
          icon: Variable,
        },
        {
          name: 'Executions',
          url: `/${selectedProjectSlug}/executions`,
          icon: Play,
        },
        {
          name: 'Credentials',
          url: `/${selectedProjectSlug}/credentials`,
          icon: Key,
        },
        {
          name: 'Repositories',
          url: `/${selectedProjectSlug}/repositories`,
          icon: FolderGit2,
        },
        {
          name: 'Runners',
          url: `/${selectedProjectSlug}/runners`,
          icon: Server,
        },
        {
          name: 'Events',
          url: `/${selectedProjectSlug}/events`,
          icon: History,
        },
      ],
      admin: [
        {
          name: 'Projects',
          url: '/admin/projects',
          icon: Book,
        },
        {
          name: 'Users',
          url: '/admin/users',
          icon: Users,
        },
        {
          name: 'Groups',
          url: '/admin/groups',
          icon: Group,
        },
        {
          name: 'Runners',
          url: '/admin/runners',
          icon: Server,
        },
        {
          name: 'Events',
          url: '/admin/events',
          icon: History,
        },
        {
          name: 'Service accounts',
          labelKey: 'nav.service_accounts',
          url: '/admin/service-accounts',
          icon: KeyRound,
        },
        {
          name: 'Dead letters',
          labelKey: 'nav.dead_letters',
          url: '/admin/dead-letters',
          icon: OctagonAlert,
        },
      ],
    }
  })

  return { links }
}
