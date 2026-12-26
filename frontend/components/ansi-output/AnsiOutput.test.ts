import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import AnsiOutput from './AnsiOutput.vue'

const ESC = '\u001b'

// text() trims each root element, which would hide whitespace that matters
// in a log, so the raw text content of a container is checked instead.
function mountRaw(text: string) {
  const container = document.createElement('div')
  const wrapper = mount(AnsiOutput, { props: { text }, attachTo: container })

  return { wrapper, container }
}

describe('AnsiOutput', () => {
  it('renders colored text without the escape codes', () => {
    const { wrapper, container } = mountRaw(
      `${ESC}[0;33mchanged: [localhost]${ESC}[0m\n`
    )

    expect(container.textContent).toBe('changed: [localhost]\n')
    expect(wrapper.text()).not.toContain('[0;33m')

    const colored = wrapper.findAll('span')[0]

    expect(colored.attributes('style')).toContain('color')
  })

  it('does not style text without escape codes', () => {
    const wrapper = mount(AnsiOutput, { props: { text: 'plain' } })

    expect(wrapper.findAll('span')).toHaveLength(1)
    expect(wrapper.find('span').attributes('style')).toBeUndefined()
  })

  it('renders markup in the log as text', () => {
    const wrapper = mount(AnsiOutput, {
      props: { text: '<img src=x onerror=alert(1)>' },
    })

    expect(wrapper.find('img').exists()).toBe(false)
    expect(wrapper.text()).toBe('<img src=x onerror=alert(1)>')
  })

  it('updates when more output arrives', async () => {
    const { wrapper, container } = mountRaw('one\n')

    await wrapper.setProps({ text: `one\n${ESC}[31mtwo${ESC}[0m\n` })

    expect(container.textContent).toBe('one\ntwo\n')
  })
})
