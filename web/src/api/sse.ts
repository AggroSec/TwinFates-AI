// Server-sent events read from a fetch() body. EventSource can't POST, and
// combat turns are POST /ai/action with a combat_id (handlerAIActionStream).

export interface SseEvent {
  event: string // "message" when the server sent no event: line
  data: string
}

/**
 * Incremental SSE parser: feed it decoded text as it arrives, in chunks of any
 * size, and it returns the events completed so far.
 */
export class SseParser {
  private buffer = ''

  feed(text: string): SseEvent[] {
    this.buffer += text.replace(/\r\n?/g, '\n')
    const events: SseEvent[] = []
    let end: number
    while ((end = this.buffer.indexOf('\n\n')) !== -1) {
      const block = this.buffer.slice(0, end)
      this.buffer = this.buffer.slice(end + 2)
      const parsed = parseBlock(block)
      if (parsed) events.push(parsed)
    }
    return events
  }

  /** Whatever is left once the stream closes (a final event with no blank line). */
  flush(): SseEvent[] {
    const rest = this.buffer
    this.buffer = ''
    const parsed = rest.trim() ? parseBlock(rest) : null
    return parsed ? [parsed] : []
  }
}

function parseBlock(block: string): SseEvent | null {
  let event = 'message'
  const data: string[] = []
  let sawData = false
  for (const line of block.split('\n')) {
    if (line === '' || line.startsWith(':')) continue
    const colon = line.indexOf(':')
    const field = colon === -1 ? line : line.slice(0, colon)
    let value = colon === -1 ? '' : line.slice(colon + 1)
    if (value.startsWith(' ')) value = value.slice(1)
    if (field === 'event') event = value
    else if (field === 'data') {
      data.push(value)
      sawData = true
    }
  }
  return sawData ? { event, data: data.join('\n') } : null
}

/** The server escapes newlines in narration as a literal "\n" (streamFn in handler_ai.go). */
export function unescapeNarration(data: string): string {
  return data.replace(/\\n/g, '\n')
}
