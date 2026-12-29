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
    this.className = ''; this.typed = ''; this.placeholder = ''; this.disabled = false; this.text = '';
  }
  // A single-line input drops the newlines of any value it is given.
  get value() { return this.typed; }
  set value(v) { this.typed = this.tag === 'input' ? String(v).replace(/[\r\n]/g, '') : v; }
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
// ruled lists the answers asked about, and refuse is hobnob's word on one, or
// null for a ruling that fails.
let ruled = [];
let refuse = () => '';
let rulings = null;
const settle = () => new Promise(r => setImmediate(r));
sandbox.fetch = (url, init) => {
  const body = JSON.parse(init.body);
  if (url.startsWith('/actions/rule')) {
    ruled.push(body.value);
    const refusal = refuse(body.value);
    const reply = { ok: refusal !== null, json: async () => (refusal ? { refusal } : {}) };
    return rulings ? new Promise(resolve => { rulings.push(() => resolve(reply)); }) : Promise.resolve(reply);
  }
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
function open(prompt, word = () => '') {
  posts.length = 0; release = null; ruled = []; refuse = word; rulings = null;
  const p = { id: ++nextID, layout: 'freeform-single', start: { picks: ['main'] }, varName: 'V', options: OPTIONS, ...prompt };
  vm.runInContext("menuDraft = { id: null }; ruled = { id: null }; typingRow = false; draft = { id: null, text: '', touched: false }", sandbox);
  sandbox.snap = { screen: 'prompt', prompt: p };
  sandbox.render = () => { page = sandbox.ask(sandbox.snap); };
  page = sandbox.ask(sandbox.snap);
}
const find = pred => page.body.flatMap(n => n ? n.all() : []).concat(page.bar.flatMap(n => n.all())).find(pred);
const search = () => find(n => n.attrs.class === 'search menu' || n.className === 'search menu');
const field = () => find(n => n.id === 'other-answer');
const cont = () => find(n => n.id === 'continue');
const cards = () => find(n => n.className === 'cards').children;
const refusal = () => find(n => n.id === 'refusal').textContent;
const lastRuled = () => JSON.stringify(ruled[ruled.length - 1]);
const needsAnswer = value => (value === '' ? 'an answer is required' : '');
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
  const prompt = secret ? { secret: true, textHidden: true, start: { onText: true } } : { start: { text: 'custom', onText: true } };
  const answer = secret ? 'null' : '{"text":"custom"}';
  scenario(`searching with ${label} chooses the top match, not the search text`, async ({ eq }) => {
    open(prompt); typeIn(search(), 'fix'); fire(cont(), 'click');
    eq(lastPost(), '"fix/empty-filter"');
  });
  scenario(`clearing the search with esc gives ${label} back`, async ({ eq }) => {
    open(prompt); typeIn(search(), 'fix'); key(search(), 'Escape');
    eq(field().value, secret ? '' : 'custom'); await settle(); eq(cont().disabled, false); fire(cont(), 'click');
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
  open({ secret: true, textHidden: true, start: { onText: true } });
  typeIn(field(), 'typed'); clickCard('alpha'); fire(other(), 'click'); fire(cont(), 'click');
  eq(lastPost(), '{"text":"typed"}');
});
const closed = { layout: 'closed-menu' };
const marked = () => cards().filter(c => c.className.split(' ').includes('at')).length;
scenario('a single choice given no pick starts with none', async ({ eq }) => {
  open({ ...closed, start: {} });
  eq(JSON.stringify(optionsOn()), '[]'); eq(lastRuled(), '""');
});
scenario('a single choice starts on the first option it is given, chosen', async ({ eq }) => {
  open(closed);
  eq(JSON.stringify(optionsOn()), '["main"]'); eq(marked(), 0); await settle(); eq(cont().disabled, false);
  fire(cont(), 'click'); eq(lastPost(), '"main"');
});
scenario('a single choice starts on its default, chosen and not outlined', async ({ eq }) => {
  open({ ...closed, start: { picks: ['develop'] } });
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
  open({ ...closed, start: { picks: ['develop'] } });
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
  refuse = needsAnswer;
  typeIn(search(), 'zzz'); await settle();
  eq(lastRuled(), '""'); eq(cont().disabled, true); eq(refusal(), 'an answer is required');
});

const secretOption = { secret: true, start: { picks: ['develop'] } };
scenario('a secret default that is an option starts chosen, and enter submits it', async ({ eq }) => {
  open(secretOption);
  eq(JSON.stringify(optionsOn()), '["develop"]'); eq(field().value, '');
  key(search(), 'Enter'); eq(lastPost(), '"develop"');
});
scenario('Other has no hidden answer when a secret default is an option', async ({ eq }) => {
  open(secretOption);
  fire(other(), 'click'); eq(lastRuled(), '{"text":""}');
});

const multi = { layout: 'freeform-multi', multi: true, start: {} };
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
  open({ ...multi, secret: true, start: { picks: ['docs'] }, options: ['bug', 'docs'] });
  eq(JSON.stringify(optionsOn()), '["docs"]'); eq(cards().length, 2);
  clickCard('docs'); eq(JSON.stringify(optionsOn()), '[]');
  clickCard('docs'); fire(cont(), 'click');
  eq(lastPost(), '{"picks":["docs"],"entries":[],"text":""}');
});

