// Runs the page's own script against a minimal fake DOM and drives menu() like
// a person at the keyboard and mouse. Usage: node menu_runner.js page.html
// It prints [{name, failures}] for the Go test to read.
const fs = require('fs');
const vm = require('vm');

const html = fs.readFileSync(process.argv[2], 'utf8');
const script = html.slice(html.lastIndexOf('<script>') + '<script>'.length, html.lastIndexOf('</script>'));

class Node {
  constructor(tag) {
    this.tag = tag; this.children = []; this.attrs = {}; this.listeners = {}; this.style = {};
    this.className = ''; this.value = ''; this.placeholder = ''; this.disabled = false; this.text = '';
  }
  append(kid) { this.children.push(typeof kid === 'string' ? Object.assign(new Node('#text'), { text: kid }) : kid); }
  replaceChildren(...kids) { this.children = []; kids.forEach(k => this.append(k)); }
  setAttribute(k, v) { this.attrs[k] = v; }
  getAttribute(k) { return this.attrs[k]; }
  addEventListener(type, fn) { (this.listeners[type] ||= []).push(fn); }
  focus() {} setSelectionRange() {} scrollIntoView() {}
  get id() { return this.attrs.id; }
  get classList() { return { contains: c => this.className.split(' ').includes(c) }; }
  get textContent() { return this.text + this.children.map(c => c.textContent).join(''); }
  all() { return [this, ...this.children.flatMap(c => c.all())]; }
  querySelector(sel) { return this.all().find(n => sel.startsWith('.') ? n.classList.contains(sel.slice(1)) : n.id === sel.slice(1)) || null; }
}

const sandbox = {
  location: { search: '' },
  document: { getElementById: () => new Node('div'), createElement: tag => new Node(tag), querySelector: () => null, activeElement: null },
  matchMedia: () => ({ matches: false }),
  EventSource: class { close() {} },
  setTimeout: () => 0, clearTimeout, setInterval, clearInterval,
  URLSearchParams, encodeURIComponent, Date, console, Promise,
};
vm.createContext(sandbox);
vm.runInContext(script, sandbox);

const posts = [];
let release = null;
let addReply = { id: 0, text: 'x' };
sandbox.fetch = (url, init) => {
  const body = JSON.parse(init.body);
  if (url.startsWith('/actions/add')) {
    const reply = { ok: true, json: async () => addReply };
    return release ? new Promise(resolve => { release.push(() => resolve(reply)); }) : Promise.resolve(reply);
  }
  posts.push(body.value === undefined ? body : body.value);
  return Promise.resolve({ ok: true });
};

const OPTIONS = ['main', 'fix/crash-on-start', 'fix/empty-filter', 'develop', 'alpha', 'beta', 'gamma', 'delta'];
let page = null;
let nextID = 0;
function open(prompt) {
  posts.length = 0; release = null;
  const p = { id: ++nextID, kind: 'menu', varName: 'V', options: OPTIONS, freeform: true, ...prompt };
  vm.runInContext('menuDraft = { id: null }; typingRow = false', sandbox);
  sandbox.snap = { screen: 'prompt', prompt: p };
  sandbox.render = () => { page = sandbox.menu(sandbox.snap); };
  page = sandbox.menu(sandbox.snap);
}
const find = pred => page.body.flatMap(n => n ? n.all() : []).concat(page.bar.flatMap(n => n.all())).find(pred);
const search = () => find(n => n.attrs.class === 'search menu' || n.className === 'search menu');
const field = () => find(n => n.id === 'other-answer');
const cont = () => find(n => n.id === 'continue');
const cards = () => find(n => n.className === 'cards').children;
const other = () => find(n => n.className.startsWith('card other'));
const fire = (node, type, event = {}) => (node.listeners[type] || []).forEach(fn => fn({ preventDefault() {}, ...event }));
const typeIn = (node, text) => { node.value = text; fire(node, 'input'); };
const key = (node, k) => fire(node, 'keydown', { key: k });
const clickCard = text => fire(cards().find(c => c.textContent.startsWith(text)), 'click');
const optionsOn = () => cards().filter(c => c.className.split(' ').includes('on')).map(c => c.textContent);

