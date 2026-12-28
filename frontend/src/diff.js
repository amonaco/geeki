import { diffArrays, diffWordsWithSpace } from 'diff'

const CONTEXT = 3 // unchanged lines kept around each change
const LIMIT = { timeout: 1000 } // ms; the library gives up and returns undefined

const toLines = (text) => (text ? text.split(/\r?\n/) : [])

// Marks the words that differ between two versions of a line. Lines with little
// in common are left whole: scattered highlights would be harder to read.
function diffWords(before, after) {
  const parts = diffWordsWithSpace(before, after, LIMIT)
  const shared = parts?.reduce((n, p) => (p.added || p.removed ? n : n + p.value.trim().length), 0)
  if (!parts || shared < Math.max(before.length, after.length) * 0.3) {
    return [[{ text: before }], [{ text: after }]]
  }
  const side = (skip, mark) => parts.filter((p) => !p[skip]).map((p) => ({ text: p.value, changed: !!p[mark] }))
  return [side('added', 'removed'), side('removed', 'added')]
}

// Compares two texts line by line. Returns blocks of { type, lines }, where type
// is same, del, add or gap (unchanged lines to collapse) and a line is a list of
// { text, changed }. An empty result means the texts are equal.
export function diffText(before, after) {
  const a = toLines(before)
  const b = toLines(after)
  const changes = diffArrays(a, b, LIMIT) ?? [{ removed: true, value: a }, { added: true, value: b }]
  if (!changes.some((c) => c.added || c.removed)) return []

  const blocks = []
  const plain = (lines) => lines.map((text) => [{ text }])
  const push = (type, lines) => lines.length && blocks.push({ type, lines })
  for (let i = 0; i < changes.length; ) {
    if (!changes[i].added && !changes[i].removed) {
      const lines = plain(changes[i].value)
      const head = i === 0 ? 0 : CONTEXT
      const tail = i === changes.length - 1 ? 0 : CONTEXT
      if (lines.length > head + tail + 1) {
        push('same', lines.slice(0, head))
        push('gap', lines.slice(head, lines.length - tail))
        push('same', lines.slice(lines.length - tail))
      } else push('same', lines)
      i++
      continue
    }
    const del = []
    const add = []
    for (; changes[i]?.added || changes[i]?.removed; i++) (changes[i].added ? add : del).push(...changes[i].value)
    const delLines = plain(del)
    const addLines = plain(add)
    for (let n = 0; n < Math.min(del.length, add.length); n++) [delLines[n], addLines[n]] = diffWords(del[n], add[n])
    push('del', delLines)
    push('add', addLines)
  }
  return blocks
}
