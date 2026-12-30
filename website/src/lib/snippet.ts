// Reads a code block of a guide, so the home page repeats no command by hand.
// The build fails when the guide no longer has it.
export function snippet(page: string, heading: string, language: string): string {
  const section = page.split(`\n## ${heading}\n`)[1]?.split('\n## ')[0];
  const block = section?.match(new RegExp('```' + language + '\\n([\\s\\S]*?)\\n```'));
  if (!block) throw new Error(`no ${language} block under "${heading}"`);
  return block[1];
}