const scenarios = [];
const scenario = (name, fn) => scenarios.push({ name, fn });
const lastPost = () => JSON.stringify(posts[posts.length - 1]);

for (const secret of [false, true]) {
  const label = secret ? 'a secret default' : 'a default that is not an option';
  const prompt = secret ? { secret: true, hasDefault: true } : { default: 'custom', hasDefault: true };
  const answer = secret ? 'null' : '{"text":"custom"}';
  scenario(`searching with ${label} chooses the top match, not the search text`, async ({ eq }) => {
    open(prompt); typeIn(search(), 'fix'); fire(cont(), 'click');
    eq(lastPost(), '"fix/empty-filter"');
  });
  scenario(`clearing the search with esc gives ${label} back`, async ({ eq }) => {
    open(prompt); typeIn(search(), 'fix'); key(search(), 'Escape');
    eq(field().value, secret ? '' : 'custom'); eq(cont().disabled, false); fire(cont(), 'click');
    eq(lastPost(), answer);
  });
  scenario(`clearing the search with backspace gives ${label} back`, async ({ eq }) => {
    open(prompt); typeIn(search(), 'fix'); typeIn(search(), '');
    eq(field().value, secret ? '' : 'custom'); fire(cont(), 'click');
    eq(lastPost(), answer);
  });
  scenario(`enter in the untouched search box submits ${label}`, async ({ eq }) => {
    open(prompt); key(search(), 'Enter');
    eq(lastPost(), answer);
  });
  scenario(`up from Other with ${label} chooses the last option`, async ({ eq }) => {
    open(prompt); key(search(), 'ArrowDown'); key(search(), 'ArrowUp'); key(search(), 'Enter');
    eq(lastPost(), '"delta"');
  });
  scenario(`enter after typing takes the highlighted option with ${label}`, async ({ eq }) => {
    open(prompt); typeIn(search(), 'fix'); key(search(), 'Enter');
    eq(lastPost(), '"fix/empty-filter"');
  });
  scenario(`clicking Other while searching makes the search the answer with ${label}`, async ({ eq }) => {
    open(prompt); typeIn(search(), 'fix'); fire(other(), 'click'); fire(cont(), 'click');
    eq(lastPost(), '{"text":"fix"}');
  });
  scenario(`a search that matches nothing is the answer with ${label}, and clearing it gives ${label} back`, async ({ eq }) => {
    open(prompt); typeIn(search(), 'zzz'); fire(cont(), 'click');
    eq(lastPost(), '{"text":"zzz"}');
    typeIn(search(), ''); fire(cont(), 'click');
    eq(lastPost(), answer);
  });
  scenario(`picking an option instead of ${label} stores the option`, async ({ eq }) => {
    open(prompt); typeIn(search(), 'fix'); clickCard('fix/crash'); fire(cont(), 'click');
    eq(lastPost(), '"fix/crash-on-start"');
  });
  scenario(`picking an option and then Other again gives ${label} back`, async ({ eq }) => {
    open(prompt); clickCard('alpha'); fire(other(), 'click');
    eq(field().value, secret ? '' : 'custom'); fire(cont(), 'click');
    eq(lastPost(), answer);
  });
}

scenario('a search chooses its top match over text typed in the field, and clearing it gives the text back', async ({ eq }) => {
  open({});
  typeIn(field(), 'mine'); typeIn(search(), 'fix'); fire(cont(), 'click');
  eq(lastPost(), '"fix/empty-filter"');
  key(search(), 'Escape'); eq(field().value, 'mine'); fire(cont(), 'click');
  eq(lastPost(), '{"text":"mine"}');
});

