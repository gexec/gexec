import type { Execution } from '../../../../client'
import { createContext } from 'radix-vue'
import type { Ref } from 'vue'

export const [useExecutions, provideExecutionsContext] = createContext<{
  executions: Ref<Execution[]>
  isLoading: Ref<boolean>
  loadExecutions: () => Promise<void>
  addExecution: (execution: Execution) => void
  removeExecution: (id: string) => void
}>('executions')
