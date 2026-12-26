import type { Template } from '../../../../client'
import { createContext } from 'radix-vue'
import type { Ref } from 'vue'

export const [useTemplates, provideTemplatesContext] = createContext<{
  templates: Ref<Template[]>
  isLoading: Ref<boolean>
  loadTemplates: () => Promise<void>
  addTemplate: (template: Template) => void
  updateTemplate: (template: Template) => void
  removeTemplate: (id: string) => void
}>('templates')