scenario('a secret default is not used after the person typed in the field and picked Other again', async ({ eq }) => {
  open({ secret: true, hasDefault: true });
  typeIn(field(), 'typed'); clickCard('alpha'); fire(other(), 'click'); fire(cont(), 'click');
  eq(lastPost(), '{"text":"typed"}');
});
const closed = { freeform: false };
const marked = () => cards().filter(c => c.className.split(' ').includes('at')).length;
scenario('a single choice without a default starts on its first option, chosen', async ({ eq }) => {
  open(closed);
  eq(JSON.stringify(optionsOn()), '["main"]'); eq(marked(), 0); eq(cont().disabled, false);
  fire(cont(), 'click'); eq(lastPost(), '"main"');
});
scenario('a single choice starts on its default, chosen and not outlined', async ({ eq }) => {
  open({ ...closed, hasDefault: true, default: 'develop' });
  eq(JSON.stringify(optionsOn()), '["develop"]'); eq(marked(), 0);
});
scenario('arrow keys move a single choice and enter submits it', async ({ eq }) => {
  open(closed);
  key(search(), 'ArrowDown'); key(search(), 'ArrowDown');
  eq(JSON.stringify(optionsOn()), '["fix/empty-filter"]'); eq(marked(), 0);
  key(search(), 'ArrowUp'); key(search(), 'Enter');
  eq(lastPost(), '"fix/crash-on-start"');
});
scenario('down past the last option moves a freeform single choice to Other', async ({ eq }) => {
  open({});
  for (let i = 0; i < OPTIONS.length; i++) key(search(), 'ArrowDown');
  eq(JSON.stringify(optionsOn()), '[]'); eq(other().className, 'card other on');
});
scenario('esc after a search gives back the choice from before it', async ({ eq }) => {
  open({ ...closed, hasDefault: true, default: 'develop' });
  typeIn(search(), 'fix'); eq(JSON.stringify(optionsOn()), '["fix/empty-filter"]');
  key(search(), 'Escape'); eq(JSON.stringify(optionsOn()), '["develop"]');
});
scenario('an arrow key during a search keeps the new choice when the search is cleared', async ({ eq }) => {
  open(closed);
  typeIn(search(), 'fix'); key(search(), 'ArrowDown'); key(search(), 'Escape');
  eq(JSON.stringify(optionsOn()), '["fix/crash-on-start"]');
});
scenario('a closed single choice whose search matches nothing has no answer', async ({ eq }) => {
  open(closed);
  typeIn(search(), 'zzz'); eq(cont().disabled, true);
});

const secretOption = { secret: true, hasDefault: true, default: 'develop' };
scenario('a secret default that is an option starts chosen, and enter submits it', async ({ eq }) => {
  open(secretOption);
  eq(JSON.stringify(optionsOn()), '["develop"]'); eq(field().value, '');
  key(search(), 'Enter'); eq(lastPost(), '"develop"');
});
scenario('Other has no hidden answer when a secret default is an option', async ({ eq }) => {
  open(secretOption);
  fire(other(), 'click'); eq(cont().disabled, true);
});

const multi = { multi: true, defaults: [], entries: [] };
scenario('text typed while an add is under way stays in the field', async ({ eq }) => {
  open(multi);
  release = [];
  typeIn(field(), 'one'); key(field(), 'Enter');
  typeIn(field(), 'two');
  release.forEach(fn => fn()); await new Promise(r => setImmediate(r));
  eq(field().value, 'two');
  eq(optionsOn().length, 1);
});
scenario('the text of an add that is done leaves the field', async ({ eq }) => {
  open(multi);
  typeIn(field(), 'one'); key(field(), 'Enter'); await new Promise(r => setImmediate(r));
  eq(field().value, ''); eq(optionsOn().length, 1);
});
scenario('a secret multi menu shows a default that is an option ticked, with no entry beside it', async ({ eq }) => {
  open({ ...multi, secret: true, hasDefault: true, defaults: ['docs'], entries: [], options: ['bug', 'docs'] });
  eq(JSON.stringify(optionsOn()), '["docs"]'); eq(cards().length, 2);
  clickCard('docs'); eq(JSON.stringify(optionsOn()), '[]');
  clickCard('docs'); fire(cont(), 'click');
  eq(lastPost(), '{"picks":["docs"],"entries":[],"text":""}');
});

(async () => {
  const out = [];
  for (const { name, fn } of scenarios) {
    const failures = [];
    const eq = (got, want) => { if (got !== want) failures.push(`got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`); };
    try { await fn({ eq }); } catch (e) { failures.push(String(e.stack || e)); }
    out.push({ name, failures });
  }
  process.stdout.write(JSON.stringify(out));
})();
