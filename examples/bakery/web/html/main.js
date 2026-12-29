const items = [
  { name: 'Country loaf', detail: '1 kg, 24 h rise', price: 4.8, qty: 1, shape: 'loaf' },
  { name: 'Rye with seeds', detail: '700 g', price: 5.2, qty: 0, shape: 'loaf' },
  { name: 'Butter croissant', detail: 'Baked at 7:00', price: 1.9, qty: 2, shape: 'croissant' },
];

const euros = new Intl.NumberFormat('en-IE', { style: 'currency', currency: 'EUR' });
const total = () => items.reduce((sum, item) => sum + item.qty * item.price, 0);
const count = () => items.reduce((sum, item) => sum + item.qty, 0);

const screens = ['breads', 'pay', 'ready'];
const find = (screen, name) => document.querySelector(`#screen-${screen} [data-testid="${name}"]`);

function show(name) {
  for (const screen of screens) {
    document.getElementById(`screen-${screen}`).hidden = screen !== name;
  }
  if (name === 'pay') drawLines();
}

function addBread(item, index) {
  const bread = document.getElementById('bread').content.cloneNode(true).firstElementChild;
  const part = (selector) => bread.querySelector(selector);
  bread.style.setProperty('--i', index);
  part(item.shape === 'loaf' ? '.croissant' : '.loaf').remove();
  part('h2').textContent = item.name;
  part('.detail').textContent = item.detail;
  part('.price').textContent = euros.format(item.price);
  part('.stepper').setAttribute('aria-label', item.name);
  part('.less').setAttribute('aria-label', `One less ${item.name}`);
  part('.more').setAttribute('aria-label', `One more ${item.name}`);
  const draw = () => {
    part('output').textContent = item.qty;
    part('.less').disabled = item.qty === 0;
    drawBasket();
  };
  const change = (by) => () => {
    item.qty += by;
    draw();
  };
  part('.less').addEventListener('click', change(-1));
  part('.more').addEventListener('click', change(1));
  draw();
  find('breads', 'breads').append(bread);
}

function drawBasket() {
  const many = count();
  find('breads', 'total').textContent =
    `${many} ${many === 1 ? 'item' : 'items'} · ${euros.format(total())}`;
  find('breads', 'order').disabled = many === 0;
}

function line(label, amount, className) {
  const row = document.createElement('li');
  row.className = className;
  for (const text of [label, euros.format(amount)]) {
    row.append(Object.assign(document.createElement('span'), { textContent: text }));
  }
  return row;
}

function drawLines() {
  const ordered = items.filter((item) => item.qty > 0);
  find('pay', 'lines').replaceChildren(
    ...ordered.map((item) => line(`${item.qty} × ${item.name}`, item.qty * item.price, '')),
    line('Total', total(), 'sum'),
  );
}

const email = find('pay', 'email');

function setStatus(status) {
  find('pay', 'alert').hidden = status !== 'declined';
  find('pay', 'busy').hidden = status !== 'sending';
  find('pay', 'pay').hidden = status === 'sending';
  find('pay', 'pay').disabled = !email.value.includes('@');
}

email.addEventListener('input', () => setStatus('idle'));
find('breads', 'order').addEventListener('click', () => show('pay'));
find('pay', 'form').addEventListener('submit', (event) => {
  event.preventDefault();
  setStatus('sending');
  // Stands in for the request to the bank.
  setTimeout(() => {
    setStatus('idle');
    show('ready');
  }, 900);
});
for (const link of [find('pay', 'back'), find('ready', 'again')]) {
  link.addEventListener('click', (event) => {
    event.preventDefault();
    show('breads');
  });
}

// The address can open any screen in any state, such as `?screen=pay&status=declined`.
const address = new URLSearchParams(location.search);
document.documentElement.dataset.theme = address.get('theme') ?? '';
email.value = address.get('email') ?? '';
items.forEach(addBread);
setStatus(address.get('status') ?? 'idle');
show(address.get('screen') ?? 'breads');
