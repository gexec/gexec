import { describe, expect, it } from 'vitest'
import { parseAnsi } from './ansi'

const ESC = '\u001b'

describe('parseAnsi', () => {
  it('returns plain text as a single unstyled segment', () => {
    expect(parseAnsi('hello\nworld')).toEqual([
      { text: 'hello\nworld', style: {} },
    ])
  })

  it('returns nothing for empty input', () => {
    expect(parseAnsi('')).toEqual([])
  })

  it('colors the changed line of an ansible run', () => {
    const segments = parseAnsi(`${ESC}[0;33mchanged: [localhost]${ESC}[0m\n`)

    expect(segments).toHaveLength(2)
    expect(segments[0].text).toBe('changed: [localhost]')
    expect(segments[0].style.color).toBeDefined()
    expect(segments[1]).toEqual({ text: '\n', style: {} })
  })

  it('maps the standard and bright colors', () => {
    const [normal, bright] = [
      parseAnsi(`${ESC}[31mx`)[0],
      parseAnsi(`${ESC}[91mx`)[0],
    ]

    expect(normal.style.color).toBeDefined()
    expect(bright.style.color).toBeDefined()
    expect(normal.style.color).not.toBe(bright.style.color)
  })

  it('supports background colors', () => {
    expect(parseAnsi(`${ESC}[44mx`)[0].style.background).toBeDefined()
    expect(parseAnsi(`${ESC}[104mx`)[0].style.background).toBeDefined()
  })

  it('supports 256 and true colors', () => {
    expect(parseAnsi(`${ESC}[38;5;196mx`)[0].style.color).toBe('#ff0000')
    expect(parseAnsi(`${ESC}[38;5;244mx`)[0].style.color).toBe('#808080')
    expect(parseAnsi(`${ESC}[38;2;1;2;3mx`)[0].style.color).toBe('#010203')
    expect(parseAnsi(`${ESC}[48;2;255;0;0mx`)[0].style.background).toBe(
      '#ff0000'
    )
  })

  it('combines styles and clears them on reset', () => {
    const segments = parseAnsi(`${ESC}[1;4;32mA${ESC}[22mB${ESC}[0mC`)

    expect(segments[0].style).toMatchObject({ bold: true, underline: true })
    expect(segments[1].style.bold).toBe(false)
    expect(segments[1].style.underline).toBe(true)
    expect(segments[2]).toEqual({ text: 'C', style: {} })
  })

  it('treats an empty parameter list as a reset', () => {
    const segments = parseAnsi(`${ESC}[31mA${ESC}[mB`)

    expect(segments[1]).toEqual({ text: 'B', style: {} })
  })

  it('keeps the style across lines until it is reset', () => {
    const segments = parseAnsi(`${ESC}[32mone\ntwo${ESC}[0m`)

    expect(segments).toHaveLength(1)
    expect(segments[0].text).toBe('one\ntwo')
    expect(segments[0].style.color).toBeDefined()
  })

  it('drops other escape sequences without leaving traces', () => {
    const segments = parseAnsi(
      `a${ESC}[2K${ESC}[1Ab${ESC}]0;title\u0007c${ESC}]8;;http://x${ESC}\\d`
    )

    expect(segments.map((segment) => segment.text).join('')).toBe('abcd')
  })

  it('ignores unknown codes', () => {
    expect(parseAnsi(`${ESC}[99mx`)).toEqual([{ text: 'x', style: {} }])
  })
})
