// Use the pinned Bun Markdown parser to distinguish links from lookalike prose,
// code and images. Probe candidate source spans because the parser exposes
// destinations, not source offsets. Keep every non-destination byte verbatim.
import { posix } from "node:path";

function linksIn(body) {
  const links = [];
  Bun.markdown.render(body, {
    link: (_, { href, title }) => { links.push([href, title]); return ""; },
  });
  return links;
}

function normalize({ body, file }, targets) {
  const links = linksIn(body);
  const edits = [];
  const hrefs = new Set(links.map(([href]) => href));
  let marker = "./concord-link-probe.md";
  while (body.includes(marker) || hrefs.has(marker)) marker = `./x${marker.slice(2)}`;
  for (const href of hrefs) {
    // The render callback reports Markdown escapes literally.
    const url = href.replace(/\\([!-/:-@[-`{-~])/g, "$1");
    if (!url || /^(?:[a-z][a-z\d+.-]*:|\/)/i.test(url)) continue;
    const relative = url.split(/[?#]/, 1)[0];
    if (/%(?:2f|5c)/i.test(relative) || relative.includes("\\")) continue;
    let decoded;
    try { decoded = decodeURIComponent(relative); } catch { continue; }
    const destination = decoded ? posix.normalize(posix.join(posix.dirname(file), decoded)) : file;
    if (!Object.hasOwn(targets, destination)) continue;
    const target = targets[destination];

    for (const spelling of new Set([href, href.replaceAll("&", "&amp;")])) {
      for (let start = body.indexOf(spelling); start >= 0; start = body.indexOf(spelling, start + spelling.length)) {
        const end = start + spelling.length;
        const projected = linksIn(body.slice(0, start) + marker + body.slice(end));
        let actual = false;
        if (projected.length === links.length && projected.every(([next, title], i) => {
          const [prev, prevTitle] = links[i];
          if (title !== prevTitle) return false;
          if (next === marker && prev === href) { actual = true; return true; }
          return next === prev;
        }) && actual && !edits.some(edit => edit.start === start && edit.end === end)) {
          edits.push({ start, end, target });
        }
      }
    }
  }
  const result = [];
  let position = 0;
  for (const { start, end, target } of edits.sort((a, b) => a.start - b.start)) {
    if (start < position) return [body]; // An ambiguous span never waives approval.
    result.push(body.slice(position, start), [target]);
    position = end;
  }
  result.push(body.slice(position));
  return result;
}

const { rules, targets } = JSON.parse(await Bun.stdin.text());
console.log(JSON.stringify(rules.map((rule, i) => normalize(rule, targets[i % 2]))));
