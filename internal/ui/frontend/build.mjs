import { readFile, writeFile } from 'node:fs/promises';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import esbuild from 'esbuild';

const here = dirname(fileURLToPath(import.meta.url));
const entry = resolve(here, 'src/richtext.js');
const outfile = resolve(here, '../assets/richtext.js');
const checkOnly = process.argv.includes('--check');

const result = await esbuild.build({
  entryPoints: [entry],
  bundle: true,
  format: 'esm',
  minify: true,
  target: ['es2022'],
  write: false,
});

const built = result.outputFiles[0].contents;

if (checkOnly) {
  const existing = await readFile(outfile);
  if (!Buffer.from(built).equals(existing)) {
    console.error('internal/ui/assets/richtext.js is out of date. Run: npm --prefix internal/ui/frontend run build');
    process.exit(1);
  }
  process.exit(0);
}

await writeFile(outfile, built);
console.log(`wrote ${outfile} (${built.byteLength} bytes)`);
