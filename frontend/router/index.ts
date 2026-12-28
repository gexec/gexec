import { useAuthStore } from '@/feature/auth/store/auth'
import NotFound from '@/feature/not-found/views/NotFound.vue'
import { useProjectsStore } from '@/feature/projects/store/projects'
import { unref } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'

const routes = [
  {
    name: 'signin',
    path: '/auth/signin',
    component: () => import('../feature/auth/views/Signin.vue'),
  },
  {
    name: 'callback',
    path: '/auth/callback',
    component: () => import('../feature/auth/views/Callback.vue'),
  },

  {
    name: 'profile',
    path: '/profile',
    component: () => import('../feature/profile/views/Profile.vue'),
    meta: { auth: true },
  },

  {
    name: 'dashboard',
    path: '/:project_slug',
    component: () => import('../feature/dashboard/views/Dashboard.vue'),
    meta: { auth: true },
  },
  {
    name: 'credentials',
    path: '/:project_slug/credentials',
    component: () => import('../feature/credentials/views/Credentials.vue'),
    meta: { auth: true },
  },
  {
    name: 'repositories',
    path: '/:project_slug/repositories',
    component: () => import('../feature/repositories/views/Repositories.vue'),
    meta: { auth: true },
  },
  {
    name: 'inventories',
    path: '/:project_slug/inventories',
    component: () => import('../feature/inventories/views/Inventories.vue'),
    meta: { auth: true },
  },
  {
    name: 'environments',
    path: '/:project_slug/environments',
    component: () => import('../feature/environments/views/Environments.vue'),
    meta: { auth: true },
  },
  {
    name: 'templates',
    path: '/:project_slug/templates',
    component: () => import('../feature/templates/views/Templates.vue'),
    meta: { auth: true },
  },
  {
    name: 'schedules',
    path: '/:project_slug/schedules',
    component: () => import('../feature/schedules/views/Schedules.vue'),
    meta: { auth: true },
  },
  {
    name: 'executions',
    path: '/:project_slug/executions',
    component: () => import('../feature/executions/views/Executions.vue'),
    meta: { auth: true },
  },
  {
    name: 'execution-detail',
    path: '/:project_slug/executions/:execution_id',
    component: () => import('../feature/executions/views/ExecutionDetail.vue'),
    meta: { auth: true },
  },
  {
    name: 'runners',
    path: '/:project_slug/runners',
    component: () => import('../feature/runners/views/Runners.vue'),
    meta: { auth: true },
  },
  {
    name: 'events',
    path: '/:project_slug/events',
    component: () => import('../feature/events/views/Events.vue'),
    meta: { auth: true },
  },

  {
    name: 'projects',
    path: '/admin/projects',
    component: () => import('../feature/projects/views/Projects.vue'),
    meta: { auth: true },
  },
  {
    name: 'project-detail',
    path: '/admin/projects/:project_id',
    component: () => import('../feature/projects/views/ProjectDetail.vue'),
    meta: { auth: true },
  },
  {
    name: 'users',
    path: '/admin/users',
    component: () => import('../feature/users/views/Users.vue'),
    meta: { auth: true },
  },
  {
    name: 'user-detail',
    path: '/admin/users/:user_id',
    component: () => import('../feature/users/views/UserDetail.vue'),
    meta: { auth: true },
  },
  {
    name: 'groups',
    path: '/admin/groups',
    component: () => import('../feature/groups/views/Groups.vue'),
    meta: { auth: true },
  },
  {
    name: 'group-detail',
    path: '/admin/groups/:group_id',
    component: () => import('../feature/groups/views/GroupDetail.vue'),
    meta: { auth: true },
  },
  {
    name: 'global-runners',
    path: '/admin/runners',
    component: () => import('../feature/runners/views/GlobalRunners.vue'),
    meta: { auth: true },
  },
  {
    name: 'global-events',
    path: '/admin/events',
    component: () => import('../feature/events/views/GlobalEvents.vue'),
    meta: { auth: true },
  },
  {
    name: 'service-accounts',
    path: '/admin/service-accounts',
    component: () =>
      import('../feature/service-accounts/views/ServiceAccounts.vue'),
    meta: { auth: true },
  },
  {
    name: 'dead-letters',
    path: '/admin/dead-letters',
    component: () => import('../feature/dead-letters/views/DeadLetters.vue'),
    meta: { auth: true },
  },

  {
    path: '/:pathMatch(.*)*',
    name: 'notfound',
    component: NotFound,
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

router.beforeEach(async (to) => {
  const authStore = useAuthStore()
  const projectsStore = useProjectsStore()

  // A session of this tab is restored before the first decision.
  await authStore.init()

  if (!unref(authStore.isAuthenticated) && to.path === '/') {
    return {
      name: 'signin',
      query: { redirect: to.fullPath },
    }
  }

  if (
    to.meta.auth &&
    !unref(authStore.isAuthenticated) &&
    to.name !== 'signin'
  ) {
    return {
      name: 'signin',
      query: { redirect: to.fullPath },
    }
  }

  if (
    unref(authStore.isAuthenticated) &&
    !unref(projectsStore.projects).length
  ) {
    await projectsStore.loadProjects()
  }

  if (
    unref(authStore.isAuthenticated) &&
    Object.hasOwn(to.params, 'project_slug')
  ) {
    const project = unref(projectsStore.projects).find(
      (project) => project.slug === to.params.project_slug
    )

    if (!project) {
      return {
        name: 'notfound',
        params: { pathMatch: to.path.substring(1).split('/') },
        query: to.query,
        hash: to.hash,
      }
    }

    projectsStore.selectProject(project)
  }

  if (
    unref(authStore.isAuthenticated) &&
    !unref(projectsStore.selectedProject) &&
    unref(projectsStore.projects).length
  ) {
    projectsStore.selectProject(unref(projectsStore.projects)[0])
  }

  if (to.path === '/') {
    return {
      name: 'dashboard',
      params: { project_slug: unref(projectsStore.projects).at(0)!.slug },
    }
  }

  if (to.name === 'signin' && unref(authStore.isAuthenticated)) {
    return {
      name: 'dashboard',
      params: { project_slug: unref(projectsStore.projects).at(0)!.slug },
    }
  }
})

export default router
