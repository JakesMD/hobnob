// Runs the page's own script in a stubbed browser, then its matchAll over the
// shared search cases. Usage: node search_runner.js page.html cases.json
const fs = require('fs');
const vm = require('vm');

const [pagePath, casesPath] = process.argv.slice(2);
const html = fs.readFileSync(pagePath, 'utf8');
const script = html.slice(html.lastIndexOf('<script>') + '<script>'.length, html.lastIndexOf('</script>'));
const cases = JSON.parse(fs.readFileSync(casesPath, 'utf8'));

const sandbox = {
  location: { search: '' },
  document: { getElementById: () => ({}) },
  matchMedia: () => ({ matches: false }),
  EventSource: class { close() {} },
  setTimeout, clearTimeout, setInterval, clearInterval,
  URLSearchParams, encodeURIComponent, Date, console,
};
vm.createContext(sandbox);
vm.runInContext(script, sandbox);
sandbox.cases = cases;
const results = vm.runInContext(
  `cases.map(c => matchAll(c.options, c.query, o => o.hint ? o.name + ' ' + o.hint : o.name).map(h => h.item.name))`,
  sandbox);
process.stdout.write(JSON.stringify(results));