// Each layout continued untouched posts its start, as the terminal's enter does.
const textField = () => find(n => n.id === 'answer');
const layouts = [
  { name: 'a text box starts filled', prompt: { layout: 'text-box', options: undefined, start: { text: 'ada' } },
    check: eq => { eq(textField().value, 'ada'); eq(field(), undefined); }, posts: '"ada"' },
  { name: 'a secret text box starts empty over its hidden text', prompt: { layout: 'text-box', options: undefined, secret: true, textHidden: true },
    check: eq => { eq(textField().value, ''); eq(textField().attrs.placeholder, '••••'); }, posts: 'null' },
  { name: 'a closed menu starts on its pick, with no typing row', prompt: { ...closed, start: { picks: ['beta'] } },
    check: eq => { eq(JSON.stringify(optionsOn()), '["beta"]'); eq(field(), undefined); }, posts: '"beta"' },
  { name: 'a ticking closed menu starts with its picks ticked', prompt: { ...closed, multi: true, start: { picks: ['alpha', 'beta'] } },
    check: eq => { eq(JSON.stringify(optionsOn()), '["alpha","beta"]'); eq(find(n => n.id === 'add-entry'), undefined); },
    posts: '{"picks":["alpha","beta"],"entries":[],"text":""}' },
  { name: 'a freeform single on an option starts with it chosen', prompt: { start: { picks: ['beta'] } },
    check: eq => { eq(JSON.stringify(optionsOn()), '["beta"]'); eq(other().className, 'card other'); eq(field().value, ''); }, posts: '"beta"' },
  { name: 'a freeform single on text starts on Other holding it', prompt: { start: { text: 'zed', onText: true } },
    check: eq => { eq(JSON.stringify(optionsOn()), '[]'); eq(other().className, 'card other on'); eq(field().value, 'zed'); }, posts: '{"text":"zed"}' },
  { name: 'a freeform multi starts with its picks and entries ticked', prompt: { ...multi, start: { picks: ['beta'], entries: ['zed'] } },
    check: eq => { eq(JSON.stringify(optionsOn()), '["beta","zed"]'); eq(field().value, ''); },
    posts: '{"picks":["beta"],"entries":[0],"text":""}' },
  { name: 'multi text is a typing row under its entries', prompt: { layout: 'multi-text', multi: true, options: undefined, start: { entries: ['x', 'y'] } },
    check: eq => { eq(JSON.stringify(optionsOn()), '["x","y"]'); eq(field().value, ''); eq(find(n => n.id === 'add-entry') !== undefined, true);
      eq(find(n => n.className === 'empty'), undefined); },
    posts: '{"picks":[],"entries":[0,1],"text":""}' },
];
for (const l of layouts) {
  scenario(l.name, async ({ eq }) => {
    open(l.prompt); l.check(eq); await settle(); eq(cont().disabled, false); fire(cont(), 'click');
    eq(lastPost(), l.posts);
  });
}

const picker = { layout: 'picker', options: undefined, start: {},
  picker: { type: 'file', open: '/w', selected: [], columns: [{ path: '/w', entries: [{ name: 'a.txt', pickable: true }] }] } };
