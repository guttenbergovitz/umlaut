#!/bin/sh
# Generates the roadmap pages of the documentation site from documentation/product/parity.md.
# Each section of the checklist becomes one page; a status page summarises them. Run with
# `task docs:roadmap`. The generated files are committed, so the site builds without this step.
set -eu
src="documentation/product/parity.md"
out="site/content/roadmap"
rm -f "$out"/[0-9][0-9]-*.md "$out"/status.md
awk -v out="$out" '
function stage_of(n) {
  if (n == 1 || n == 6) return "1";
  if (n == 4 || n == 5) return "2";
  if (n == 7) return "3";
  if (n == 2 || n == 3) return "4";
  if (n == 8) return "5";
  return "6";
}
function slug(s) {
  s = tolower(s); gsub(/[^a-z0-9]+/, "-", s); sub(/^-/, "", s); sub(/-$/, "", s); return s
}
function flush() {
  if (file == "") return;
  printf "---\ntitle: \"%s\"\ndescription: \"%d of %d done.\"\nweight: %d\nstage: \"%s\"\n---\n\n", title, done, total, num * 10, stage > file;
  printf "<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. Edit the source instead. -->\n\n" > file;
  printf "%s\n", body > file;
  close(file);
  rows = rows sprintf("| %s | %s | %d | %d | %d%% |\n", title, stage, done, total, (total ? int(100 * done / total) : 0));
  file = ""; body = ""; done = 0; total = 0;
}
BEGIN { file = ""; rows = ""; }
/^## [0-9]+\. / {
  flush();
  line = $0; sub(/^## /, "", line);
  num = line; sub(/\..*/, "", num) ; num = num + 0;
  title = line; sub(/^[0-9]+\. /, "", title);
  stage = stage_of(num);
  file = out "/" sprintf("%02d", num) "-" slug(title) ".md";
  body = ""; done = 0; total = 0;
  next
}
/^- \[[ x]\] / {
  if (file == "") next;
  total++;
  if ($0 ~ /^- \[x\] /) { done++; body = body "\n- [x] " substr($0, 7) } else { body = body "\n- [ ] " substr($0, 7) }
  next
}
END {
  flush();
  f = out "/status.md";
  printf "---\ntitle: \"Status\"\ndescription: \"Progress of every area against the parity list.\"\nweight: 5\n---\n\n" > f;
  printf "<!-- Generated from documentation/product/parity.md by scripts/roadmap.sh. -->\n\n" > f;
  printf "| Area | Stage | Done | Total | Progress |\n| --- | --- | ---: | ---: | ---: |\n%s", rows > f;
  close(f);
}' "$src"
echo "roadmap pages written to $out"
