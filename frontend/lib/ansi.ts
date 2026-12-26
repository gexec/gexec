export interface AnsiStyle {
  color?: string
  background?: string
  bold?: boolean
  dim?: boolean
  italic?: boolean
  underline?: boolean
}

export interface AnsiSegment {
  text: string
  style: AnsiStyle
}

// Mid-tone colors that stay readable on light and dark backgrounds alike.
const palette = [
  '#6b7280', // black
  '#dc2626', // red
  '#16a34a', // green
  '#ca8a04', // yellow
  '#2563eb', // blue
  '#c026d3', // magenta
  '#0891b2', // cyan
  '#9ca3af', // white
  '#4b5563', // bright black
  '#ef4444', // bright red
  '#22c55e', // bright green
  '#eab308', // bright yellow
  '#3b82f6', // bright blue
  '#d946ef', // bright magenta
  '#06b6d4', // bright cyan
  '#d1d5db', // bright white
]

const cubeLevels = [0, 95, 135, 175, 215, 255]

// CSI sequences (colors, cursor movement, erase, ...) and OSC sequences
// (window titles, hyperlinks), the latter terminated by BEL or ESC \.
const escapes =
  // eslint-disable-next-line no-control-regex
  /\u001b\[([0-9;:]*)([@-~])|\u001b\][^\u0007\u001b]*(?:\u0007|\u001b\\)/g

function hex(value: number): string {
  return Math.max(0, Math.min(255, value)).toString(16).padStart(2, '0')
}

function rgb(r: number, g: number, b: number): string {
  return `#${hex(r)}${hex(g)}${hex(b)}`
}

function color256(index: number): string | undefined {
  if (index < 0 || index > 255) {
    return undefined
  }

  if (index < 16) {
    return palette[index]
  }

  if (index >= 232) {
    const level = 8 + (index - 232) * 10

    return rgb(level, level, level)
  }

  const cube = index - 16

  return rgb(
    cubeLevels[Math.floor(cube / 36)],
    cubeLevels[Math.floor(cube / 6) % 6],
    cubeLevels[cube % 6]
  )
}

// Reads the arguments of an extended color (38/48), returning the color and
// how many parameters were consumed after the 38/48 itself.
function extendedColor(
  params: number[],
  at: number
): [string | undefined, number] {
  if (params[at] === 5) {
    return [color256(params[at + 1]), 2]
  }

  if (params[at] === 2) {
    return [rgb(params[at + 1], params[at + 2], params[at + 3]), 4]
  }

  return [undefined, 1]
}

function applySgr(style: AnsiStyle, params: number[]): AnsiStyle {
  const next = { ...style }

  for (let i = 0; i < params.length; i++) {
    const code = params[i]

    if (code === 0) {
      return applySgr({}, params.slice(i + 1))
    } else if (code === 1) {
      next.bold = true
    } else if (code === 2) {
      next.dim = true
    } else if (code === 3) {
      next.italic = true
    } else if (code === 4) {
      next.underline = true
    } else if (code === 22) {
      next.bold = false
      next.dim = false
    } else if (code === 23) {
      next.italic = false
    } else if (code === 24) {
      next.underline = false
    } else if (code >= 30 && code <= 37) {
      next.color = palette[code - 30]
    } else if (code >= 90 && code <= 97) {
      next.color = palette[code - 90 + 8]
    } else if (code >= 40 && code <= 47) {
      next.background = palette[code - 40]
    } else if (code >= 100 && code <= 107) {
      next.background = palette[code - 100 + 8]
    } else if (code === 39) {
      next.color = undefined
    } else if (code === 49) {
      next.background = undefined
    } else if (code === 38 || code === 48) {
      const [value, consumed] = extendedColor(params, i + 1)

      if (code === 38) {
        next.color = value
      } else {
        next.background = value
      }

      i += consumed
    }
  }

  return next
}

/**
 * Splits terminal output into text segments with the colors and text styles
 * set by ANSI SGR escape sequences. Any other escape sequence is dropped, so
 * the result never contains control characters of the terminal.
 */
export function parseAnsi(input: string): AnsiSegment[] {
  const segments: AnsiSegment[] = []

  let style: AnsiStyle = {}
  let last = 0

  const push = (text: string) => {
    if (text) {
      segments.push({ text, style })
    }
  }

  for (const match of input.matchAll(escapes)) {
    push(input.slice(last, match.index))
    last = match.index + match[0].length

    if (match[2] === 'm') {
      const params = match[1]
        .split(/[;:]/)
        .map((part) => (part === '' ? 0 : Number.parseInt(part, 10)))

      style = applySgr(style, params)
    }
  }

  push(input.slice(last))

  return segments
}
