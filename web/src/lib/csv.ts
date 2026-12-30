/** Reads CSV as spreadsheets save it: with commas, semicolons or tabs, and quoted cells. */
export function parseCsv(text: string): string[][] {
  const source = text.replace(/^\uFEFF/, "")
  const firstLine = source.slice(0, source.search(/[\r\n]|$/))
  const count = (separator: string) => firstLine.split(separator).length
  const separator = [",", ";", "\t"].reduce((best, next) =>
    count(next) > count(best) ? next : best
  )

  const rows: string[][] = []
  let row: string[] = []
  let cell = ""
  let quoted = false
  const endCell = () => {
    row.push(cell.trim())
    cell = ""
  }
  const endRow = () => {
    endCell()
    if (row.some(Boolean)) rows.push(row)
    row = []
  }
  for (let i = 0; i < source.length; i++) {
    const char = source[i]
    if (quoted) {
      if (char !== '"') cell += char
      else if (source[i + 1] === '"') cell += source[++i]
      else quoted = false
    } else if (char === '"' && cell.trim() === "") {
      cell = ""
      quoted = true
    } else if (char === separator) endCell()
    else if (char === "\n") endRow()
    else if (char !== "\r") cell += char
  }
  endRow()
  return rows
}
