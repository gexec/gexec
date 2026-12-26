import { mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { defineComponent, h } from 'vue'

const listProjectTemplatesMock = vi.fn()

vi.mock('@/feature/projects/store/projects', () => ({
  useProjectsStore: () => ({ selectedProject: { id: 'p1' } }),
}))

vi.mock('../../../../client', () => ({
  listProjectTemplates: (...args: unknown[]) =>
    listProjectTemplatesMock(...args),
}))

import TemplatesProvider from './TemplatesProvider.vue'
import { useTemplates } from './context'

function mountWithContext() {
  let context!: NonNullable<ReturnType<typeof useTemplates>>

  const Consumer = defineComponent({
    setup() {
      context = useTemplates()
      return () => h('div')
    },
  })

  mount(TemplatesProvider, {
    slots: {
      default: () => h(Consumer),
    },
  })

  return context
}

describe('TemplatesProvider', () => {
  beforeEach(() => {
    listProjectTemplatesMock.mockReset()
  })

  it('starts with an empty templates list', () => {
    const { templates } = mountWithContext()

    expect(templates.value).toEqual([])
  })

  it('loads templates for the selected project', async () => {
    listProjectTemplatesMock.mockResolvedValue({
      data: { templates: [{ id: '1', name: 'Deploy' }], total: 1 },
      error: undefined,
    })

    const { templates, loadTemplates } = mountWithContext()

    await loadTemplates()

    expect(listProjectTemplatesMock).toHaveBeenCalledWith({
      path: { project_id: 'p1' },
    })
    expect(templates.value).toHaveLength(1)
  })

  it('prepends a new template', () => {
    const { templates, addTemplate } = mountWithContext()

    addTemplate({ id: '1', name: 'Deploy' })

    expect(templates.value).toEqual([{ id: '1', name: 'Deploy' }])
  })

  it('updates an existing template by id', () => {
    const { templates, addTemplate, updateTemplate } = mountWithContext()

    addTemplate({ id: '1', name: 'Deploy' })
    updateTemplate({ id: '1', name: 'Renamed' })

    expect(templates.value).toEqual([{ id: '1', name: 'Renamed' }])
  })

  it('removes a template by id', () => {
    const { templates, addTemplate, removeTemplate } = mountWithContext()

    addTemplate({ id: '1', name: 'Deploy' })
    removeTemplate('1')

    expect(templates.value).toEqual([])
  })
})
