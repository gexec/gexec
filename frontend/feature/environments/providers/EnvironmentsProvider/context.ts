import type { Environment } from '../../../../client'
import { createContext } from 'radix-vue'
import type { Ref } from 'vue'

export const [useEnvironments, provideEnvironmentsContext] = createContext<{
  environments: Ref<Environment[]>
  isLoading: Ref<boolean>
  loadEnvironments: () => Promise<void>
  addEnvironment: (environment: Environment) => void
  updateEnvironment: (environment: Environment) => void
  removeEnvironment: (id: string) => void
}>('environments')
