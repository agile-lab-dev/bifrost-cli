// Reads a code block of a guide, so the home page repeats no command by hand.
// The build fails when the guide no longer has it.
export function snippet(page: string, heading: string, language: string): string {
  const section = page.split(`\n## ${heading}\n`)[1]?.split('\n## ')[0];
  const blocks = [...(section?.matchAll(new RegExp('```' + language + '\\n([\\s\\S]*?)\\n```', 'g')) ?? [])];
  // With a second block, the page could show the wrong one.
  if (blocks.length !== 1) throw new Error(`want one ${language} block under "${heading}", found ${blocks.length}`);
  return blocks[0][1];
}