const ruledPrompts = [
  { name: 'a text box', prompt: { layout: 'text-box', options: undefined, start: {} }, act: () => typeIn(textField(), 'x'), asks: '"x"' },
  { name: 'a single choice', prompt: closed, act: () => clickCard('beta'), asks: '"beta"' },
  { name: 'a multi menu', prompt: multi, act: () => typeIn(field(), 'x'), asks: '{"picks":[],"entries":[],"text":"x"}' },
  { name: 'a picker', prompt: picker, act: () => fire(find(n => n.textContent === 'a.txt' && n.tag === 'button'), 'click'), asks: '"/w/a.txt"' },
];
for (const c of ruledPrompts) {
  scenario(`${c.name} disables Continue and says why when hobnob refuses its answer`, async ({ eq }) => {
    open(c.prompt); await settle();
    eq(cont().disabled, false); eq(refusal(), '');
    refuse = () => 'not that'; c.act(); await settle();
    eq(lastRuled(), c.asks); eq(cont().disabled, true); eq(refusal(), 'not that');
  });
}
scenario('a required prompt opened empty disables Continue without saying why yet', async ({ eq }) => {
  open({ layout: 'text-box', options: undefined, start: {} }, needsAnswer); await settle();
  eq(cont().disabled, true); eq(refusal(), '');
});
scenario('a start that hobnob refuses says why as the prompt opens', async ({ eq }) => {
  open({ layout: 'text-box', options: undefined, start: { text: 'bad' } }, () => 'bad is no good'); await settle();
  eq(refusal(), 'bad is no good');
});
scenario('a ruling on an answer since changed is ignored', async ({ eq }) => {
  open({ layout: 'text-box', options: undefined, start: {} }); await settle();
  rulings = [];
  refuse = () => 'stale'; typeIn(textField(), 'a');
  refuse = () => ''; typeIn(textField(), 'ab');
  rulings[1](); await settle(); rulings[0](); await settle();
  eq(cont().disabled, false); eq(refusal(), '');
});
scenario('Continue is disabled as a prompt opens, until hobnob has ruled', async ({ eq }) => {
  open({ layout: 'text-box', options: undefined, start: {} }, needsAnswer);
  eq(cont().disabled, true); await settle(); eq(cont().disabled, true);
  open({ layout: 'text-box', options: undefined, start: { text: 'ada' } });
  eq(cont().disabled, true); await settle(); eq(cont().disabled, false);
});
scenario('a ruling that fails leaves the answer free to send', async ({ eq }) => {
  open({ layout: 'text-box', options: undefined, start: {} }, () => null); await settle();
  eq(cont().disabled, false); key(textField(), 'Enter'); eq(lastPost(), '""');
});
scenario('enter sends an answer still being ruled on, and not one ruled out', async ({ eq }) => {
  open({ layout: 'text-box', options: undefined, start: {} }, needsAnswer); await settle();
  key(textField(), 'Enter'); eq(posts.length, 0);
  rulings = []; typeIn(textField(), 'x'); key(textField(), 'Enter');
  eq(lastPost(), '"x"');
});

const lines = 'a\tb\r\nc';
const textDefaults = [
  { name: 'a text box', prompt: { layout: 'text-box', options: undefined, start: { text: lines } }, row: textField, posts: JSON.stringify(lines) },
  { name: 'a freeform typing row', prompt: { start: { text: lines, onText: true } }, row: field, posts: JSON.stringify({ text: lines }) },
];
for (const d of textDefaults) {
  scenario(`${d.name} accepted as it opened posts its default's tabs and newlines`, async ({ eq }) => {
    open(d.prompt); eq(d.row().value, 'a\tbc'); fire(cont(), 'click');
    eq(lastPost(), d.posts);
  });
  scenario(`${d.name} edited and put back posts its default's tabs and newlines`, async ({ eq }) => {
    open(d.prompt); typeIn(d.row(), 'a\tbcd'); typeIn(d.row(), 'a\tbc'); fire(cont(), 'click');
    eq(lastPost(), d.posts);
  });
  scenario(`${d.name} that was edited posts what it shows`, async ({ eq }) => {
    open(d.prompt); typeIn(d.row(), 'a\tbcd'); fire(cont(), 'click');
    eq(lastPost(), d.posts.replace(JSON.stringify(lines), JSON.stringify('a\tbcd')));
  });
}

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
